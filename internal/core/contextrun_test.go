package core_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// newCheckout makes the workspaces shop-a-backend and shop-a-frontend of [checkoutCore].
func newCheckout(t *testing.T, more map[string]string) (*core.Core, *noteEngine) {
	t.Helper()

	c, engine, _ := checkoutCore(t, nil, more)

	if _, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	return c, engine
}

// readsStorefront makes booking read storefront, which reads booking: the two workspaces need each other. start is what
// the part says about the start of storefront.
func readsStorefront(start string) map[string]string {
	return map[string]string{
		"backend": "external:\n  web: {service: storefront, " + start + "from: [" +
			"{workspace: {template: frontend, context: same}}, {name: staging, url: \"https://web.example.test\"}]}\n",
		"booking": `, env: {WEB_URL: "${web.internal_url}"}`,
	}
}

// upContext starts the two workspaces of context shop-a.
func upContext(t *testing.T, c *core.Core) []contract.UpResult {
	t.Helper()

	res, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{})
	if err != nil || len(res) != 2 {
		t.Fatalf("up of the context: %d results, %v", len(res), err)
	}

	return res
}

func address(t *testing.T, c *core.Core, ws, name string) string {
	t.Helper()

	return "http://127.0.0.1:" + strconv.Itoa(service(t, c, ws, name).HostPort)
}

// The names have the reader first. Started first, storefront would call a booking that does not run yet.
func TestAContextStartsWhatOthersReadFirst(t *testing.T) {
	t.Parallel()

	c, engine, _ := checkoutCore(t, nil, nil)
	mustNewIn(t, c, contract.NewRequest{
		Name: "a-front", Template: "frontend", Context: "shop-a", Services: []string{"storefront"},
	})
	mustNewIn(t, c, contract.NewRequest{
		Name: "z-back", Template: "backend", Context: "shop-a", Services: []string{"booking"}, Own: []string{"booking"},
	})
	mustNewIn(t, c, contract.NewRequest{Name: "shop-b", Template: "backend", Services: []string{"orders"}})

	upContext(t, c)

	if !slices.Equal(engine.started, []string{"booking", "storefront"}) {
		t.Errorf("started %v", engine.started)
	}

	if got, want := engine.env["storefront"]["API_URL"], address(t, c, "z-back", "booking"); got != want {
		t.Errorf("storefront reads %s, want %s", got, want)
	}
}

// The backend has no unit of a service that a shared instance runs for it. The frontend must find it all the same, and
// not read staging without a word. It reads staging for customer, which the backend does not run either way.
func TestAContextReachesAServiceThatRunsShared(t *testing.T) {
	t.Parallel()

	part := func(name, service string) string {
		return fmt.Sprintf("  %s: {service: %s, from: [{workspace: {template: backend, context: same}}, "+
			"{name: staging, url: \"https://%[1]s.example.test\"}]}\n", name, service)
	}
	c, engine := newCheckout(t, map[string]string{
		"booking":    `, env: {CUSTOMER_URL: "${customer.internal_url}"}`,
		"payment":    ", shared: true",
		"parts":      part("pay", "payment") + part("person", "customer"),
		"storefront": ", depends_on: [pay, person]",
	})
	res := upContext(t, c)

	parts := lo.KeyBy(res[1].Workspace.External, func(u contract.RemoteUnit) string { return u.Name })
	if pay := parts["pay"]; pay.Workspace != "shop-a-backend" || pay.Status != contract.UnitRunning {
		t.Errorf("the frontend pays at %+v", pay)
	}

	if person := parts["person"]; person.URL != "https://person.example.test" {
		t.Errorf("the frontend reads %+v, want its own remote", person)
	}

	if last := engine.started[len(engine.started)-1]; last != "storefront" {
		t.Errorf("started %v, want storefront last", engine.started)
	}
}

