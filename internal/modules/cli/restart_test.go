package cli_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
)

// RestartContext tells that only payment of the backend changed.
func (*checkoutCore) RestartContext(
	_ context.Context,
	devContext string,
	changed bool,
	_ func(contract.Event),
) ([]contract.UpResult, error) {
	if devContext != "shop-a" {
		return nil, fmt.Errorf("restart of context %q", devContext)
	}

	backend := contract.UpResult{Workspace: contract.Workspace{Name: "shop-a-backend", Status: "up"}}
	if changed {
		backend.Restarted = []string{"payment"}
	}

	return []contract.UpResult{backend, {Workspace: contract.Workspace{Name: "shop-a-frontend", Status: "up"}}}, nil
}

// withChange is the workspace shop-a-backend with a changed secret of payment, and shop-a-frontend with nothing new.
func withChange() []contract.Workspace {
	return []contract.Workspace{
		{Name: "shop-a-backend", Context: "shop-a", Services: []contract.ServiceState{
			{Name: "booking"},
			{Name: "payment", Changes: []contract.Change{
				{Field: "env.STRIPE_KEY", Was: contract.Masked, Now: contract.Masked},
			}},
		}},
		{Name: "shop-a-frontend", Context: "shop-a", Services: []contract.ServiceState{{Name: "storefront"}}},
		{Name: "shop-b", Services: []contract.ServiceState{
			{Name: "orders", Changes: []contract.Change{{Field: "command"}}},
		}},
	}
}

func TestDiffAndRestartTakeAContext(t *testing.T) {
	t.Parallel()

	c := &checkoutCore{list: withChange()}

	for args, want := range map[string]string{
		"diff --context shop-a": `shop-a-backend/payment
  env.STRIPE_KEY: changed (secret)

A restart changes: shop-a-backend/payment
`,
		"restart --context shop-a --changed": `shop-a-backend    up

No running service of shop-a-frontend differs from its template.
`,
		"restart --context shop-a": `shop-a-backend    up

shop-a-frontend    up
`,
	} {
		if code, out, errOut := run(t, c, nil, strings.Fields(args)...); code != 0 || out != want {
			t.Errorf("lo %s: exit %d, %q%s, want %q", args, code, out, errOut, want)
		}
	}

	for args, want := range map[string]string{
		"diff":                            "requires at least 1 arg",
		"restart":                         "accepts 1 arg",
		"diff shop-b --context shop-a":    "name a workspace or --context, not both",
		"restart shop-b --context shop-a": "name a workspace or --context, not both",
		"restart --context shop-a --service payment": "[context service]",
		"diff --context shop-c":                      `no workspace in context "shop-c"`,
		"diff --context=":                            `no workspace in context ""`,
	} {
		if code, _, errOut := run(t, c, nil, strings.Fields(args)...); code == 0 || !strings.Contains(errOut, want) {
			t.Errorf("lo %s: exit %d, %s, want %q", args, code, errOut, want)
		}
	}
}
