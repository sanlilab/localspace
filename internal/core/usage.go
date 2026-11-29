package core

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

// hostWindow is how long the host's CPU is watched; engines measure their units over about as long.
const hostWindow = time.Second

// Usage implements [contract.Core]: every running unit measured by its engine, at the same time as the host. An
// engine that cannot measure (not a Stater, or not answering) leaves its units out rather than failing the sample.
func (c *Core) Usage(ctx context.Context) (contract.Usage, error) {
	units, err := c.store.Q().ListRunningUnits(ctx)
	if err != nil {
		return contract.Usage{}, fmt.Errorf("read units: %w", err)
	}

	usage := contract.Usage{At: time.Now().UTC()}

	var (
		wg      sync.WaitGroup
		hostErr error
	)

	wg.Go(func() { usage.Host, hostErr = hostUsage(ctx) })

	usage.Engines, usage.Units = c.measureAll(ctx, units)

	wg.Wait()

	if hostErr != nil {
		return contract.Usage{}, hostErr
	}

	slices.SortFunc(usage.Engines, func(a, b contract.EngineUsage) int {
		return cmp.Or(cmp.Compare(a.Engine, b.Engine), cmp.Compare(a.Endpoint, b.Endpoint))
	})
	slices.SortFunc(usage.Units, func(a, b contract.UnitUsage) int {
		return cmp.Or(cmp.Compare(a.Owner, b.Owner), cmp.Compare(a.Unit, b.Unit))
	})

	return usage, nil
}

// measureAll groups units by engine endpoint and measures every group at the same time. The results are unordered.
func (c *Core) measureAll(ctx context.Context, units []db.Unit) ([]contract.EngineUsage, []contract.UnitUsage) {
	type key struct{ engine, endpoint string }

	groups := map[key][]db.Unit{}
	for _, u := range units {
		k := key{u.Engine, u.Endpoint}
		groups[k] = append(groups[k], u)
	}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		engines = []contract.EngineUsage{}
		out     = []contract.UnitUsage{}
	)

	for k, us := range groups {
		wg.Go(func() {
			eu, measured, ok := c.measure(ctx, k.engine, k.endpoint, us)
			if !ok {
				return
			}

			mu.Lock()
			defer mu.Unlock()

			engines = append(engines, eu)
			out = append(out, measured...)
		})
	}

	wg.Wait()

	return engines, out
}

// measure asks one engine endpoint for its units' stats and its capacity.
func (c *Core) measure(
	ctx context.Context,
	engine, endpoint string,
	units []db.Unit,
) (contract.EngineUsage, []contract.UnitUsage, bool) {
	e, err := c.engine(engine)
	if err != nil {
		return contract.EngineUsage{}, nil, false
	}

	stater, ok := e.(contract.Stater)
	if !ok {
		return contract.EngineUsage{}, nil, false
	}

	handles := make([]contract.Handle, len(units))
	for i, u := range units {
		handles[i] = handleOf(u)
	}

	stats, err := stater.Stats(ctx, endpoint, handles)
	if err != nil && len(stats) == 0 {
		return contract.EngineUsage{}, nil, false
	}

	eu := contract.EngineUsage{Engine: engine, Endpoint: endpoint, Capacity: c.capacity(ctx, stater, engine, endpoint)}
	out := make([]contract.UnitUsage, 0, len(stats))

	for i, s := range stats {
		eu.CPU += s.CPU
		eu.Memory += s.Memory
		out = append(out, contract.UnitUsage{
			Owner: units[i].Owner, Unit: units[i].Name, CPU: s.CPU, Memory: s.Memory, MemoryLimit: s.MemoryLimit,
		})
	}

	return eu, out, true
}

// capacity is an engine endpoint's capacity, asked once per process.
func (c *Core) capacity(ctx context.Context, s contract.Stater, engine, endpoint string) contract.Capacity {
	k := engine + " " + endpoint
	if v, ok := c.capacities.Load(k); ok {
		if cached, isCap := v.(contract.Capacity); isCap {
			return cached
		}
	}

	got, err := s.Capacity(ctx, endpoint)
	if err == nil {
		c.capacities.Store(k, got)
	}

	return got
}

// hostUsage measures the machine's CPU over hostWindow and its memory.
func hostUsage(ctx context.Context) (contract.HostUsage, error) {
	cpus, err := cpu.CountsWithContext(ctx, true)
	if err != nil {
		return contract.HostUsage{}, fmt.Errorf("count CPUs: %w", err)
	}

	busy, err := cpu.PercentWithContext(ctx, hostWindow, false)
	if err != nil || len(busy) == 0 {
		return contract.HostUsage{}, fmt.Errorf("measure CPU: %w", err)
	}

	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return contract.HostUsage{}, fmt.Errorf("read memory: %w", err)
	}

	return contract.HostUsage{CPUs: cpus, CPU: busy[0], Memory: vm.Used, MemoryTotal: vm.Total}, nil
}
