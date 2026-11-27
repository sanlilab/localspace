package discover_test

import (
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
