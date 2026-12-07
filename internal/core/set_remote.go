package core

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/remote"
	"github.com/sanlilab/localspace/internal/core/state/db"
	"github.com/sanlilab/localspace/internal/core/template"
)

// remoteMoves is what a switch does to where services and resources run: the choices and attributes the workspace
// has afterwards, and which units moved.
type remoteMoves struct {
	choices map[string]remoteChoice
	attrs   map[string]map[string]string
	// changed are the units whose choice or attributes differ from what is recorded, sorted.
	changed []string
	// toRemote and toLocal are the units that move between this machine and a remote, sorted.
	toRemote, toLocal []string
}

// planMoves works out what the picks and attributes of a switch change, and refuses what cannot work: the new
// choices go through the checks of a new workspace.
func (c *Core) planMoves(
	ctx context.Context,
	l *loaded,
	p placement,
	attrs map[string]map[string]string,
) (remoteMoves, error) {
	was, wasAttrs, err := readRemoteRows(ctx, c.store.Q(), l.row.ID)
	if err != nil {
		return remoteMoves{}, err
	}

	m := remoteMoves{choices: maps.Clone(was), attrs: map[string]map[string]string{}}

	for unit := range p.local {
		delete(m.choices, unit)
	}

	maps.Copy(m.choices, p.remote)

	for unit, set := range wasAttrs {
		m.attrs[unit] = maps.Clone(set)
	}

	for _, unit := range slices.Sorted(maps.Keys(merged(was, m.choices))) {
		if was[unit] == m.choices[unit] {
			continue
		}

		m.changed = append(m.changed, unit)
		// What a workspace gave to one remote means nothing to another.
		delete(m.attrs, unit)

		if _, isAway := m.choices[unit]; isAway {
			if _, wasAway := was[unit]; !wasAway {
				m.toRemote = append(m.toRemote, unit)
			}
		} else {
			m.toLocal = append(m.toLocal, unit)
		}
	}

	for unit, set := range attrs {
		if m.attrs[unit] == nil {
			m.attrs[unit] = map[string]string{}
		}

		maps.Copy(m.attrs[unit], set)

		if !slices.Contains(m.changed, unit) {
			m.changed = append(m.changed, unit)
		}
	}

	slices.Sort(m.changed)

	return m, c.checkMoves(l, m)
}

// merged is the units that a and b between them have a choice for.
func merged(a, b map[string]remoteChoice) map[string]remoteChoice {
	out := maps.Clone(a)
	if out == nil {
		out = map[string]remoteChoice{}
	}

	maps.Copy(out, b)

	return out
}

func (c *Core) checkMoves(l *loaded, m remoteMoves) error {
	sharedNames := slices.Collect(maps.Keys(l.shared))

	for _, unit := range m.toRemote {
		if _, isShared := l.shared[unit]; isShared {
			return contract.Errorf(contract.Invalid,
				"%s runs in a shared instance here; lo new a workspace to use a remote for it", unit)
		}
	}

	if err := checkAway(l.base, placement{remote: m.choices}, sharedNames); err != nil {
		return err
	}

	uses, err := resolveUses(l.base, m.choices, m.attrs)
	if err != nil {
		return err
	}

	if err = checkAttrs(l.base, uses, m.attrs); err != nil {
		return err
	}

	return checkReads(l.base, uses)
}

// consumers are the services running here, by name, that read an attribute of a unit that moved.
func (m remoteMoves) consumers(l *loaded) []string {
	var out []string

	for _, name := range slices.Sorted(maps.Keys(l.units)) {
		if _, away := m.choices[name]; away || l.units[name].Kind != kindService {
			continue
		}

		for target := range envReads(l.base.Services[name]) {
			if slices.Contains(m.changed, target) {
				out = append(out, name)

				break
			}
		}
	}

	return out
}

// addRestarts adds to restart what the moves make start again: the services running here that read a unit that
// moved, and the services that come back to run here, when the workspace runs. It drops the services that moved
// away.
func (m remoteMoves) addRestarts(l *loaded, restart map[string]string) {
	for _, name := range m.toRemote {
		delete(restart, name)
	}

	if l.row.Status != contract.StatusUp && l.row.Status != contract.StatusPartial {
		return
	}

	for _, name := range m.consumers(l) {
		if l.units[name].Status == contract.UnitRunning {
			restart[name] = template.SwitchRestart
		}
	}

	for _, name := range m.toLocal {
		if _, isService := l.base.Services[name]; isService {
			restart[name] = template.SwitchRestart
		}
	}
}

