package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/env"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/ready"
	"github.com/sanlilab/localspace/internal/core/ref"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// Resource statuses.
const (
	resourceReady  = "ready"
	resourceFailed = "failed"
	logDirMode     = 0o700
	logFileMode    = 0o600
)

// run is one Up: the workspace, where its sources are, and what failed so far.
type run struct {
	l      *loaded
	paths  map[string]string // repo → checkout
	emit   func(contract.Event)
	flags  map[string]map[string]string
	failed []string
	causes map[string]error // unit → why it failed
	// noCache names services whose images are rebuilt from scratch.
	noCache map[string]bool
	// restarting names the units a restart stopped, which read restarting until they are ready or fail.
	restarting map[string]bool
}

// Up implements [contract.Core].
func (c *Core) Up(ctx context.Context, r contract.UpRequest) (contract.UpResult, error) {
	row, unlock, err := c.hold(ctx, r.Name)
	if err != nil {
		return contract.UpResult{}, err
	}
	defer unlock()

	return c.upHeld(ctx, row, r, nil)
}

// hold takes the lock of workspace name and brings its records in line with the machine, refusing a broken one; the
// caller runs unlock when done.
func (c *Core) hold(ctx context.Context, name string) (db.Workspace, func(), error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return row, nil, err
	}

	unlock, err := state.Lock(ctx, c.home, row.ID)
	if err != nil {
		return row, nil, err
	}

	if row, err = c.reconcileHeld(ctx, row); err != nil {
		unlock()

		return row, nil, err
	}

	if row.Status == contract.StatusBroken {
		unlock()

		return row, nil, c.brokenError(ctx, row)
	}

	return row, unlock, nil
}

// upHeld is [Core.Up] for a caller that holds the workspace; restarting names the units a restart stopped.
func (c *Core) upHeld(
	ctx context.Context,
	row db.Workspace,
	r contract.UpRequest,
	restarting map[string]bool,
) (contract.UpResult, error) {
	l, err := c.load(ctx, row)
	if err != nil {
		return contract.UpResult{}, err
	}

	services, resources, err := selection(l.t, r.Services)
	if err != nil {
		return contract.UpResult{}, err
	}

	// A restart starts again what it stopped, which takes nothing more.
	if restarting == nil && !r.Anyway {
		need, needErr := c.startNeed(ctx, l, r.Services, services, resources)
		if needErr != nil {
			return contract.UpResult{}, needErr
		}

		if need.Short {
			return contract.UpResult{}, contract.Errorf(contract.Conflict, "%w", &contract.ShortError{Need: need})
		}
	}

	if err = c.prepareUp(ctx, l); err != nil {
		return contract.UpResult{}, err
	}

	emit := r.Progress
	if emit == nil {
		emit = func(contract.Event) {}
	}

	ru := &run{l: l, emit: emit, flags: r.Env, causes: map[string]error{}, restarting: restarting}

	if ru.paths, err = c.materialize(ctx, row.ID, row.Slug, emit); err != nil {
		return contract.UpResult{}, err
	}

	if err = c.backfillFrameworks(ctx, l); err != nil {
		return contract.UpResult{}, err
	}

	if err = c.upShared(ctx, l, ru); err != nil {
		return contract.UpResult{}, err
	}

	c.ensureCA(ctx, l)
	c.runUnits(ctx, ru, ownServices(l, services), filterOwn(resources, l.resources))

	if err = c.applyRoutes(ctx); err != nil {
		c.fail(ctx, ru, "proxy", false, err)
	}

	ws, err := c.settle(ctx, l)

	return contract.UpResult{Workspace: ws, Failed: append([]string{}, ru.failed...)}, err
}

// Restart implements [contract.Core]: down, then up, under one hold of the workspace, so no read in between finds
// the units it stopped anything but restarting.
func (c *Core) Restart(ctx context.Context, r contract.UpRequest) (contract.UpResult, error) {
	row, unlock, err := c.hold(ctx, r.Name)
	if err != nil {
		return contract.UpResult{}, err
	}
	defer unlock()

	restarting, err := c.markRestarting(ctx, row, r.Services, r.Progress)
	// However the restart ends, no unit is left reading restarting; it reads what its engine says.
	defer c.settleRestarting(context.WithoutCancel(ctx), row)

	if err != nil {
		return contract.UpResult{}, err
	}

	if err = c.downHeld(ctx, row, r.Services); err != nil {
		return contract.UpResult{}, err
	}

	return c.upHeld(ctx, row, r, restarting)
}

// markRestarting records the units a down of services (every unit when none) stops as restarting.
func (c *Core) markRestarting(
	ctx context.Context,
	row db.Workspace,
	services []string,
	emit func(contract.Event),
) (map[string]bool, error) {
	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("read units: %w", err)
	}

	marked := map[string]bool{}

	for _, u := range units {
		if !stops(u, services) {
			continue
		}

		err = c.change(ctx, emit, u.Owner, contract.EventUnitRestarting, u.Name, "restarting "+u.Name,
			func(q *db.Queries) error {
				return q.SetUnitStatus(ctx, db.SetUnitStatusParams{
					Status: contract.UnitRestarting, Owner: u.Owner, Name: u.Name,
				})
			})
		if err != nil {
			return marked, err
		}

		marked[u.Name] = true
	}

	return marked, nil
}

