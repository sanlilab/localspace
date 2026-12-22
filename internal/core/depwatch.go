package core

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

const (
	// depQuiet is how long the files that a service depends on stay as they are before lo acts on them: a branch
	// switch or a pull writes many files, one after the other.
	depQuiet = 2 * time.Second
	// depSlack lets a look that comes a little early count, since the supervisor looks about depQuiet apart.
	depSlack = 250 * time.Millisecond
	// installTimeout is the longest an install runs.
	installTimeout = 15 * time.Minute
	// tailBytes is how much of the end of an install's output a tail keeps, and tailLines how many lines of it an
	// event shows.
	tailBytes = 4096
	tailLines = 5
	tailRunes = 400
)

// stamp is what the supervisor remembers of a file between two looks.
type stamp struct{ mod, size int64 }

// fileSet is the files a watch looks at, by path, as they were at one look.
type fileSet map[string]stamp

func add(set fileSet, path string) {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		set[path] = stamp{info.ModTime().UnixNano(), info.Size()}
	}
}

// changedFiles are the paths that differ between two looks: added, removed or written again, sorted.
func changedFiles(before, after fileSet) []string {
	var out []string

	for path, was := range before {
		if now, ok := after[path]; !ok || now != was {
			out = append(out, path)
		}
	}

	for path := range after {
		if _, ok := before[path]; !ok {
			out = append(out, path)
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// depProbe is one set of files that the supervisor looks at for a workspace, and the services a change in it is
// about.
type depProbe struct {
	key string
	// label is what an event calls the change, when it is not the names of the files that changed.
	label string
	// prefix goes before the name of each file that changed in a label.
	prefix string
	// reinstall says that a change installs the dependencies of its services again, and not only starts them again.
	reinstall bool
	services  []string
	scan      func() fileSet
}

// depChange is what the supervisor waits to do to one service.
type depChange struct {
	reinstall bool
	labels    []string
	files     []string
}

// depWatch is what the supervisor remembers of the dependency files of one workspace between its looks.
type depWatch struct {
	snaps   map[string]fileSet
	pending map[string]*depChange
	// last is the look that saw the latest change.
	last time.Time
}

func (s *supervisor) depsOf(id string) *depWatch {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.deps[id] == nil {
		s.deps[id] = &depWatch{snaps: map[string]fileSet{}, pending: map[string]*depChange{}}
	}

	return s.deps[id]
}

// installLock is the lock of one environment that services share: the same directory and the same install.
func (s *supervisor) installLock(key string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.installs[key] == nil {
		s.installs[key] = &sync.Mutex{}
	}

	return s.installs[key]
}

// observe looks at the files of probes and remembers the services that a change since the last look is about.
// Files seen for the first time are the state to compare with, not a change.
func (w *depWatch) observe(probes []depProbe, now time.Time) {
	seen := map[string]bool{}

	for _, p := range probes {
		seen[p.key] = true

		after := p.scan()
		before, looked := w.snaps[p.key]
		w.snaps[p.key] = after

		files := changedFiles(before, after)
		if !looked || len(files) == 0 {
			continue
		}

		w.last = now

		for _, name := range p.services {
			ch := w.pending[name]
			if ch == nil {
				ch = &depChange{}
				w.pending[name] = ch
			}

			ch.reinstall = ch.reinstall || p.reinstall
			ch.labels = append(ch.labels, p.labelOf(files))
			ch.files = append(ch.files, files...)
		}
	}

	maps.DeleteFunc(w.snaps, func(key string, _ fileSet) bool { return !seen[key] })
}

// labelOf names the change of files in p.
func (p depProbe) labelOf(files []string) string {
	if p.label != "" {
		return p.label
	}

	names := make([]string, len(files))
	for i, f := range files {
		names[i] = p.prefix + filepath.Base(f)
	}

	slices.Sort(names)

	return strings.Join(slices.Compact(names), ", ")
}

// labelsOf is what changed, as an event says it.
func (ch *depChange) labelsOf() string {
	labels := slices.Clone(ch.labels)
	slices.Sort(labels)

	return strings.Join(slices.Compact(labels), ", ")
}

// serviceDir is the directory service s of l runs in, in the checkouts paths.
func serviceDir(l *loaded, paths map[string]string, s template.Service) string {
	return filepath.Join(paths[l.repoOf(s)], s.Dir)
}

// watchGlobs are the patterns of the files that service s depends on: what its template says, else the lockfiles
// that discovery finds in dir.
func watchGlobs(s template.Service, dir string) []string {
	switch {
	case s.Watch.Off:
		return nil
	case s.Watch.Globs != nil:
		return s.Watch.Globs
	}

	return discover.Lockfiles(os.DirFS(dir))
}

// globSet is the files of the patterns in dir.
func globSet(dir string, patterns []string) fileSet {
	set := fileSet{}

	for _, p := range patterns {
		matches, _ := filepath.Glob(filepath.Join(dir, p))
		for _, m := range matches {
			add(set, m)
		}
	}

	return set
}

// runningFrom are the services of l that run now from a source, as processes or containers.
func runningFrom(l *loaded) []string {
	var names []string

	for _, name := range slices.Sorted(maps.Keys(l.t.Services)) {
		u, ok := l.units[name]
		if ok && u.Kind == kindService && u.Status == contract.UnitRunning && l.t.Services[name].FromSource() {
			names = append(names, name)
		}
	}

	return names
}

// depProbes are the files to look at for the running services of l: each service's own, and the package files of
// the packages that they use.
func depProbes(l *loaded, paths map[string]string) []depProbe {
	running := runningFrom(l)

	var probes []depProbe

	for _, name := range running {
		dir := serviceDir(l, paths, l.t.Services[name])

		globs := watchGlobs(l.t.Services[name], dir)
		if len(globs) == 0 {
			continue
		}

		probes = append(probes, depProbe{
			key: "service/" + name, reinstall: true, services: []string{name},
			scan: func() fileSet { return globSet(dir, globs) },
		})
	}

	for _, name := range slices.Sorted(maps.Keys(l.base.Packages)) {
		consumers := slices.DeleteFunc(slices.Clone(l.base.Packages[name].Consumers),
			func(c string) bool { return !slices.Contains(running, c) })
		if len(consumers) == 0 {
			continue
		}

		dir, ok := packageDir(l, paths, l.base.Packages[name])
		if !ok {
			continue
		}

		probes = append(probes,
			depProbe{
				key: "package/" + name + "/manifest", prefix: name + " ", reinstall: true, services: consumers,
				scan: func() fileSet { return manifestSet(dir) },
			},
			depProbe{
				key: "package/" + name + "/source", label: name + " source", services: consumers,
				scan: func() fileSet { return sourceSet(dir) },
			})
	}

	return probes
}

// packageDir is the directory of package p in the checkout of its repository; false when paths has no checkout of it.
func packageDir(l *loaded, paths map[string]string, p template.Package) (string, bool) {
	repo := p.Repo
	if l.row.Mode == contract.ModeWorktree {
		repo = l.row.Template
	}

	root := paths[repo]

	return filepath.Join(root, p.Path), root != ""
}

// manifestSet is the manifests and lockfiles in the top directory of a package.
func manifestSet(dir string) fileSet {
	set := fileSet{}

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() && discover.IsDependencyFile(e.Name()) {
			add(set, filepath.Join(dir, e.Name()))
		}
	}

	return set
}

// sourceSet is the files of a package that are its code: all but its manifests, what tools generate and what
// editors leave beside the file they write.
func sourceSet(dir string) fileSet {
	set := fileSet{}

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil //nolint:nilerr // an entry that cannot be read is not code to follow.
		case d.IsDir():
			if path != dir && ignoredDir(d.Name()) {
				return filepath.SkipDir
			}
		case filepath.Dir(path) == dir && discover.IsDependencyFile(d.Name()), ignoredFile(d.Name()):
		default:
			add(set, path)
		}

		return nil
	})

	return set
}

