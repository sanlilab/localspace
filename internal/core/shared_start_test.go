package core_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// startsEngine is a [processEngine] that records the units it starts.
type startsEngine struct {
	processEngine

	mu      sync.Mutex
	started []string
}

func (e *startsEngine) Start(_ context.Context, u contract.Unit) (contract.Handle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.started = append(e.started, u.Name)

	return contract.Handle{}, nil
}

func (e *startsEngine) take() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := slices.Sorted(slices.Values(e.started))
	e.started = nil

	return out
}

// `lo up --service` starts only the shared instances its services need: cms lists db in depends_on, so the shared
// search, which nothing it needs uses, stays down. A service without depends_on still gets the shared services it
// references.
func TestServiceStartsOnlyTheSharedInstancesItNeeds(t *testing.T) {
	t.Parallel()

	repo := newRepo(t, t.TempDir(), "app")
	engine := &startsEngine{}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c := newCore(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  db: {repo: app, run: process, command: "true", port: 5432, ready: "true", shared: true}
  search: {repo: app, run: process, command: "true", port: 9200, ready: "true", shared: true}
  orders: {repo: app, run: process, command: "true", port: 8080, ready: "true"}
  cms:
    repo: app
    run: process
    command: "true"
    depends_on: [db]
    env: {DB_HOST: "${db.internal_host}", ORDERS_HOOK: "${orders.internal_url}", SEARCH: "${search.internal_url}"}
  admin:
    repo: app
    run: process
    command: "true"
    env: {SEARCH_URL: "${search.internal_url}"}
`, repo))

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shop"}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ service, want []string }{
		{[]string{"cms"}, []string{"cms", "db"}},
		{[]string{"admin"}, []string{"admin", "search"}},
	} {
		up, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a", Services: tc.service})
		if err != nil || len(up.Failed) > 0 {
			t.Fatalf("up --service %v: failed %v, %v", tc.service, up.Failed, err)
		}

		if got := engine.take(); !slices.Equal(got, tc.want) {
			t.Errorf("--service %v started %v, want %v", tc.service, got, tc.want)
		}
	}
}
