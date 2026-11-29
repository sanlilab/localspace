package core

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// DBReset implements [contract.Core]: an instance's server is removed with its data and started again from the
// seed; a database is dropped and cloned again.
func (c *Core) DBReset(ctx context.Context, name, res string) (contract.ResourceState, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return contract.ResourceState{}, err
	}

	unlock, err := state.Lock(ctx, c.home, row.ID)
	if err != nil {
		return contract.ResourceState{}, err
	}
	defer unlock()

	l, err := c.load(ctx, row)
	if err != nil {
		return contract.ResourceState{}, err
	}

	r, ok := l.resources[res]
	if !ok {
		return contract.ResourceState{}, contract.Errorf(
			contract.NotFound,
			"workspace %s has no resource %s",
			name,
			res,
		)
	}

	if err = c.wipe(ctx, l, r); err != nil {
		return contract.ResourceState{}, err
	}

	// The data is gone, so is what a seed command put there.
	if err = c.store.Q().SetResourceSeeded(ctx, db.SetResourceSeededParams{Owner: r.Owner, Name: res}); err != nil {
		return contract.ResourceState{}, err
	}

	if err = c.refresh(ctx, l); err != nil {
		return contract.ResourceState{}, err
	}

	ru := &run{l: l, emit: func(contract.Event) {}, causes: map[string]error{}, paths: map[string]string{}}
	c.startResource(ctx, ru, res)

	if cause := ru.causes[res]; cause != nil {
		return contract.ResourceState{}, cause
	}

	if err = c.reseed(ctx, l, res); err != nil {
		return contract.ResourceState{}, err
	}

	ws, err := c.view(ctx, row)
	if err != nil {
		return contract.ResourceState{}, err
	}

	for _, rs := range ws.Resources {
		if rs.Name == res {
			return rs, nil
		}
	}

	return contract.ResourceState{}, fmt.Errorf("resource %s vanished", res)
}

// wipe removes a resource's data: the instance's container and volumes, or the database on its server.
func (c *Core) wipe(ctx context.Context, l *loaded, r db.Resource) error {
	provider, err := c.resource(r.Kind)
	if err != nil {
		return err
	}

	spec := l.spec(r.Name)
	unit, hasUnit := l.units[r.Name]

	if spec.Isolation == contract.Database {
		prov, provErr := c.serverProvision(ctx, r, unit, hasUnit, provider)
		if provErr != nil {
			return provErr
		}

		return provider.Drop(ctx, spec, prov, details(r))
	}

	engine, err := c.engine(unit.Engine)
	if err != nil {
		return err
	}

	if h := handleOf(unit); h != nil {
		if err = engine.Remove(ctx, c.engineUnit(l.row, unit), h); err != nil {
			return err
		}
	}

	for _, v := range c.volumesOf(provider, spec) {
		if err = engine.RemoveVolume(ctx, unit.Endpoint, r.Owner, v); err != nil {
			return err
		}
	}

	return c.change(ctx, nil, r.Owner, contract.EventResourceDropped, r.Name, "reset "+r.Name,
		func(q *db.Queries) error {
			if resErr := q.SetResourceProvided(ctx, db.SetResourceProvidedParams{
				Details: "{}", Status: contract.UnitStopped, Owner: r.Owner, Name: r.Name,
			}); resErr != nil {
				return resErr
			}

			return q.SetUnitStatus(ctx, db.SetUnitStatusParams{
				Status: contract.UnitStopped, Owner: r.Owner, Name: r.Name,
			})
		})
}

// volumesOf names the volumes that hold an instance resource's data: its server's volume mounts, or, for a resource
// that runs nothing (a volume), the one volume named after it.
func (c *Core) volumesOf(provider contract.Resource, spec contract.ResourceSpec) []string {
	u, err := provider.Instance(spec, c.home)
	if err != nil || u == nil {
		return []string{contract.UnitName(spec.Owner, spec.Name)}
	}

	var volumes []string

	for _, m := range u.Mounts {
		if !m.Bind {
			volumes = append(volumes, m.Source)
		}
	}

	return volumes
}

// DataSizes implements [contract.Core]: each instance resource's volumes, measured by its pinned engine when that
// engine can; every engine and endpoint is asked once.
func (c *Core) DataSizes(ctx context.Context, name string) ([]contract.DataSize, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return nil, err
	}

	return c.dataSizes(ctx, row)
}

// dataSizes is [Core.DataSizes] of the workspace row.
func (c *Core) dataSizes(ctx context.Context, row db.Workspace) ([]contract.DataSize, error) {
	l, err := c.load(ctx, row)
	if err != nil {
		return nil, err
	}

	measured := map[string]map[string]int64{} // engine and endpoint → volume → bytes
	out := []contract.DataSize{}

	for _, res := range slices.Sorted(maps.Keys(l.resources)) {
		r, unit := l.resources[res], l.units[res]
		spec := l.spec(res)

		provider, provErr := c.resource(r.Kind)
		if provErr != nil || spec.Isolation != contract.Instance {
			continue
		}

		sizes, sizeErr := c.volumeSizes(ctx, measured, unit)
		if sizeErr != nil {
			return nil, sizeErr
		}

		if sizes == nil {
			continue
		}

		ds := contract.DataSize{Resource: res}
		for _, v := range c.volumesOf(provider, spec) {
			ds.Bytes += sizes[v]
		}

		out = append(out, ds)
	}

	return out, nil
}

// volumeSizes is the volume sizes of unit's engine and endpoint, measured once per call of DataSizes; nil when the
// engine cannot measure its volumes.
func (c *Core) volumeSizes(
	ctx context.Context,
	measured map[string]map[string]int64,
	unit db.Unit,
) (map[string]int64, error) {
	key := unit.Engine + "\x00" + unit.Endpoint
	if sizes, ok := measured[key]; ok {
		return sizes, nil
	}

	engine, err := c.engine(unit.Engine)
	if err != nil {
		return nil, err
	}

	var sizes map[string]int64

	if sizer, ok := engine.(contract.VolumeSizer); ok {
		if sizes, err = sizer.VolumeSizes(ctx, unit.Endpoint); err != nil {
			return nil, err
		}
	}

	measured[key] = sizes

	return sizes, nil
}

// Exec implements [contract.Core]: argv runs in the service's directory with its env, or in its container.
func (c *Core) Exec(ctx context.Context, name, svc string, argv []string, stdio contract.Stdio) (int, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), name)
	if err != nil {
		return 0, err
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return 0, err
	}

	if _, ok := l.t.Services[svc]; !ok {
		return 0, contract.Errorf(contract.NotFound, "workspace %s has no service %s", name, svc)
	}

	unit, own := l.units[svc]
	if p, shared := l.shared[svc]; !own && shared {
		return 0, contract.Errorf(contract.Invalid,
			"%s is the shared instance %s@%s; it runs outside workspace %s", svc, svc, p.instance.Ref, name)
	}

	engine, err := c.engine(unit.Engine)
	if err != nil {
		return 0, err
	}

	vars, err := c.buildEnv(ctx, l, svc, nil)
	if err != nil {
		return 0, err
	}

	paths := map[string]string{}

	for _, s := range l.sources {
		if s.Path == "" {
			return 0, contract.Errorf(contract.Conflict, "workspace %s has not been up yet; run lo up %s", name, name)
		}

		paths[s.Repo] = s.Path
	}

	u := c.unitOf(&run{l: l, paths: paths}, svc, vars)

	return engine.Exec(ctx, u, handleOf(unit), argv, stdio)
}
