package require_test

import (
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/core/require"
)

// A constraint compares the parts it writes, so a tool that tells more or less than the constraint does, or text
// after the number, still compares.
func TestSatisfiesComparesThePartsTheConstraintWrites(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		have, constraint string
		want             bool
	}{
		{"3.11.4", ">=3.11", true},
		{"3.11", ">=3.11.4", false},
		{"3.10.9", ">=3.11", false},
		{"3.11.4", ">3.11", false},
		{"3.12", ">3.11", true},
		{"3.11.4", "<=3.11", true},
		{"3.11.4", "<3.11", false},
		{"20.1.0", "<21", true},
		{"3.11.4", "=3.11", true},
		{"3.12.0", "=3.11", false},
		{"3.11", "3.11", true},
		{"3.11.4", "~3.11.2", true},
		{"3.11.1", "~3.11.2", false},
		{"3.12.0", "~3.11.2", false},
		{"3.12.0", "~3", true},
		{"3", ">=3.11", false},
	} {
		got, err := require.Satisfies(c.have, c.constraint)
		if err != nil || got != c.want {
			t.Errorf("Satisfies(%q, %q) = %v, %v; want %v", c.have, c.constraint, got, err, c.want)
		}
	}
}

func TestSatisfiesRefusesAConstraintThatIsNoVersion(t *testing.T) {
	t.Parallel()

	for _, c := range []string{"soon", ">=", ">=3.11rc1", "3.11.4.1"} {
		if _, err := require.Satisfies("3.11", c); err == nil {
			t.Errorf("constraint %q was accepted", c)
		}
	}
}

// A requirement that is not met names what is missing, with its hint, and a bin that cannot exist is one.
func TestCheckListsEveryRequirementThatIsMissing(t *testing.T) {
	t.Parallel()

	problems := require.Check(t.Context(), t.TempDir(), []require.Spec{
		{Bin: "nosuchbin-xyz", Hint: "brew install nosuchbin"},
		{Bin: "sh", Version: ">=999"},
		{Check: "exit 1", Hint: "fix it"},
		{Check: "exit 0"},
	})

	if len(problems) != 3 {
		t.Fatalf("got %d problems, want 3: %q", len(problems), problems)
	}

	for _, want := range []string{"nosuchbin-xyz is not installed; brew install nosuchbin", "check failed: exit 1; fix it"} {
		if !strings.Contains(strings.Join(problems, "\n"), want) {
			t.Errorf("problems %q lack %q", problems, want)
		}
	}
}

// An explicit bin replaces the discovered one of the same name and the others stay.
func TestMergeLetsAnExplicitBinReplaceTheDiscoveredOne(t *testing.T) {
	t.Parallel()

	got := require.Merge(
		[]require.Spec{{Bin: "node", Version: ">=22"}},
		[]require.Spec{{Bin: "node", Version: ">=18"}, {Bin: "pnpm"}},
	)

	if len(got) != 2 || got[0].Bin != "pnpm" || got[1].Version != ">=22" {
		t.Errorf("got %+v", got)
	}
}
