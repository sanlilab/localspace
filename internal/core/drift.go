package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// spec is what a service starts with, field by field: the command, setup, image, env, ports, mounts and external
// sources it gets. A unit records it when its run starts; the changes of a running service are the fields that a
// spec built from the template as it is now gives another value.
type spec map[string]string

// secretMark starts the value of an env variable that holds a secret: the spec keeps a hash of it, so a change shows
// and the secret does not.
const secretMark = "secret:"

// specOf is the spec of service name of l, which starts as unit u with env vars.
func specOf(l *loaded, name string, u contract.Unit, vars []contract.EnvVar) spec {
	s := l.base.Services[name]
	sp := spec{}
	add := func(field, value string) {
		if value != "" {
			sp[field] = value
		}
	}

	// What discovery finds in the source is not a field of the template: only what the template gives counts.
	add("run", s.Run)
	add("command", s.Command)
	add("install", installOf(s.Install))
	add("setup", s.Setup)
	add("image", u.Image)
	add("port", positive(u.Port))
	add(
		"ports",
		strings.Join(lo.Map(u.Ports, func(p contract.PortMap, _ int) string { return strconv.Itoa(p.Container) }), ","),
	)

	if u.MemoryBytes > 0 {
		add("memory", bytesSize(u.MemoryBytes))
	}

	if u.CPUs > 0 {
		add("cpus", strconv.FormatFloat(u.CPUs, 'f', -1, 64))
	}

	add("entrypoint", strings.Join(u.Entrypoint, " "))
	add("args", strings.Join(u.Args, " "))
	add("platform", u.Platform)
	add("workdir", u.WorkingDir)
	add("capAdd", strings.Join(u.CapAdd, ","))

	for _, m := range u.Mounts {
		value := m.Source
		if m.ReadOnly {
			value += " (read only)"
		}

		add("mount."+m.Target, value)
	}

	for _, v := range vars {
		value := v.Value
		if v.Secret {
			value = secretMark + hashOf(l.row.ID, name, v.Value)
		}

		add("env."+v.Name, value)
	}

	for _, part := range partsRead(l.t, []string{name}) {
		add("external."+part, l.remotes[part].source)
	}

	return sp
}

func installOf(i template.Install) string {
	if i.Skip {
		return "false"
	}

	return i.Command
}

func positive(n int) string {
	if n <= 0 {
		return ""
	}

	return strconv.Itoa(n)
}

// hashOf is a short hash of a secret value that tells apart the values of one service of one owner.
func hashOf(owner, service, value string) string {
	sum := sha256.Sum256([]byte(owner + "\x00" + service + "\x00" + value))

	return hex.EncodeToString(sum[:8])
}

// decodeSpec reads the spec a unit recorded; nil when it recorded none.
func decodeSpec(s string) spec {
	var sp spec
	if s == "" || json.Unmarshal([]byte(s), &sp) != nil {
		return nil
	}

	return sp
}

// diffSpecs lists the fields whose value differs between the spec a service started with and the one it gets now,
// by field name.
func diffSpecs(was, now spec) []contract.Change {
	var changes []contract.Change

	fields := maps.Clone(was)
	maps.Copy(fields, now)

	for _, field := range slices.Sorted(maps.Keys(fields)) {
		if was[field] != now[field] {
			changes = append(changes, contract.Change{Field: field, Was: shown(was[field]), Now: shown(now[field])})
		}
	}

	return changes
}

// shown is a spec value as a change tells it: a secret is masked.
func shown(v string) string {
	if strings.HasPrefix(v, secretMark) {
		return contract.Masked
	}

	return v
}

// describe is how service name of ru starts: its unit for its engine and its spec. flags are the --env flags of
// this run, nil when none.
func (c *Core) describe(
	ctx context.Context,
	ru *run,
	name string,
	flags map[string]string,
) (contract.Unit, spec, error) {
	l := ru.l

	vars, err := c.buildEnv(ctx, l, name, flags)
	if err != nil {
		return contract.Unit{}, nil, err
	}

	u := c.unitWith(ctx, ru, name, vars)

	return u, specOf(l, name, u, vars), nil
}