// Whichever of two that read each other starts first, both get the address of the other. One that waits for the other
// starts second, also when a part would start it from the first one.
func TestWorkspacesThatReadEachOtherReachEachOther(t *testing.T) {
	t.Parallel()

	for _, start := range []string{"", "start: true, "} {
		more := readsStorefront(start)
		more["storefront"] = `, depends_on: [api]`

		c, engine := newCheckout(t, more)
		res := upContext(t, c)

		if last := engine.started[len(engine.started)-1]; last != "storefront" || len(engine.started) != 3 {
			t.Errorf("started %v, want storefront last: it waits for booking", engine.started)
		}

		for got, want := range map[string]string{
			engine.env["storefront"]["API_URL"]: address(t, c, "shop-a-backend", "booking"),
			engine.env["booking"]["WEB_URL"]:    address(t, c, "shop-a-frontend", "storefront"),
		} {
			if got != want {
				t.Errorf("one reads %s, want %s", got, want)
			}
		}

		for _, r := range res {
			if e := r.Workspace.External; len(r.Failed) > 0 || len(e) != 1 || e[0].Status != contract.UnitRunning {
				t.Errorf("%s failed %v and shows %+v", r.Workspace.Name, r.Failed, e)
			}
		}
	}
}

// waitForEachOther are two templates that each have a service that waits for one of the other: orders for settings, and
// storefront for payment. start is what their parts say about the start.
func waitForEachOther(t *testing.T, start string) (*core.Core, *noteEngine) {
	t.Helper()

	c, engine, _ := checkoutCore(
		t,
		map[string]string{
			"orders":     "checkout",
			"payment":    "checkout",
			"storefront": "checkout",
			"settings":   "checkout",
		},
		map[string]string{
			"backend": "external:\n  lists: {service: settings, " + start +
				"from: [{workspace: {template: frontend, context: same}}]}\n",
			"orders":     ", depends_on: [lists]",
			"parts":      "  pay: {service: payment, " + start + "from: [{workspace: {template: backend, context: same}}]}\n",
			"storefront": ", depends_on: [pay]",
		},
	)

	for _, name := range []string{"shop-a", "shop-b"} {
		if _, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	return c, engine
}

// No order of the two is right: the first one brings what it waits for.
func TestServicesOfTwoWorkspacesCanWaitForEachOther(t *testing.T) {
	t.Parallel()

	for _, start := range []string{"", "start: true, "} {
		c, engine := waitForEachOther(t, start)

		for _, r := range upContext(t, c) {
			if len(r.Failed) > 0 {
				t.Errorf("%s failed %v", r.Workspace.Name, r.Failed)
			}
		}

		at := func(name string) int { return slices.Index(engine.started, name) }
		if len(engine.started) != 4 || at("orders") < at("settings") || at("storefront") < at("payment") {
			t.Errorf("started %v, want settings before orders, and payment before storefront", engine.started)
		}
	}
}

// storefront of the context waits for payment of shop-b, which is not in it and waits for customer, which is.
func TestAContextStartsThroughAWorkspaceOutsideIt(t *testing.T) {
	t.Parallel()

	c, engine, _ := checkoutCore(t, nil, map[string]string{
		"backend": "external:\n  clients: {service: customer, " +
			"from: [{workspace: {template: backend, context: same}}]}\n",
		"payment":    ", depends_on: [clients]",
		"parts":      "  pay: {service: payment, start: true, from: [{workspace: {template: backend, context: same}}]}\n",
		"storefront": ", depends_on: [pay]",
	})
	mustNewIn(t, c, contract.NewRequest{
		Name: "z-back", Template: "backend", Context: "shop-a", Services: []string{"customer"},
		Picks: map[string]string{"customer": "local"},
	})
	mustNewIn(t, c, contract.NewRequest{
		Name: "shop-b", Template: "backend", Services: []string{"payment"},
		Picks: map[string]string{"clients": "workspace:z-back"},
	})
	mustNewIn(t, c, contract.NewRequest{
		Name: "a-front", Template: "frontend", Context: "shop-a", Services: []string{"storefront"},
		Picks: map[string]string{"pay": "workspace:shop-b"},
	})

	for _, r := range upContext(t, c) {
		if len(r.Failed) > 0 {
			t.Errorf("%s failed %v", r.Workspace.Name, r.Failed)
		}
	}

	if !slices.Equal(engine.started, []string{"customer", "payment", "storefront"}) {
		t.Errorf("started %v", engine.started)
	}
}

// The check before the first start brings the checkouts up to date, that of a shared service too. A second time would
// take as long, and could start something else than what was checked.
func TestAContextReadsItsRepositoriesOnce(t *testing.T) {
	t.Parallel()

	c, engine, repos := checkoutCore(t, nil, map[string]string{
		"storefront": ", depends_on: [settings]", "settings": ", shared: true",
	})
	if _, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	var once sync.Once

	res, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{Progress: func(ev contract.Event) {
		if ev.Unit != "shop-a-backend/booking" {
			return
		}

		once.Do(func() {
			if err := os.Rename(filepath.Join(repos, "frontend"), filepath.Join(repos, "gone")); err != nil {
				t.Error(err)
			}
		})
	}})
	if err != nil || len(res) != 2 || len(res[1].Failed) > 0 {
		t.Errorf("up of the context: %+v, %v", res, err)
	}

	if !slices.Equal(engine.started, []string{"booking", "payment", "settings", "storefront"}) {
		t.Errorf("started %v", engine.started)
	}
}