// ignoredDir reports a directory of a package that holds no code of it: version control, installed dependencies and
// what tools generate.
func ignoredDir(name string) bool {
	switch name {
	case ".git", "node_modules", "__pycache__", ".venv", "venv", ".tox", "dist", "build", "target":
		return true
	}

	return strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".egg-info")
}

// ignoredFile reports a file that is no code: a hidden one, compiled code and what editors write beside a file.
func ignoredFile(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, "~") {
		return true
	}

	switch filepath.Ext(name) {
	case ".pyc", ".pyo", ".swp", ".swx", ".tmp":
		return true
	}

	return false
}

// watchDeps looks at the dependency files of the running services of l, and when they have stayed as they are for
// [depQuiet] after a change, installs again and starts the services again.
func (s *supervisor) watchDeps(ctx context.Context, l *loaded) {
	paths, ok := l.checkouts()
	if !ok {
		return
	}

	w := s.depsOf(l.row.ID)
	now := s.now()

	w.observe(depProbes(l, paths), now)

	if len(w.pending) == 0 || now.Sub(w.last) < depQuiet-depSlack {
		return
	}

	if !s.applyDeps(ctx, l.row, w) {
		return
	}

	// What the install and the restart wrote is the state to compare with from now on.
	w.pending, w.snaps = map[string]*depChange{}, map[string]fileSet{}

	if after, err := s.c.load(ctx, l.row); err == nil {
		w.observe(depProbes(after, paths), now)
	}
}

