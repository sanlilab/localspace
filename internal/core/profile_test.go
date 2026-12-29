package core_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// noteEngine is a fleetEngine that keeps the env that each service last started with, counts the tries, and starts none
// of broken.
type noteEngine struct {
	fleetEngine

	env    map[string]map[string]string
	tries  map[string]int
	broken map[string]bool
}

func (e *noteEngine) Start(ctx context.Context, u contract.Unit) (contract.Handle, error) {
	e.mu.Lock()
	e.env[u.Name] = u.Env
	e.tries[u.Name]++
	broken := e.broken[u.Name]
	e.mu.Unlock()

	if broken {
		return contract.Handle{}, errors.New("it does not start")
	}

	return e.fleetEngine.Start(ctx, u)
}

// Stop fails for a unit that is broken.
func (e *noteEngine) Stop(ctx context.Context, u contract.Unit, h contract.Handle) error {
	if e.broken[u.Name] {
		return errors.New("it does not stop")
	}

	return e.fleetEngine.Stop(ctx, u, h)
}

// Stats reports that each unit uses 1GiB of memory.
func (*noteEngine) Stats(_ context.Context, _ string, hs []contract.Handle) (map[int]contract.Stats, error) {
	out := make(map[int]contract.Stats, len(hs))
	for i := range hs {
		out[i] = contract.Stats{Memory: 1 << 30}
	}

	return out, nil
}

func (*noteEngine) Capacity(context.Context, string) (contract.Capacity, error) {
	return contract.Capacity{}, nil
}

// checkoutCore is a core with two templates. backend has booking and customer, which run on staging by default, payment
// and orders. frontend has storefront, which reads booking through the part api, and settings. in are the profiles of
// each service: checkout for booking, payment and storefront when nil. more adds to the templates, by the name of a
// service or a template, or by api, parts, "<template> services" and "<template> repos", where REPOS is the directory of
// the repositories. It also returns that directory.
func checkoutCore(t *testing.T, in, more map[string]string) (*core.Core, *noteEngine, string) {
	t.Helper()

	if in == nil {
		in = map[string]string{"booking": "checkout", "payment": "checkout", "storefront": "checkout"}
	}

	dir, repos := t.TempDir(), t.TempDir()

	service := func(repo, name, fields string) string {
		return fmt.Sprintf(
			"  %s: {repo: %s, run: process, command: \"true\", ready: \"true\", port: 3000, profiles: [%s]%s%s}\n",
			name, repo, in[name], fields, more[name])
	}
	staging := func(name string) string {
		return fmt.Sprintf(", default: staging, remotes: {staging: {url: \"https://%s.example.test\"}}", name)
	}
	template := func(name string, services ...string) {
		repo := newRepo(t, repos, name)
		git(t, repo, "branch", "feature-x")
		writeTemplate(t, dir, name, fmt.Sprintf("defaults: {ref: develop}\nrepos: {%s: %q%s}\n%sservices:\n%s%s",
			name, repo, strings.ReplaceAll(more[name+" repos"], "REPOS", repos), more[name], strings.Join(services, ""),
			more[name+" services"]))
	}

	template("backend",
		service("backend", "booking", staging("booking")), service("backend", "customer", staging("customer")),
		service("backend", "payment", ""), service("backend", "orders", ""))

	more = maps.Clone(more)
	if more == nil {
		more = map[string]string{}
	}

	more["frontend"] += "external:\n  api: {service: booking, " + more["api"] + "from: [" +
		"{workspace: {template: backend, context: same}}, {name: staging, url: \"https://api.example.test\"}]}\n" +
		more["parts"]

	template("frontend",
		service("frontend", "storefront", ", env: {API_URL: \"${api.internal_url}\"}"),
		service("frontend", "settings", ""))

	engine := &noteEngine{
		running: map[string]bool{},
		env:     map[string]map[string]string{}, tries: map[string]int{}, broken: map[string]bool{},
	}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)
	do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, containerEngine{})
	do.ProvideNamedValue[contract.Resource](i, "resource.volume", emptyResource{})
	do.ProvideNamedValue[contract.Resource](i, "resource.postgres", dualResource{})

	c, _ := coreOn(t, i, config.Fixed(config.Settings{Templates: []string{dir}}))

	return c, engine, repos
}