// Somebody can remove a workspace and make it again while the first one starts. It then has no checkout yet, so its
// services must not start as if the check had made one: they would run in the directory of the caller.
func TestAWorkspaceThatIsMadeAgainSinceTheCheckGetsItsCheckout(t *testing.T) {
	t.Parallel()

	c, _ := newCheckout(t, nil)

	var once sync.Once

	res, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{Progress: func(ev contract.Event) {
		if ev.Unit != "shop-a-backend/booking" {
			return
		}

		once.Do(func() {
			if _, err := c.Remove(t.Context(), "shop-a-frontend", true); err != nil {
				t.Error(err)
			}

			mustNewIn(t, c, contract.NewRequest{
				Name: "shop-a-frontend", Template: "frontend", Context: "shop-a", Services: []string{"storefront"},
			})
		})
	}})
	if err != nil {
		t.Fatal(err)
	}

	if ws := res[1].Workspace; len(res[1].Failed) > 0 || ws.Sources[0].Path == "" {
		t.Errorf("failed %v, sources %+v", res[1].Failed, ws.Sources)
	}
}

// A service that waits for one that failed does not start, and does not have it tried again.
func TestAFailureInOneWorkspaceHoldsUpWhatWaitsForIt(t *testing.T) {
	t.Parallel()

	for _, start := range []string{"", "start: true, "} {
		c, engine := newCheckout(t, map[string]string{"api": start, "storefront": ", depends_on: [api]"})
		engine.broken["booking"] = true

		res := upContext(t, c)
		if !slices.Equal(res[0].Failed, []string{"booking"}) || !slices.Equal(res[1].Failed, []string{"storefront"}) {
			t.Errorf("failed %v and %v", res[0].Failed, res[1].Failed)
		}

		if tries := engine.tries["booking"]; tries != 1 {
			t.Errorf("booking was tried %d times", tries)
		}
	}
}