// depTask is what applyDeps does to one service.
type depTask struct {
	name    string
	change  *depChange
	install string
	dir     string
}

// applyDeps installs again, once for each environment, then starts again the services whose files changed; it
// reports whether it did, which it does not while another operation holds the workspace.
func (s *supervisor) applyDeps(ctx context.Context, row db.Workspace, w *depWatch) bool {
	c := s.c

	h, ok := c.tryHold(ctx, row)
	if !ok {
		return false
	}
	defer h.release()

	l, err := c.load(ctx, h.row)
	if err != nil {
		return false
	}

	paths, ok := l.checkouts()
	if !ok {
		return false
	}

	tasks := c.depTasks(ctx, l, paths, w.pending)
	failed := s.installAll(ctx, l, paths, tasks)

	var restart []string

	for _, t := range tasks {
		if msg, bad := failed[t.name]; bad {
			c.failInstall(ctx, l, t, msg)
		} else {
			restart = append(restart, t.name)
		}
	}

	c.restartDeps(ctx, h, l, paths, tasks, restart)

	return true
}

// depTasks are the services that changes are about and that still run, sorted, each with the install it asks for.
func (c *Core) depTasks(
	ctx context.Context,
	l *loaded,
	paths map[string]string,
	changes map[string]*depChange,
) []depTask {
	var tasks []depTask

	for _, name := range slices.Sorted(maps.Keys(changes)) {
		if u, ok := l.units[name]; !ok || u.Status != contract.UnitRunning {
			continue
		}

		s := l.t.Services[name]
		t := depTask{name: name, change: changes[name], dir: serviceDir(l, paths, s)}

		if t.change.reinstall && s.RunKind() == contract.RunProcess {
			t.install = c.installStep(ctx, l, name)
		}

		tasks = append(tasks, t)
	}

	return tasks
}

// installStep is the install that service name of l runs before it starts: its template's, else the one discovery
// finds in its directory as it is now; empty when it has none.
func (c *Core) installStep(ctx context.Context, l *loaded, name string) string {
	var found discover.Result

	if fsys := stateFiles(ctx, l.base, l.sources)(name); fsys != nil {
		found = discover.Detect(fsys)
	}

	return l.base.Services[name].Install.Step(found.Setup)
}

// installAll runs the install of each environment of tasks once: services in the same directory with the same
// install share it. It returns why each service whose install failed did not get one.
func (s *supervisor) installAll(
	ctx context.Context,
	l *loaded,
	paths map[string]string,
	tasks []depTask,
) map[string]string {
	groups := map[string][]depTask{}

	for _, t := range tasks {
		if t.install != "" {
			key := t.dir + "\x00" + t.install
			groups[key] = append(groups[key], t)
		}
	}

	failed := map[string]string{}

	for _, key := range slices.Sorted(maps.Keys(groups)) {
		group := groups[key]

		tail, err := s.install(ctx, l, paths, group[0], key)
		if err == nil {
			continue
		}

		for _, t := range group {
			failed[t.name] = cmp.Or(tail, err.Error())
		}
	}

	return failed
}

// install runs the install of t, which others that use the same environment wait for, and returns the end of its
// output when it fails.
func (s *supervisor) install(
	ctx context.Context,
	l *loaded,
	paths map[string]string,
	t depTask,
	key string,
) (string, error) {
	lock := s.installLock(key)
	lock.Lock()
	defer lock.Unlock()

	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()

	c := s.c

	engine, err := c.engine(l.units[t.name].Engine)
	if err != nil {
		return "", err
	}

	vars, err := c.buildEnv(ctx, l, t.name, nil)
	if err != nil {
		return "", err
	}

	var out tailWriter

	u := c.unitOf(&run{l: l, paths: paths}, t.name, vars)

	if err = c.runBeforeTee(ctx, engine, u, t.install, "install of "+t.name, &out); err != nil {
		return out.tail(), err
	}

	return "", nil
}

