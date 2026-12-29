package core

import (
	"cmp"
	"context"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
	"github.com/sanlilab/localspace/internal/core/require"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// checkStart checks what those of services that are not running must find on this machine before an up starts anything,
// and settles the workspace again when that refuses it or when ru only checks, which starts nothing. done says the up
// ends here, with the result and error to return. A restart did this before it stopped anything.
func (c *Core) checkStart(ctx context.Context, ru *run, services []string) (bool, contract.UpResult, error) {
	if ru.restarting != nil || ru.checked {
		return false, contract.UpResult{}, nil
	}

	l, names := ru.l, ownServices(ru.l, services)

	// What runs has what it needs, so it does not hold up the rest of its context either.
	if !ru.check || together(ctx, l.row.Name) {
		names = idle(l, names)
	}

	err := c.checkRequires(ctx, l, names)
	if err == nil && !ru.check {
		return false, contract.UpResult{}, nil
	}

	if err == nil {
		err = c.upShared(ctx, l, ru, services)
	}

	ws, settleErr := c.settle(ctx, l)
	if err != nil {
		return true, contract.UpResult{}, err
	}

	return true, contract.UpResult{Workspace: ws, Failed: []string{}}, settleErr
}

// idle are the services among names that do not run.
func idle(l *loaded, names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return l.units[name].Status == contract.UnitRunning
	})
}

// checkRestart places what a restart of services needs and the template gained, and checks what the services that a restart of services starts again need: also those that they depend
// on, unless only is set.
func (c *Core) checkRestart(ctx context.Context, row db.Workspace, services []string, only bool) error {
	l, err := c.load(ctx, row)
	if err != nil {
		return err
	}

	if left := lo.Intersect(services, absent(l.base, l.full)); len(left) > 0 {
		return contract.Errorf(contract.NotFound, "workspace %s does not have %s; lo up %s --service %s adds it",
			row.Name, left[0], row.Name, left[0])
	}

	if err = c.placeGained(ctx, l, services, picksHere(l.full, services, nil)); err != nil {
		return err
	}

	names, _, err := selection(l.t, services)
	if err != nil {
		return err
	}

	if only {
		names = services
	}

	return c.checkRequires(ctx, l, ownServices(l, names))
}

// checkRequires refuses the start of the services among names that run as a process on this machine and need what
// it lacks: a program or library that their template asks for, or the runtime and package manager discovery found.
// One Conflict lists every problem of every service, each with how to fix it.
func (c *Core) checkRequires(ctx context.Context, l *loaded, names []string) error {
	files := stateFiles(ctx, l.base, l.sources)
	problems := map[string][]string{}

	var mu sync.Mutex

	var wg sync.WaitGroup

	for _, name := range names {
		s := l.t.Services[name]
		if s.RunKind() != contract.RunProcess {
			continue
		}

		wg.Go(func() {
			found := require.Check(ctx, checkDir(l, name), requirements(s, files(name)))

			mu.Lock()
			defer mu.Unlock()

			if len(found) > 0 {
				problems[name] = found
			}
		})
	}

	wg.Wait()

	if len(problems) == 0 {
		return nil
	}

	var b strings.Builder

	b.WriteString("this machine lacks what services need to run on it:")

	for _, name := range slices.Sorted(maps.Keys(problems)) {
		for _, p := range problems[name] {
			b.WriteString("\n  " + name + ": " + p)
		}
	}

	return contract.Errorf(contract.Conflict, "%s", b.String())
}

// requirements are what service s needs on the host: the template's requires, and what discovery found in fsys, its
// directory in the source it runs from. A requirement of the template replaces the discovered one for the same bin.
func requirements(s template.Service, fsys fs.FS) []require.Spec {
	var implicit []require.Spec

	if fsys != nil {
		found := discover.Detect(fsys)
		// An install of the template's own is not the one discovery found, so its package manager is not needed.
		if !s.Install.IsZero() {
			found.Setup = ""
		}

		for _, n := range discover.Needs(fsys, found) {
			implicit = append(implicit, require.Spec{Bin: n.Bin, Version: n.Version})
		}
	}

	return require.Merge(s.Requires, implicit)
}

// checkDir is where the check commands of service name run: its directory in the checkout or worktree it runs from,
// else the current directory.
func checkDir(l *loaded, name string) string {
	for _, src := range l.sources {
		if !slices.Contains(servicesOf(src), name) {
			continue
		}

		if root := cmp.Or(src.Path, src.Worktree); root != "" {
			return filepath.Join(root, l.t.Services[name].Dir)
		}
	}

	return "."
}
