package core

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strconv"

	"github.com/samber/lo"
	psnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

const (
	checkoutOwner = "checkout"
	socatImage    = "alpine/socat"
)

// forwarder is what the checkouts table keeps about a forwarder: the engine that runs it and its handle.
type forwarder struct {
	Engine   string          `json:"engine"`
	Endpoint string          `json:"endpoint"`
	Handle   contract.Handle `json:"handle"`
}

// canonical is one of a workspace's canonical ports and where its unit listens on the host.
type canonical struct {
	port     int
	unit     string
	hostPort int
	loopback string
}

// Checkout implements [contract.Core]: the template's own ports forward to this workspace, taken over from the
// workspace that had them, and the template's aliases reach its services, taken from the workspace that had them,
// which keeps running.
func (c *Core) Checkout(ctx context.Context, name string, hostsOnly bool) (contract.CheckoutResult, error) {
	row, err := c.workspaceRow(ctx, name)
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	unlock, err := state.Lock(ctx, c.home, checkoutOwner)
	if err != nil {
		return contract.CheckoutResult{}, err
	}
	defer unlock()

	l, err := c.load(ctx, row)
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	ports, skipped, targets, err := c.checkoutTargets(l, hostsOnly)
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	result := contract.CheckoutResult{
		Workspace: name, Ports: []contract.CheckoutPort{}, Aliases: []contract.CheckoutAlias{}, Skipped: skipped,
	}

	if !hostsOnly {
		if result.Ports, err = c.forward(ctx, row, ports); err != nil {
			return result, err
		}
	}

	if len(targets) == 0 {
		return result, nil
	}

	if err = c.holdAliases(ctx, l, targets); err != nil {
		return result, err
	}

	for _, t := range targets {
		result.Aliases = append(result.Aliases, contract.CheckoutAlias{Host: t.host, Service: t.service})
	}

	return result, c.applyRoutes(ctx)
}

// forward makes every port forward to its unit of workspace row, after freeing every forwarder: those of the workspace
// that had the checkout and any this one had from before.
func (c *Core) forward(ctx context.Context, row db.Workspace, ports []canonical) ([]contract.CheckoutPort, error) {
	out := []contract.CheckoutPort{}

	if err := c.checkPortsFree(ctx, ports); err != nil {
		return out, err
	}

	var (
		proxy contract.Proxy
		pe    pinnedEngine
		err   error
	)

	if len(ports) > 0 {
		if proxy, err = c.proxy(); err != nil {
			return out, err
		}

		if pe, err = c.pinEngine(ctx, contract.RunContainer); err != nil {
			return out, err
		}
	}

	if err = c.releaseAll(ctx); err != nil {
		return out, err
	}

	for _, p := range ports {
		up := proxy.Upstream(p.loopback, p.hostPort)
		u := forwarderUnit(c.scoped(checkoutOwner), p.port, pe.endpoint, fmt.Sprintf("TCP:%s:%d", up.Host, up.Port))

		h, startErr := pe.engine.Start(ctx, u)
		if startErr != nil {
			return out, startErr
		}

		record, encErr := json.Marshal(forwarder{Engine: pe.name, Endpoint: pe.endpoint, Handle: h})
		if encErr != nil {
			return out, fmt.Errorf("encode forwarder handle: %w", encErr)
		}

		if err = c.store.Q().PutCheckout(ctx, db.PutCheckoutParams{
			Port: int64(p.port), WorkspaceID: row.ID, Unit: p.unit, Handle: string(record),
		}); err != nil {
			return out, fmt.Errorf("record checkout of port %d: %w", p.port, err)
		}

		out = append(out, contract.CheckoutPort{Port: p.port, Unit: p.unit})
	}

	return out, nil
}

// checkoutTargets are what a checkout of l takes: the ports to forward, those skipped, and the aliases to point at
// l's services. Only the aliases with hostsOnly. Aliases need the proxy's domain mode: without it a full checkout
// leaves them out, and one of aliases alone is refused.
func (c *Core) checkoutTargets(
	l *loaded,
	hostsOnly bool,
) ([]canonical, []contract.CheckoutConflict, []aliasTarget, error) {
	targets := aliasTargets(l)

	if c.proxySettings().Address == config.AddressIP {
		if hostsOnly {
			return nil, nil, nil, contract.Errorf(contract.Conflict,
				"aliases need the proxy in domain mode; this machine uses ip mode")
		}

		targets = nil
	}

	if hostsOnly {
		if len(targets) == 0 {
			return nil, nil, nil, contract.Errorf(contract.Conflict, "the template of %s has no aliases", l.row.Name)
		}

		return nil, nil, targets, nil
	}

	ports, skipped, err := c.canonicalPorts(l)
	if err != nil {
		return nil, nil, nil, err
	}

	if len(ports) == 0 && len(targets) == 0 {
		return nil, nil, nil, noPortsError(l, skipped)
	}

	return ports, skipped, targets, nil
}

