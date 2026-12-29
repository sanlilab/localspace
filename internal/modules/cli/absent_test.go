package cli_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

func (c *checkoutCore) Get(_ context.Context, name string) (contract.Workspace, error) {
	return contract.Workspace{
		Name:      name,
		Absent:    c.absent,
		Resources: []contract.ResourceState{{Name: "shop-db", Kind: "postgres"}},
	}, nil
}

func (c *checkoutCore) Plan(context.Context, contract.NewRequest) (contract.Plan, error) {
	return contract.Plan{Absent: c.absent, Ready: true}, nil
}

// A workspace can have three of the 300 services of its template, so what it does not have is one line at most.
func TestTheServicesThatAWorkspaceDoesNotHaveAreOneLine(t *testing.T) {
	t.Parallel()

	services := func(n int) []string {
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf("s%d", i+1))
		}

		return out
	}

	const ten = "s1, s2, s3, s4, s5, s6, s7, s8, s9, s10"

	tests := map[string]struct {
		absent  []string
		ls, dry string
	}{
		"none":   {},
		"two":    {services(2), "  not added: s1, s2\n", "left out: s1, s2\n"},
		"ten":    {services(10), "  not added: " + ten + "\n", "left out: " + ten + "\n"},
		"eleven": {services(11), "  not added: 11 services (lo ls shop-a --absent)\n", "left out: 11 services\n"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c := &checkoutCore{absent: tt.absent}
			lo := func(args string) string {
				code, out, errOut := run(t, c, nil, strings.Fields(args)...)
				if code != 0 {
					t.Fatalf("lo %s: exit %d, %s", args, code, errOut)
				}

				return out
			}

			ls := lo("ls shop-a")
			if !strings.HasSuffix(ls, tt.ls) || strings.Contains(ls, "not added") != (tt.ls != "") {
				t.Errorf("lo ls printed %q, want %q at the end", ls, tt.ls)
			}

			dry := lo("new --template backend --dry-run")
			if !strings.Contains(dry, tt.dry) || strings.Contains(dry, "left out") != (tt.dry != "") {
				t.Errorf("the dry run printed %q, want %q in it", dry, tt.dry)
			}

			want := strings.Join(append(tt.absent, ""), "\n")
			if got := lo("ls shop-a --absent"); got != want {
				t.Errorf("lo ls --absent printed %q, want %q", got, want)
			}
		})
	}
}

func TestAbsentNeedsAWorkspace(t *testing.T) {
	t.Parallel()

	code, out, errOut := run(t, &checkoutCore{}, nil, "ls", "--absent")
	if code == 0 || out != "" || !strings.Contains(errOut, "lo ls <workspace> --absent") {
		t.Errorf("exit %d, output %q, errors %q", code, out, errOut)
	}
}