func namesOf(list []contract.Workspace) string {
	names := make([]string, 0, len(list))
	for _, ws := range list {
		names = append(names, ws.Name)
	}

	return strings.Join(names, " ")
}

// needsMore makes booking read customer, which is on staging, and payment wait for orders. Both of these use a volume.
func needsMore() map[string]string {
	return map[string]string{
		"backend":  "resources: {files: {kind: volume}}\n",
		"booking":  `, env: {CUSTOMER_URL: "${customer.internal_url}"}`,
		"customer": `, env: {FILES: "${files.name}"}`,
		"payment":  `, depends_on: [orders]`,
		"orders":   `, env: {FILES: "${files.name}", OWN_URL: "${orders.internal_url}"}`,
	}
}

// A mistake elsewhere in a template must not hide its profiles.
func TestTheProfilesAreFoundInTheTemplates(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, map[string]string{
		"booking": "returns, checkout", "payment": "checkout", "orders": "returns", "storefront": "checkout",
	}, map[string]string{"settings": ", no_such_field: 1"})

	got, err := c.Profiles(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if want := []contract.Profile{
		{Name: "checkout", Templates: []contract.ProfileTemplate{
			{Template: "backend", Services: []string{"booking", "payment"}},
			{Template: "frontend", Services: []string{"storefront"}},
		}},
		{Name: "returns", Templates: []contract.ProfileTemplate{
			{Template: "backend", Services: []string{"booking", "orders"}},
		}},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("found %+v, want %+v", got, want)
	}

	// The mistake refuses only what needs that template.
	if _, err = c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"}); err == nil ||
		!strings.Contains(err.Error(), "no_such_field") {
		t.Errorf("new of the profile with the mistake: %v", err)
	}

	if _, err = c.NewFromProfile(t.Context(), "returns", contract.NewRequest{Name: "shop-a"}); err != nil {
		t.Errorf("new of the other profile: %v", err)
	}
}

func TestATemplateTellsTheProfilesOfItsServices(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, map[string]string{"booking": "returns, checkout, returns"},
		map[string]string{"frontend": "profiles: [demo]\n"})

	all, err := c.Templates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, s := range all[0].Services {
		if s.Name == "booking" && !slices.Equal(s.Profiles, []string{"returns", "checkout"}) ||
			s.Name == "orders" && len(s.Profiles) > 0 {
			t.Errorf("%s is in %q", s.Name, s.Profiles)
		}
	}

	for _, s := range all[1].Services {
		if !slices.Equal(s.Profiles, []string{"demo"}) {
			t.Errorf("%s of the template that is in demo is in %q", s.Name, s.Profiles)
		}
	}
}

// The dashboard leaves out an external part that none of the services of a new workspace reads.
func TestATemplateTellsWhichServicesReadAnExternalPart(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, map[string]string{"parts": "  lists: {url: \"https://lists.example.test\"}\n"})

	all, err := c.Templates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][]string{}
	for _, part := range all[1].External {
		got[part.Name] = part.UsedBy
	}

	if want := map[string][]string{"api": {"storefront"}, "lists": {}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the parts of %s are read by %v, want %v", all[1].Name, got, want)
	}
}