// settleRestarting records the units a restart left restarting, having failed before they were ready, as what their
// engine says they are.
func (c *Core) settleRestarting(ctx context.Context, row db.Workspace) {
	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil {
		return
	}

	for _, u := range units {
		if u.Status == contract.UnitRestarting {
			c.settleInterrupted(ctx, row, u)
		}
	}
}

// runUnits starts resources, then services in reference order.
func (c *Core) runUnits(ctx context.Context, ru *run, services, resources []string) {
	for _, name := range resources {
		c.startResource(ctx, ru, name)
	}

	for _, name := range order(ru.l.t, services) {
		c.startService(ctx, ru, name)
	}
}

// ownServices are the services among names, or all when names is nil, that l runs itself rather than shares.
func ownServices(l *loaded, names []string) []string {
	if names == nil {
		names = slices.Sorted(maps.Keys(l.t.Services))
	}

	return filterOwn(names, l.units)
}

// ownResources are the resources l provides itself.
func ownResources(l *loaded) []string {
	return slices.Sorted(maps.Keys(l.resources))
}

func filterOwn[V any](names []string, own map[string]V) []string {
	out := make([]string, 0, len(names))

	for _, n := range names {
		if _, ok := own[n]; ok {
			out = append(out, n)
		}
	}

	return out
}

// prepareUp records units the template gained since the workspace was created, marks the workspace starting and
// allocates its ports.
func (c *Core) prepareUp(ctx context.Context, l *loaded) error {
	if err := c.syncUnits(ctx, l); err != nil {
		return err
	}

	if err := c.setStatus(ctx, l.row.ID, contract.StatusStarting); err != nil {
		return err
	}

	if err := c.allocatePorts(ctx, l); err != nil {
		return err
	}

	return c.reservePublicPorts(ctx, l)
}

// allocatePorts gives every unit of l that listens its host port.
func (c *Core) allocatePorts(ctx context.Context, l *loaded) error {
	lo, hi, err := port.ParseRange(c.settings.Ports)
	if err != nil {
		return err
	}

	for name, u := range l.units {
		if !c.listens(l, name, u) {
			continue
		}

		p, allocErr := port.Allocate(ctx, c.store, l.row.ID, name, lo, hi)
		if allocErr != nil {
			return allocErr
		}

		if err = c.store.Q().SetUnitHostPort(ctx, db.SetUnitHostPortParams{
			HostPort: sql.NullInt64{Int64: int64(p), Valid: true}, Owner: l.row.ID, Name: name,
		}); err != nil {
			return fmt.Errorf("record port of %s: %w", name, err)
		}
	}

	return c.refresh(ctx, l)
}

// listens reports whether unit name of l needs a host port: a service with a port, or an instance resource.
func (c *Core) listens(l *loaded, name string, u db.Unit) bool {
	if u.Kind == kindService {
		return l.t.Services[name].Port > 0
	}

	r, ok := l.t.Resources[name]
	if !ok || l.resources[name].Isolation != string(contract.Instance) {
		return false
	}

	provider, err := c.resource(r.Kind)

	return err == nil && provider.DefaultPort() > 0
}

// syncUnits records units for services and resources the template gained since the workspace was created.
func (c *Core) syncUnits(ctx context.Context, l *loaded) error {
	var services, resources []string

	for name := range l.base.Services {
		if _, ok := l.units[name]; !ok && !isShared(l, name) {
			services = append(services, name)
		}
	}

	for name := range l.base.Resources {
		if _, ok := l.resources[name]; !ok && !isShared(l, name) {
			resources = append(resources, name)
		}
	}

	if len(services) == 0 && len(resources) == 0 {
		return nil
	}

	missing, err := c.planUnits(ctx, subset(l.base, services, resources), stateFiles(ctx, l.base, l.sources), nil)
	if err != nil {
		return err
	}

	if err = c.store.Tx(ctx, func(q *db.Queries) error { return missing.insert(ctx, q, l.row.ID) }); err != nil {
		return err
	}

	return c.refresh(ctx, l)
}

func isShared(l *loaded, name string) bool {
	_, ok := l.shared[name]

	return ok
}

// setStatus records a workspace's status, with a workspace.status event when it changed.
func (c *Core) setStatus(ctx context.Context, id, status string) error {
	return c.store.Tx(ctx, func(q *db.Queries) error {
		changed, err := q.SetWorkspaceStatus(ctx, db.SetWorkspaceStatusParams{
			Status: status, UpdatedAt: now(), ID: id,
		})
		if err != nil {
			return fmt.Errorf("record workspace status: %w", err)
		}

		if changed > 0 {
			_, err = insertEvent(ctx, q, id, contract.EventWorkspaceStatus, "", status)
		}

		return err
	})
}

