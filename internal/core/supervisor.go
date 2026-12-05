package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/ready"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

const (
	// supervisorLock is the lock of the one supervisor of a machine, in the same directory as the workspaces' locks.
	supervisorLock = "supervisor"
	// superviseEvery is how often the supervisor looks at every workspace.
	superviseEvery = 2 * time.Second
	// superviseRetry is how often a Supervise that does not hold the lock tries to take it.
	superviseRetry = 30 * time.Second
	// reasonLimit is the longest reason of an unhealthy service that is kept.
	reasonLimit = 200
)

// Supervise implements [contract.Core].
func (c *Core) Supervise(ctx context.Context) error {
	for {
		held, err := c.superviseHeld(ctx)
		if err != nil || held {
			return err
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(superviseRetry):
		}
	}
}

// superviseHeld supervises until ctx ends, if no other supervisor holds the machine's lock; held says it did.
func (c *Core) superviseHeld(ctx context.Context) (bool, error) {
	unlock, ok, err := state.TryLock(c.home, supervisorLock)
	if err != nil || !ok {
		return false, err
	}
	defer unlock()

	c.supervise(ctx)

	return true, nil
}

// supervise watches the workspaces until ctx ends and every restart it started has finished.
func (c *Core) supervise(ctx context.Context) {
	s := newSupervisor(c)
	defer s.wg.Wait()

	s.tick(ctx)

	ticker := time.NewTicker(superviseEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

// supervised reports whether a supervisor runs on this machine, or could not be asked.
func (c *Core) supervised() bool {
	unlock, ok, err := state.TryLock(c.home, supervisorLock)
	if err == nil && ok {
		unlock()

		return false
	}

	return true
}

// warnUnwatched tells the user that nothing will start again, or check, the started services whose template says
// restart or health, when no supervisor runs.
func (c *Core) warnUnwatched(ru *run, started []string) {
	var names []string

	for _, name := range started {
		if watched(ru.l.t.Services[name]) && !slices.Contains(ru.failed, name) {
			names = append(names, name)
		}
	}

	if len(names) == 0 || c.supervised() {
		return
	}

	ru.warnings = append(ru.warnings,
		"nothing watches "+strings.Join(names, ", ")+": run lo ui, lo supervise, or keep lo mcp open")
}

// watched reports whether the template of svc asks the supervisor to do anything for it.
func watched(svc template.Service) bool {
	return svc.RestartRules().OnFailure || svc.Health != nil || watchesMemory(svc)
}

// watch is what the supervisor remembers of one unit between its looks.
type watch struct {
	// restarts are when the supervisor started the unit again; the ones inside the restart window count.
	restarts []time.Time
	// due is when a restart the unit needs may happen; zero when it needs none.
	due time.Time
	// fails is how many health checks in a row failed, and probed when the last one ran.
	fails  int
	probed time.Time
	// measured is when the memory of the unit was last measured, against its limit.
	measured time.Time
}

// supervisor looks at the workspaces of a machine every [superviseEvery].
type supervisor struct {
	c  *Core
	wg sync.WaitGroup

	mu      sync.Mutex
	watches map[string]*watch // "<workspace ID>/<unit>"
	busy    map[string]bool   // workspace ID → a look at it has not finished
	// deps are the dependency files of each workspace, by ID; installs are the locks of the environments that
	// services share, by directory and install command.
	deps     map[string]*depWatch
	installs map[string]*sync.Mutex
	now      func() time.Time
}

func newSupervisor(c *Core) *supervisor {
	return &supervisor{
		c: c, watches: map[string]*watch{}, busy: map[string]bool{}, deps: map[string]*depWatch{},
		installs: map[string]*sync.Mutex{}, now: time.Now,
	}
}

// tick looks at every workspace and shared instance at the same time, apart from one that a look has not finished
// with: a restart takes as long as the service needs to be ready.
func (s *supervisor) tick(ctx context.Context) {
	rows, err := s.c.store.Q().ListWorkspaces(ctx)
	if err != nil {
		return
	}

	for _, row := range rows {
		if row.Status != contract.StatusBroken {
			s.look(row.ID, func() { s.watchWorkspace(ctx, row) })
		}
	}

	instances, err := s.c.store.Q().ListSharedInstances(ctx)
	if err != nil {
		return
	}

	for _, inst := range instances {
		s.look(inst.ID, func() { s.watchShared(ctx, inst) })
	}
}

// look runs fn on its own, unless a look at id has not finished.
func (s *supervisor) look(id string, fn func()) {
	if !s.claim(id) {
		return
	}

	s.wg.Go(func() {
		defer s.release(id)

		fn()
	})
}

func (s *supervisor) claim(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.busy[id] {
		return false
	}

	s.busy[id] = true

	return true
}

func (s *supervisor) release(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.busy, id)
}

func (s *supervisor) watchOf(owner, unit string) *watch {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := owner + "/" + unit

	if s.watches[key] == nil {
		s.watches[key] = &watch{}
	}

	return s.watches[key]
}

// watchable reports whether the engine may have news of unit u: one that was started and that runs, or that ran and
// exited. A workspace whose every unit the user stopped, or never started, has none to look at.
func watchable(u db.Unit) bool {
	if u.Kind != kindService || handleOf(u) == nil {
		return false
	}

	switch u.Status {
	case contract.UnitRunning, contract.UnitExited, contract.UnitMissing:
		return true
	}

	return false
}

// watchWorkspace brings a workspace's records in line with the machine, then looks at each of its services that has
// restart or health. A workspace whose only service exited reads down by now, so the status is no reason to skip it.
func (s *supervisor) watchWorkspace(ctx context.Context, row db.Workspace) {
	c := s.c

	units, err := c.store.Q().ListUnits(ctx, row.ID)
	if err != nil || !slices.ContainsFunc(units, watchable) {
		return
	}

	if row, err = c.reconcile(ctx, row); err != nil || row.Status == contract.StatusBroken {
		return
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return
	}

	s.watchServices(ctx, l)
	s.watchDeps(ctx, l)
}

// watchShared is [supervisor.watchWorkspace] for a shared instance: its services follow the restart, health and
// limits of the template service they run, as a workspace's do. The template is the one of a workspace that uses it.
func (s *supervisor) watchShared(ctx context.Context, inst db.SharedInstance) {
	c := s.c

	units, err := c.store.Q().ListUnits(ctx, inst.ID)
	if err != nil || !slices.ContainsFunc(units, watchable) {
		return
	}

	consumer, err := c.consumerOf(ctx, inst)
	if err != nil {
		return
	}

	if _, err = c.reconcile(ctx, sharedRow(inst, consumer)); err != nil {
		return
	}

	cl, err := c.load(ctx, consumer)
	if err != nil {
		return
	}

	l, err := c.loadShared(ctx, inst, cl)
	if err != nil {
		return
	}

	s.watchServices(ctx, l)
}

// watchServices looks at each service of l that its template gives restart, health or a memory limit.
func (s *supervisor) watchServices(ctx context.Context, l *loaded) {
	var wg sync.WaitGroup

	for name, svc := range l.t.Services {
		u, ok := l.units[name]
		if !ok || u.Kind != kindService || !watched(svc) {
			continue
		}

		wg.Go(func() { s.watchUnit(ctx, l, u, svc) })
	}

	wg.Wait()
}

// watchUnit looks at one service: it starts it again when it exited and its restart says so, or checks its health.
func (s *supervisor) watchUnit(ctx context.Context, l *loaded, u db.Unit, svc template.Service) {
	w := s.watchOf(l.row.ID, u.Name)

	// The user started the unit since: what was counted against it is forgiven.
	if u.Restarts == 0 {
		w.restarts = nil
	}

	rules := svc.RestartRules()
	health, hasHealth := svc.HealthRules()

	if u.Status == contract.UnitRunning && s.overMemory(ctx, l.row, u, svc, w, rules) {
		return
	}

	switch {
	case (u.Status == contract.UnitExited || u.Status == contract.UnitMissing) && rules.OnFailure:
		why := u.Name + " exited"
		if u.Status == contract.UnitMissing {
			why = u.Name + " is missing"
		}

		s.restart(ctx, l.row, u, w, rules, why, false)
	case u.Status == contract.UnitRunning && hasHealth:
		if !s.check(ctx, l, u, health, w) || !health.Restart {
			w.due = time.Time{}

			return
		}

		s.restart(ctx, l.row, u, w, rules, u.Name+" is unhealthy", true)
	default:
		*w = watch{restarts: w.restarts, measured: w.measured}
	}
}

// check asks a running service's health when its time has come, records what it found, and reports whether the
// service is unhealthy: it failed as many checks in a row as the rules say.
func (s *supervisor) check(
	ctx context.Context,
	l *loaded,
	u db.Unit,
	rules template.HealthRules,
	w *watch,
) bool {
	if time.Since(w.probed) < rules.Every {
		return w.fails >= rules.Retries
	}

	w.probed = time.Now()

	if err := s.c.probe(ctx, l, u, rules); err != nil {
		w.fails++

		if w.fails >= rules.Retries {
			s.c.recordHealth(ctx, l.row.Name, u, contract.HealthUnhealthy, reasonOf(err, rules.Timeout))
		}
	} else {
		w.fails = 0

		s.c.recordHealth(ctx, l.row.Name, u, contract.HealthHealthy, "")
	}

	return w.fails >= rules.Retries
}

// probe runs the health check of unit u once, as ready would, within the rules' timeout.
func (c *Core) probe(ctx context.Context, l *loaded, u db.Unit, rules template.HealthRules) error {
	ctx, cancel := context.WithTimeout(ctx, rules.Timeout)
	defer cancel()

	check := ready.Check{Port: int(u.HostPort.Int64), Ready: rules.Check, Request: rules.Timeout}

	if ready.IsCommand(rules.Check) {
		paths, _ := l.checkouts()

		vars, err := c.buildEnv(ctx, l, u.Name, nil)
		if err != nil {
			return err
		}

		unit := c.unitOf(&run{l: l, paths: paths}, u.Name, vars)
		check.Dir, check.Env = unit.Dir, unit.Env
	}

	return ready.Probe(ctx, check)
}

// reasonOf is why a check failed, on one line and not longer than [reasonLimit].
func reasonOf(err error, timeout time.Duration) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("no answer within %s", compact(timeout))
	}

	reason := strings.TrimRight(strings.Join(strings.Fields(err.Error()), " "), ": ")
	if r := []rune(reason); len(r) > reasonLimit {
		reason = string(r[:reasonLimit]) + "…"
	}

	return reason
}