// What a profile shows is what a person gets: the services in it here, also those that their template keeps on staging,
// and what they need without a question.
func TestAProfileBringsItsServicesAndWhatTheyNeed(t *testing.T) {
	t.Parallel()

	more := needsMore()
	more["parts"] = "  lists: {url: \"https://lists.example.test\"}\n"

	c, engine, _ := checkoutCore(t, nil, more)

	got, err := c.Profile(t.Context(), "checkout")
	if err != nil {
		t.Fatal(err)
	}

	if want := (contract.Profile{Name: "checkout", Templates: []contract.ProfileTemplate{
		{Template: "backend", Services: []string{"booking", "payment"}, Needs: []contract.ProfileNeed{
			{Name: "customer", Kind: "service", Remote: "staging", By: []string{"booking"}},
			{Name: "orders", Kind: "service", By: []string{"payment"}},
			{Name: "files", Kind: "volume", By: []string{"orders"}},
		}},
		{Template: "frontend", Services: []string{"storefront"}, Needs: []contract.ProfileNeed{}},
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("the profile brings %+v, want %+v", got, want)
	}

	made, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"})
	if err != nil || namesOf(made) != "shop-a-backend shop-a-frontend" {
		t.Fatalf("made %q: %v", namesOf(made), err)
	}

	for i, want := range []string{"booking customer orders payment", "storefront"} {
		if services, _ := has(made[i]); services != want || made[i].Context != "shop-a" {
			t.Errorf("%s has %q in context %q, want %q", made[i].Name, services, made[i].Context, want)
		}
	}

	if api := made[1].External; len(api) != 1 || api[0].Workspace != "shop-a-backend" {
		t.Errorf("the frontend has the parts %+v, want only the one that storefront reads", api)
	}

	if r := made[0].Resources; len(r) != 1 || r[0].Name != "files" {
		t.Errorf("the backend has the resources %+v", r)
	}

	upContext(t, c)

	if slices.Sort(
		engine.started,
	); !slices.Equal(
		engine.started,
		[]string{"booking", "orders", "payment", "storefront"},
	) {
		t.Errorf("started %v", engine.started)
	}
}

// A template that is in a profile itself comes as it does without one: every service, those on staging still there, and
// also what no service uses.
func TestAWholeTemplateInAProfileComesAsItIs(t *testing.T) {
	t.Parallel()

	c, engine, _ := checkoutCore(t, map[string]string{"booking": "checkout", "storefront": "checkout"},
		map[string]string{"backend": "profiles: [checkout]\nresources: {files: {kind: volume}}\n"})

	got, err := c.Profile(t.Context(), "checkout")
	if err != nil {
		t.Fatal(err)
	}

	if want := (contract.Profile{Name: "checkout", Templates: []contract.ProfileTemplate{
		{
			Template: "backend", Services: []string{"booking", "customer", "orders", "payment"}, All: true,
			Remotes: map[string]string{"booking": "staging", "customer": "staging"},
			Needs:   []contract.ProfileNeed{{Name: "files", Kind: "volume", By: []string{}}},
		},
		{Template: "frontend", Services: []string{"storefront"}, Needs: []contract.ProfileNeed{}},
	}}); !reflect.DeepEqual(got, want) {
		t.Errorf("the profile brings %+v, want %+v", got, want)
	}

	alone, err := c.New(t.Context(), contract.NewRequest{Name: "alone", Template: "backend"})
	if err != nil {
		t.Fatal(err)
	}

	made, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"})
	if err != nil || namesOf(made) != "shop-a-backend shop-a-frontend" {
		t.Fatalf("made %q: %v", namesOf(made), err)
	}

	if got, want := outline(made[0]), outline(alone); got != want {
		t.Errorf("the backend has %s, want %s as without a profile", got, want)
	}

	if absent := made[1].Absent; !slices.Equal(absent, []string{"settings"}) {
		t.Errorf("the frontend, of which one service is in the profile, leaves out %q", absent)
	}

	upContext(t, c)

	if slices.Sort(engine.started); !slices.Equal(engine.started, []string{"orders", "payment", "storefront"}) {
		t.Errorf("started %v", engine.started)
	}
}

func TestAPairMovesAServiceOfAWholeTemplate(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, map[string]string{"storefront": "checkout"}, map[string]string{
		"backend": "profiles: [checkout]\nresources: {files: {kind: volume}}\n",
	})

	made, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{
		Name: "shop-a", Picks: map[string]string{"customer": "local", "backend": "feature-x"},
		Isolation: map[string]contract.Isolation{"files": contract.Instance},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := outline(
		made[0],
	), "booking=staging customer orders payment files=instance backend@feature-x"; got != want {
		t.Errorf("the backend has %s, want %s", got, want)
	}
}

// A profile says that a service runs here, not that each workspace gets its own.
func TestASharedServiceInAProfileStaysShared(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, map[string]string{"payment": ", shared: true"})

	made, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := outline(made[0]), "booking payment=shared backend@develop"; got != want {
		t.Errorf("the backend has %s, want %s", got, want)
	}
}

func TestAProfileCanGoOnWithoutWhatItsServicesNeed(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, needsMore())

	made, err := c.NewFromProfile(t.Context(), "checkout",
		contract.NewRequest{Name: "shop-a", Deps: contract.DepsWithout})
	if err != nil {
		t.Fatal(err)
	}

	if services, _ := has(made[0]); services != "booking customer payment" {
		t.Errorf("the backend has %q", services)
	}
}

