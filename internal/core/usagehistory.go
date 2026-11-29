package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/docker/go-units"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

const (
	// usageKept is how long a sample counts toward its template's averages.
	usageKept = 30 * 24 * time.Hour
	// memoryEvery is how often a workspace's memory is recorded at most. The callers of RecordUsage run about this
	// often, and several of them (lo ui serve, each lo mcp) share one record.
	memoryEvery = 4 * time.Minute
	// diskEvery is how often a running workspace's worktrees and volumes are measured at most: walking a worktree
	// with its dependencies takes seconds.
	diskEvery = time.Hour
	// warmup is how long a unit runs before its memory counts: one that just started has not settled yet.
	warmup = time.Minute
)

// averages are a template's recorded averages: kind → unit → bytes.
type averages map[string]map[string]contract.UnitAverage

// RecordUsage implements [contract.Core].
func (c *Core) RecordUsage(ctx context.Context) error {
	if !c.recording.Load() {
		return nil
	}

	q := c.store.Q()

	rows, err := q.ListWorkspaces(ctx)
	if err != nil {
		return fmt.Errorf("read workspaces: %w", err)
	}

	byID := make(map[string]db.Workspace, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}

	units, err := q.ListRunningUnits(ctx)
	if err != nil {
		return fmt.Errorf("read units: %w", err)
	}

	running := map[string]bool{}

	var owned []db.Unit

	for _, u := range units {
		// Shared instances and localspace's own units belong to no workspace, so to no template.
		if _, ok := byID[u.Owner]; ok {
			running[u.Owner] = true
			owned = append(owned, u)
		}
	}

	errs := []error{c.recordMemory(ctx, byID, owned)}

	for id := range running {
		if c.due(ctx, id, contract.UsageWorktree, diskEvery) {
			errs = append(errs, c.recordDisk(ctx, byID[id]))
		}
	}

	return errors.Join(errs...)
}

// recordBeforeStop records the memory of units a down is about to stop, so a machine where no long-running command
// records still learns what its workspaces use.
func (c *Core) recordBeforeStop(ctx context.Context, row db.Workspace, units []db.Unit) {
	if c.recording.Load() {
		_ = c.recordMemory(ctx, map[string]db.Workspace{row.ID: row}, units)
	}
}

// recordBeforeRemove records what a workspace about to be removed uses, its worktrees and volumes included: the last
// chance to learn their size.
func (c *Core) recordBeforeRemove(ctx context.Context, row db.Workspace) {
	if !c.recording.Load() {
		return
	}

	if units, err := c.store.Q().ListUnits(ctx, row.ID); err == nil {
		_ = c.recordMemory(ctx, map[string]db.Workspace{row.ID: row}, units)
	}

	_ = c.recordDisk(ctx, row)
}

// recordMemory measures the units that ran long enough, of the workspaces whose memory was not recorded lately, and
// records each one's memory under its workspace's template.
func (c *Core) recordMemory(ctx context.Context, byID map[string]db.Workspace, units []db.Unit) error {
	type key struct{ engine, endpoint string }

	groups := map[key][]db.Unit{}
	due := map[string]bool{}

	for _, u := range units {
		if u.Status != contract.UnitRunning || handleOf(u) == nil || time.Since(startedAt(u)) < warmup {
			continue
		}

		isDue, seen := due[u.Owner]
		if !seen {
			isDue = c.due(ctx, u.Owner, contract.UsageMemory, memoryEvery)
			due[u.Owner] = isDue
		}

		if isDue {
			k := key{u.Engine, u.Endpoint}
			groups[k] = append(groups[k], u)
		}
	}

	var samples []db.InsertUsageSampleParams

	at := now()

	for k, us := range groups {
		_, measured, ok := c.measure(ctx, k.engine, k.endpoint, us)
		if !ok {
			continue
		}

		for _, m := range measured {
			samples = append(samples, db.InsertUsageSampleParams{
				At: at, Template: byID[m.Owner].Template, WorkspaceID: m.Owner, Unit: m.Unit,
				Kind: contract.UsageMemory, Bytes: int64(m.Memory), //nolint:gosec // resident memory fits
			})
		}
	}

	return c.insertSamples(ctx, samples)
}