// resources are the units that moved back to run here, that are resources.
func (m remoteMoves) resources(l *loaded) []string {
	return slices.DeleteFunc(slices.Clone(m.toLocal), func(name string) bool {
		_, isResource := l.base.Resources[name]

		return !isResource || (l.row.Status != contract.StatusUp && l.row.Status != contract.StatusPartial)
	})
}

// applyMoves stops what moved away, once life told the keepers, keeping its worktree and data, and records the new
// choices and attributes.
func (c *Core) applyMoves(ctx context.Context, life lifecycle, l *loaded, m remoteMoves) error {
	var parking, running []db.Unit

	for _, name := range m.toRemote {
		if u, ok := l.units[name]; ok {
			parking = append(parking, u)

			if stops(u, nil) {
				running = append(running, u)
			}
		}
	}

	life.stopping(ctx, running)

	for _, u := range parking {
		if err := c.parkUnit(ctx, l.row, u); err != nil {
			return err
		}
	}

	for _, unit := range m.changed {
		msg := unit + " runs here"
		if ch, away := m.choices[unit]; away {
			msg = unit + " runs on " + chosenLabel(ch)
		}

		if err := c.change(ctx, nil, l.row.ID, contract.EventRemoteChanged, unit, msg, func(q *db.Queries) error {
			return replaceRemote(ctx, q, l.row.ID, unit, m)
		}); err != nil {
			return err
		}
	}

	return c.refresh(ctx, l)
}

// chosenLabel is how a choice reads in an event: the remote's name, the workspace, or the entered URL without its
// secrets.
func chosenLabel(ch remoteChoice) string {
	if ch.workspace != "" {
		return remote.WorkspacePrefix + ch.workspace
	}

	if ch.name != "" {
		return "remote:" + ch.name
	}

	return shownURL(ch.url)
}

// replaceRemote records unit's choice and attributes as m has them, in place of what was recorded.
func replaceRemote(ctx context.Context, q *db.Queries, id, unit string, m remoteMoves) error {
	if err := q.DeleteRemoteChoice(ctx, db.DeleteRemoteChoiceParams{WorkspaceID: id, Unit: unit}); err != nil {
		return fmt.Errorf("forget the remote of %s: %w", unit, err)
	}

	if err := q.DeleteRemoteAttrs(ctx, db.DeleteRemoteAttrsParams{WorkspaceID: id, Unit: unit}); err != nil {
		return fmt.Errorf("forget the attributes of %s: %w", unit, err)
	}

	only := map[string]remoteChoice{}
	if ch, away := m.choices[unit]; away {
		only[unit] = ch
	}

	return recordRemotes(ctx, q, id, only, map[string]map[string]string{unit: m.attrs[unit]})
}

// parkUnit stops unit u and removes its container, which a unit that runs elsewhere has no use for, and keeps what
// it holds in state: its data and its row, which a move back to this machine finds again.
func (c *Core) parkUnit(ctx context.Context, row db.Workspace, u db.Unit) error {
	if err := c.stopUnit(ctx, row, u); err != nil {
		return err
	}

	h := handleOf(u)
	if h == nil {
		return nil
	}

	engine, err := c.engine(u.Engine)
	if err != nil {
		return err
	}

	if err = engine.Remove(ctx, c.engineUnit(row, u), h); err != nil {
		return err
	}

	return c.change(ctx, nil, row.ID, contract.EventUnitRemoved, u.Name, "removed "+u.Name+"; it runs elsewhere now",
		func(q *db.Queries) error {
			return q.SetUnitHandle(ctx, db.SetUnitHandleParams{Owner: row.ID, Name: u.Name})
		})
}

// prepareMoved records units for what moved back to run here, and gives the units that listen their ports.
func (c *Core) prepareMoved(ctx context.Context, l *loaded) error {
	if err := c.syncUnits(ctx, l); err != nil {
		return err
	}

	if err := c.allocatePorts(ctx, l); err != nil {
		return err
	}

	return c.reservePublicPorts(ctx, l)
}