// recordSharedStatus records a shared instance's status, with a workspace.status event when it changed.
func (c *Core) recordSharedStatus(ctx context.Context, id, status string) error {
	return c.store.Tx(ctx, func(q *db.Queries) error {
		changed, err := q.SetSharedStatus(ctx, db.SetSharedStatusParams{Status: status, ID: id})
		if err != nil {
			return fmt.Errorf("record shared instance status: %w", err)
		}

		if changed > 0 {
			_, err = insertEvent(ctx, q, id, contract.EventWorkspaceStatus, "", status)
		}

		return err
	})
}

// selection returns the services to start and the resources they need: everything when names is empty, else the
// named services and the resources their env and mounts reference.
func selection(t template.Template, names []string) ([]string, []string, error) {
	if len(names) == 0 {
		return slices.Sorted(maps.Keys(t.Services)), slices.Sorted(maps.Keys(t.Resources)), nil
	}

	resources := map[string]bool{}

	for _, name := range names {
		s, ok := t.Services[name]
		if !ok {
			return nil, nil, contract.Errorf(contract.NotFound, "the template has no service %s", name)
		}

		for target := range references(s) {
			if _, isResource := t.Resources[target]; isResource {
				resources[target] = true
			}
		}

		for res := range s.Mounts {
			resources[res] = true
		}
	}

	return names, slices.Sorted(maps.Keys(resources)), nil
}

// references returns the services and resources s's env names.
func references(s template.Service) map[string]bool {
	out := map[string]bool{}

	for _, v := range s.Env {
		refs, _ := ref.Scan(v)
		for _, r := range refs {
			if r.Kind == ref.Attr {
				out[r.Name] = true
			}
		}
	}

	return out
}

// order sorts services so that each comes after the services it references; a cycle is broken by name order.
func order(t template.Template, services []string) []string {
	want := lo.SliceToMap(services, func(s string) (string, bool) { return s, true })

	var (
		out   []string
		state = map[string]int{} // 1 visiting, 2 done
		visit func(string)
	)

	visit = func(name string) {
		if state[name] != 0 {
			return
		}

		state[name] = 1

		deps := references(t.Services[name])
		for _, dep := range slices.Sorted(maps.Keys(deps)) {
			if want[dep] {
				visit(dep)
			}
		}

		state[name] = 2
		out = append(out, name)
	}

	for _, s := range slices.Sorted(maps.Keys(want)) {
		visit(s)
	}

	return out
}

// fail records a unit as failed with its reason.
func (c *Core) fail(ctx context.Context, ru *run, name string, isResource bool, cause error) {
	ru.failed = append(ru.failed, name)
	ru.causes[name] = cause

	_ = c.change(ctx, ru.emit, ru.l.row.ID, contract.EventUnitFailed, name, cause.Error(),
		func(q *db.Queries) error {
			if isResource {
				if err := q.SetResourceStatus(ctx, db.SetResourceStatusParams{
					Status: resourceFailed, Owner: ru.l.row.ID, Name: name,
				}); err != nil {
					return err
				}
			}

			return q.SetUnitStatus(ctx, db.SetUnitStatusParams{
				Status: contract.UnitFailed, Owner: ru.l.row.ID, Name: name,
			})
		})
}

func handleOf(u db.Unit) contract.Handle {
	if !u.Handle.Valid || u.Handle.String == "" {
		return nil
	}

	var h contract.Handle
	if err := json.Unmarshal([]byte(u.Handle.String), &h); err != nil {
		return nil
	}

	return h
}

// running reports whether the unit's recorded handle still runs.
func running(ctx context.Context, e contract.Engine, u contract.Unit, h contract.Handle) bool {
	if h == nil {
		return false
	}

	status, err := e.Status(ctx, u, h)

	return err == nil && status == contract.UnitRunning
}

// started records a unit's handle and status, and the event.
func (c *Core) started(
	ctx context.Context,
	ru *run,
	name string,
	h contract.Handle,
	hostPort int,
	loopback, typ, msg string,
) error {
	handle, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("encode handle of %s: %w", name, err)
	}

	status := contract.UnitStarting

	switch {
	case typ == contract.EventUnitReady:
		status = contract.UnitRunning
	case ru.restarting[name]:
		status = contract.UnitRestarting
	}

	return c.change(ctx, ru.emit, ru.l.row.ID, typ, name, msg, func(q *db.Queries) error {
		return q.SetUnitStarted(ctx, db.SetUnitStartedParams{
			Status: status, Handle: sql.NullString{String: string(handle), Valid: h != nil},
			HostPort: sql.NullInt64{Int64: int64(hostPort), Valid: hostPort > 0},
			Loopback: sql.NullString{String: loopback, Valid: loopback != ""},
			Owner:    ru.l.row.ID, Name: name,
		})
	})
}

