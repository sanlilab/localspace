package draft

import (
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// maxDepth is how deep below the root repositories are looked for: code/shop/services/booking is three.
const maxDepth = 4

// findRepos returns the git repositories in fsys, its root included, named after their directory; rootName names
// the root. Dependencies, build output and hidden directories are not entered.
func findRepos(fsys fs.FS, rootName string) []repo {
	var repos []repo

	taken := map[string]bool{}

	_ = fs.WalkDir(fsys, ".", func(p string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return fs.SkipDir
		case !e.IsDir():
			return nil
		case p != "." && skipped(e.Name()):
			return fs.SkipDir
		}

		if exists(fsys, path.Join(p, ".git")) {
			name := key(path.Base(p))
			if p == "." {
				name = key(rootName)
			}

			for n := 2; taken[name]; n++ {
				name = key(path.Base(p)) + "-" + strconv.Itoa(n)
			}

			taken[name] = true
			repos = append(repos, repo{name: name, dir: p})
		}

		if p != "." && strings.Count(p, "/")+1 >= maxDepth {
			return fs.SkipDir
		}

		return nil
	})

	return repos
}

// skipped reports whether a directory holds no repositories worth drafting: dependencies, build output, and
// hidden directories such as .git.
func skipped(name string) bool {
	switch name {
	case "node_modules", "vendor", "dist", "build", "target", "out", "coverage":
		return true
	}

	return strings.HasPrefix(name, ".")
}

// repoOf is the repository that holds dir, the innermost when repositories nest, and dir inside it.
func (d *drafter) repoOf(dir string) (*repo, string, bool) {
	var best *repo

	for i := range d.repos {
		r := &d.repos[i]
		if (r.dir == "." || dir == r.dir || strings.HasPrefix(dir, r.dir+"/")) &&
			(best == nil || len(r.dir) > len(best.dir) || best.dir == ".") {
			best = r
		}
	}

	if best == nil {
		return nil, "", false
	}

	inside := dir
	if best.dir != "." {
		inside = strings.TrimPrefix(strings.TrimPrefix(dir, best.dir), "/")
	}

	if inside == "." {
		inside = ""
	}

	return best, inside, true
}

func exists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)

	return err == nil
}

// sub is the files under dir; nothing for a dir that is not a valid path, so a path never reaches above fsys.
func sub(fsys fs.FS, dir string) fs.FS {
	if dir == "" || dir == "." {
		return fsys
	}

	s, err := fs.Sub(fsys, dir)
	if err != nil {
		return empty{}
	}

	return s
}

// empty is an FS with no files.
type empty struct{}

func (empty) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
