package resourcekit_test

import (
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/resourcekit"
)

// An instance runs the template's image when it names one, such as postgres with pgvector, and the kind's official
// image otherwise; the shared server always runs the official one.
func TestAnInstanceRunsTheTemplatesImage(t *testing.T) {
	t.Parallel()

	c := resourcekit.Container{Image: "postgres:16", Port: 5432, Data: "/var/lib/postgresql/data"}

	if got := c.Instance(
		contract.ResourceSpec{Name: "db", Image: "pgvector/pgvector:pg16"},
	).Image; got != "pgvector/pgvector:pg16" {
		t.Errorf("instance with an image runs %s", got)
	}

	if got := c.Instance(contract.ResourceSpec{Name: "db"}).Image; got != "postgres:16" {
		t.Errorf("instance without an image runs %s", got)
	}
}
