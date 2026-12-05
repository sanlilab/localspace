package template

import (
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Watch says which files of a service's directory make lo install its dependencies again and start it again, as
// written: a list of globs, or false for none. A service that says nothing watches the lockfile or manifest that
// discovery finds in its directory.
//
//	watch: [pnpm-lock.yaml, ../../shared/package.json]
//	watch: false
type Watch struct {
	// Globs are patterns relative to the directory of the service, where * matches inside one path element.
	Globs []string
	// Off turns the watch off.
	Off bool
}

// UnmarshalYAML reads watch written as a list of globs or as false.
func (w *Watch) UnmarshalYAML(n *yaml.Node) error {
	switch {
	case n.Kind == yaml.SequenceNode:
		return n.Decode(&w.Globs)
	case n.Kind == yaml.ScalarNode && n.ShortTag() == "!!bool":
		var on bool
		if err := n.Decode(&on); err != nil {
			return err
		}

		if !on {
			w.Off = true

			return nil
		}
	}

	return fmt.Errorf("line %d: watch is a list of globs, or false for no watch", n.Line)
}

// IsZero reports watch left to discovery.
func (w Watch) IsZero() bool {
	return !w.Off && w.Globs == nil
}

// Package is a package that services of the template use from a repository of the template, as written. A change
// in its source files starts its consumers again, and one in its manifest or lockfile also installs their
// dependencies again.
//
//	packages:
//	  shared-lib: {repo: libs, path: python/shared, consumers: [api, worker]}
type Package struct {
	// Repo is the repository that holds the package: one of the template's repos, empty in a worktree's file.
	Repo string `yaml:"repo"`
	// Path is the directory of the package in Repo; empty for its root.
	Path string `yaml:"path"`
	// Consumers are the services that use the package.
	Consumers []string `yaml:"consumers"`
}

// checkWatch checks the watch of s: globs that stay inside the repository, on a service that keeps running and has
// a source.
func (c *checker) checkWatch(at func(...string) []string, s Service) {
	if s.Watch.IsZero() {
		return
	}

	if s.Oneshot {
		c.addf(at("watch"), "a oneshot runs to completion; watch is for a service that keeps running")
	}

	for i, glob := range s.Watch.Globs {
		if _, err := path.Match(glob, ""); err != nil {
			c.addf(at("watch", strconv.Itoa(i)), "glob %q is not a pattern: %v", glob, err)

			continue
		}

		if filepath.IsAbs(glob) || !filepath.IsLocal(filepath.Join(s.Dir, glob)) {
			c.addf(at("watch", strconv.Itoa(i)), "glob %q must stay inside the repository", glob)
		}
	}
}

func (c *checker) checkPackages() {
	for _, name := range slices.Sorted(maps.Keys(c.t.Packages)) {
		at := func(field ...string) []string { return append([]string{"packages", name}, field...) }
		p := c.t.Packages[name]

		c.checkPackageSource(at, name, p)

		if len(p.Consumers) == 0 {
			c.addf(at(), "package %q needs consumers: the services that use it", name)
		}

		for i, consumer := range p.Consumers {
			s, ok := c.t.Services[consumer]

			switch {
			case !ok:
				c.addf(at("consumers", strconv.Itoa(i)), "unknown service %q", consumer)
			case !s.FromSource():
				c.addf(at("consumers", strconv.Itoa(i)),
					"%q runs the image %s, which holds no code of the package", consumer, s.Image)
			}
		}
	}
}

func (c *checker) checkPackageSource(at func(...string) []string, name string, p Package) {
	switch {
	case c.mode == WorktreeMode:
		if p.Repo != "" {
			c.addf(at("repo"), "repos are not used in %s; the package is in this worktree", RepoFileName)
		}
	case p.Repo == "":
		c.addf(at(), "package %q needs a repo", name)
	case !c.hasRepo(p.Repo):
		c.addf(at("repo"), "unknown repo %q; repos are listed under repos", p.Repo)
	}

	if p.Path != "" && !filepath.IsLocal(p.Path) {
		c.addf(at("path"), "path %q must stay inside the repository", p.Path)
	}
}
