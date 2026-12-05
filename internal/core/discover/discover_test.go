package discover_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/sanlilab/localspace/internal/core/discover"
)

// A service without a Dockerfile runs as a process with the command discovery finds; a wrong package manager or
// script name means `lo up` starts nothing, or installs with the wrong tool and rewrites the lockfile.
func TestDetectFindsHowToRunAService(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files fstest.MapFS
		want  discover.Result
	}{
		{
			name: "nestjs with pnpm",
			files: fstest.MapFS{
				"package.json": {Data: []byte(`{"scripts": {"start": "nest start", "start:dev": "nest start --watch"},
					"dependencies": {"@nestjs/core": "^11"}}`)},
				"pnpm-lock.yaml": {},
			},
			want: discover.Result{
				Framework: "nestjs", Command: "pnpm run start:dev", Setup: "pnpm install --frozen-lockfile",
			},
		},
		{
			name: "vite with npm, which does not read PORT",
			files: fstest.MapFS{
				"package.json":      {Data: []byte(`{"scripts": {"dev": "vite"}, "devDependencies": {"vite": "^7"}}`)},
				"package-lock.json": {},
			},
			want: discover.Result{Framework: "vite", Command: "npx vite --port $PORT --strictPort", Setup: "npm ci"},
		},
		{
			name: "laravel, whose package.json only builds assets with vite",
			files: fstest.MapFS{
				"composer.json":     {Data: []byte(`{"require": {"php": "^8.3", "laravel/framework": "^13.0"}}`)},
				"package.json":      {Data: []byte(`{"scripts": {"dev": "vite"}, "devDependencies": {"vite": "^7"}}`)},
				"package-lock.json": {},
			},
			want: discover.Result{
				Framework: "laravel", Command: "php artisan serve --port=$PORT --no-reload", Setup: "composer install",
			},
		},
		{
			name: "go with its main package under cmd",
			files: fstest.MapFS{
				"go.mod":           {Data: []byte("module example.com/api\n")},
				"cmd/api/main.go":  {Data: []byte("package main\n")},
				"internal/x/x.go":  {Data: []byte("package x\n")},
				"Dockerfile":       {Data: []byte("FROM scratch\n")},
				"cmd/api/serve.go": {Data: []byte("package main\n")},
			},
			want: discover.Result{Framework: "go", Command: "go run ./cmd/api", Dockerfile: true},
		},
		{
			name:  "nothing known",
			files: fstest.MapFS{"README.md": {}},
			want:  discover.Result{},
		},
		{
			name: "a prebuilt image is known by the image its Dockerfile builds from",
			files: fstest.MapFS{"Dockerfile": {Data: []byte(
				"FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build\nRUN go build -o /svc .\n" +
					"FROM alpine:3\nCOPY --from=build /svc /svc\n")}},
			want: discover.Result{Framework: "go", Dockerfile: true},
		},
		{
			name:  "a Dockerfile of nothing known is still a container",
			files: fstest.MapFS{"Dockerfile": {Data: []byte("FROM alpine:3\nCOPY svc /svc\n")}},
			want:  discover.Result{Framework: "docker", Dockerfile: true},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if got := discover.Detect(c.files); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// What a process service needs on the host: its runtime at the lowest version its project files allow, and its
// package manager. A wrong version makes `lo up` refuse a machine that is fine.
func TestNeedsAreTheRuntimeAndPackageManagerWithTheVersionTheFilesAsk(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		files fstest.MapFS
		want  []discover.Need
	}{
		{
			name: "node from engines, with pnpm",
			files: fstest.MapFS{
				"package.json":   {Data: []byte(`{"engines": {"node": ">=18.17 <23"}, "scripts": {"dev": "x"}}`)},
				"pnpm-lock.yaml": {},
			},
			want: []discover.Need{{Bin: "node", Version: ">=18.17"}, {Bin: "pnpm"}},
		},
		{
			name: "node from nvmrc, whose version wins over engines",
			files: fstest.MapFS{
				"package.json": {Data: []byte(`{"engines": {"node": ">=16"}}`)},
				".nvmrc":       {Data: []byte("v20.11.0\n")},
			},
			want: []discover.Need{{Bin: "node", Version: ">=20.11.0"}, {Bin: "npm"}},
		},
		{
			name: "go from go.mod",
			files: fstest.MapFS{
				"go.mod": {Data: []byte("module x\n\ngo 1.25.0\n")},
			},
			want: []discover.Need{{Bin: "go", Version: ">=1.25.0"}},
		},
		{
			name: "python from requires-python, with uv",
			files: fstest.MapFS{
				"pyproject.toml": {Data: []byte("[project]\nrequires-python = \">=3.11,<4\"\n")},
				"uv.lock":        {},
			},
			want: []discover.Need{{Bin: "python3", Version: ">=3.11"}, {Bin: "uv"}},
		},
		{
			name: "python that no file gives a version",
			files: fstest.MapFS{
				"requirements.txt": {Data: []byte("flask\n")},
			},
			want: []discover.Need{{Bin: "python3"}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := discover.Needs(c.files, discover.Detect(c.files))
			if !slices.Equal(got, c.want) {
				t.Errorf("Needs = %+v, want %+v", got, c.want)
			}
		})
	}
}
