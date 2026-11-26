package env_test

import (
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/env"
	"github.com/sanlilab/localspace/internal/core/template"
)

// One reference is a different address for each consumer: a container reaches another container by its
// alias on the workspace's network, a host process reaches it on the published port, and a dev server that only
// answered on ::1 must be dialled there.
func TestInternalURLDependsOnTheConsumer(t *testing.T) {
	t.Parallel()

	tmpl := template.Template{Services: map[string]template.Service{
		"booking": {Port: 8080, Env: map[string]string{"PAYMENT_URL": "${payment.internal_url}"}},
		"payment": {Port: 8080},
	}}

	cases := []struct {
		name     string
		consumer contract.RunKind
		loopback string
		want     string
	}{
		{"container consumer", contract.RunContainer, "127.0.0.1", "http://payment:8080"},
		{"process consumer", contract.RunProcess, "127.0.0.1", "http://127.0.0.1:20002"},
		{"process consumer, payment on ::1", contract.RunProcess, "::1", "http://[::1]:20002"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			vars, err := env.Build(env.Input{
				Template: tmpl, Service: "booking", Consumer: tc.consumer, HostAlias: "host.docker.internal",
				Targets: map[string]env.Target{
					"booking": {Kind: env.KindService, Run: tc.consumer, Alias: "booking", Port: 8080, HostPort: 20001},
					"payment": {
						Kind: env.KindService, Run: contract.RunContainer, Alias: "payment", Port: 8080,
						HostPort: 20002, Loopback: tc.loopback,
					},
				},
			})
			if err != nil {
				t.Fatal(err)
			}

			for _, v := range vars {
				if v.Name == "PAYMENT_URL" && v.Value != tc.want {
					t.Errorf("got %s, want %s", v.Value, tc.want)
				}
			}
		})
	}
}