func TestAProfileOfOneTemplateMakesTheWorkspaceItIsAskedFor(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, map[string]string{"storefront": "checkout"}, nil)

	made, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"})
	if err != nil || namesOf(made) != "shop-a" || made[0].Context != "shop-a" {
		t.Errorf("made %q: %v", namesOf(made), err)
	}
}

func TestAProfileMakesEveryWorkspaceOrNone(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		// spoil makes the second of the two workspaces impossible.
		spoil func(t *testing.T, c *core.Core, repos string)
		want  string
		left  string
	}{
		"its name is taken": {
			func(t *testing.T, c *core.Core, _ string) {
				t.Helper()
				mustNew(t, c, "shop-a-frontend", "frontend", nil)
			}, "workspace shop-a-frontend exists", "shop-a-frontend",
		},
		"its context has a workspace": {
			func(t *testing.T, c *core.Core, _ string) {
				t.Helper()
				mustNewIn(t, c, contract.NewRequest{Name: "front-ui", Template: "frontend", Context: "shop-a"})
			}, "context shop-a already has front-ui: start it with lo up --context shop-a", "front-ui",
		},
		"its repository is gone": {
			func(t *testing.T, _ *core.Core, repos string) {
				t.Helper()

				if err := os.RemoveAll(filepath.Join(repos, "frontend")); err != nil {
					t.Fatal(err)
				}
			}, "is not a git repository", "",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c, _, repos := checkoutCore(t, nil, nil)
			tt.spoil(t, c, repos)

			_, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("new: %v, want %q", err, tt.want)
			}

			if list, _ := c.List(t.Context()); namesOf(list) != tt.left {
				t.Errorf("left %q, want %q", namesOf(list), tt.left)
			}
		})
	}
}

// The rest of a piece of work can be there already, when no part can find two workspaces of one template.
func TestAProfileJoinsAContextOfOtherTemplates(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, map[string]string{"orders": "returns"}, nil)
	mustNewIn(t, c, contract.NewRequest{Name: "front-ui", Template: "frontend", Context: "shop-a"})

	made, err := c.NewFromProfile(t.Context(), "returns", contract.NewRequest{Name: "shop-a"})
	if err != nil || namesOf(made) != "shop-a" {
		t.Errorf("made %q: %v", namesOf(made), err)
	}
}

// With a question about the first template only, the yes to it would also approve the domains of the second one, which
// nobody saw. A domain of both is in the question once.
func TestAProfileAsksOnceForAllItsTemplates(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, map[string]string{
		"backend": "domains: [api.shop.test]\n", "frontend": "domains: [web.shop.test, api.shop.test]\n",
	})
	r := contract.NewRequest{Name: "shop-a"}

	_, err := c.NewFromProfile(t.Context(), "checkout", r)
	if d, ok := errors.AsType[*contract.DomainsError](err); !ok || d.Template != "backend and frontend" ||
		!slices.Equal(d.Domains, []string{"api.shop.test", "web.shop.test"}) {
		t.Fatalf("new: %v, want one refusal with both domains", err)
	}

	if list, _ := c.List(t.Context()); len(list) > 0 {
		t.Errorf("the refusal left %q", namesOf(list))
	}

	r.AllowDomains = true

	if made, newErr := c.NewFromProfile(t.Context(), "checkout", r); newErr != nil || len(made) != 2 {
		t.Errorf("after the yes: made %q, %v", namesOf(made), newErr)
	}
}

