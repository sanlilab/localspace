package core

import (
	"slices"
	"testing"

	"github.com/sanlilab/localspace/internal/core/template"
)

// depends_on, not references, decides what --service starts and in what order: cms refers to orders and pricing
// only for webhook addresses, so it starts first and alone, while orders brings what it needs. A service without
// depends_on keeps starting after the services it references.
func TestDependsOnDecidesWhatStartsAndWhen(t *testing.T) {
	t.Parallel()

	tmpl := template.Template{
		Services: map[string]template.Service{
			"cms": {DependsOn: []string{"db"}, Env: map[string]string{
				"PRICING_HOOK": "${pricing.internal_url}", "ORDERS_HOOK": "${orders.internal_url}",
			}},
			"pricing": {DependsOn: []string{"cms"}},
			"orders": {
				DependsOn: []string{"cms", "pricing"},
				Env:       map[string]string{"DATABASE_URL": "${db.url}", "CACHE_URL": "${cache.url}"},
			},
			"admin": {Env: map[string]string{"ORDERS_URL": "${orders.internal_url}"}},
		},
		Resources: map[string]template.Resource{"db": {Kind: "postgres"}, "cache": {Kind: "redis"}},
	}

	for _, tc := range []struct {
		named, services, resources, order []string
	}{
		{[]string{"cms"}, []string{"cms"}, []string{"db"}, []string{"cms"}},
		{
			[]string{"orders"},
			[]string{"cms", "orders", "pricing"},
			[]string{"cache", "db"},
			[]string{"cms", "pricing", "orders"},
		},
		{nil, nil, nil, []string{"cms", "pricing", "orders", "admin"}},
	} {
		services, resources, err := selection(tmpl, tc.named)
		if err != nil {
			t.Fatal(err)
		}

		if tc.named != nil && (!slices.Equal(services, tc.services) || !slices.Equal(resources, tc.resources)) {
			t.Errorf("--service %v starts %v and %v, want %v and %v", tc.named, services, resources, tc.services,
				tc.resources)
		}

		if got := order(tmpl, services); !slices.Equal(got, tc.order) {
			t.Errorf("--service %v starts in order %v, want %v", tc.named, got, tc.order)
		}
	}
}