// startResource starts an instance resource's server, provides the resource and records its details.
func (c *Core) startResource(ctx context.Context, ru *run, name string) {
	l := ru.l
	spec := l.spec(name)

	provider, err := c.resource(spec.Kind)
	if err != nil {
		c.fail(ctx, ru, name, true, err)

		return
	}

	prov, err := c.provision(ctx, ru, name, provider, spec)
	if err != nil {
		c.fail(ctx, ru, name, true, err)

		return
	}

	details, err := provider.Provide(ctx, spec, prov)
	if err != nil {
		c.fail(ctx, ru, name, true, err)

		return
	}

	encoded, err := json.Marshal(details)
	if err != nil {
		c.fail(ctx, ru, name, true, err)

		return
	}

	err = c.change(ctx, ru.emit, l.row.ID, contract.EventResourceProvisioned, name, spec.Kind+" "+name+" ready",
		func(q *db.Queries) error {
			return q.SetResourceProvided(ctx, db.SetResourceProvidedParams{
				Details: string(encoded), Status: resourceReady, Owner: l.row.ID, Name: name,
			})
		})
	if err == nil && prov.Handle != nil && spec.Isolation == contract.Instance {
		err = c.started(ctx, ru, name, prov.Handle, prov.Unit.HostPort, "127.0.0.1", contract.EventUnitReady,
			name+" running")
	}

	if err != nil {
		c.fail(ctx, ru, name, true, err)

		return
	}

	_ = c.refresh(ctx, l)
}

// provision returns where resource name lives, starting its instance container when it has one.
func (c *Core) provision(
	ctx context.Context,
	ru *run,
	name string,
	provider contract.Resource,
	spec contract.ResourceSpec,
) (contract.Provision, error) {
	l := ru.l
	unit, hasUnit := l.units[name]

	if spec.Isolation == contract.Database {
		return c.serverProvision(ctx, l.resources[name], unit, hasUnit, provider)
	}

	engine, err := c.engine(unit.Engine)
	if err != nil {
		return contract.Provision{}, err
	}

	prov := contract.Provision{Engine: engine, Endpoint: unit.Endpoint}

	u, err := provider.Instance(spec, c.home)
	if err != nil || u == nil {
		return prov, err
	}

	u.Endpoint, u.HostPort, u.Group = unit.Endpoint, int(unit.HostPort.Int64), groupOf(l.row)

	h := handleOf(unit)
	if !running(ctx, engine, *u, h) {
		c.newRun(ctx, l.row, unit, engine, *u, h)
		_ = c.change(ctx, ru.emit, l.row.ID, contract.EventUnitStarting, name, "starting "+name, noop)

		if h, err = engine.Start(ctx, *u); err != nil {
			return prov, err
		}

		if err = c.started(ctx, ru, name, h, u.HostPort, "", contract.EventUnitStarting, "started "+name); err != nil {
			return prov, err
		}
	}

	prov.Server = contract.Server{Host: loopback4, Port: u.HostPort}
	prov.Unit, prov.Handle = *u, h

	return prov, nil
}

func noop(*db.Queries) error { return nil }

// unitOf describes service name of l for its engine.
func (c *Core) unitOf(ru *run, name string, vars []contract.EnvVar) contract.Unit {
	l := ru.l
	s := l.t.Services[name]
	unit := l.units[name]

	repo := s.Repo
	if l.row.Mode == contract.ModeWorktree {
		repo = l.row.Template
	}

	u := contract.Unit{
		Owner: l.row.ID, Name: name, Group: groupOf(l.row), Endpoint: unit.Endpoint, Image: s.Image,
		Command: s.Command, Env: withColor(env.Map(vars)), Port: s.Port, HostPort: int(unit.HostPort.Int64),
		LogFile: c.logFile(l.row.Slug, name),
	}
	if s.FromSource() {
		u.Dir = filepath.Join(ru.paths[repo], s.Dir)
	}

	if s.Expose && s.RunKind() == contract.RunContainer {
		u.BindHost = bindHost(c.proxySettings())
	}

	for _, res := range slices.Sorted(maps.Keys(s.Mounts)) {
		u.Mounts = append(u.Mounts, contract.Mount{Source: contract.UnitName(l.row.ID, res), Target: s.Mounts[res]})
	}

	if s.RunKind() == contract.RunContainer {
		c.reachPublic(&u, l)
	}

	for target := range references(s) {
		network := ""

		if r, ok := l.resources[target]; ok && r.Isolation == string(contract.Database) && r.Server == "" {
			network = c.scoped(contract.ServerNetwork)
		}

		if p, ok := l.shared[target]; ok {
			network = contract.OwnerName(p.instance.ID)
		}

		if network != "" && !slices.Contains(u.Networks, network) {
			u.Networks = append(u.Networks, network)
		}
	}

	return u
}

// groupOf is the project container UIs list w's units under: ls-<slug> for a workspace, ls-shared-<service>-<ref>
// for a shared instance, whose slug only carries its ID. The ls- prefix keeps docker compose commands for a project
// of the user's own with the same name off them.
func groupOf(w db.Workspace) string {
	if !strings.HasPrefix(w.ID, sharedPrefix) {
		return contract.OwnerName(w.Slug)
	}

	// Compose project names take lowercase letters, digits, - and _; a ref may hold / and . too.
	return contract.OwnerName("shared-" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}

		return '-'
	}, strings.ToLower(w.Name)))
}

