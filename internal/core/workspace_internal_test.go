package core

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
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

// The name shared stays reserved for the proxy host of shared instances. A name that starts with shared- is a name
// like any other: whether it is free is up to what exists, which checkFree looks at.
func TestOnlyTheNameSharedIsReserved(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"shared", "Shared"} {
		var e *contract.Error
		if _, err := checkName(name); !errors.As(err, &e) || e.Code != contract.Invalid {
			t.Errorf("%s: %v, want it refused", name, err)
		}
	}

	for _, name := range []string{"shared-3fa2b1c0", "shared-cart", "sharedcart", "shop-shared"} {
		if _, err := checkName(name); err != nil {
			t.Errorf("%s: %v, want it taken", name, err)
		}
	}
}

// A new workspace takes no name that something still in place has, whatever that is: another workspace, a shared
// instance whose slug or group of units has that name, or the logs or the worktrees directory that an earlier
// workspace of the name left on disk. The two would share them, and the removal of one would delete the other's.
func TestANewWorkspaceTakesNoNameThatIsInUse(t *testing.T) {
	t.Parallel()

	c := lockCore(t)
	insertWorkspace(t, c, "1f2e3d4c", "shop-a")

	if err := c.store.Q().InsertSharedInstance(t.Context(), db.InsertSharedInstanceParams{
		ID: sharedPrefix + "3fa2b1c0", Template: "shop", Service: "db", Ref: "main", Status: contract.StatusDown,
	}); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{filepath.Join(c.logsRoot(), "old-a"), c.worktreesRoot("shop", "old-b")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	for name, want := range map[string]string{
		"shop-a":          "workspace shop-a exists",
		"shared-3fa2b1c0": "shared instance db@main has the name shared-3fa2b1c0",
		"shared-db-main":  "shared instance db@main has the name shared-db-main",
		"old-a":           filepath.Join(c.logsRoot(), "old-a"),
		"old-b":           c.worktreesRoot("shop", "old-b"),
	} {
		var e *contract.Error

		err := c.checkFree(t.Context(), c.store.Q(), name, name, "shop")
		if !errors.As(err, &e) || e.Code != contract.Conflict || !strings.Contains(e.Message, want) {
			t.Errorf("%s: %v, want a conflict that names %s", name, err, want)
		}
	}

	for _, name := range []string{"shop-b", "shared-cart"} {
		if err := c.checkFree(t.Context(), c.store.Q(), name, name, "shop"); err != nil {
			t.Errorf("%s: %v, want it free", name, err)
		}
	}
}

// The other way round: a shared instance is not made while a workspace has the name the instance would have.
func TestASharedInstanceTakesNoNameAWorkspaceHas(t *testing.T) {
	t.Parallel()

	c := lockCore(t)
	insertWorkspace(t, c, "1f2e3d4c", "shared-db-main")
	insertWorkspace(t, c, "5e6f7a8b", "shared-3fa2b1c0")

	for _, inst := range []db.SharedInstance{
		{ID: sharedPrefix + "9a8b7c6d", Template: "shop", Service: "db", Ref: "main"},
		{ID: sharedPrefix + "3fa2b1c0", Template: "shop", Service: "cache", Ref: "main"},
	} {
		var e *contract.Error

		err := c.checkSharedFree(t.Context(), c.store.Q(), inst)
		if !errors.As(err, &e) || e.Code != contract.Conflict || !strings.Contains(e.Message, "workspace shared-") {
			t.Errorf("%s@%s (%s): %v, want a conflict that names the workspace", inst.Service, inst.Ref, inst.ID, err)
		}
	}

	if err := c.checkSharedFree(t.Context(), c.store.Q(), db.SharedInstance{
		ID: sharedPrefix + "0a0b0c0d", Template: "shop", Service: "api", Ref: "main",
	}); err != nil {
		t.Errorf("api@main: %v, want it free", err)
	}
}
