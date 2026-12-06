package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// A team's template copied into the local templates directory to tweak must not silently shadow the team's.
func TestTemplateInTwoDirectoriesIsRefused(t *testing.T) {
	t.Parallel()

	team, local := t.TempDir(), t.TempDir()
	for _, dir := range []string{team, local} {
		if err := os.MkdirAll(filepath.Join(dir, "shopping"), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(
			filepath.Join(dir, "shopping", "localspace.yaml"),
			[]byte("services: {}\n"),
			0o600,
		); err != nil {
			t.Fatal(err)
		}
	}

	_, err := core.New(config.Fixed(config.Settings{Templates: []string{team, local}}), "", nil, do.New()).
		ValidateTemplate(t.Context(), "shopping")

	var e *contract.Error
	if !errors.As(err, &e) || e.Code != contract.Conflict ||
		!strings.Contains(e.Message, team) || !strings.Contains(e.Message, local) {
		t.Fatalf("got %v", err)
	}
}
