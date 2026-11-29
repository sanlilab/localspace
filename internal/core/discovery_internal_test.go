package core

import (
	"testing"

	"github.com/sanlilab/localspace/internal/core/discover"
	"github.com/sanlilab/localspace/internal/core/template"
)

// A template's setup adds to the install discovery found instead of replacing it, so a template that names only its
// migration still gets its dependencies installed, in any language discovery knows.
func TestProcessCommandsRunTheTemplateSetupAfterTheDiscoveredInstall(t *testing.T) {
	t.Parallel()

	nest := discover.Result{Command: "pnpm run start:dev", Setup: "pnpm install --frozen-lockfile"}
	goMod := discover.Result{Command: "go run ."}

	for _, tc := range []struct {
		name           string
		service        template.Service
		found          discover.Result
		command, setup string
	}{
		{
			"migration after install",
			template.Service{Setup: "pnpm prisma migrate deploy"},
			nest,
			"pnpm run start:dev", "pnpm install --frozen-lockfile && pnpm prisma migrate deploy",
		},
		{"install alone", template.Service{}, nest, "pnpm run start:dev", "pnpm install --frozen-lockfile"},
		{
			"written command keeps the install",
			template.Service{Command: "pnpm run serve"},
			nest,
			"pnpm run serve", "pnpm install --frozen-lockfile",
		},
		{"nothing to install", template.Service{Setup: "goose up"}, goMod, "go run .", "goose up"},
		{"nothing found", template.Service{Command: "./run", Setup: "make"}, discover.Result{}, "./run", "make"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			command, setup := processCommands(tc.service, tc.found)
			if command != tc.command || setup != tc.setup {
				t.Fatalf("got %q, %q; want %q, %q", command, setup, tc.command, tc.setup)
			}
		})
	}
}
