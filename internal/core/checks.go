package core

import (
	"bufio"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/core/template"
	"github.com/sanlilab/localspace/internal/kernel"
)

// registerChecks adds the core's `lo doctor` checks.
func registerChecks(r *kernel.Registrar) {
	r.Check("git", func(ctx context.Context, _ do.Injector) error {
		if out, err := exec.CommandContext(ctx, "git", "--version").CombinedOutput(); err != nil {
			return fmt.Errorf("git is needed for sources: %w: %s", err, out)
		}

		return nil
	})

	r.Check("config", func(context.Context, do.Injector) error {
		_, err := config.Load()

		return err
	})

	r.Check("templates", func(_ context.Context, i do.Injector) error {
		settings, err := config.Load()
		if err != nil {
			return err
		}

		c, err := coreOf(i)
		if err != nil {
			return err
		}

		return checkTemplates(settings.Templates, c.kinds())
	})

	r.Check("worktrees", func(ctx context.Context, i do.Injector) error {
		c, err := coreOf(i)
		if err != nil {
			return err
		}

		return c.checkWorktrees(ctx)
	})

	r.Check("env files", func(ctx context.Context, i do.Injector) error {
		c, err := coreOf(i)
		if err != nil {
			return err
		}

		return c.checkEnvFiles(ctx)
	})
}

func coreOf(i do.Injector) (*Core, error) {
	c, err := invoke(i)
	if err != nil {
		return nil, err
	}

	core, ok := c.(*Core)
	if !ok {
		return nil, fmt.Errorf("core is a %T", c)
	}

	return core, nil
}

// checkTemplates loads every template in every template directory.
func checkTemplates(dirs []string, kinds template.Kinds) error {
	var failed []string

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // a template directory that does not exist yet holds no templates
		}

		for _, e := range entries {
			if !e.IsDir() || !exists(filepath.Join(dir, e.Name(), template.FileName)) {
				continue
			}

			report, validateErr := template.Validate(filepath.Join(dir, e.Name()), kinds)
			if validateErr != nil {
				failed = append(failed, e.Name()+": "+validateErr.Error())
			} else if n := len(report.Problems); n > 0 {
				failed = append(failed, fmt.Sprintf("%s: %d problems (lo template validate %s)", e.Name(), n, e.Name()))
			}
		}
	}

	if len(failed) > 0 {
		return fmt.Errorf("%s", strings.Join(failed, "; "))
	}

	return nil
}

// checkWorktrees reports sources whose checkout is gone.
func (c *Core) checkWorktrees(ctx context.Context) error {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return fmt.Errorf("read workspaces: %w", err)
	}

	var gone []string

	for _, row := range rows {
		sources, srcErr := c.store.Q().ListSources(ctx, row.ID)
		if srcErr != nil {
			return fmt.Errorf("read sources: %w", srcErr)
		}

		for _, s := range sources {
			if s.Path != "" && !exists(s.Path) {
				gone = append(gone, fmt.Sprintf("%s/%s: %s is gone", row.Name, s.Repo, s.Path))
			}
		}
	}

	if len(gone) > 0 {
		return fmt.Errorf("%s", strings.Join(gone, "; "))
	}

	return nil
}

// checkEnvFiles reports keys in a checkout's .env or .env.local that the workspace also sets for a service of
// that checkout: the app may read the file's value instead.
func (c *Core) checkEnvFiles(ctx context.Context) error {
	rows, err := c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return fmt.Errorf("read workspaces: %w", err)
	}

	var conflicts []string

	for _, row := range rows {
		l, loadErr := c.load(ctx, row)
		if loadErr != nil {
			continue // the templates check reports it
		}

		for _, s := range l.sources {
			if s.Path == "" {
				continue
			}

			for svc := range strings.SplitSeq(s.Services, servicesJoinSep) {
				conflicts = append(conflicts, envFileConflicts(row.Name, svc, s.Path, l)...)
			}
		}
	}

	if len(conflicts) > 0 {
		return fmt.Errorf(".env files set what the workspace sets: %s", strings.Join(conflicts, ", "))
	}

	return nil
}

func envFileConflicts(ws, svc, checkout string, l *loaded) []string {
	s, ok := l.t.Services[svc]
	if !ok {
		return nil
	}

	set := map[string]bool{}
	for k := range s.Env {
		set[k] = true
	}

	for k := range l.overrides[svc] {
		set[k] = true
	}

	var out []string

	for _, name := range []string{".env", ".env.local"} {
		for _, key := range envFileKeys(filepath.Join(checkout, s.Dir, name)) {
			if set[key] {
				out = append(out, fmt.Sprintf("%s/%s %s (%s)", ws, svc, key, name))
			}
		}
	}

	return out
}

// envFileKeys returns the keys a dotenv file sets.
func envFileKeys(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}

	defer func() { _ = f.Close() }()

	keys := map[string]bool{}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		line = strings.TrimPrefix(line, "export ")

		if key, _, found := strings.Cut(line, "="); found && !strings.HasPrefix(line, "#") {
			keys[strings.TrimSpace(key)] = true
		}
	}

	return slices.Sorted(maps.Keys(keys))
}
