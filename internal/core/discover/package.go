package discover

import (
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// lockfiles are the files that say which dependencies a directory installs, by name or by pattern.
func lockfiles() []string {
	return []string{
		"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "uv.lock", "poetry.lock",
		"requirements*.txt", "Pipfile.lock", "go.sum", "Gemfile.lock", "composer.lock",
	}
}

// manifests are what, besides the lockfiles, says what a package needs and which version of the language it runs on.
func manifests() []string {
	return []string{
		"pyproject.toml", "setup.cfg", "setup.py", "package.json", "go.mod", "Gemfile", "*.gemspec", "composer.json",
	}
}

// Lockfiles are the lockfiles in the directory fsys: the files whose change makes a service install its
// dependencies again.
func Lockfiles(fsys fs.FS) []string {
	return present(fsys, lockfiles())
}

func present(fsys fs.FS, patterns []string) []string {
	var found []string

	for _, p := range patterns {
		matches, _ := fs.Glob(fsys, p)
		found = append(found, matches...)
	}

	return found
}

// IsDependencyFile reports whether name, a file in the top directory of a package, is a lockfile or a manifest: a
// change of it changes what the package needs.
func IsDependencyFile(name string) bool {
	for _, p := range append(lockfiles(), manifests()...) {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}

	return false
}

// Pkg is what a package directory tells about the package.
type Pkg struct {
	// Name is the name that installs it: the project name of a Python package, the name in package.json.
	Name string
	// Bin is the program that runs it, python3 or node, empty for a directory that is no package of either.
	Bin string
	// Version is the constraint on Bin that the package asks for, as >=3.10; empty when it asks for none.
	Version string
}

var (
	projectName = regexp.MustCompile(`(?m)^\s*name\s*=\s*["']([^"']+)["']`)
	cfgName     = regexp.MustCompile(`(?m)^\s*name\s*=\s*(\S+)`)
	cfgPython   = regexp.MustCompile(`(?m)^\s*python_requires\s*=\s*(.+)$`)
)

// Package reads the package in the directory fsys.
func Package(fsys fs.FS) Pkg {
	switch {
	case exists(fsys, "pyproject.toml") || exists(fsys, "setup.cfg"):
		return pythonPackage(fsys)
	case exists(fsys, "package.json"):
		var p struct {
			Name    string `json:"name"`
			Engines struct {
				Node string `json:"node"`
			} `json:"engines"`
		}

		_ = json.Unmarshal([]byte(read(fsys, "package.json")), &p)

		return Pkg{Name: p.Name, Bin: Node, Version: lowest(p.Engines.Node)}
	}

	return Pkg{}
}

func pythonPackage(fsys fs.FS) Pkg {
	toml := read(fsys, "pyproject.toml")
	cfg := read(fsys, "setup.cfg")

	name := first(projectName, projectSection(toml))
	if name == "" {
		name = first(cfgName, cfg)
	}

	version := lowest(first(pythonVersion, toml))
	if version == "" {
		version = lowest(first(cfgPython, cfg))
	}

	return Pkg{Name: name, Bin: "python3", Version: version}
}

// projectSection is the text of the [project] or [tool.poetry] table of a pyproject.toml, up to the next table.
func projectSection(toml string) string {
	var b strings.Builder

	in := false

	for line := range strings.Lines(toml) {
		switch head := strings.TrimSpace(line); {
		case strings.HasPrefix(head, "["):
			in = head == "[project]" || head == "[tool.poetry]"
		case in:
			b.WriteString(line)
		}
	}

	return b.String()
}