// noPortsError is why a workspace has nothing to check out.
func noPortsError(l *loaded, skipped []contract.CheckoutConflict) error {
	if len(skipped) == 0 {
		return contract.Errorf(contract.Invalid, "workspace %s has no ports to check out", l.row.Name)
	}

	return contract.Errorf(contract.Conflict,
		"every template port of %s is one several of its units listen on; give them different ports in the "+
			"template to check them out", l.row.Name)
}

// ReleaseCheckout implements [contract.Core]: every forwarder is removed and every alias freed.
func (c *Core) ReleaseCheckout(ctx context.Context) (contract.Held, error) {
	unlock, err := state.Lock(ctx, c.home, checkoutOwner)
	if err != nil {
		return contract.Held{}, err
	}
	defer unlock()

	held, err := c.heldAll(ctx)
	if err != nil {
		return contract.Held{}, err
	}

	if err = c.releaseAll(ctx); err != nil {
		return contract.Held{}, err
	}

	if len(held.Aliases) == 0 {
		return held, nil
	}

	if err = c.store.Q().DeleteAliasHolds(ctx); err != nil {
		return contract.Held{}, fmt.Errorf("free aliases: %w", err)
	}

	return held, c.applyRoutes(ctx)
}

// Checkouts implements [contract.Core].
func (c *Core) Checkouts(ctx context.Context) (contract.Held, error) {
	return c.heldAll(ctx)
}

// CheckoutPlan implements [contract.Core]: what Checkout would forward, take from another workspace, free and
// refuse for, read without the checkout lock, since it changes nothing.
func (c *Core) CheckoutPlan(ctx context.Context, name string, hostsOnly bool) (contract.CheckoutPlan, error) {
	l, err := c.loadWorkspace(ctx, name)
	if err != nil {
		return contract.CheckoutPlan{}, err
	}

	ports, skipped, targets, err := c.checkoutTargets(l, hostsOnly)
	if err != nil {
		return contract.CheckoutPlan{}, err
	}

	plan := contract.CheckoutPlan{
		Workspace: name, Ports: []contract.PlannedPort{}, Aliases: []contract.PlannedAlias{}, Skipped: skipped,
	}

	if !hostsOnly {
		if err = c.planPorts(ctx, name, ports, &plan); err != nil {
			return plan, err
		}
	}

	if len(targets) == 0 {
		return plan, nil
	}

	plan.Aliases, plan.ReleasedAliases, err = c.planAliases(ctx, l, targets)

	return plan, err
}

// planPorts adds to plan the ports of workspace name that a checkout would forward, and the ports it frees.
func (c *Core) planPorts(ctx context.Context, name string, ports []canonical, plan *contract.CheckoutPlan) error {
	rows, err := c.store.Q().ListCheckouts(ctx)
	if err != nil {
		return fmt.Errorf("read checkouts: %w", err)
	}

	held := c.held(ctx, rows)
	byPort := lo.KeyBy(held, func(h contract.HeldPort) int { return h.Port })

	for _, p := range ports {
		planned := contract.PlannedPort{Port: p.port, Unit: p.unit}

		if h, ok := byPort[p.port]; ok {
			if h.Workspace != name || h.Unit != p.unit {
				planned.From = &h
			}

			delete(byPort, p.port)
		} else if !port.Free(ctx, p.port) {
			planned.BusyBy = listener(ctx, p.port)
		}

		plan.Ports = append(plan.Ports, planned)
	}

	for _, h := range held {
		if _, untaken := byPort[h.Port]; untaken {
			plan.Released = append(plan.Released, h)
		}
	}

	return nil
}

// held names the workspace of each checkout row.
func (c *Core) held(ctx context.Context, rows []db.Checkout) []contract.HeldPort {
	names := map[string]string{}
	out := make([]contract.HeldPort, 0, len(rows))

	for _, r := range rows {
		if _, ok := names[r.WorkspaceID]; !ok {
			names[r.WorkspaceID] = r.WorkspaceID
			if ws, err := c.store.Q().GetWorkspaceByID(ctx, r.WorkspaceID); err == nil {
				names[r.WorkspaceID] = ws.Name
			}
		}

		out = append(out, contract.HeldPort{Port: int(r.Port), Workspace: names[r.WorkspaceID], Unit: r.Unit})
	}

	return out
}

// listener names the program that listens on port p, as "postgres (pid 812)", or "another program" when this
// user may not see it.
func listener(ctx context.Context, p int) string {
	conns, err := psnet.ConnectionsWithContext(ctx, "tcp")
	if err != nil {
		return "another program"
	}

	for _, conn := range conns {
		if conn.Status != "LISTEN" || int(conn.Laddr.Port) != p || conn.Pid <= 0 {
			continue
		}

		if proc, procErr := process.NewProcessWithContext(ctx, conn.Pid); procErr == nil {
			if name, nameErr := proc.NameWithContext(ctx); nameErr == nil {
				return fmt.Sprintf("%s (pid %d)", name, conn.Pid)
			}
		}

		return fmt.Sprintf("pid %d", conn.Pid)
	}

	return "another program"
}