// unitWith is unitOf with the extra ports of the service published.
func (c *Core) unitWith(ctx context.Context, ru *run, name string, vars []contract.EnvVar) contract.Unit {
	u := c.unitOf(ru, name, vars)
	u.Ports = c.publishedPorts(ctx, ru.l.row.ID, name, ru.l.t.Services[name])

	return u
}

// recordSpec records the spec unit name of l started with.
func (c *Core) recordSpec(ctx context.Context, l *loaded, name string, sp spec) error {
	b, err := json.Marshal(sp)
	if err != nil {
		return err
	}

	return c.store.Q().SetUnitSpec(ctx, db.SetUnitSpecParams{Spec: string(b), Owner: l.row.ID, Name: name})
}

// changesOf lists how running unit u of l differs from what it started with: the fields whose value the template as
// it is now, the secrets and the sources of external parts give other values. A service that records no spec, as one
// that started before lo kept it, has none.
func (c *Core) changesOf(ctx context.Context, l *loaded, u db.Unit) []contract.Change {
	was := decodeSpec(u.Spec)
	if was == nil {
		return nil
	}

	if _, inTemplate := l.base.Services[u.Name]; !inTemplate {
		return nil
	}

	ru := &run{l: l, paths: map[string]string{}}

	_, sp, err := c.describe(ctx, ru, u.Name, nil)
	if err != nil {
		// A reference of its env that cannot resolve now, such as one to a service that does not run, leaves the values
		// of its env unknown: only the other fields compare.
		sp = specOf(l, u.Name, c.unitWith(ctx, ru, u.Name, nil), nil)

		for field, v := range was {
			if strings.HasPrefix(field, "env.") {
				sp[field] = v
			}
		}
	}

	return diffSpecs(was, sp)
}

// markChanges sets Changes on the running services of ws, a view of workspace row, that started with other values
// than their template gives them now. units are the unit rows the view lists.
func (c *Core) markChanges(ctx context.Context, row db.Workspace, units []db.Unit, ws *contract.Workspace) {
	running := lo.Filter(units, func(u db.Unit, _ int) bool {
		return u.Kind == kindService && u.Status == contract.UnitRunning && u.Spec != ""
	})
	if len(running) == 0 {
		return
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return
	}

	for _, u := range running {
		if i := slices.IndexFunc(ws.Services, func(s contract.ServiceState) bool { return s.Name == u.Name }); i >= 0 {
			ws.Services[i].Changes = c.changesOf(ctx, l, u)
		}
	}
}

// RestartChanged implements [contract.Core].
func (c *Core) RestartChanged(
	ctx context.Context,
	name string,
	progress func(contract.Event),
) (contract.UpResult, error) {
	h, err := c.hold(ctx, name)
	if err != nil {
		return contract.UpResult{}, err
	}
	defer h.release()

	// A view shows no changes when the template does not load, so that refuses here.
	l, err := c.load(ctx, h.row)
	if err != nil {
		return contract.UpResult{}, err
	}

	ws, err := c.view(ctx, h.row)
	if err != nil {
		return contract.UpResult{}, err
	}

	changed, warnings := c.changedServices(ctx, l, ws)
	if len(changed) == 0 {
		return contract.UpResult{Workspace: ws, Failed: []string{}, Warnings: warnings, Restarted: changed}, nil
	}

	r := contract.UpRequest{Name: name, Services: changed, Progress: progress}

	res, err := c.restartHeldWith(ctx, h, r, startOptions{only: true})
	if err != nil {
		return contract.UpResult{}, err
	}

	res.Restarted, res.Warnings = changed, append(warnings, res.Warnings...)

	return res, nil
}

// changedServices are the services of ws, the view of l, that have changes and can start again now, and a warning
// for each that cannot: its env refers to something that is gone, such as the service of a stopped workspace.
func (c *Core) changedServices(ctx context.Context, l *loaded, ws contract.Workspace) ([]string, []string) {
	changed := []string{}

	var warnings []string

	for _, s := range ws.Services {
		if len(s.Changes) == 0 {
			continue
		}

		if _, _, err := c.describe(ctx, &run{l: l, paths: map[string]string{}}, s.Name, nil); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s keeps running with its earlier values: %v", s.Name, err))

			continue
		}

		changed = append(changed, s.Name)
	}

	return changed, warnings
}