// Each template refuses what names a unit that it does not have, so the request goes through only when each part of it
// reaches the right one. No template has a service api, so the pair is for the part of the frontend.
func TestEachPartOfARequestReachesItsTemplate(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, map[string]string{
		"payment": ", shareable: true", "orders": ", shared: true",
	})
	mustNew(t, c, "shop-b", "backend", nil)

	made, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{
		Name: "shop-a", Share: []string{"payment"}, Own: []string{"orders"},
		Picks: map[string]string{
			"api": "workspace:shop-b", "booking": "remote:staging", "customer": "local", "backend": "feature-x",
		},
		Attrs: map[string]map[string]string{"booking": {"region": "eu"}},
		Env:   map[string]map[string]string{"storefront": {"LEVEL": "debug"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if services, _ := has(
		made[0],
	); services != "booking customer orders payment" ||
		made[0].Sources[0].Ref != "feature-x" {
		t.Errorf("the backend has %q from %+v", services, made[0].Sources)
	}

	if service(t, c, "shop-a-backend", "booking").Remote == nil ||
		service(t, c, "shop-a-backend", "customer").Remote != nil {
		t.Error("booking is not on staging, or customer is not here")
	}

	if e := made[1].External; len(e) != 1 || e[0].Workspace != "shop-b" {
		t.Errorf("the part of the frontend reads %+v", e)
	}

	vars, err := c.Env(t.Context(), "shop-a-frontend", "storefront", false)
	if err != nil || envValue(vars, "LEVEL") != "debug" {
		t.Errorf("env of storefront %+v: %v", vars, err)
	}
}

// outline tells what ws is made of: its services, each with the remote or the shared instance that runs it, its
// resources with their isolation, the branch of each repository, and the picks of its external parts. The attributes
// of a remote come after a plus.
func outline(ws contract.Workspace) string {
	var out []string

	on := func(name, remote string, attrs map[string]string) string {
		return strings.Join(append([]string{name + "=" + remote}, slices.Sorted(maps.Values(attrs))...), "+")
	}

	for _, s := range ws.Services {
		name := s.Name
		if s.Remote != nil {
			name = on(name, s.Remote.Name, s.Remote.Attrs)
		}

		if s.Shared != "" {
			name += "=shared"
		}

		out = append(out, name)
	}

	for _, r := range ws.Resources {
		out = append(out, r.Name+"="+string(r.Isolation))
	}

	for _, s := range ws.Sources {
		out = append(out, s.Repo+"@"+s.Ref)
	}

	for _, e := range ws.External {
		if e.Pick != "" {
			out = append(out, on(e.Name, e.Pick, e.Attrs))
		}
	}

	return strings.Join(out, " ")
}

// Templates of one system use the same names. The frontend has a repository payment, for a package of storefront, which
// also reads the parts booking and orders. Both templates have settings and db: storefront needs that settings, and
// payment uses that db.
func TestANameThatTwoTemplatesHaveIsForWhatItFits(t *testing.T) {
	t.Parallel()

	const (
		back  = "booking payment db=instance backend@develop"
		front = "settings storefront frontend@develop payment@develop"
	)

	tests := map[string]struct {
		r                   contract.NewRequest
		wantBack, wantFront string
		refusal             string
	}{
		"a branch for a service and a repository": {
			r:         contract.NewRequest{Picks: map[string]string{"payment": "feature-x"}},
			wantBack:  "booking payment db=instance backend@feature-x",
			wantFront: "settings storefront frontend@develop payment@feature-x",
		},
		"a branch for a service and a part": {
			r:        contract.NewRequest{Picks: map[string]string{"booking": "feature-x"}},
			wantBack: "booking payment db=instance backend@feature-x", wantFront: front,
		},
		"a branch for a service that only one of them uses": {
			r:        contract.NewRequest{Picks: map[string]string{"settings": "feature-x"}},
			wantBack: back, wantFront: "settings storefront frontend@feature-x payment@develop",
		},
		"a branch for a service that the other one reads": {
			r:        contract.NewRequest{Picks: map[string]string{"orders": "feature-x"}},
			wantBack: "booking orders payment db=instance backend@feature-x", wantFront: front,
		},
		"here": {
			r:        contract.NewRequest{Picks: map[string]string{"payment": "local"}},
			wantBack: back, wantFront: front,
		},
		"here for a resource": {
			r:        contract.NewRequest{Picks: map[string]string{"db": "local"}},
			wantBack: back, wantFront: front,
		},
		"here for a service that the other one reads": {
			r:        contract.NewRequest{Picks: map[string]string{"orders": "local"}},
			wantBack: "booking orders payment db=instance backend@develop", wantFront: front,
		},
		"a remote": {
			r:        contract.NewRequest{Picks: map[string]string{"payment": "remote:staging"}},
			wantBack: "booking payment=staging db=instance backend@develop", wantFront: front,
		},
		"a remote for a service and a part": {
			r:         contract.NewRequest{Picks: map[string]string{"booking": "remote:staging"}},
			wantBack:  "booking=staging payment db=instance backend@develop",
			wantFront: front + " booking=remote:staging",
		},
		"a remote with an attribute for a service and a part": {
			r: contract.NewRequest{
				Picks: map[string]string{"booking": "remote:staging"},
				Attrs: map[string]map[string]string{"booking": {"region": "eu"}},
			},
			wantBack:  "booking=staging+eu payment db=instance backend@develop",
			wantFront: front + " booking=remote:staging+eu",
		},
		"a remote that only the service nobody uses has": {
			r:       contract.NewRequest{Picks: map[string]string{"settings": "remote:staging"}},
			refusal: "settings lists no remotes",
		},
		"a workspace": {
			r:        contract.NewRequest{Picks: map[string]string{"booking": "workspace:shop-b"}},
			wantBack: back, wantFront: front + " booking=workspace:shop-b",
		},
		"a branch and a variable": {
			r: contract.NewRequest{
				Picks: map[string]string{"payment": "feature-x"},
				Env:   map[string]map[string]string{"payment": {"LEVEL": "debug"}},
			},
			wantBack:  "booking payment db=instance backend@feature-x",
			wantFront: "settings storefront frontend@develop payment@feature-x",
		},
		"a shared instance": {
			r:        contract.NewRequest{Share: []string{"payment"}},
			wantBack: "booking payment=shared db=instance backend@develop", wantFront: front,
		},
		"an isolation": {
			r:        contract.NewRequest{Isolation: map[string]contract.Isolation{"db": contract.Database}},
			wantBack: "booking payment db=database backend@develop", wantFront: front,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			const (
				db      = "resources: {db: {kind: postgres, version: 16}}\n"
				staging = `remotes: {staging: {url: "https://staging.example.test"}}`
				part    = "  %s: {service: %[1]s, from: [{workspace: {template: backend, context: same}}, " +
					"{name: staging, url: \"https://staging.example.test\"}]}\n"
			)

			c, _, _ := checkoutCore(t, nil, map[string]string{
				"backend":          db,
				"backend services": "  settings: {repo: backend, run: process, command: \"true\", " + staging + "}\n",
				"payment":          `, shareable: true, env: {DB: "${db.name}"}, ` + staging,

				"frontend":       db + "packages: {money: {repo: payment, path: ., consumers: [storefront]}}\n",
				"frontend repos": ", payment: REPOS/backend",
				"storefront":     ", depends_on: [settings, booking, orders]",
				"parts":          fmt.Sprintf(part, "booking") + fmt.Sprintf(part, "orders"),
			})
			mustNew(t, c, "shop-b", "backend", map[string]string{"booking": "local"})

			tt.r.Name = "shop-a"

			made, err := c.NewFromProfile(t.Context(), "checkout", tt.r)

			if tt.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tt.refusal) {
					t.Errorf("new: %v, want %q", err, tt.refusal)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if got := outline(made[0]); got != tt.wantBack {
				t.Errorf("the backend has %s, want %s", got, tt.wantBack)
			}

			if got := outline(made[1]); got != tt.wantFront {
				t.Errorf("the frontend has %s, want %s", got, tt.wantFront)
			}
		})
	}
}

// Both workspaces use a customer of their own: the backend on staging, and the frontend here, as it lists no remote. A
// pair must not change only one of them without a word. A variable is only for the one that runs here.
func TestAPairThatOneOfTwoCannotTakeIsRefused(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, map[string]string{
		"booking":           `, env: {CUSTOMER_URL: "${customer.internal_url}"}`,
		"frontend services": "  customer: {repo: frontend, run: process, command: \"true\", profiles: [checkout]}\n",
	})
	r := contract.NewRequest{Name: "shop-a", Picks: map[string]string{"customer": "remote:staging"}}

	_, err := c.NewFromProfile(t.Context(), "checkout", r)
	if err == nil || !strings.Contains(err.Error(), "customer lists no remotes") {
		t.Errorf("new with a pair: %v, want the refusal of the frontend", err)
	}

	r.Picks, r.Env = nil, map[string]map[string]string{"customer": {"LEVEL": "debug"}}
	if _, err = c.NewFromProfile(t.Context(), "checkout", r); err != nil {
		t.Errorf("new with a variable: %v", err)
	}
}