// A backend that does not start must not send the frontend to staging without a word, and a part of the frontend that
// starts it does not try it again. The next start tries only what does not run.
func TestAFailureInOneWorkspaceLeavesTheOthersOnTheirOwn(t *testing.T) {
	t.Parallel()

	c, engine := newCheckout(t, map[string]string{"api": "start: true, "})
	engine.broken["booking"] = true

	res := upContext(t, c)
	if !slices.Equal(res[0].Failed, []string{"booking"}) || len(res[1].Failed) > 0 {
		t.Errorf("failed %v and %v", res[0].Failed, res[1].Failed)
	}

	if tries := engine.tries["booking"]; tries != 1 {
		t.Errorf("booking was tried %d times", tries)
	}

	if got, want := engine.env["storefront"]["API_URL"], address(t, c, "shop-a-backend", "booking"); got != want {
		t.Errorf("storefront reads %s, want %s", got, want)
	}

	engine.broken["booking"] = false
	engine.started = nil

	upContext(t, c)

	if !slices.Equal(engine.started, []string{"booking"}) {
		t.Errorf("started %v", engine.started)
	}

	if s := service(t, c, "shop-a-frontend", "storefront"); len(s.Changes) > 0 {
		t.Errorf("storefront needs a restart for %+v", s.Changes)
	}
}

func TestARefusalOfOneWorkspaceComesBeforeTheFirstStart(t *testing.T) {
	t.Parallel()

	const missing = `, requires: [{bin: no-such-program}]`

	c, engine := newCheckout(t, map[string]string{"payment": missing, "storefront": missing})

	_, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{})
	if err == nil || !strings.Contains(err.Error(), "shop-a-backend: ") ||
		!strings.Contains(err.Error(), "shop-a-frontend: ") || !strings.Contains(err.Error(), "no-such-program") {
		t.Errorf("up of the context: %v", err)
	}

	if len(engine.started) > 0 {
		t.Errorf("started %v", engine.started)
	}
}

// A shared service runs from a checkout of its own. What it needs is checked there, and before the first start too.
func TestASharedServiceIsCheckedWhereItRuns(t *testing.T) {
	t.Parallel()

	c, engine, repos := checkoutCore(t, nil, map[string]string{
		"storefront": ", depends_on: [settings]",
		"settings":   `, shared: true, requires: [{check: "test -f lists.json"}]`,
	})
	if _, err := c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	_, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{})
	if err == nil || !strings.Contains(err.Error(), "settings: check failed: test -f lists.json") {
		t.Errorf("up of the context: %v", err)
	}

	if len(engine.started) > 0 {
		t.Errorf("started %v", engine.started)
	}

	repo := filepath.Join(repos, "frontend")
	write(t, filepath.Join(repo, "lists.json"), "{}")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "--message", "lists")
	git(t, repo, "push", "--quiet", "origin", "develop")

	upContext(t, c)

	if len(engine.started) != 4 {
		t.Errorf("started %v", engine.started)
	}
}

// With a question about the first workspace only, the yes to it would also approve the domains of the others, which
// nobody saw. Two workspaces of one template ask for it once.
func TestAContextAsksOnceForAllItsWorkspaces(t *testing.T) {
	t.Parallel()

	c, engine := newCheckout(t, nil)
	mustNewIn(t, c, contract.NewRequest{
		Name: "shop-b", Template: "backend", Context: "shop-a", Services: []string{"orders"},
	})

	for name, domain := range map[string]string{"backend": "api.shop.test", "frontend": "web.shop.test"} {
		file := filepath.Join(templateDir(t, c), name, "localspace.yaml")

		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		write(t, file, "domains: ["+domain+"]\n"+string(src))
	}

	_, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{})
	if d, ok := errors.AsType[*contract.DomainsError](err); !ok || d.Template != "backend and frontend" ||
		!slices.Equal(d.Domains, []string{"api.shop.test", "web.shop.test"}) {
		t.Errorf("up of the context: %v, want one question about both templates", err)
	}

	if len(engine.started) > 0 {
		t.Errorf("started %v", engine.started)
	}
}

