package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strconv"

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
// workspace that had them.
func (c *Core) Checkout(ctx context.Context, name string) (contract.CheckoutResult, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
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

	ports, skipped, err := c.canonicalPorts(l)
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	if err = c.checkPortsFree(ctx, ports); err != nil {
		return contract.CheckoutResult{}, err
	}

	proxy, err := c.proxy()
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	engineName, endpoint, err := c.pinEngine(ctx, contract.RunContainer)
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	engine, err := c.engine(engineName)
	if err != nil {
		return contract.CheckoutResult{}, err
	}

	// One workspace holds the checkout: every forwarder is released first, those of the workspace that had it and
	// any this one had from before.
	if _, err = c.releaseAll(ctx); err != nil {
		return contract.CheckoutResult{}, err
	}

	result := contract.CheckoutResult{Workspace: name, Ports: []contract.CheckoutPort{}, Skipped: skipped}

	for _, p := range ports {
		up := proxy.Upstream(p.loopback, p.hostPort)
		u := forwarderUnit(c.scoped(checkoutOwner), p.port, endpoint, fmt.Sprintf("TCP:%s:%d", up.Host, up.Port))

		h, startErr := engine.Start(ctx, u)
		if startErr != nil {
			return result, startErr
		}

		record, encErr := json.Marshal(forwarder{Engine: engineName, Endpoint: endpoint, Handle: h})
		if encErr != nil {
			return result, fmt.Errorf("encode forwarder handle: %w", encErr)
		}

		if err = c.store.Q().PutCheckout(ctx, db.PutCheckoutParams{
			Port: int64(p.port), WorkspaceID: row.ID, Unit: p.unit, Handle: string(record),
		}); err != nil {
			return result, fmt.Errorf("record checkout of port %d: %w", p.port, err)
		}

		result.Ports = append(result.Ports, contract.CheckoutPort{Port: p.port, Unit: p.unit})
	}

	return result, nil
}

// ReleaseCheckout implements [contract.Core].
func (c *Core) ReleaseCheckout(ctx context.Context) (contract.CheckoutResult, error) {
	unlock, err := state.Lock(ctx, c.home, checkoutOwner)
	if err != nil {
		return contract.CheckoutResult{}, err
	}
	defer unlock()

	released, err := c.releaseAll(ctx)
	result := contract.CheckoutResult{Ports: []contract.CheckoutPort{}}

	for _, r := range released {
		result.Ports = append(result.Ports, contract.CheckoutPort{Port: int(r.Port), Unit: r.Unit})

		if ws, getErr := c.store.Q().GetWorkspaceByID(ctx, r.WorkspaceID); getErr == nil {
			result.Workspace = ws.Name
		}
	}

	return result, err
}

// releaseAll removes every forwarder and returns what they forwarded.
func (c *Core) releaseAll(ctx context.Context) ([]db.Checkout, error) {
	rows, err := c.store.Q().ListCheckouts(ctx)
	if err != nil {
		return nil, fmt.Errorf("read checkouts: %w", err)
	}

	for i, r := range rows {
		if err = c.dropForwarder(ctx, int(r.Port)); err != nil {
			return rows[:i], err
		}
	}

	return rows, nil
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
// those one unit listens on, and those several do, which forward to none of them.
func (c *Core) canonicalPorts(l *loaded) ([]canonical, []contract.CheckoutConflict, error) {
	var out []canonical

	for _, name := range slices.Sorted(maps.Keys(l.units)) {
		u := l.units[name]
		p := 0

		switch {
		case u.Kind == kindService:
			p = l.t.Services[name].Port
		case l.resources[name].Isolation == string(contract.Instance):
			if provider, err := c.resource(l.resources[name].Kind); err == nil {
				p = provider.DefaultPort()
			}
		}

		if p == 0 || !u.HostPort.Valid {
			continue
		}

		if u.Status != contract.UnitRunning {
			return nil, nil, contract.Errorf(contract.Conflict, "%s is %s; lo up %s first", name, u.Status,
				l.row.Name)
		}

		loopback := u.Loopback.String
		if loopback == "" {
			loopback = loopback4
		}

		out = append(out, canonical{port: p, unit: name, hostPort: int(u.HostPort.Int64), loopback: loopback})
	}

	if len(out) == 0 {
		return nil, nil, contract.Errorf(contract.Invalid, "workspace %s has no ports to check out", l.row.Name)
	}

	ports, shared := splitShared(out)
	if len(ports) == 0 {
		return nil, nil, contract.Errorf(contract.Conflict,
			"every template port of %s is one several of its units listen on; give them different ports in the "+
				"template to check them out", l.row.Name)
	}

	return ports, shared, nil
}

// splitShared separates the ports one unit listens on from those several do; a forwarder reaches one unit.
func splitShared(all []canonical) ([]canonical, []contract.CheckoutConflict) {
	units := map[int][]string{}
	for _, p := range all {
		units[p.port] = append(units[p.port], p.unit)
	}

	var (
		ports  []canonical
		shared []contract.CheckoutConflict
	)

	for _, p := range all {
		if len(units[p.port]) == 1 {
			ports = append(ports, p)
		}
	}

	for _, n := range slices.Sorted(maps.Keys(units)) {
		if len(units[n]) > 1 {
			shared = append(shared, contract.CheckoutConflict{Port: n, Units: units[n]})
		}
	}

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
			return contract.Errorf(contract.Conflict, "port %d is in use by something localspace did not start",
				p.port)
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

// dropCheckouts removes the forwarders that serve a workspace.
func (c *Core) dropCheckouts(ctx context.Context, workspaceID string) error {
	rows, err := c.store.Q().ListCheckoutsOf(ctx, workspaceID)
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