// withColor asks a service's tools for colors, as a terminal would get them, so its logs keep them for the dashboard.
// The service's own env wins, and NO_COLOR, in it or in lo's environment, turns colors off.
func withColor(vars map[string]string) map[string]string {
	if _, off := vars["NO_COLOR"]; off || os.Getenv("NO_COLOR") != "" {
		return vars
	}

	// FORCE_COLOR: Node (chalk, npm), Python's rich; CLICOLOR_FORCE: Go and BSD tools; PY_COLORS: pytest, tox.
	for _, k := range []string{"FORCE_COLOR", "CLICOLOR_FORCE", "PY_COLORS"} {
		if _, set := vars[k]; !set {
			vars[k] = "1"
		}
	}

	return vars
}

func (c *Core) logFile(slug, name string) string {
	return filepath.Join(c.logsRoot(), slug, name+".log")
}

// logsRoot holds every workspace's logs: <home>/logs/<slug>/<unit>.log, and earlier runs under history/.
func (c *Core) logsRoot() string {
	return filepath.Join(c.home, "logs")
}

// startService runs a service's setup, starts it and waits until it is ready.
func (c *Core) startService(ctx context.Context, ru *run, name string) {
	l := ru.l
	unit := l.units[name]

	engine, err := c.engine(unit.Engine)
	if err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	vars, err := c.buildEnv(ctx, l, name, ru.flags[name])
	if err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	u := c.unitOf(ru, name, vars)
	u.NoCache = ru.noCache[name]
	h := handleOf(unit)

	if running(ctx, engine, u, h) {
		return
	}

	c.newRun(ctx, l.row, unit, engine, u, h)

	typ := contract.EventUnitStarting
	if l.t.Services[name].RunKind() == contract.RunContainer {
		typ = contract.EventUnitBuilding
	}

	_ = c.change(ctx, ru.emit, l.row.ID, typ, name, "starting "+name, noop)

	if err = c.runBefore(ctx, engine, u, l.t.Services[name].Setup, "setup of "+name); err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	if err = c.seed(ctx, ru, engine, u, name); err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	if err = c.checkReach(ctx, ru, engine, u); err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	if h, err = engine.Start(ctx, u); err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	if err = c.started(ctx, ru, name, h, u.HostPort, "", contract.EventUnitStarting, "started "+name); err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	if err = c.recordPublicURL(ctx, l, name); err != nil {
		c.fail(ctx, ru, name, false, err)

		return
	}

	s := l.t.Services[name]

	loopback, err := ready.Wait(ctx, ready.Check{Port: u.HostPort, Ready: s.Ready, Dir: u.Dir, Env: u.Env})
	if err != nil {
		c.fail(ctx, ru, name, false, fmt.Errorf("%s: %w", name, err))

		return
	}

	msg := name + " ready"
	if u.HostPort > 0 {
		msg = fmt.Sprintf("%s ready on %s", name, hostPortString(loopback, u.HostPort))
	}

	if err = c.started(ctx, ru, name, h, u.HostPort, loopback, contract.EventUnitReady, msg); err != nil {
		c.fail(ctx, ru, name, false, err)
	}
}

// recordPublicURL records the public URL service name of l was started with, the one in its env, which stays its
// address while it runs, whatever the settings become. A service that is not exposed has none.
func (c *Core) recordPublicURL(ctx context.Context, l *loaded, name string) error {
	url := ""
	if l.t.Services[name].Expose {
		url = c.publicURL(ctx, l, name)
	}

	err := c.store.Q().SetUnitPublicURL(ctx, db.SetUnitPublicURLParams{PublicUrl: url, Owner: l.row.ID, Name: name})
	if err != nil {
		return fmt.Errorf("record public URL of %s: %w", name, err)
	}

	return nil
}

func hostPortString(loopback string, p int) string {
	if strings.Contains(loopback, ":") {
		return "[" + loopback + "]:" + strconv.Itoa(p)
	}

	return loopback + ":" + strconv.Itoa(p)
}

// runBefore runs a one-off command for a service before it starts, its setup or a seed (what names it): on the host
// in its directory with its env for a process, in a throwaway container of its image for a container.
func (c *Core) runBefore(ctx context.Context, engine contract.Engine, u contract.Unit, command, what string) error {
	if command == "" {
		return nil
	}

	if slices.Contains(engine.Runs(), contract.RunContainer) {
		if _, err := engine.RunOnce(ctx, u, []string{"sh", "-c", command}, nil); err != nil {
			return fmt.Errorf("%s failed: %w", what, err)
		}

		return nil
	}

	if err := os.MkdirAll(filepath.Dir(u.LogFile), logDirMode); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(u.LogFile), err)
	}

	log, err := os.OpenFile(u.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFileMode)
	if err != nil {
		return fmt.Errorf("open %s: %w", u.LogFile, err)
	}

	defer func() { _ = log.Close() }()

	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = u.Dir
	cmd.Env = os.Environ()

	for _, k := range slices.Sorted(maps.Keys(u.Env)) {
		cmd.Env = append(cmd.Env, k+"="+u.Env[k])
	}

	cmd.Stdout, cmd.Stderr = log, log

	if err = cmd.Run(); err != nil {
		return fmt.Errorf("%s failed (%w); see %s", what, err, u.LogFile)
	}

	return nil
}