// releaseAll removes every forwarder.
func (c *Core) releaseAll(ctx context.Context) error {
	rows, err := c.store.Q().ListCheckouts(ctx)
	if err != nil {
		return fmt.Errorf("read checkouts: %w", err)
	}

	for _, r := range rows {
		if err = c.dropForwarder(ctx, int(r.Port)); err != nil {
			return err
		}
	}

	return nil
}

func forwarderUnit(owner string, p int, endpoint, upstream string) contract.Unit {
	u := contract.Unit{
		Owner: owner, Name: "p" + strconv.Itoa(p), Endpoint: endpoint, Image: socatImage,
		Args: []string{"TCP-LISTEN:" + strconv.Itoa(p) + ",fork,reuseaddr", upstream},
	}

	if runtime.GOOS == "linux" {
		u.HostNetwork = true
	} else {
		u.Publish = []int{p}
	}

	return u
}

// canonicalPorts are the template's ports of the services and instance resources l runs, which must be running:
// those one unit listens on, and those several do, which forward to none of them. A workspace may have none.
func (c *Core) canonicalPorts(l *loaded) ([]canonical, []contract.CheckoutConflict, error) {
	var out []canonical

	for _, name := range slices.Sorted(maps.Keys(l.units)) {
		u := l.units[name]

		p := c.ownPort(l, name, u)
		if p == 0 || !u.HostPort.Valid {
			continue
		}

		if u.Status != contract.UnitRunning {
			return nil, nil, contract.Errorf(contract.Conflict, "%s is %s; lo up %s first", name, u.Status,
				l.row.Name)
		}

		out = append(out, canonical{
			port: p, unit: name, hostPort: int(u.HostPort.Int64), loopback: cmp.Or(u.Loopback.String, loopback4),
		})
	}

	ports, shared := splitShared(out)

	return ports, shared, nil
}

// splitShared separates the ports one unit listens on from those several do; a forwarder reaches one unit.
func splitShared(all []canonical) ([]canonical, []contract.CheckoutConflict) {
	units := map[int][]string{}
	for _, p := range all {
		units[p.port] = append(units[p.port], p.unit)
	}

	ports := lo.Filter(all, func(p canonical, _ int) bool { return len(units[p.port]) == 1 })
	shared := lo.FilterMap(slices.Sorted(maps.Keys(units)), func(n, _ int) (contract.CheckoutConflict, bool) {
		return contract.CheckoutConflict{Port: n, Units: units[n]}, len(units[n]) > 1
	})

	return ports, shared
}

// checkPortsFree refuses, before anything changes, a port that something other than a checkout holds.
func (c *Core) checkPortsFree(ctx context.Context, ports []canonical) error {
	for _, p := range ports {
		_, err := c.store.Q().GetCheckout(ctx, int64(p.port))

		switch {
		case err == nil:
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("read checkouts: %w", err)
		case !port.Free(ctx, p.port):
			return contract.Errorf(contract.Conflict,
				"port %d is in use by %s, which localspace did not start; stop it to check the port out", p.port,
				listener(ctx, p.port))
		}
	}

	return nil
}

// dropForwarder removes the forwarder of port, whichever workspace it served.
func (c *Core) dropForwarder(ctx context.Context, p int) error {
	row, err := c.store.Q().GetCheckout(ctx, int64(p))
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read checkout of port %d: %w", p, err)
	}

	var f forwarder
	if err = json.Unmarshal([]byte(row.Handle), &f); err != nil {
		return fmt.Errorf("read forwarder of port %d: %w", p, err)
	}

	engine, err := c.engine(f.Engine)
	if err != nil {
		return err
	}

	u := contract.Unit{Owner: c.scoped(checkoutOwner), Name: "p" + strconv.Itoa(p), Endpoint: f.Endpoint}
	if err = engine.Remove(ctx, u, f.Handle); err != nil {
		return err
	}

	if err = c.store.Q().DeleteCheckout(ctx, int64(p)); err != nil {
		return fmt.Errorf("forget checkout of port %d: %w", p, err)
	}

	return nil
}

// checkoutKeeper keeps the forwarders that serve a workspace on the ports of its template (lo checkout).
type checkoutKeeper struct{ c *Core }

var _ contract.Releaser = checkoutKeeper{}

// Release implements [contract.Releaser]: the forwarders go while the units that they serve are still there, and
// one that does not go refuses the removal.
func (k checkoutKeeper) Release(ctx context.Context, o contract.Owner) error {
	return k.drop(ctx, o.ID)
}

// Forget implements [contract.Keeper]: a forwarder that another lo made since the release goes too.
func (k checkoutKeeper) Forget(ctx context.Context, o contract.Owner) error { return k.drop(ctx, o.ID) }

// drop removes the forwarders that serve the workspace with the ID id.
func (k checkoutKeeper) drop(ctx context.Context, id string) error {
	rows, err := k.c.store.Q().ListCheckoutsOf(ctx, id)
	if err != nil {
		return fmt.Errorf("read checkouts: %w", err)
	}

	for _, r := range rows {
		if err = k.c.dropForwarder(ctx, int(r.Port)); err != nil {
			return err
		}
	}

	return nil
}