// recordDisk records what a workspace's own worktrees and its resources' volumes hold now.
func (c *Core) recordDisk(ctx context.Context, row db.Workspace) error {
	sizes, err := c.dataSizes(ctx, row)
	if err != nil {
		return err
	}

	sources, err := c.store.Q().ListSources(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("read sources: %w", err)
	}

	at := now()
	samples := make([]db.InsertUsageSampleParams, 0, len(sizes)+len(sources))

	for _, s := range sizes {
		samples = append(samples, db.InsertUsageSampleParams{
			At: at, Template: row.Template, WorkspaceID: row.ID, Unit: s.Resource, Kind: contract.UsageVolume,
			Bytes: s.Bytes,
		})
	}

	for _, s := range sources {
		// Only worktrees localspace creates take disk a new workspace adds; a checkout picked by path was there.
		if s.Owned == 0 || s.Path == "" || !exists(s.Path) {
			continue
		}

		size, sizeErr := dirSize(ctx, s.Path)
		if sizeErr != nil {
			return sizeErr
		}

		samples = append(samples, db.InsertUsageSampleParams{
			At: at, Template: row.Template, WorkspaceID: row.ID, Unit: s.Repo, Kind: contract.UsageWorktree,
			Bytes: size,
		})
	}

	return c.insertSamples(ctx, samples)
}

// due reports whether workspace id's last sample of kind is older than every.
func (c *Core) due(ctx context.Context, id, kind string, every time.Duration) bool {
	last, err := c.store.Q().LastUsageSampleAt(ctx, db.LastUsageSampleAtParams{WorkspaceID: id, Kind: kind})
	if err != nil {
		return false
	}

	at, err := time.Parse(time.RFC3339, last)

	return err != nil || time.Since(at) >= every
}

// insertSamples records samples and forgets those older than usageKept.
func (c *Core) insertSamples(ctx context.Context, samples []db.InsertUsageSampleParams) error {
	if len(samples) == 0 {
		return nil
	}

	return c.store.Tx(ctx, func(q *db.Queries) error {
		for _, s := range samples {
			if err := q.InsertUsageSample(ctx, s); err != nil {
				return fmt.Errorf("record usage: %w", err)
			}
		}

		cutoff := time.Now().UTC().Add(-usageKept).Format(time.RFC3339)
		if err := q.DeleteUsageSamplesBefore(ctx, cutoff); err != nil {
			return fmt.Errorf("forget old usage: %w", err)
		}

		return nil
	})
}

// dirSize sums the sizes of the files under dir, not following symbolic links.
func dirSize(ctx context.Context, dir string) (int64, error) {
	var size int64

	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			// A file removed while walking, or one this user cannot read, is left out.
			return nil //nolint:nilerr // see above
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		if d.Type().IsRegular() {
			if info, infoErr := d.Info(); infoErr == nil {
				size += info.Size()
			}
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("measure %s: %w", dir, err)
	}

	return size, nil
}

// averages reads the recorded averages, by template.
func (c *Core) averages(ctx context.Context) (map[string]averages, error) {
	rows, err := c.store.Q().ListUsageAverages(ctx)
	if err != nil {
		return nil, fmt.Errorf("read usage: %w", err)
	}

	out := map[string]averages{}

	for _, r := range rows {
		if out[r.Template] == nil {
			out[r.Template] = averages{}
		}

		if out[r.Template][r.Kind] == nil {
			out[r.Template][r.Kind] = map[string]contract.UnitAverage{}
		}

		out[r.Template][r.Kind][r.Unit] = contract.UnitAverage{
			Unit: r.Unit, Kind: r.Kind, Average: uint64(max(r.Average, 0)), Peak: uint64(max(r.Peak, 0)),
			Samples: int(r.Samples),
		}
	}

	return out, nil
}

