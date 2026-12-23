package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// A running service that started with other values than its template gives it now lists each field, a secret only as
// changed; a service that is as it started lists nothing, and a restart settles the changes.
func TestADriftedServiceListsItsChangesAndASecretStaysMasked(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	booking, payment := newRepo(t, root, "booking-service"), newRepo(t, root, "payment-service")
	secrets := fakeSecrets{"app/token": "first-value"}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", &watchedEngine{onStop: func() {}})
	do.ProvideNamedValue[contract.Secret](i, "secret.file", secrets)

	template := func(command, mode string) string {
		return fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s, payment-service: %s}
services:
  booking:
    repo: booking-service
    run: process
    command: %q
    env: {MODE: %s, TOKEN: "${secret:app/token}"}
  payment: {repo: payment-service, run: process, command: "true"}
`, booking, payment, command, mode)
	}

	c, _ := newCoreAt(t, i, "shopping", template("true", "dev"))

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if got := service(t, c, "shop-a", "booking").Changes; len(got) > 0 {
		t.Fatalf("changes of a service as it started = %+v", got)
	}

	templates, err := c.Templates(t.Context())
	if err != nil || len(templates) != 1 {
		t.Fatalf("templates = %v, %v", templates, err)
	}

	if err = os.WriteFile(filepath.Join(templates[0].Dir, "localspace.yaml"),
		[]byte(template("true && true", "prod")), 0o600); err != nil {
		t.Fatal(err)
	}

	secrets["app/token"] = "second-value"

	want := map[string][2]string{
		"command":   {"true", "true && true"},
		"env.MODE":  {"dev", "prod"},
		"env.TOKEN": {contract.Masked, contract.Masked},
	}

	got := map[string][2]string{}
	for _, ch := range service(t, c, "shop-a", "booking").Changes {
		got[ch.Field] = [2]string{ch.Was, ch.Now}
	}

	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("changes = %v, want %v", got, want)
	}

	if len(service(t, c, "shop-a", "payment").Changes) > 0 {
		t.Errorf("an unchanged service lists changes: %+v", service(t, c, "shop-a", "payment").Changes)
	}

	if _, err = c.Restart(t.Context(), contract.UpRequest{Name: "shop-a", Services: []string{"booking"}}); err != nil {
		t.Fatal(err)
	}

	if after := service(t, c, "shop-a", "booking").Changes; len(after) > 0 {
		t.Errorf("changes after the restart = %+v", after)
	}

	for _, ch := range got {
		if strings.Contains(ch[0]+ch[1], "-value") {
			t.Errorf("a secret value shows in %v", ch)
		}
	}
}

// editTemplate replaces pairs of old and new text in the file of template name.
func editTemplate(t *testing.T, c *core.Core, name string, pairs ...string) {
	t.Helper()

	templates, err := c.Templates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	i := slices.IndexFunc(templates, func(tm contract.TemplateSummary) bool { return tm.Name == name })
	file := filepath.Join(templates[i].Dir, "localspace.yaml")

	was, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(file, []byte(strings.NewReplacer(pairs...).Replace(string(was))), 0o600); err != nil {
		t.Fatal(err)
	}
}

// restartChanged runs RestartChanged on workspace name and returns its result with the services it started, in order.
func restartChanged(t *testing.T, c *core.Core, name string) (contract.UpResult, []string) {
	t.Helper()

	started := []string{}

	res, err := c.RestartChanged(t.Context(), name, func(ev contract.Event) {
		if ev.Type == contract.EventUnitStarting && !slices.Contains(started, ev.Unit) {
			started = append(started, ev.Unit)
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	return res, started
}

func TestRestartChangedLeavesTheStoppedAndTheUnchanged(t *testing.T) {
	t.Parallel()

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", &fleetEngine{running: map[string]bool{}})

	c, _ := newCoreAt(t, i, "shopping", `
defaults: {ref: develop}
repos: {shop: `+newRepo(t, t.TempDir(), "shop")+`}
services:
  booking: {repo: shop, run: process, command: "true", ready: "true", depends_on: [customer, payment], env: {MODE: old}}
  customer: {repo: shop, run: process, command: "true", ready: "true", env: {MODE: old}}
  payment: {repo: shop, run: process, command: "true", ready: "true", env: {MODE: old}}
  storefront: {repo: shop, run: process, command: "true", ready: "true"}
`)

	mustNew(t, c, "shop-a", "shopping", nil)

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Down(t.Context(), "shop-a", []string{"customer"}, false); err != nil {
		t.Fatal(err)
	}

	if res, started := restartChanged(t, c, "shop-a"); len(started)+len(res.Restarted) > 0 {
		t.Errorf("with no change it started %v and told %v, want none", started, res.Restarted)
	}

	editTemplate(t, c, "shopping", "MODE: old", "MODE: new")

	res, started := restartChanged(t, c, "shop-a")
	if want := []string{"payment", "booking"}; !slices.Equal(started, want) || res.Failure() != nil {
		t.Errorf("started %v, %v, want %v: the changed ones, a dependency first", started, res.Failure(), want)
	}

	if want := []string{"booking", "payment"}; !slices.Equal(res.Restarted, want) {
		t.Errorf("told %v, want %v", res.Restarted, want)
	}

	if s := service(t, c, "shop-a", "customer"); s.Status == contract.UnitRunning {
		t.Error("it started customer, which the user stopped")
	}

	if changes := service(t, c, "shop-a", "booking").Changes; len(changes) > 0 {
		t.Errorf("booking still has changes: %+v", changes)
	}
}

// A backend that stops takes the source of the part that web reads, which is a change of web. A restart could not
// give web a value, so it would only take web down.
func TestRestartChangedKeepsAServiceThatCannotStartAgain(t *testing.T) {
	t.Parallel()

	c := linkedCore(t, "    from: [{workspace: {template: backend, ref: develop}}]\n    service: api")
	editTemplate(t, c, "frontend", "  web:\n",
		"  admin: {repo: frontend, run: process, command: \"true\", env: {MODE: old}}\n  web:\n")
	mustNew(t, c, "shop-back", "backend", nil)
	mustNew(t, c, "shop-front", "frontend", nil)

	for _, name := range []string{"shop-back", "shop-front"} {
		if _, err := c.Up(t.Context(), contract.UpRequest{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := c.Down(t.Context(), "shop-back", nil, true); err != nil {
		t.Fatal(err)
	}

	editTemplate(t, c, "frontend", "MODE: old", "MODE: new")

	if len(service(t, c, "shop-front", "web").Changes) == 0 {
		t.Fatal("web has no changes, so this tests nothing")
	}

	res, started := restartChanged(t, c, "shop-front")
	if !slices.Equal(started, []string{"admin"}) || !slices.Equal(res.Restarted, []string{"admin"}) {
		t.Errorf("started %v and told %v, want admin", started, res.Restarted)
	}

	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "web keeps running with its earlier values") ||
		!strings.Contains(res.Warnings[0], "workspace shop-back does not run api") {
		t.Errorf("warnings %q, want one that tells why web keeps running", res.Warnings)
	}

	if s := service(t, c, "shop-front", "web"); s.Status != contract.UnitRunning {
		t.Errorf("web is %s, want running", s.Status)
	}
}

func TestRestartChangedRefusesATemplateThatDoesNotLoad(t *testing.T) {
	t.Parallel()

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", &fleetEngine{running: map[string]bool{}})

	c, _ := newCoreAt(t, i, "shopping", `
defaults: {ref: develop}
repos: {shop: `+newRepo(t, t.TempDir(), "shop")+`}
services:
  booking: {repo: shop, run: process, command: "true", ready: "true"}
`)

	mustNew(t, c, "shop-a", "shopping", nil)

	if _, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	editTemplate(t, c, "shopping", "services:", "servces:")

	if res, err := c.RestartChanged(t.Context(), "shop-a", nil); err == nil {
		t.Errorf("it told %+v, want an error: what changed is unknown", res)
	}

	if s := service(t, c, "shop-a", "booking"); s.Status != contract.UnitRunning {
		t.Errorf("booking is %s, want running", s.Status)
	}
}
