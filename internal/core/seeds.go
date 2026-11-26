package core

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// seed runs, in service name, the seed commands of the resources it has not filled yet: after its setup, so its
// dependencies are installed, and before it starts, so it never sees an empty database. A failed
// seed fails the service and runs again on the next up.
func (c *Core) seed(ctx context.Context, ru *run, engine contract.Engine, u contract.Unit, name string) error {
	l := ru.l

	for _, res := range slices.Sorted(maps.Keys(l.t.Resources)) {
		s := l.t.Resources[res].Seed
		r, own := l.resources[res]

		if s.Run == "" || s.Service != name || !own || r.SeededAt != "" {
			continue
		}

		if err := c.seedOne(ctx, ru.emit, engine, u, r, s.Run); err != nil {
			return err
		}
	}

	return nil
}

// seedOne runs one resource's seed command in u and records that it filled the resource.
func (c *Core) seedOne(
	ctx context.Context,
	emit func(contract.Event),
	engine contract.Engine,
	u contract.Unit,
	r db.Resource,
	command string,
) error {
	_ = c.change(ctx, emit, r.Owner, contract.EventResourceSeeded, r.Name, "seeding "+r.Name+" in "+u.Name, noop)

	if err := c.runBefore(ctx, engine, u, command, "seed of "+r.Name+" in "+u.Name); err != nil {
		return err
	}

	at := time.Now().UTC().Format(time.RFC3339)

	return c.change(ctx, emit, r.Owner, contract.EventResourceSeeded, r.Name, r.Name+" seeded by "+u.Name,
		func(q *db.Queries) error {
			return q.SetResourceSeeded(ctx, db.SetResourceSeededParams{SeededAt: at, Owner: r.Owner, Name: r.Name})
		})
}

// reseed runs resource res's seed command again after lo db reset, when its workspace's sources are on disk; before
// the first up they are not, and that up seeds it.
func (c *Core) reseed(ctx context.Context, l *loaded, res string) error {
	s := l.t.Resources[res].Seed
	if s.Run == "" {
		return nil
	}

	paths := map[string]string{}

	for _, src := range l.sources {
		if src.Path == "" {
			return nil
		}

		paths[src.Repo] = src.Path
	}

	unit, ok := l.units[s.Service]
	if !ok {
		// The seeding service is a shared instance's here; the instance seeds what it owns.
		return nil
	}

	engine, err := c.engine(unit.Engine)
	if err != nil {
		return err
	}

	vars, err := c.buildEnv(ctx, l, s.Service, nil)
	if err != nil {
		return err
	}

	u := c.unitOf(&run{l: l, paths: paths}, s.Service, vars)

	return c.seedOne(ctx, nil, engine, u, l.resources[res], s.Run)
}
