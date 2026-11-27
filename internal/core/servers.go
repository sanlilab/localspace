package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/env"
	"github.com/sanlilab/localspace/internal/core/port"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// serverOwner owns the shared resource servers localspace runs; they are never stopped automatically.
const serverOwner = "server"

const serverNetwork = "localspace-servers"

const loopback4 = "127.0.0.1"

// scoped is the Docker name of a machine-wide object of this home (see [config.Scope]).
func (c *Core) scoped(name string) string { return config.Scope(c.home, name) }

// sharedServer is provider's shared server with the Docker names that belong to this home: its owner label, network
// and volumes. Another home on the machine runs its own server of the same kind under other names. State keeps the
// unscoped owner; only what Docker sees is scoped.
func (c *Core) sharedServer(provider contract.Resource, version int) (*contract.Unit, error) {
	u, err := provider.SharedServer(version)
	if err != nil || u == nil {
		return u, err
	}

	u.Owner = c.scoped(u.Owner)
	u.Network = c.scoped(u.Network)

	for i, m := range u.Mounts {
		if !m.Bind {
			u.Mounts[i].Source = c.scoped(m.Source)
		}
	}

	return u, nil
}

// userServer reads a server: setting from machine settings, such as postgres://postgres@127.0.0.1:5432.
func userServer(raw string, defaultPort int) (contract.Server, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return contract.Server{}, contract.Errorf(contract.Invalid, "server %q is not a URL such as "+
			"postgres://postgres@127.0.0.1:5432", raw)
	}

	p := defaultPort
	if u.Port() != "" {
		p, _ = strconv.Atoi(u.Port())
	}

	return contract.Server{Host: u.Hostname(), Port: p, URL: raw}, nil
}

// serverProvision is where a database-isolation resource lives: the user's server, or the shared server
// localspace runs on the engine pinned for the resource, started when it is not running.
func (c *Core) serverProvision(
	ctx context.Context,
	r db.Resource,
	unit db.Unit,
	hasUnit bool,
	provider contract.Resource,
) (contract.Provision, error) {
	if r.Server != "" {
		s, err := userServer(r.Server, provider.DefaultPort())

		return contract.Provision{Server: s}, err
	}

	if !hasUnit {
		return contract.Provision{}, fmt.Errorf("resource %s has no pinned engine", r.Name)
	}

	return c.ensureServer(ctx, unit.Engine, unit.Endpoint, provider, int(r.Version))
}

// ensureServer starts the shared server of provider's kind and major version unless it runs.
func (c *Core) ensureServer(
	ctx context.Context,
	engineName, endpoint string,
	provider contract.Resource,
	version int,
) (contract.Provision, error) {
	u, err := c.sharedServer(provider, version)
	if err != nil {
		return contract.Provision{}, err
	}

	if u == nil {
		return contract.Provision{}, contract.Errorf(contract.Invalid,
			"this resource kind has no shared server; set its server: in machine settings")
	}

	unlock, err := state.Lock(ctx, c.home, serverOwner+"-"+u.Name)
	if err != nil {
		return contract.Provision{}, err
	}
	defer unlock()

	row, err := c.store.Q().GetUnit(ctx, db.GetUnitParams{Owner: serverOwner, Name: u.Name})

	switch {
	case errors.Is(err, sql.ErrNoRows):
		row = db.Unit{Owner: serverOwner, Name: u.Name, Engine: engineName, Endpoint: endpoint}
		if err = c.store.Q().InsertUnit(ctx, db.InsertUnitParams{
			Owner: serverOwner, Name: u.Name, Kind: kindResource, Run: string(contract.RunContainer),
			Engine: engineName, Endpoint: endpoint, Status: contract.UnitStopped,
		}); err != nil {
			return contract.Provision{}, fmt.Errorf("record server %s: %w", u.Name, err)
		}
	case err != nil:
		return contract.Provision{}, fmt.Errorf("read server %s: %w", u.Name, err)
	}

	engine, err := c.engine(row.Engine)
	if err != nil {
		return contract.Provision{}, err
	}

	lo, hi, err := port.ParseRange(c.settings.Ports)
	if err != nil {
		return contract.Provision{}, err
	}

	if u.HostPort, err = port.Allocate(ctx, c.store, serverOwner, u.Name, lo, hi); err != nil {
		return contract.Provision{}, err
	}

	u.Endpoint = row.Endpoint
	h := handleOf(row)

	if !running(ctx, engine, *u, h) {
		if h, err = engine.Start(ctx, *u); err != nil {
			return contract.Provision{}, err
		}

		if err = c.recordServer(ctx, u, h); err != nil {
			return contract.Provision{}, err
		}
	}

	return contract.Provision{
		Engine: engine, Endpoint: row.Endpoint, Unit: *u, Handle: h,
		Server: contract.Server{Host: loopback4, Port: u.HostPort},
	}, nil
}

func (c *Core) recordServer(ctx context.Context, u *contract.Unit, h contract.Handle) error {
	handle, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("encode handle of %s: %w", u.Name, err)
	}

	if err = c.store.Q().SetUnitStarted(ctx, db.SetUnitStartedParams{
		Status: contract.UnitRunning, Handle: sql.NullString{String: string(handle), Valid: true},
		HostPort: sql.NullInt64{Int64: int64(u.HostPort), Valid: true},
		Loopback: sql.NullString{String: loopback4, Valid: true}, Owner: serverOwner, Name: u.Name,
	}); err != nil {
		return fmt.Errorf("record server %s: %w", u.Name, err)
	}

	return nil
}

// serverTarget is how references reach a database-isolation resource's server.
func (c *Core) serverTarget(ctx context.Context, r db.Resource, provider contract.Resource) (*env.Server, error) {
	if r.Server != "" {
		s, err := userServer(r.Server, provider.DefaultPort())
		if err != nil {
			return nil, err
		}

		return &env.Server{Host: s.Host, HostPort: s.Port}, nil
	}

	u, err := c.sharedServer(provider, int(r.Version))
	if err != nil || u == nil {
		return nil, err
	}

	row, err := c.store.Q().GetUnit(ctx, db.GetUnitParams{Owner: serverOwner, Name: u.Name})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("read server %s: %w", u.Name, err)
	}

	return &env.Server{Alias: u.Name, Port: u.Port, Host: loopback4, HostPort: int(row.HostPort.Int64)}, nil
}