// checkReach makes sure, on Linux, that a container can reach every host process it references: there the host
// alias is the bridge address, which a process bound to loopback never answers.
func (c *Core) checkReach(ctx context.Context, ru *run, engine contract.Engine, u contract.Unit) error {
	if runtime.GOOS != "linux" || !slices.Contains(engine.Runs(), contract.RunContainer) {
		return nil
	}

	for target := range references(ru.l.t.Services[u.Name]) {
		ts, ok := ru.l.t.Services[target]
		if !ok || ts.RunKind() != contract.RunProcess || ts.Port == 0 {
			continue
		}

		p := int(ru.l.units[target].HostPort.Int64)
		probe := contract.Unit{Owner: u.Owner, Name: u.Name + "-probe", Endpoint: u.Endpoint, Image: "busybox:1"}

		if _, err := engine.RunOnce(ctx, probe,
			[]string{"nc", "-z", "-w", "3", engine.HostAlias(), strconv.Itoa(p)}, nil); err != nil {
			return contract.Errorf(contract.Unavailable, "%s cannot reach %s at %s:%d; bind it to 0.0.0.0",
				u.Name, target, engine.HostAlias(), p)
		}
	}

	return nil
}

// settle sets the workspace's status from its units: up when every service runs and every resource is ready,
// down when nothing runs, partial otherwise.
func (c *Core) settle(ctx context.Context, l *loaded) (contract.Workspace, error) {
	if err := c.refresh(ctx, l); err != nil {
		return contract.Workspace{}, err
	}

	all, none := true, true

	for name, u := range l.units {
		if _, inTemplate := l.t.Services[name]; u.Kind == kindService && inTemplate {
			if u.Status == contract.UnitRunning {
				none = false
			} else {
				all = false
			}
		}
	}

	for name, r := range l.resources {
		if _, inTemplate := l.t.Resources[name]; inTemplate && r.Status != resourceReady {
			all = false
		}
	}

	status := contract.StatusPartial

	switch {
	case all:
		status = contract.StatusUp
	case none:
		status = contract.StatusDown
	}

	if err := c.setStatus(ctx, l.row.ID, status); err != nil {
		return contract.Workspace{}, err
	}

	return c.Get(ctx, l.row.Name)
}

// Down implements [contract.Core].
func (c *Core) Down(ctx context.Context, name string, services []string) (contract.Workspace, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return contract.Workspace{}, err
	}

	unlock, err := state.Lock(ctx, c.home, row.ID)
	if err != nil {
		return contract.Workspace{}, err
	}
	defer unlock()

	if err = c.downHeld(ctx, row, services); err != nil {
		return contract.Workspace{}, err
	}

	ws, err := c.Get(ctx, name)
	if err != nil {
		return ws, err
	}

	return ws, c.applyRoutes(ctx)
}

// downHeld stops the units of services (every unit when none) of a workspace the caller holds, and the shared
// instances it used that no other workspace runs with.
func (c *Core) downHeld(ctx context.Context, row db.Workspace, services []string) error {
	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("read units: %w", err)
	}

	units = slices.DeleteFunc(units, func(u db.Unit) bool { return !stops(u, services) })
	c.recordBeforeStop(ctx, row, units)

	for _, u := range units {
		if err = c.stopUnit(ctx, row, u); err != nil {
			return err
		}
	}

	if err = c.downStatus(ctx, row.ID); err != nil {
		return err
	}

	return c.stopUnusedShared(ctx, row)
}

// stops reports whether a down of services (every unit when none) stops u: one of them that was ever started.
func stops(u db.Unit, services []string) bool {
	return (len(services) == 0 || slices.Contains(services, u.Name)) && handleOf(u) != nil
}

// downStatus sets a workspace down when none of its units runs any more, partial otherwise.
func (c *Core) downStatus(ctx context.Context, id string) error {
	units, err := c.store.Q().ListUnits(ctx, id)
	if err != nil {
		return fmt.Errorf("read units: %w", err)
	}

	status := contract.StatusDown

	for _, u := range units {
		if u.Status == contract.UnitRunning || u.Status == contract.UnitStarting {
			status = contract.StatusPartial
		}
	}

	return c.setStatus(ctx, id, status)
}

// engineUnit is the part of a unit its engine needs to verify, stop or remove it.
func (c *Core) engineUnit(row db.Workspace, u db.Unit) contract.Unit {
	return contract.Unit{
		Owner: u.Owner, Name: u.Name, Endpoint: u.Endpoint, LogFile: c.logFile(row.Slug, u.Name),
	}
}

