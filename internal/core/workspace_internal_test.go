package core

import (
	"reflect"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/template"
)

// A service lists the services and remotes its env reads, with each variable and attribute, and those depends_on
// names: the resources and its own name stay out, since resourceUses and the service itself cover them.
func TestServiceRefersListsServicesAndRemotes(t *testing.T) {
	t.Parallel()

	tpl := template.Template{
		Resources: map[string]template.Resource{"cache": {}},
		External:  map[string]template.External{"stripe": {}},
		Services: map[string]template.Service{
			"api": {
				Env: map[string]string{
					"DB_HOST":  "${db.internal_host}",
					"DB_PORT":  "${db.internal_port}",
					"CACHE":    "${cache.url}",
					"SELF":     "${api.host}",
					"MAIL_URL": "${mail.url}",
					"PAY_KEY":  "${stripe.key}",
				},
				DependsOn: []string{"mail", "worker"},
			},
			"db":     {},
			"mail":   {},
			"worker": {},
		},
	}

	want := []contract.ServiceUse{
		{Service: "db", Vars: []contract.UsedVar{
			{Name: "DB_HOST", Attr: "internal_host"}, {Name: "DB_PORT", Attr: "internal_port"},
		}},
		{Service: "mail", Vars: []contract.UsedVar{{Name: "MAIL_URL", Attr: "url"}}, DependsOn: true},
		{Service: "stripe", Vars: []contract.UsedVar{{Name: "PAY_KEY", Attr: "key"}}},
		{Service: "worker", DependsOn: true},
	}

	if got := serviceRefers(tpl, "api"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
