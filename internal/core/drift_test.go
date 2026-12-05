package core_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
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