// wallet of the frontend runs from a repository that it calls payment, as the backend calls a service. Both templates
// have the repository common. The backend uses it only for audit, which is not in the profile.
func TestABranchReachesEveryWorkspaceThatRunsFromIt(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		picks               map[string]string
		wantBack, wantFront string
	}{
		{
			map[string]string{"payment": "feature-x"},
			"booking payment backend@feature-x",
			"page storefront wallet common@develop frontend@develop payment@feature-x",
		},
		{
			map[string]string{"audit": "local", "common": "feature-x"},
			"audit booking payment backend@develop common@feature-x",
			"page storefront wallet common@feature-x frontend@develop payment@develop",
		},
	} {
		c, _, _ := checkoutCore(t, nil, map[string]string{
			"backend repos":    ", common: REPOS/frontend",
			"backend services": "  audit: {repo: common, run: process, command: \"true\"}\n",
			"frontend repos":   ", common: REPOS/backend, payment: REPOS/backend",
			"frontend services": "  page: {repo: common, run: process, command: \"true\", profiles: [checkout]}\n" +
				"  wallet: {repo: payment, run: process, command: \"true\", profiles: [checkout]}\n",
		})

		made, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a", Picks: tt.picks})
		if err != nil {
			t.Fatal(err)
		}

		if got := outline(made[0]); got != tt.wantBack {
			t.Errorf("%v: the backend has %s, want %s", tt.picks, got, tt.wantBack)
		}

		if got := outline(made[1]); got != tt.wantFront {
			t.Errorf("%v: the frontend has %s, want %s", tt.picks, got, tt.wantFront)
		}
	}
}