// Each of the two workspaces fits on the machine, and both together do not: 2GiB for the backend, 1GiB for the frontend.
// The question comes once, and never after the first start, which leaves less free.
func TestAContextAsksForTheMemoryOfAllItsWorkspaces(t *testing.T) {
	t.Parallel()

	c, engine := newCheckout(t, nil)
	upContext(t, c)

	ws, err := c.Get(t.Context(), "shop-a-backend")
	if err != nil {
		t.Fatal(err)
	}

	home := filepath.Join(ws.Sources[0].Path, "..", "..", "..")
	startedLongAgo(t, c, home, "shop-a-backend", "booking")
	startedLongAgo(t, c, home, "shop-a-backend", "payment")
	startedLongAgo(t, c, home, "shop-a-frontend", "storefront")

	if err = c.RecordUsage(t.Context()); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"shop-b", "shop-c"} {
		if _, err = c.NewFromProfile(t.Context(), "checkout", contract.NewRequest{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	c.SetFree(5 << 29)

	engine.started = nil

	_, err = c.UpContext(t.Context(), "shop-b", contract.UpRequest{})
	if want := "context shop-b uses 3GiB of memory on average and 2.5GiB is free"; err == nil || err.Error() != want {
		t.Errorf("up of the context: %v, want %q", err, want)
	}

	if len(engine.started) > 0 {
		t.Errorf("started %v", engine.started)
	}

	if _, err = c.UpContext(t.Context(), "shop-b", contract.UpRequest{Anyway: true}); err != nil {
		t.Errorf("up of the context after a yes: %v", err)
	}

	c.SetFree(3 << 30)

	if _, err = c.Down(t.Context(), "shop-a-backend", nil, true); err != nil {
		t.Fatal(err)
	}

	upContext(t, c)

	if _, err = c.UpContext(t.Context(), "shop-c", contract.UpRequest{
		Progress: func(contract.Event) { c.SetFree(0) },
	}); err != nil {
		t.Errorf("up of the context with enough memory: %v", err)
	}
}

// What starts takes the memory that was free. A second question about what the first workspace brings of the other one
// would refuse it in the middle of the start.
func TestWhatAWorkspaceBringsOfAnotherAsksNoMore(t *testing.T) {
	t.Parallel()

	c, _ := waitForEachOther(t, "")
	upContext(t, c)

	ws, err := c.Get(t.Context(), "shop-a-backend")
	if err != nil {
		t.Fatal(err)
	}

	home := filepath.Join(ws.Sources[0].Path, "..", "..", "..")
	startedLongAgo(t, c, home, "shop-a-backend", "payment")
	startedLongAgo(t, c, home, "shop-a-frontend", "settings")

	if err = c.RecordUsage(t.Context()); err != nil {
		t.Fatal(err)
	}

	c.SetFree(2 << 30)

	res, err := c.UpContext(t.Context(), "shop-b", contract.UpRequest{
		Progress: func(contract.Event) { c.SetFree(0) },
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, r := range res {
		if len(r.Failed) > 0 {
			t.Errorf("%s failed %v", r.Workspace.Name, r.Failed)
		}
	}
}

// A service that runs has what it needs. It must not hold up the rest of the context when the program is gone now, but a
// check by itself tells it.
func TestAContextThatRunsInPartStartsTheRest(t *testing.T) {
	t.Parallel()

	program := filepath.Join(t.TempDir(), "installed")
	write(t, program, "")

	c, engine := newCheckout(t, map[string]string{
		"booking": fmt.Sprintf(`, requires: [{check: "test -f %s"}]`, program),
	})
	upContext(t, c)

	if _, err := c.Down(t.Context(), "shop-a-frontend", nil, false); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}

	engine.started = nil

	upContext(t, c)

	if !slices.Equal(engine.started, []string{"storefront"}) {
		t.Errorf("started %v", engine.started)
	}

	if _, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{Check: true}); err == nil {
		t.Error("the check does not tell that booking misses its program")
	}
}

// A shared instance is not of the workspace that starts it, so its events do not name one. Those of a workspace that
// another one brings forward name it.
func TestTheEventsOfAContextNameTheWorkspace(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t,
		map[string]string{"orders": "checkout", "storefront": "checkout", "settings": "checkout"},
		map[string]string{
			"backend": "external:\n  lists: {service: settings, from: [{workspace: {template: frontend, context: same}}]}\n",
			"orders":  ", depends_on: [lists, payment]",
			"payment": ", shared: true",
		})
	mustNewIn(t, c, contract.NewRequest{
		Name: "a-back", Template: "backend", Context: "shop-a", Services: []string{"orders", "payment"},
	})
	mustNewIn(t, c, contract.NewRequest{
		Name: "z-front", Template: "frontend", Context: "shop-a", Services: []string{"settings"},
	})

	units := map[string]bool{}

	if _, err := c.UpContext(t.Context(), "shop-a", contract.UpRequest{
		Progress: func(ev contract.Event) { units[ev.Unit] = true },
	}); err != nil {
		t.Fatal(err)
	}

	for unit, want := range map[string]bool{
		"a-back/orders": true, "z-front/settings": true, "payment": true, "a-back/payment": false,
	} {
		if units[unit] != want {
			t.Errorf("events of %s: %t, want %t", unit, units[unit], want)
		}
	}
}

// Two workspaces that read each other both refuse lo down, so no order of it stops them. A reader outside the context
// still refuses, before anything stops.
func TestAContextStopsTogether(t *testing.T) {
	t.Parallel()

	c, engine := newCheckout(t, readsStorefront(""))
	upContext(t, c)

	for _, name := range []string{"shop-a-backend", "shop-a-frontend"} {
		if _, err := c.Down(t.Context(), name, nil, false); !contract.IsForceable(err) {
			t.Fatalf("down %s: %v, want the refusal that it is in use", name, err)
		}
	}

	mustNewIn(t, c, contract.NewRequest{
		Name: "shop-b", Template: "frontend", Services: []string{"storefront"},
		Picks: map[string]string{"api": "workspace:shop-a-backend"},
	})

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-b"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.DownContext(t.Context(), "shop-a", false); !contract.IsForceable(err) ||
		!strings.Contains(err.Error(), "shop-b/storefront") || strings.Contains(err.Error(), "shop-a-frontend/") {
		t.Fatalf("down of the context: %v, want a refusal that names shop-b only", err)
	}

	if len(engine.stopped) > 0 {
		t.Errorf("the refusal stopped %v", engine.stopped)
	}

	stopped, err := c.DownContext(t.Context(), "shop-a", true)
	if err != nil || namesOf(stopped) != "shop-a-backend shop-a-frontend" {
		t.Fatalf("stopped %q: %v", namesOf(stopped), err)
	}

	for _, ws := range stopped {
		if ws.Status != contract.StatusDown {
			t.Errorf("%s is %s", ws.Name, ws.Status)
		}

		if status := ws.External[0].Status; status == contract.UnitRunning {
			t.Errorf("%s shows that the other one is %s", ws.Name, status)
		}
	}

	if s := service(t, c, "shop-b", "storefront"); s.Status != contract.UnitRunning {
		t.Errorf("storefront of shop-b is %s", s.Status)
	}
}

// A workspace that does not stop leaves the others to stop, and the error names it.
func TestAContextStopsWhatItCan(t *testing.T) {
	t.Parallel()

	c, engine := newCheckout(t, nil)
	upContext(t, c)

	engine.broken["booking"] = true

	_, err := c.DownContext(t.Context(), "shop-a", true)
	if err == nil || !strings.Contains(err.Error(), "shop-a-backend: ") ||
		!slices.Contains(engine.stopped, "storefront") {
		t.Errorf("stopped %v: %v", engine.stopped, err)
	}
}

// Most workspaces have no context, so an empty one must not stand for all of them.
func TestAnEmptyContextNamesNoWorkspace(t *testing.T) {
	t.Parallel()

	c, _, _ := checkoutCore(t, nil, nil)
	mustNewIn(t, c, contract.NewRequest{Name: "shop-b", Template: "frontend", Services: []string{"settings"}})

	if _, err := c.UpContext(t.Context(), "", contract.UpRequest{}); err == nil {
		t.Error("up took an empty context")
	}

	if _, err := c.DownContext(t.Context(), "", true); err == nil {
		t.Error("down took an empty context")
	}
}

// inOneContext makes and starts a-frontend, which reads z-backend: their names sort against the order of their start.
// The env of payment and of settings says old.
func inOneContext(t *testing.T) (*core.Core, *noteEngine) {
	t.Helper()

	c, engine, _ := checkoutCore(t, nil, map[string]string{
		"payment": ", env: {MODE: old}", "settings": ", env: {MODE: old}",
	})

	for name, template := range map[string]string{"a-frontend": "frontend", "z-backend": "backend"} {
		r := contract.NewRequest{Name: name, Template: template, Context: "shop-a"}
		if template == "backend" {
			r.Picks = map[string]string{"booking": "local"}
		}

		if _, err := c.New(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}

	upContext(t, c)

	return c, engine
}

// restartContext restarts context shop-a and returns the results with the units it started, in order.
func restartContext(t *testing.T, c *core.Core, changed bool) ([]contract.UpResult, []string) {
	t.Helper()

	var started []string

	res, err := c.RestartContext(t.Context(), "shop-a", changed, func(ev contract.Event) {
		if ev.Type == contract.EventUnitStarting && !slices.Contains(started, ev.Unit) {
			started = append(started, ev.Unit)
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	return res, started
}

func TestRestartOfAContextRestartsOnlyWhatChanged(t *testing.T) {
	t.Parallel()

	c, _ := inOneContext(t)

	if _, started := restartContext(t, c, true); len(started) > 0 {
		t.Errorf("with no change it started %v", started)
	}

	editTemplate(t, c, "backend", "MODE: old", "MODE: new")

	res, started := restartContext(t, c, true)
	if want := []string{"z-backend/payment"}; !slices.Equal(started, want) {
		t.Errorf("a change in the backend started %v, want %v", started, want)
	}

	if len(res) != 2 || res[0].Workspace.Name != "z-backend" || len(res[1].Restarted) > 0 {
		t.Errorf("told %+v", res)
	}

	if _, err := c.Down(t.Context(), "z-backend", []string{"payment"}, false); err != nil {
		t.Fatal(err)
	}

	editTemplate(t, c, "backend", "MODE: new", "MODE: newer")
	editTemplate(t, c, "frontend", "MODE: old", "MODE: new")

	if _, started = restartContext(t, c, true); !slices.Equal(started, []string{"a-frontend/settings"}) {
		t.Errorf("started %v, want settings only: the user stopped payment", started)
	}
}

func TestRestartOfAContextGoesInTheOrderOfItsStart(t *testing.T) {
	t.Parallel()

	c, _ := inOneContext(t)

	res, started := restartContext(t, c, false)
	want := []string{
		"z-backend/booking", "z-backend/orders", "z-backend/payment", "a-frontend/settings", "a-frontend/storefront",
	}

	if !slices.Equal(started, want) {
		t.Errorf("started %v, want %v", started, want)
	}

	for _, r := range res {
		if r.Workspace.Status != "up" || r.Failure() != nil {
			t.Errorf("%s is %s: %v", r.Workspace.Name, r.Workspace.Status, r.Failure())
		}
	}

	if _, err := c.RestartContext(t.Context(), "shop-b", true, nil); err == nil ||
		!strings.Contains(err.Error(), `no workspace in context "shop-b"`) {
		t.Errorf("restart of a context without workspaces: %v", err)
	}
}

// Of two that read each other, the first one restarts while the other one still runs, and again after both stopped.
func TestRestartOfAContextWhoseWorkspacesNeedEachOther(t *testing.T) {
	t.Parallel()

	c, _ := newCheckout(t, readsStorefront(""))

	for _, state := range []string{"stopped", "running"} {
		res, started := restartContext(t, c, false)
		if len(started) != 3 {
			t.Errorf("%s before: started %v, want all three", state, started)
		}

		for _, r := range res {
			if r.Failure() != nil {
				t.Errorf("%s before: %s: %v", state, r.Workspace.Name, r.Failure())
			}
		}
	}
}