// templateUsage is what a workspace of template s uses on average, counting only what s still has; nil when
// nothing of it was recorded.
func templateUsage(s contract.TemplateSummary, avg averages) *contract.TemplateUsage {
	var services, resources []string
	for _, v := range s.Services {
		services = append(services, v.Name)
	}

	for _, r := range s.Resources {
		resources = append(resources, r.Name)
	}

	u := contract.TemplateUsage{Units: []contract.UnitAverage{}}

	add := func(kind string, names []string) {
		for _, n := range names {
			if a, ok := avg[kind][n]; ok {
				u.Units = append(u.Units, a)

				if kind == contract.UsageMemory {
					u.Memory += a.Average
				} else {
					u.Disk += a.Average
				}
			}
		}
	}

	add(contract.UsageMemory, append(services, resources...))
	add(contract.UsageVolume, resources)
	add(contract.UsageWorktree, s.Repos)

	if len(u.Units) == 0 {
		return nil
	}

	return &u
}

// StartNeed implements [contract.Core].
func (c *Core) StartNeed(ctx context.Context, r contract.UpRequest) (contract.StartNeed, error) {
	row, err := c.workspaceRow(ctx, c.store.Q(), r.Name)
	if err != nil {
		return contract.StartNeed{}, err
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return contract.StartNeed{}, err
	}

	services, resources, err := selection(l.t, r.Services)
	if err != nil {
		return contract.StartNeed{}, err
	}

	return c.startNeed(ctx, l, r.Services, services, resources)
}

// startNeed is what starting services and resources of l takes on average: the memory of its own units that do
// not run, and the disk of worktrees and volumes not made yet; named are the services the start was asked for.
func (c *Core) startNeed(
	ctx context.Context,
	l *loaded,
	named, services, resources []string,
) (contract.StartNeed, error) {
	need := contract.StartNeed{Workspace: l.row.Name, Template: l.row.Template}

	if !c.recording.Load() {
		return need, nil
	}

	all, err := c.averages(ctx)
	if err != nil {
		return need, err
	}

	avg := all[l.row.Template]

	for _, name := range append(ownServices(l, services), filterOwn(resources, l.units)...) {
		if s := l.units[name].Status; s != contract.UnitRunning && s != contract.UnitStarting {
			need.Memory += avg[contract.UsageMemory][name].Average
		}
	}

	for _, s := range l.sources {
		if s.Path == "" {
			need.Disk += avg[contract.UsageWorktree][s.Repo].Average
		}
	}

	for _, name := range filterOwn(resources, l.resources) {
		if l.resources[name].Status != resourceReady {
			need.Disk += avg[contract.UsageVolume][name].Average
		}
	}

	if need.Memory == 0 && need.Disk == 0 {
		return need, nil
	}

	if need.MemoryFree, need.DiskFree, err = c.free(ctx, c.home); err != nil {
		return need, err
	}

	need.Reason = shortReason(need, named)
	need.Short = need.Reason != ""

	return need, nil
}

// shortReason says what the machine is short of for need, empty when it has enough.
func shortReason(need contract.StartNeed, named []string) string {
	var short []string

	if need.Memory > need.MemoryFree {
		short = append(short, fmt.Sprintf("%s of memory on average and %s is free",
			units.BytesSize(float64(need.Memory)), units.BytesSize(float64(need.MemoryFree))))
	}

	if need.Disk > need.DiskFree {
		short = append(short, fmt.Sprintf("%s of disk on average and %s is free",
			units.BytesSize(float64(need.Disk)), units.BytesSize(float64(need.DiskFree))))
	}

	if len(short) == 0 {
		return ""
	}

	what := need.Template
	if len(named) > 0 {
		what = strings.Join(named, ", ") + " of " + what
	}

	return what + " uses " + strings.Join(short, "; it uses ")
}

// hostFree is the memory the machine has available and what the filesystem of path has free.
func hostFree(ctx context.Context, path string) (uint64, uint64, error) {
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("read memory: %w", err)
	}

	du, err := disk.UsageWithContext(ctx, path)
	if err != nil {
		return 0, 0, fmt.Errorf("read free disk of %s: %w", path, err)
	}

	return vm.Available, du.Free, nil
}

// SetUsage implements [contract.Core].
func (c *Core) SetUsage(ctx context.Context, u contract.UsageConfig) (contract.Settings, error) {
	if err := config.SaveUsage(config.UsageSettings{Record: &u.Record}); err != nil {
		return contract.Settings{}, err
	}

	c.recording.Store(u.Record)

	return c.Settings(ctx)
}