// recordHealth records the health of unit u of who when it is not the one recorded. A service that turns unhealthy,
// or healthy again, is an event and a notification; the first check of a service that is healthy is not worth one.
func (c *Core) recordHealth(ctx context.Context, who string, u db.Unit, health, reason string) {
	if u.Health == health {
		return
	}

	set := func(q *db.Queries) error {
		return q.SetUnitHealth(ctx, db.SetUnitHealthParams{
			Health: health, HealthReason: reason, HealthAt: sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true},
			Owner: u.Owner, Name: u.Name,
		})
	}

	switch {
	case health == contract.HealthUnhealthy:
		msg := u.Name + " is unhealthy: " + reason

		if c.change(ctx, nil, u.Owner, contract.EventUnitHealth, u.Name, msg, set) == nil {
			c.notify(ctx, who+": "+msg)
		}
	case u.Health == contract.HealthUnhealthy:
		msg := u.Name + " is healthy again"

		if c.change(ctx, nil, u.Owner, contract.EventUnitHealth, u.Name, msg, set) == nil {
			c.notify(ctx, who+": "+msg)
		}
	default:
		_ = set(c.store.Q())
	}
}

// restart starts service u again once the wait of its restart rules has passed, or fails it when it was started again
// as often as the rules allow in their window. unhealthy says u runs; otherwise it exited.
func (s *supervisor) restart(
	ctx context.Context,
	row db.Workspace,
	u db.Unit,
	w *watch,
	rules template.RestartRules,
	why string,
	unhealthy bool,
) {
	now := time.Now()
	w.restarts = slices.DeleteFunc(w.restarts, func(at time.Time) bool { return now.Sub(at) > rules.Window })

	if len(w.restarts) >= rules.Max {
		s.giveUp(ctx, row, u, w, rules, unhealthy)

		return
	}

	if w.due.IsZero() {
		w.due = now.Add(rules.Backoff(len(w.restarts)))
	}

	if now.Before(w.due) {
		return
	}

	s.restartNow(ctx, row, u, w, rules, why, unhealthy)
}

