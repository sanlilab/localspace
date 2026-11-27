// Package discover finds what a service's directory is built with and how to run it without a Dockerfile: the
// framework from composer.json, package.json, go.mod, pyproject.toml or a Gemfile, the package manager from the
// lockfile, the command that starts it and the setup that installs its dependencies. When none of those says, the
// images a Dockerfile builds from name the language. A template's own run, command and setup always win over what
// is found here.
package discover

import (
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Frameworks, the IDs the dashboard draws logos for.
const (
	NestJS    = "nestjs"
	Next      = "nextjs"
	Nuxt      = "nuxt"
	Strapi    = "strapi"
	SvelteKit = "sveltekit"
	Astro     = "astro"
	Vite      = "vite"
	Express   = "express"
	Fastify   = "fastify"
	Node      = "node"
	Go        = "go"
	FastAPI   = "fastapi"
	Django    = "django"
	Flask     = "flask"
	Python    = "python"
	Rails     = "rails"
	Ruby      = "ruby"
	Java      = "java"
	Rust      = "rust"
	Laravel   = "laravel"
	PHP       = "php"
	Deno      = "deno"
	Bun       = "bun"
	// Docker is a container whose language nothing tells.
	Docker = "docker"
)

// Result is what Detect found; empty fields are unknown.
type Result struct {
	Framework  string
	Dockerfile bool
	// Command starts the service as a process with $PORT set; Setup installs its dependencies first.
	Command string
	Setup   string
}

// Detect inspects a service's directory, given as fsys.
func Detect(fsys fs.FS) Result {
	r := Result{Dockerfile: exists(fsys, "Dockerfile")}
	composer := exists(fsys, "composer.json")

	switch {
	// Before package.json: a Laravel app ships one for Vite, which only builds its assets.
	case composer && strings.Contains(read(fsys, "composer.json"), `"laravel/framework"`):
		// --no-reload: without it artisan serve hands the PHP server only the variables .env defines, dropping the
		// env the workspace injects.
		r.Framework, r.Command, r.Setup = Laravel, "php artisan serve --port=$PORT --no-reload", "composer install"
	case exists(fsys, "package.json"):
		node(fsys, &r)
	case exists(fsys, "go.mod"):
		goModule(fsys, &r)
	case exists(fsys, "pyproject.toml") || exists(fsys, "requirements.txt") || exists(fsys, "manage.py"):
		python(fsys, &r)
	case exists(fsys, "Gemfile"):
		ruby(fsys, &r)
	case composer:
		r.Framework = PHP
	}

	if r.Framework == "" && r.Dockerfile {
		r.Framework = fromImages(read(fsys, "Dockerfile"))
	}

	return r
}

// fromImages names the language of the first base image a Dockerfile's stages build from that is known, such as
// golang in a build stage whose result runs on alpine; Docker when none is.
func fromImages(dockerfile string) string {
	for line := range strings.Lines(dockerfile) {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "FROM") {
			continue
		}

		image := fields[1]
		if strings.HasPrefix(image, "--") && len(fields) > 2 {
			image = fields[2]
		}

		if id := known(image); id != "" {
			return id
		}
	}

	return Docker
}

// Image names what an image service runs, such as mongo for mongo:8; Docker when nothing tells.
func Image(ref string) string {
	if id := known(ref); id != "" {
		return id
	}

	return Docker
}

// known is the framework or language of an image reference, "" when unknown.
func known(ref string) string {
	image, _, _ := strings.Cut(ref, "@")
	image = path.Base(image)
	image, _, _ = strings.Cut(image, ":")

	switch image {
	case "node":
		return Node
	case "golang":
		return Go
	case "python":
		return Python
	case "ruby":
		return Ruby
	case "openjdk", "eclipse-temurin", "amazoncorretto", "maven", "gradle":
		return Java
	case "rust":
		return Rust
	case "php":
		return PHP
	case "deno":
		return Deno
	case "bun":
		return Bun
	case "postgres", "mongo", "redis":
		return image // the resource kinds' IDs, whose logos the dashboard has
	}

	return ""
}

func exists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)

	return err == nil
}

func read(fsys fs.FS, name string) string {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return ""
	}

	return string(b)
}

