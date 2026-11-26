package core

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/env"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// loaded is a workspace's state together with its template, what every operation on a running workspace reads.
type loaded struct {
	row       db.Workspace
	t         template.Template
	units     map[string]db.Unit
	resources map[string]db.Resource
	sources   []db.Source
	overrides map[string]map[string]string
}

// modeOf is how a workspace's template file is read.
func modeOf(row db.Workspace) template.Mode {
	if row.Mode == contract.ModeWorktree {
		return template.WorktreeMode
	}

	return template.TemplateMode
}

// load reads a workspace and its template, refusing a template that no longer validates.
func (c *Core) load(ctx context.Context, row db.Workspace) (*loaded, error) {
	t, err := loadTemplate(row.TemplateDir, row.TemplateFile, modeOf(row))
	if err != nil {
		return nil, err
	}

	l := &loaded{
		row: row, t: t, units: map[string]db.Unit{}, resources: map[string]db.Resource{},
		overrides: map[string]map[string]string{},
	}

	if err = c.refresh(ctx, l); err != nil {
		return nil, err
	}

	return l, nil
}

// refresh re-reads l's rows from state.
func (c *Core) refresh(ctx context.Context, l *loaded) error {
	q := c.store.Q()

	units, err := q.ListUnits(ctx, l.row.ID)
	if err != nil {
		return fmt.Errorf("read units: %w", err)
	}

	clear(l.units)

	for _, u := range units {
		l.units[u.Name] = u
	}

	resources, err := q.ListResources(ctx, l.row.ID)
	if err != nil {
		return fmt.Errorf("read resources: %w", err)
	}

	clear(l.resources)

	for _, r := range resources {
		l.resources[r.Name] = r
	}

	if l.sources, err = q.ListSources(ctx, l.row.ID); err != nil {
		return fmt.Errorf("read sources: %w", err)
	}

	overrides, err := q.ListEnvOverrides(ctx, l.row.ID)
	if err != nil {
		return fmt.Errorf("read env overrides: %w", err)
	}

	clear(l.overrides)

	for _, o := range overrides {
		if l.overrides[o.Service] == nil {
			l.overrides[o.Service] = map[string]string{}
		}

		l.overrides[o.Service][o.Key] = o.Value
	}

	return nil
}

// spec describes resource name of l for its provider.
func (l *loaded) spec(name string) contract.ResourceSpec {
	r := l.t.Resources[name]

	seed := ""
	if r.Seed != "" {
		seed = template.Path(l.row.TemplateDir, r.Seed)
	}

	return contract.ResourceSpec{
		Owner: l.row.ID, Name: name, Kind: r.Kind, Version: r.Version, Seed: seed, ReadonlyRole: r.ReadonlyRole,
		Isolation: contract.Isolation(l.resources[name].Isolation), Template: l.row.Template,
	}
}

func details(r db.Resource) map[string]string {
	d := map[string]string{}
	_ = json.Unmarshal([]byte(r.Details), &d)

	return d
}

// targets are every service and resource of l as references see them.
func (c *Core) targets(ctx context.Context, l *loaded) (map[string]env.Target, error) {
	out := map[string]env.Target{}

	for name, s := range l.t.Services {
		u := l.units[name]
		out[name] = env.Target{
			Kind: env.KindService, Run: s.RunKind(), Alias: name, Port: s.Port, HostPort: int(u.HostPort.Int64),
			Loopback: u.Loopback.String,
		}
	}

	for _, name := range slices.Sorted(maps.Keys(l.t.Resources)) {
		provider, err := c.resource(l.t.Resources[name].Kind)
		if err != nil {
			return nil, err
		}

		spec, d := l.spec(name), details(l.resources[name])
		u := l.units[name]
		t := env.Target{
			Kind: env.KindResource, Run: contract.RunContainer, Alias: name, Port: provider.DefaultPort(),
			HostPort: int(u.HostPort.Int64), Loopback: u.Loopback.String,
			Refs: func(a contract.Address) map[string]string { return provider.References(spec, d, a) },
		}

		if spec.Isolation == contract.Database {
			if t.Server, err = c.serverTarget(ctx, l.resources[name], provider); err != nil {
				return nil, err
			}
		}

		out[name] = t
	}

	return out, nil
}

// buildEnv resolves the env of service svc of l, with flags from this run's --env.
func (c *Core) buildEnv(
	ctx context.Context,
	l *loaded,
	svc string,
	flags map[string]string,
) ([]contract.EnvVar, error) {
	targets, err := c.targets(ctx, l)
	if err != nil {
		return nil, err
	}

	consumer := l.t.Services[svc].RunKind()

	hostAlias := ""
	if consumer == contract.RunContainer {
		engine, engErr := c.engine(l.units[svc].Engine)
		if engErr != nil {
			return nil, engErr
		}

		hostAlias = engine.HostAlias()
	}

	return env.Build(env.Input{
		Template: l.t, Service: svc, Consumer: consumer, HostAlias: hostAlias,
		Workspace: env.Workspace{Name: l.row.Name, Slug: l.row.Slug}, Targets: targets,
		Secret:    func(path string) (string, error) { return c.resolveSecret(ctx, path) },
		Overrides: l.overrides[svc], Flags: flags,
		PublicURL: func(name string) string { return c.publicURL(l, name) }, PublicPort: c.publicPort(l.t),
	})
}

// publicURL is the address the browser uses for service name of l: its host on the proxy.
func (c *Core) publicURL(l *loaded, name string) string {
	p, err := c.proxy()
	if err != nil {
		return ""
	}

	return p.URL(host(name, l.row.Slug), l.t.HTTPS)
}

// resolveSecret reads a secret from the store the machine settings name.
func (c *Core) resolveSecret(ctx context.Context, path string) (string, error) {
	store, err := c.secrets()
	if err != nil {
		return "", err
	}

	return store.Resolve(ctx, path)
}

// secrets returns the secret store the machine settings name.
func (c *Core) secrets() (contract.Secret, error) {
	name := c.settings.Secrets
	if name == "" {
		name = defaultSecrets
	}

	s, err := do.InvokeNamed[contract.Secret](c.i, "secret."+name)
	if err != nil {
		return nil, contract.Errorf(contract.Invalid, "no secret store %s; installed: %s", name,
			strings.Join(c.installed("secret."), ", "))
	}

	return s, nil
}

// Env implements [contract.Core].
func (c *Core) Env(ctx context.Context, name, svc string, reveal bool) ([]contract.EnvVar, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return nil, err
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return nil, err
	}

	if _, ok := l.t.Services[svc]; !ok {
		return nil, contract.Errorf(contract.NotFound, "workspace %s has no service %s", name, svc)
	}

	vars, err := c.buildEnv(ctx, l, svc, nil)
	if err != nil {
		return nil, err
	}

	return env.Mask(vars, reveal), nil
}

// SetSecret implements [contract.Core].
func (c *Core) SetSecret(ctx context.Context, path, value string) error {
	if value == "" {
		return contract.Errorf(contract.Invalid, "secret %s: the value on stdin is empty", path)
	}

	store, err := c.secrets()
	if err != nil {
		return err
	}

	return store.Set(ctx, path, value)
}

// Secrets implements [contract.Core].
func (c *Core) Secrets(ctx context.Context) ([]string, error) {
	store, err := c.secrets()
	if err != nil {
		return nil, err
	}

	return store.List(ctx)
}
