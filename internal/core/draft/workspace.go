package draft

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/discover"
)

// readRepos adds the services of each repository no compose file builds from: one per runnable package of a
// monorepo's workspace file, else the repository itself.
func (d *drafter) readRepos() {
	for _, r := range d.repos {
		if d.covered[r.name] {
			continue
		}

		files := sub(d.fsys, r.dir)
		if file, dirs := packages(files); file != "" {
			d.addPackages(r, file, dirs)

			continue
		}

		found := discover.Detect(files)
		if found.Framework == "" && !found.Dockerfile {
			d.guessf("%s: no framework, command or Dockerfile found; left out", r.name)

			continue
		}

		d.services = append(d.services, &service{name: d.unique(serviceName(r.name)), repo: r.name, found: found})
	}
}

// addPackages adds a service for each package of r's workspace file that discovery finds a way to run; the others
// are libraries.
func (d *drafter) addPackages(r repo, file string, dirs []string) {
	var runs, libraries []string

	for _, dir := range dirs {
		found := discover.Detect(sub(d.fsys, path.Join(r.dir, dir)))
		if found.Command == "" && !found.Dockerfile {
			libraries = append(libraries, dir)

			continue
		}

		s := &service{name: d.unique(path.Base(dir)), repo: r.name, dir: dir, found: found}
		d.services = append(d.services, s)
		runs = append(runs, dir)
	}

	text := fmt.Sprintf("%s: %s lists %s", r.name, file, strings.Join(runs, ", "))
	if len(runs) == 0 {
		text = fmt.Sprintf("%s: %s lists no package with a way to run it", r.name, file)
	}

	if len(libraries) > 0 {
		text += fmt.Sprintf(" (%s: no start command, left out as %s)", strings.Join(libraries, ", "),
			plural(len(libraries), "a library", "libraries"))
	}

	d.finish(contract.DraftCertain, text)
}

// packages are the package directories a monorepo's workspace file lists, and that file; "" when it has none.
func packages(fsys fs.FS) (string, []string) {
	if src, err := fs.ReadFile(fsys, "pnpm-workspace.yaml"); err == nil {
		var w struct {
			Packages []string `yaml:"packages"`
		}

		if yaml.Unmarshal(src, &w) == nil && len(w.Packages) > 0 {
			return "pnpm-workspace.yaml", expand(fsys, w.Packages, "package.json")
		}
	}

	if src, err := fs.ReadFile(fsys, "package.json"); err == nil {
		if globs := npmWorkspaces(src); len(globs) > 0 {
			return "package.json workspaces", expand(fsys, globs, "package.json")
		}
	}

	if src, err := fs.ReadFile(fsys, "go.work"); err == nil {
		if w, werr := modfile.ParseWork("go.work", src, nil); werr == nil && len(w.Use) > 0 {
			var dirs []string
			for _, u := range w.Use {
				if dir := path.Clean(u.Path); fs.ValidPath(dir) && dir != "." {
					dirs = append(dirs, dir)
				}
			}

			return "go.work", dirs
		}
	}

	return "", nil
}

// npmWorkspaces reads workspaces from package.json, as a list or as {packages: [...]}.
func npmWorkspaces(src []byte) []string {
	var p struct {
		Workspaces json.RawMessage `json:"workspaces"`
	}

	if json.Unmarshal(src, &p) != nil || len(p.Workspaces) == 0 {
		return nil
	}

	var list []string
	if json.Unmarshal(p.Workspaces, &list) == nil {
		return list
	}

	var long struct {
		Packages []string `json:"packages"`
	}

	_ = json.Unmarshal(p.Workspaces, &long)

	return long.Packages
}

// expand returns the directories holding marker that globs match, without those a "!" glob excludes. A trailing
// /** matches one level, as most workspaces mean it.
func expand(fsys fs.FS, globs []string, marker string) []string {
	var dirs, excluded []string

	for _, g := range globs {
		exclude := strings.HasPrefix(g, "!")
		g = strings.TrimPrefix(strings.TrimPrefix(g, "!"), "./")
		if base, ok := strings.CutSuffix(g, "/**"); ok {
			g = base + "/*"
		}

		matches, err := fs.Glob(fsys, g)
		if err != nil {
			continue
		}

		for _, m := range matches {
			switch {
			case exclude:
				excluded = append(excluded, m)
			case exists(fsys, path.Join(m, marker)) && !slices.Contains(dirs, m):
				dirs = append(dirs, m)
			}
		}
	}

	slices.Sort(dirs)

	return slices.DeleteFunc(dirs, func(dir string) bool { return slices.Contains(excluded, dir) })
}

// serviceName is the service a repository runs: booking for booking-service.
func serviceName(repo string) string {
	if name, ok := strings.CutSuffix(repo, "-service"); ok && name != "" {
		return name
	}

	return repo
}
