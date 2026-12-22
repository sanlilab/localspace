package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
	"github.com/sanlilab/localspace/internal/core/require"
	"github.com/sanlilab/localspace/internal/core/source"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

var pythonNameSeparators = regexp.MustCompile(`[-_.]+`)

// warnPackages tells, for each package of the template that a started service uses, whether the service takes the
// code of the package from the checkout of this workspace, and whether the language it runs on is one that the
// package supports. Each thing that is wrong is a warning with the way to fix it.
func (c *Core) warnPackages(ctx context.Context, ru *run, started []string) {
	l := ru.l

	if ru.restarting != nil {
		return
	}

	for _, name := range slices.Sorted(maps.Keys(l.base.Packages)) {
		p := l.base.Packages[name]
		dir, ok := packageDir(l, ru.paths, p)
		if !ok {
			continue // addPackageSources tells why
		}

		pkg := discover.Package(os.DirFS(dir))

		for _, consumer := range p.Consumers {
			if !slices.Contains(started, consumer) {
				continue
			}

			cdir := serviceDir(l, ru.paths, l.t.Services[consumer])
			root := ru.paths[l.repoOf(l.t.Services[consumer])]

			for _, problem := range packageProblems(ctx, pkg, dir, cdir, root) {
				ru.warnings = append(ru.warnings, fmt.Sprintf("%s uses package %s: %s", consumer, name, problem))
			}
		}
	}
}

// addPackageSources records a source for each repository of a package that a service here uses and the workspace has
// none of: one made before its template had the package, or before lo resolved it. A repository that does not
// resolve is a warning, because the services start without it.
func (c *Core) addPackageSources(ctx context.Context, ru *run) error {
	l := ru.l
	if l.row.Mode == contract.ModeWorktree {
		return nil
	}

	added := false

	for _, repo := range l.base.PackageRepos(slices.Collect(maps.Keys(l.units))) {
		if hasSource(l, repo) {
			continue
		}

		sources, err := source.Resolve(ctx, subset(l.base, nil, nil), []string{repo}, nil, "")
		if _, refused := errors.AsType[*contract.Error](err); refused {
			ru.warnings = append(ru.warnings, fmt.Sprintf(
				"the packages of repo %s are not in the workspace, so a change in them restarts nothing: %v",
				repo,
				err,
			))

			continue
		}

		if err != nil {
			return err
		}

		if err = c.store.Tx(ctx, func(q *db.Queries) error {
			return insertSources(ctx, q, l.row.ID, creation{t: l.base, mode: l.row.Mode, sources: sources})
		}); err != nil {
			return err
		}

		added = true
	}

	if !added {
		return nil
	}

	return c.refresh(ctx, l)
}

// packageProblems are what is wrong with how the service in cdir, in the repository at root, uses pkg, whose code
// is in dir.
func packageProblems(ctx context.Context, pkg discover.Pkg, dir, cdir, root string) []string {
	var problems []string

	var have, lang string

	switch pkg.Bin {
	case "python3":
		venv := findUp(cdir, root, ".venv", "venv")
		problems = append(problems, pythonProblems(venv, pkg.Name, dir)...)
		have, lang = require.Version(ctx, pythonOf(venv)), "python"
	case "node":
		problems = append(problems, nodeProblems(cdir, root, pkg.Name, dir)...)
		have, lang = require.Version(ctx, "node"), "node"
	}

	if pkg.Version != "" && have != "" {
		if ok, err := require.Satisfies(have, pkg.Version); err == nil && !ok {
			problems = append(
				problems,
				fmt.Sprintf("it needs %s %s and the service runs %s %s: run the service with a "+
					"version that fits", lang, pkg.Version, lang, have),
			)
		}
	}

	return problems
}

// pythonOf is the python of venv, or python3 on the path when there is no venv.
func pythonOf(venv string) string {
	for _, p := range []string{"bin/python", "Scripts/python.exe"} {
		if full := filepath.Join(venv, p); venv != "" && fileExists(full) {
			return full
		}
	}

	return "python3"
}

func fileExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && !info.IsDir()
}

// findUp is the first directory called one of names in dir or in a parent of it up to root; empty when none.
func findUp(dir, root string, names ...string) string {
	for {
		for _, n := range names {
			if info, err := os.Stat(filepath.Join(dir, n)); err == nil && info.IsDir() {
				return filepath.Join(dir, n)
			}
		}

		parent := filepath.Dir(dir)
		if dir == root || parent == dir {
			return ""
		}

		dir = parent
	}
}

// sameDir reports whether a and b are the same directory, through links.
func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)

	return errA == nil && errB == nil && ra == rb
}

// pythonProblems tells whether the venv has the package name from somewhere other than its code in dir: an
// installed copy, or an editable install of another directory. A venv without the package says nothing.
func pythonProblems(venv, name, dir string) []string {
	if venv == "" || name == "" {
		return nil
	}

	normal := pythonNameSeparators.ReplaceAllString(strings.ToLower(name), "_")

	for _, sp := range sitePackages(venv) {
		infos, _ := filepath.Glob(filepath.Join(sp, normal+"-*.dist-info"))
		if len(infos) == 0 {
			continue
		}

		var direct struct {
			URL     string `json:"url"`
			DirInfo struct {
				Editable bool `json:"editable"`
			} `json:"dir_info"`
		}

		b, _ := os.ReadFile(filepath.Join(infos[0], "direct_url.json"))
		_ = json.Unmarshal(b, &direct)

		from, _ := url.Parse(direct.URL)

		switch {
		case direct.DirInfo.Editable && from != nil && sameDir(from.Path, dir):
			return nil
		case direct.DirInfo.Editable && from != nil && from.Path != "":
			return []string{
				fmt.Sprintf("its venv installs %s as editable from %s, not from %s: %s", name, from.Path, dir,
					editableFix(dir)),
			}
		}

		return []string{fmt.Sprintf("its venv holds an installed copy of %s in %s, not the code in %s: %s", name, sp,
			dir, editableFix(dir))}
	}

	return nil
}

func editableFix(dir string) string {
	return fmt.Sprintf("run pip install -e %s in that venv (uv pip install -e %s for a uv venv)", dir, dir)
}

// sitePackages are the site-packages directories of venv.
func sitePackages(venv string) []string {
	unix, _ := filepath.Glob(filepath.Join(venv, "lib", "python*", "site-packages"))

	return append(unix, filepath.Join(venv, "Lib", "site-packages"))
}

// nodeProblems tells whether node_modules next to the service, or above it in the repository, holds the package name
// as a copy rather than as a link to its code in dir.
func nodeProblems(cdir, root, name, dir string) []string {
	if name == "" {
		return nil
	}

	for at := cdir; ; at = filepath.Dir(at) {
		installed := filepath.Join(at, "node_modules", filepath.FromSlash(name))

		if _, err := os.Lstat(installed); err == nil {
			if sameDir(installed, dir) {
				return nil
			}

			return []string{fmt.Sprintf(
				"%s holds a copy or a link to other code of %s, not %s: depend on it with a link or workspace entry "+
					"that points there, then install again", installed, name, dir)}
		}

		if at == root || filepath.Dir(at) == at {
			return nil
		}
	}
}