type packageJSON struct {
	PackageManager  string            `json:"packageManager"`
	Main            string            `json:"main"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (p packageJSON) has(dep string) bool {
	_, a := p.Dependencies[dep]
	_, b := p.DevDependencies[dep]

	return a || b
}

// script is the first of names the package defines.
func (p packageJSON) script(names ...string) string {
	for _, n := range names {
		if _, ok := p.Scripts[n]; ok {
			return n
		}
	}

	return ""
}

// manager is a Node package manager: how it installs a locked tree, runs a script and runs a local binary.
type manager struct {
	install, run, exec string
}

// Package managers, as packageManager in package.json names them.
const (
	pnpm = "pnpm"
	yarn = "yarn"
	bun  = "bun"
	npm  = "npm"
)

func managerNamed(name string) (manager, bool) {
	switch name {
	case pnpm:
		return manager{install: "pnpm install --frozen-lockfile", run: "pnpm run", exec: "pnpm exec"}, true
	case yarn:
		return manager{install: "yarn install", run: "yarn run", exec: yarn}, true
	case bun:
		return manager{install: "bun install", run: "bun run", exec: "bunx"}, true
	case npm:
		return manager{install: "npm install", run: "npm run", exec: "npx"}, true
	}

	return manager{}, false
}

func managerOf(fsys fs.FS, p packageJSON) manager {
	name, _, _ := strings.Cut(p.PackageManager, "@")
	if m, ok := managerNamed(name); ok {
		return m
	}

	switch {
	case exists(fsys, "pnpm-lock.yaml"):
		name = pnpm
	case exists(fsys, "yarn.lock"):
		name = yarn
	case exists(fsys, "bun.lock") || exists(fsys, "bun.lockb"):
		name = bun
	case exists(fsys, "package-lock.json"):
		m, _ := managerNamed(npm)
		m.install = "npm ci"

		return m
	default:
		name = npm
	}

	m, _ := managerNamed(name)

	return m
}

// nodeFramework is a framework recognized by a dependency, and the scripts that start it in development, in order.
type nodeFramework struct {
	id, dep string
	scripts []string
	// bin, when set, is run directly with these flags, because the framework does not read $PORT.
	bin, flags string
}

// Common script names.
const (
	scriptDev   = "dev"
	scriptStart = "start"
	viteFlags   = "--port $PORT --strictPort"
)

// nodeFrameworks are checked in order: a NestJS or Strapi app also depends on express, a SvelteKit app on vite.
func nodeFrameworks() []nodeFramework {
	devOrStart := []string{scriptDev, scriptStart}

	return []nodeFramework{
		{id: NestJS, dep: "@nestjs/core", scripts: []string{"start:dev", scriptDev, scriptStart}},
		{id: Strapi, dep: "@strapi/strapi", scripts: []string{"develop", scriptDev, scriptStart}},
		{id: Next, dep: "next", scripts: devOrStart},
		{id: Nuxt, dep: "nuxt", scripts: devOrStart},
		{id: SvelteKit, dep: "@sveltejs/kit", bin: "vite dev", flags: viteFlags},
		{id: Astro, dep: "astro", bin: "astro dev", flags: "--port $PORT"},
		{id: Vite, dep: "vite", bin: "vite", flags: viteFlags},
		{id: Express, dep: "express", scripts: devOrStart},
		{id: Fastify, dep: "fastify", scripts: devOrStart},
	}
}

func node(fsys fs.FS, r *Result) {
	var p packageJSON
	if json.Unmarshal([]byte(read(fsys, "package.json")), &p) != nil {
		return
	}

	m := managerOf(fsys, p)
	r.Framework, r.Setup = Node, m.install

	for _, f := range nodeFrameworks() {
		if !p.has(f.dep) {
			continue
		}

		r.Framework = f.id

		if f.bin != "" {
			r.Command = m.exec + " " + f.bin + " " + f.flags

			return
		}

		if s := p.script(f.scripts...); s != "" {
			r.Command = m.run + " " + s
		}

		return
	}

	switch s := p.script(scriptDev, scriptStart); {
	case s != "":
		r.Command = m.run + " " + s
	case p.Main != "":
		r.Command = "node " + p.Main
	}
}

func goModule(fsys fs.FS, r *Result) {
	r.Framework = Go

	if exists(fsys, "main.go") {
		r.Command = "go run ."

		return
	}

	// One main package under cmd/ is the service; several leave the choice to the template.
	entries, _ := fs.ReadDir(fsys, "cmd")
	mains := slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
		return !e.IsDir() || !exists(fsys, path.Join("cmd", e.Name(), "main.go"))
	})

	if len(mains) == 1 {
		r.Command = "go run ./cmd/" + mains[0].Name()
	}
}

func python(fsys fs.FS, r *Result) {
	deps := strings.ToLower(read(fsys, "pyproject.toml") + "\n" + read(fsys, "requirements.txt"))
	run := ""

	switch {
	case exists(fsys, "uv.lock"):
		run, r.Setup = "uv run ", "uv sync"
	case exists(fsys, "poetry.lock"):
		run, r.Setup = "poetry run ", "poetry install"
	}

	r.Framework = Python

	switch {
	case exists(fsys, "manage.py"):
		r.Framework, r.Command = Django, run+"python manage.py runserver $PORT"
	case strings.Contains(deps, "fastapi"):
		r.Framework = FastAPI

		for _, app := range []string{"main", "app/main", "src/main"} {
			if exists(fsys, app+".py") {
				r.Command = run + "uvicorn " + strings.ReplaceAll(app, "/", ".") + ":app --port $PORT"

				break
			}
		}
	case strings.Contains(deps, "flask"):
		r.Framework, r.Command = Flask, run+"flask run --port $PORT"
	}
}

func ruby(fsys fs.FS, r *Result) {
	r.Framework = Ruby
	if strings.Contains(read(fsys, "Gemfile"), "rails") {
		r.Framework, r.Command, r.Setup = Rails, "bin/rails server -p $PORT", "bundle install"
	}
}