func TestARequestForAProfileIsRefusedWithWhatIsWrong(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		profile string
		r       contract.NewRequest
		want    string
	}{
		"a typing mistake": {
			"chekout",
			contract.NewRequest{},
			`no profile "chekout"; the profiles are checkout, returns`,
		},
		"a template too": {"checkout", contract.NewRequest{Template: "backend"}, "leave out template"},
		"services too":   {"checkout", contract.NewRequest{Services: []string{"orders"}}, "=local"},
		"a context too":  {"checkout", contract.NewRequest{Context: "shop-b"}, "is the context"},
		"a unit of no template": {
			"checkout",
			contract.NewRequest{Own: []string{"custmer"}},
			"has custmer: backend, frontend",
		},
		"a remote that is not": {
			"checkout",
			contract.NewRequest{Picks: map[string]string{"booking": "remote:preprod"}},
			"preprod",
		},
	}

	c, _, _ := checkoutCore(t, map[string]string{
		"booking": "checkout", "storefront": "checkout", "orders": "returns",
	}, nil)

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tt.r.Name = "shop-a"
			if _, err := c.NewFromProfile(t.Context(), tt.profile, tt.r); err == nil ||
				!strings.Contains(err.Error(), tt.want) {
				t.Errorf("new: %v, want %q", err, tt.want)
			}
		})
	}
}

// Without one, the person learns how to write it.
func TestWithoutProfilesTheRefusalTellsWhereTheyGo(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, map[string]string{}, nil)

	if list, err := c.Profiles(t.Context()); err != nil || len(list) > 0 {
		t.Errorf("profiles %+v: %v", list, err)
	}

	if _, err := c.Profile(
		t.Context(),
		"checkout",
	); err == nil ||
		!strings.Contains(err.Error(), "profiles: [checkout]") {
		t.Errorf("profile: %v", err)
	}
}

// The part of the profile that lo cannot read would be missing without a word.
func TestAProfileIsRefusedWhenATemplateCannotBeRead(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, nil)
	write(t, filepath.Join(templateDir(t, c), "mobile", "localspace.yaml"), "services: {app: {profiles: checkout}}\n")

	_, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"})
	if err == nil || !strings.Contains(err.Error(), filepath.Join("mobile", "localspace.yaml")) {
		t.Errorf("new: %v, want the template that cannot be read", err)
	}
}

// After lo new shop-a --profile checkout there is no workspace shop-a, although a person just made it.
func TestTheNameOfAContextLeadsToItsWorkspaces(t *testing.T) {
	t.Parallel()

	c, _ := newCheckout(t, nil)

	_, err := c.Get(t.Context(), "shop-a")
	if err == nil || !strings.Contains(err.Error(), "shop-a-backend and shop-a-frontend; lo up and lo down take all") ||
		!strings.HasSuffix(err.Error(), "--context shop-a") {
		t.Errorf("get shop-a: %v, want its two workspaces and the flag for both", err)
	}
}

// templateDir is the template directory of c.
func templateDir(t *testing.T, c *core.Core) string {
	t.Helper()

	all, err := c.Templates(t.Context())
	if err != nil || len(all) == 0 {
		t.Fatalf("templates: %v", err)
	}

	return filepath.Dir(all[0].Dir)
}
