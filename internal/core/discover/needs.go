package discover

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
)

// Need is a program a process service needs on the host: Bin, with the Version constraint, such as >=3.11, that its
// project files ask for when they say one.
type Need struct {
	Bin     string
	Version string
}

var (
	versionNumber = regexp.MustCompile(`([<>=~^]*)\s*v?(\d+(?:\.\d+){0,2})`)
	goVersion     = regexp.MustCompile(`(?m)^go\s+(\d+(?:\.\d+){0,2})`)
	pythonVersion = regexp.MustCompile(`(?m)^\s*(?:requires-python|python)\s*=\s*["']([^"']+)["']`)
)

// Needs are the programs a service whose directory is fsys needs, given what Detect found in it: the runtime of its
// framework, at the lowest version its project files allow, and the package manager that its setup runs.
func Needs(fsys fs.FS, r Result) []Need {
	var needs []Need

	switch r.Framework {
	case NestJS, Next, Nuxt, Strapi, SvelteKit, Astro, Vite, Express, Fastify, Node:
		needs = append(needs, Need{"node", nodeMinimum(fsys)})
	case Go:
		needs = append(needs, Need{"go", lowest(first(goVersion, read(fsys, "go.mod")))})
	case FastAPI, Django, Flask, Python:
		needs = append(needs, Need{"python3", pythonMinimum(fsys)})
	case Rails, Ruby:
		needs = append(needs, Need{"ruby", ""})
	case Laravel, PHP:
		needs = append(needs, Need{"php", ""})
	}

	if manager, _, _ := strings.Cut(strings.TrimSpace(r.Setup), " "); isManager(manager) {
		needs = append(needs, Need{manager, ""})
	}

	return needs
}

func isManager(name string) bool {
	switch name {
	case pnpm, yarn, bun, npm, "composer", "uv", "poetry", "bundle":
		return true
	}

	return false
}

// first is the first group of the first match of re in text, "" when it does not match.
func first(re *regexp.Regexp, text string) string {
	if m := re.FindStringSubmatch(text); m != nil {
		return m[1]
	}

	return ""
}

// lowest is the constraint for the oldest version that text allows: >=3.11 for >=3.11, ^3.11 and 3.11; "" when it
// names none. An upper bound alone says nothing about the oldest.
func lowest(text string) string {
	for _, m := range versionNumber.FindAllStringSubmatch(text, -1) {
		switch m[1] {
		case "<", "<=":
			continue
		case ">":
			return ">" + m[2]
		}

		return ">=" + m[2]
	}

	return ""
}

func nodeMinimum(fsys fs.FS) string {
	for _, name := range []string{".nvmrc", ".node-version"} {
		if v := lowest(read(fsys, name)); v != "" {
			return v
		}
	}

	var p struct {
		Engines struct {
			Node string `json:"node"`
		} `json:"engines"`
	}

	_ = json.Unmarshal([]byte(read(fsys, "package.json")), &p)

	return lowest(p.Engines.Node)
}

func pythonMinimum(fsys fs.FS) string {
	if v := lowest(read(fsys, ".python-version")); v != "" {
		return v
	}

	return lowest(first(pythonVersion, read(fsys, "pyproject.toml")))
}
