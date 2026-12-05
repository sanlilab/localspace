package core_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
)

// A start that a service cannot make on this machine is refused before anything starts, with every problem of every
// service listed with its hint.
func TestUpRefusesWhatTheMachineLacksAndStartsNothing(t *testing.T) {
	t.Parallel()

	engine := &crashEngine{up: map[string]bool{}, starts: map[string]int{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  api:
    repo: booking-service
    run: process
    command: "true"
    requires:
      - {bin: nosuchbin-one, version: ">=3.11", hint: "brew install one"}
      - {bin: nosuchbin-two}
  web: {repo: booking-service, run: process, command: "true", requires: [{check: "exit 1"}]}
  worker: {repo: booking-service, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "booking-service")))

	if _, err := c.New(t.Context(), contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	_, err := c.Up(t.Context(), contract.UpRequest{Name: "shop-a"})
	if err == nil {
		t.Fatal("up started although the machine lacks what the services need")
	}

	for _, want := range []string{
		"api: nosuchbin-one is not installed; brew install one",
		"api: nosuchbin-two is not installed; install nosuchbin-two",
		"web: check failed: exit 1",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}

	for _, name := range []string{"api", "web", "worker"} {
		if engine.startsOf(name) != 0 {
			t.Errorf("%s started although up was refused", name)
		}
	}
}