// needsRestart reports whether unit u, as it is recorded now, still needs the restart that was due.
func needsRestart(u db.Unit, unhealthy bool) bool {
	if unhealthy {
		return u.Status == contract.UnitRunning
	}

	return u.Status == contract.UnitExited || u.Status == contract.UnitMissing
}

// tryHold takes the workspace of row and brings it in line with the machine; false when another operation holds
// it, which leaves what the caller would do to the next look.
func (c *Core) tryHold(ctx context.Context, row db.Workspace) (db.Workspace, func(), bool) {
	unlock, ok, err := state.TryLock(c.home, row.ID)
	if err != nil || !ok {
		return row, nil, false
	}

	if row, err = c.reconcileHeld(ctx, row); err != nil || row.Status == contract.StatusBroken {
		unlock()

		return row, nil, false
	}

	return row, unlock, true
}

// holdUnit is [Core.tryHold] that also returns the unit u as it is now.
func (c *Core) holdUnit(ctx context.Context, row db.Workspace, u db.Unit) (db.Workspace, db.Unit, func(), bool) {
	row, unlock, ok := c.tryHold(ctx, row)
	if !ok {
		return row, u, nil, false
	}

	u, err := c.store.Q().GetUnit(ctx, db.GetUnitParams{Owner: u.Owner, Name: u.Name})
	if err != nil {
		unlock()

		return row, u, nil, false
	}

	return row, u, unlock, true
}