// failInstall stops service t, which cannot start again onto the dependencies that its failed install left, and
// records it as failed with the end of the install's output, and the command that tries again.
func (c *Core) failInstall(ctx context.Context, l *loaded, t depTask, why string) {
	u := l.units[t.name]
	retry := fmt.Sprintf("lo restart %s --service %s", l.row.Name, t.name)
	labels := t.change.labelsOf()

	if err := c.stopUnit(ctx, l.row, u); err != nil {
		return
	}

	msg := fmt.Sprintf("%s changed; the install failed, so %s did not start again: %s (fix it, then %s)",
		labels, t.name, why, retry)

	if c.setUnitStatus(ctx, nil, u, contract.UnitFailed, contract.EventUnitFailed, msg) == nil {
		c.notify(ctx, fmt.Sprintf("%s: %s failed: %s changed and its install failed; fix it, then run %s",
			l.row.Name, t.name, labels, retry))
	}

	_ = c.runningStatus(ctx, l.row)
}

// restartDeps starts the services names again, of the workspace that h holds, and records each as an event.
func (c *Core) restartDeps(
	ctx context.Context,
	h hold,
	l *loaded,
	paths map[string]string,
	tasks []depTask,
	names []string,
) {
	if len(names) == 0 {
		return
	}

	opts := startOptions{installed: map[string]bool{}, rebuild: map[string]bool{}}
	did := map[string]string{}

	for _, t := range tasks {
		s := l.t.Services[t.name]

		if s.RunKind() == contract.RunProcess {
			// The install was done above when the change asks for it, and a start again for new code does not need one.
			opts.installed[t.name] = true
		}

		switch {
		case t.install != "":
			did[t.name] = "reinstalled and restarted"
		case s.RunKind() == contract.RunContainer && t.change.reinstall:
			opts.rebuild[t.name] = s.SwitchAction(
				repoPaths(paths[l.repoOf(s)], t.change.files),
			) == template.SwitchRebuild
			did[t.name] = "rebuilt and restarted"
		default:
			did[t.name] = "restarted"
		}
	}

	res, err := c.restartHeldWith(ctx, h, contract.UpRequest{Name: l.row.Name, Services: names}, opts)

	for _, name := range names {
		msg := fmt.Sprintf("%s changed; %s %s", tasksLabels(tasks, name), did[name], name)

		switch {
		case err != nil:
			msg = fmt.Sprintf("%s changed; could not restart %s: %v", tasksLabels(tasks, name), name, err)
		case slices.Contains(res.Failed, name):
			c.notify(ctx, fmt.Sprintf("%s: %s did not start after %s changed; lo restart %s --service %s tries again",
				l.row.Name, name, tasksLabels(tasks, name), l.row.Name, name))

			continue
		}

		_ = c.change(ctx, nil, l.row.ID, contract.EventUnitRestarted, name, msg, noop)
	}
}

// tasksLabels is what changed for service name, as the task of it says.
func tasksLabels(tasks []depTask, name string) string {
	i := slices.IndexFunc(tasks, func(t depTask) bool { return t.name == name })

	return tasks[i].change.labelsOf()
}

// repoPaths are files, given with their full path, as paths in the repository at root, with / as the separator.
func repoPaths(root string, files []string) []string {
	out := make([]string, 0, len(files))

	for _, f := range files {
		if rel, err := filepath.Rel(root, f); err == nil {
			out = append(out, filepath.ToSlash(rel))
		}
	}

	return out
}

// tailWriter keeps the end of what is written to it.
type tailWriter struct{ buf []byte }

func (t *tailWriter) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > tailBytes {
		t.buf = t.buf[len(t.buf)-tailBytes:]
	}

	return len(p), nil
}

// tail is the last lines of what was written, on one line, not longer than [tailRunes].
func (t *tailWriter) tail() string {
	var lines []string

	for line := range strings.Lines(string(t.buf)) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}

	out := strings.Join(lines[max(0, len(lines)-tailLines):], " | ")
	if r := []rune(out); len(r) > tailRunes {
		out = "…" + string(r[len(r)-tailRunes:])
	}

	return out
}