// stopUnit stops a unit through its pinned engine and records it stopped. Until its engine has stopped it, the unit
// reads stopping, or restarting when a restart holds it.
func (c *Core) stopUnit(ctx context.Context, row db.Workspace, u db.Unit) error {
	h := handleOf(u)
	if h == nil {
		return nil
	}

	engine, err := c.engine(u.Engine)
	if err != nil {
		return err
	}

	if u.Status != contract.UnitRestarting {
		err = c.change(ctx, nil, u.Owner, contract.EventUnitStopping, u.Name, "stopping "+u.Name,
			func(q *db.Queries) error {
				return q.SetUnitStatus(ctx, db.SetUnitStatusParams{
					Status: contract.UnitStopping, Owner: u.Owner, Name: u.Name,
				})
			})
		if err != nil {
			return err
		}
	}

	if err = engine.Stop(ctx, c.engineUnit(row, u), h); err != nil {
		c.settleInterrupted(context.WithoutCancel(ctx), row, u)

		return err
	}

	status := contract.UnitStopped
	if u.Status == contract.UnitRestarting {
		status = contract.UnitRestarting
	}

	return c.recordStopped(ctx, u, status)
}

// recordStopped records a stopped unit with status, a stopped resource's server as stopped too, and the event.
func (c *Core) recordStopped(ctx context.Context, u db.Unit, status string) error {
	return c.change(ctx, nil, u.Owner, contract.EventUnitStopped, u.Name, "stopped "+u.Name,
		func(q *db.Queries) error {
			if u.Kind == kindResource {
				if resErr := q.SetResourceStatus(ctx, db.SetResourceStatusParams{
					Status: contract.UnitStopped, Owner: u.Owner, Name: u.Name,
				}); resErr != nil {
					return resErr
				}
			}

			return q.SetUnitStatus(ctx, db.SetUnitStatusParams{Status: status, Owner: u.Owner, Name: u.Name})
		})
}

// settleInterrupted records a unit that a stop or restart left stopping or restarting, cut short, as what its
// engine says it is: running, else stopped.
func (c *Core) settleInterrupted(ctx context.Context, row db.Workspace, u db.Unit) {
	engine, err := c.engine(u.Engine)
	if err == nil && running(ctx, engine, c.engineUnit(row, u), handleOf(u)) {
		c.recordRunning(ctx, u)

		return
	}

	_ = c.recordStopped(ctx, u, contract.UnitStopped)
}

// recordRunning records a unit an operation left unsettled, which its engine says runs, as running.
func (c *Core) recordRunning(ctx context.Context, u db.Unit) {
	_ = c.change(ctx, nil, u.Owner, contract.EventUnitReady, u.Name, u.Name+" runs",
		func(q *db.Queries) error {
			return q.SetUnitStatus(ctx, db.SetUnitStatusParams{
				Status: contract.UnitRunning, Owner: u.Owner, Name: u.Name,
			})
		})
}

// removeUnits stops and removes every unit of a workspace, drops its resources and removes its networks and
// volumes, returning the dropped resources.
func (c *Core) removeUnits(ctx context.Context, row db.Workspace) ([]string, error) {
	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("read units: %w", err)
	}

	engines := map[string]contract.Engine{} // endpoint → engine
	byName := map[string]db.Unit{}

	for _, u := range units {
		engine, engErr := c.engine(u.Engine)
		if engErr != nil {
			return nil, contract.Errorf(contract.Conflict, "%s: %w; reinstall it to remove the workspace", u.Name,
				engErr)
		}

		engines[u.Endpoint], byName[u.Name] = engine, u

		if h := handleOf(u); h != nil {
			if err = engine.Remove(ctx, c.engineUnit(row, u), h); err != nil {
				return nil, err
			}
		}
	}

	dropped, err := c.dropResources(ctx, row, byName)
	if err != nil {
		return dropped, err
	}

	for _, u := range units {
		if err = c.change(ctx, nil, row.ID, contract.EventUnitRemoved, u.Name, "removed "+u.Name,
			func(q *db.Queries) error {
				return q.DeleteUnit(ctx, db.DeleteUnitParams{Owner: row.ID, Name: u.Name})
			}); err != nil {
			return dropped, err
		}
	}

	for endpoint, engine := range engines {
		if err = engine.RemoveOwner(ctx, endpoint, row.ID); err != nil {
			return dropped, err
		}
	}

	return dropped, nil
}

// dropResources drops every resource of a workspace through the provider that created it; units are the
// workspace's units by name, which pin the engine of each resource's server.
func (c *Core) dropResources(ctx context.Context, row db.Workspace, units map[string]db.Unit) ([]string, error) {
	resources, err := c.store.Q().ListResources(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("read resources: %w", err)
	}

	dropped := []string{}

	for _, r := range resources {
		provider, provErr := c.resource(r.Kind)
		if provErr != nil {
			return dropped, contract.Errorf(contract.Conflict, "resource %s: %w; reinstall it to drop it", r.Name,
				provErr)
		}

		spec := contract.ResourceSpec{
			Owner: r.Owner, Name: r.Name, Kind: r.Kind, Version: int(r.Version),
			Isolation: contract.Isolation(r.Isolation), Template: row.Template,
		}

		var prov contract.Provision

		if spec.Isolation == contract.Database {
			unit, hasUnit := units[r.Name]
			if prov, provErr = c.serverProvision(ctx, r, unit, hasUnit, provider); provErr != nil {
				return dropped, provErr
			}
		}

		if err = provider.Drop(ctx, spec, prov, details(r)); err != nil {
			return dropped, err
		}

		dropped = append(dropped, r.Name)

		if err = c.change(ctx, nil, row.ID, contract.EventResourceDropped, r.Name, "dropped "+r.Name,
			func(q *db.Queries) error {
				return q.SetResourceStatus(ctx, db.SetResourceStatusParams{
					Status: contract.UnitStopped, Owner: row.ID, Name: r.Name,
				})
			}); err != nil {
			return dropped, err
		}
	}

	return dropped, nil
}