// restartNow starts service u again, through the restart a user would ask for, and records it.
func (s *supervisor) restartNow(
	ctx context.Context,
	row db.Workspace,
	u db.Unit,
	w *watch,
	rules template.RestartRules,
	why string,
	unhealthy bool,
) {
	c := s.c

	row, u, unlock, ok := c.holdUnit(ctx, row, u)
	if !ok {
		return
	}
	defer unlock()

	if !needsRestart(u, unhealthy) {
		return
	}

	err := c.restartUnitHeld(ctx, row, u)

	w.restarts = append(w.restarts, time.Now())
	w.due, w.fails, w.probed = time.Time{}, 0, time.Time{}

	msg := fmt.Sprintf("%s; restarted it (%d of %d in %s)", why, len(w.restarts), rules.Max, compact(rules.Window))
	if err != nil {
		msg = fmt.Sprintf("%s; could not restart it: %v", why, err)
	}

	// Starting a unit clears what was counted, so the count comes after it.
	_ = c.change(ctx, nil, row.ID, contract.EventUnitRestarted, u.Name, msg, func(q *db.Queries) error {
		return q.SetUnitRestarted(ctx, db.SetUnitRestartedParams{
			Restarts: u.Restarts + 1, RestartedAt: sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true},
			Owner: u.Owner, Name: u.Name,
		})
	})
}

// giveUp fails service u, which its restart rules started again as often as they allow: a service that keeps
// exiting, or stays unhealthy, is not one to start again for ever. A running one stops first.
func (s *supervisor) giveUp(
	ctx context.Context,
	row db.Workspace,
	u db.Unit,
	w *watch,
	rules template.RestartRules,
	unhealthy bool,
) {
	c := s.c

	row, u, unlock, ok := c.holdUnit(ctx, row, u)
	if !ok {
		return
	}
	defer unlock()

	if !needsRestart(u, unhealthy) {
		return
	}

	if u.Status == contract.UnitRunning {
		if err := c.stopUnit(ctx, row, u); err != nil {
			return
		}
	}

	keeps := "it keeps exiting"
	if unhealthy {
		keeps = "it stays unhealthy"
	}

	msg := fmt.Sprintf("%s restarted %d times in %s; %s (lo logs %s %s, lo runs %s %s)",
		u.Name, len(w.restarts), compact(rules.Window), keeps, row.Name, u.Name, row.Name, u.Name)

	if c.setUnitStatus(ctx, nil, u, contract.UnitFailed, contract.EventUnitFailed, msg) == nil {
		c.notify(ctx, fmt.Sprintf("%s: %s failed after %d restarts in %s; %s",
			row.Name, u.Name, len(w.restarts), compact(rules.Window), keeps))
	}

	_ = c.runningStatus(ctx, row)

	*w = watch{}
}

// restartUnitHeld starts service u of row again, which the caller holds: a workspace's as a user's restart would, a
// shared instance's by stopping it and starting only it.
func (c *Core) restartUnitHeld(ctx context.Context, row db.Workspace, u db.Unit) error {
	if !strings.HasPrefix(row.ID, sharedPrefix) {
		_, err := c.restartHeld(ctx, row, contract.UpRequest{Name: row.Name, Services: []string{u.Name}})

		return err
	}

	service, ref, _ := strings.Cut(row.Name, "@")

	inst, err := c.store.Q().GetSharedInstance(
		ctx, db.GetSharedInstanceParams{Template: row.Template, Service: service, Ref: ref},
	)
	if err != nil {
		return fmt.Errorf("read shared instance %s: %w", row.Name, err)
	}

	consumer, err := c.consumerOf(ctx, inst)
	if err != nil {
		return err
	}

	cl, err := c.load(ctx, consumer)
	if err != nil {
		return err
	}

	if err = c.stopUnit(ctx, row, u); err != nil {
		return err
	}

	return c.upOneSharedHeld(ctx, inst, cl, &run{}, []string{u.Name})
}

// consumerOf is a workspace that uses shared instance inst, whose template says how the instance runs.
func (c *Core) consumerOf(ctx context.Context, inst db.SharedInstance) (db.Workspace, error) {
	users, err := c.store.Q().ListSharedUsers(ctx, inst.ID)
	if err != nil {
		return db.Workspace{}, fmt.Errorf("read users of %s: %w", inst.ID, err)
	}

	if len(users) == 0 {
		return db.Workspace{}, fmt.Errorf("no workspace uses %s@%s", inst.Service, inst.Ref)
	}

	return c.store.Q().GetWorkspaceByID(ctx, users[0].ID)
}

// compact writes a duration without its zero units: 10m, not 10m0s.
func compact(d time.Duration) string {
	text := d.String()

	if strings.HasSuffix(text, "m0s") {
		text = strings.TrimSuffix(text, "0s")
	}

	if strings.HasSuffix(text, "h0m") {
		text = strings.TrimSuffix(text, "0m")
	}

	return text
}