// Logs implements [contract.Core].
func (c *Core) Logs(
	ctx context.Context,
	name string,
	units []string,
	follow bool,
	emit func(contract.LogLine) error,
) error {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return err
	}

	all, err := c.reachableUnits(ctx, row)
	if err != nil {
		return err
	}

	selected := all

	if len(units) > 0 {
		selected = nil

		for _, n := range units {
			ou, found := findUnit(all, n)
			if !found {
				return contract.Errorf(contract.NotFound, "workspace %s has no unit %s", name, n)
			}

			selected = append(selected, ou)
		}
	}

	var mu sync.Mutex

	locked := func(line contract.LogLine) error {
		mu.Lock()
		defer mu.Unlock()

		return emit(line)
	}

	read := func(ou ownedUnit) error {
		engine, engErr := c.engine(ou.unit.Engine)
		if engErr != nil {
			return engErr
		}

		w := &lineWriter{unit: ou.unit.Name, emit: locked}
		logErr := engine.Logs(ctx, c.engineUnit(ou.row, ou.unit), handleOf(ou.unit), follow, w)

		return errors.Join(logErr, w.flush())
	}

	return eachUnit(selected, follow, read)
}

// ownedUnit is a unit with the row it runs under: its workspace's, or that of the shared instance that runs it.
type ownedUnit struct {
	row  db.Workspace
	unit db.Unit
}

// reachableUnits are the units a workspace shows logs of: its own, then those of the shared instances it uses, which
// run outside it but serve it.
func (c *Core) reachableUnits(ctx context.Context, row db.Workspace) ([]ownedUnit, error) {
	q := c.store.Q()

	own, err := q.ListUnits(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("read units: %w", err)
	}

	out := lo.Map(own, func(u db.Unit, _ int) ownedUnit { return ownedUnit{row: row, unit: u} })

	instances, err := q.ListSharedOf(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("read shared instances: %w", err)
	}

	for _, inst := range instances {
		units, unitsErr := q.ListUnits(ctx, inst.ID)
		if unitsErr != nil {
			return nil, fmt.Errorf("read units of %s@%s: %w", inst.Service, inst.Ref, unitsErr)
		}

		for _, u := range units {
			out = append(out, ownedUnit{row: sharedRow(inst, row), unit: u})
		}
	}

	return out, nil
}

// findUnit finds unit name among units: by its name, or as <service>@<ref>/<unit> for a shared instance's unit, the
// name lo up prints for one that failed. Unit names are unique within a template, so a shared instance's unit has no
// namesake in the workspace.
func findUnit(units []ownedUnit, name string) (ownedUnit, bool) {
	instance, unit, qualified := strings.Cut(name, "/")
	if !qualified {
		unit = name
	}

	for _, ou := range units {
		if ou.unit.Name == unit && (!qualified || ou.row.Name == instance) {
			return ou, true
		}
	}

	return ownedUnit{}, false
}

// eachUnit runs read for every unit: one after the other, or all at once when following.
func eachUnit(units []ownedUnit, parallel bool, read func(ownedUnit) error) error {
	if !parallel {
		for _, ou := range units {
			if ou.unit.Kind == kindResource && !ou.unit.Handle.Valid {
				continue
			}

			if err := read(ou); err != nil {
				return err
			}
		}

		return nil
	}

	errs := make([]error, len(units))

	var wg sync.WaitGroup

	for i, ou := range units {
		if ou.unit.Kind == kindResource && !ou.unit.Handle.Valid {
			continue
		}

		wg.Go(func() { errs[i] = read(ou) })
	}

	wg.Wait()

	return errors.Join(errs...)
}

// lineWriter turns an engine's log output into lines for emit.
type lineWriter struct {
	unit string
	emit func(contract.LogLine) error
	buf  []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)

	for {
		i := slices.Index(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}

		// A container with a TTY ends lines with \r\n; a \r inside a line (a progress bar) stays for the viewer.
		line := bytes.TrimSuffix(w.buf[:i], []byte{'\r'})
		if err := w.emit(contract.LogLine{Unit: w.unit, Line: string(line)}); err != nil {
			return 0, err
		}

		w.buf = w.buf[i+1:]
	}
}

func (w *lineWriter) flush() error {
	if len(w.buf) == 0 {
		return nil
	}

	return w.emit(contract.LogLine{Unit: w.unit, Line: string(w.buf)})
}
