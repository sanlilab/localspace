package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/docker/go-units"
	"github.com/samber/lo"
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

func (c *Core) recording() bool {
	return c.settings.Get().Usage.Records()
}

// RecordUsage implements [contract.Core].
func (c *Core) RecordUsage(ctx context.Context) error {
	if !c.recording() {
		return nil
	}

	q := c.store.Q()

	rows, err := q.ListWorkspaces(ctx)
	if err != nil {
		return fmt.Errorf("read workspaces: %w", err)
	}

	byID := lo.KeyBy(rows, func(r db.Workspace) string { return r.ID })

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

// usageKeeper takes the last measures of a workspace before lo down and lo rm stop its units and before it goes, so
// a machine where no long-running command records still learns what its workspaces use. A shared instance belongs to
// no template, so nothing of one is recorded, as in [Core.RecordUsage].
type usageKeeper struct{ c *Core }

var (
	_ contract.StopObserver = usageKeeper{}
	_ contract.Releaser     = usageKeeper{}
)

// Stopping implements [contract.StopObserver]: the memory of the units that are about to stop.
func (k usageKeeper) Stopping(ctx context.Context, o contract.Owner, units []string) {
	row, ok := k.workspace(ctx, o)
	if !ok {
		return
	}

	all, err := k.c.store.Q().ListUnits(ctx, o.ID)
	if err != nil {
		return
	}

	stopping := lo.Filter(all, func(u db.Unit, _ int) bool { return slices.Contains(units, u.Name) })
	_ = k.c.recordMemory(ctx, map[string]db.Workspace{row.ID: row}, stopping)
}

// Release implements [contract.Releaser]: what the worktrees and volumes of the workspace hold, the last chance to
// learn their size. It refuses no removal.
func (k usageKeeper) Release(ctx context.Context, o contract.Owner) error {
	if row, ok := k.workspace(ctx, o); ok {
		_ = k.c.recordDisk(ctx, row)
	}

	return nil
}

// Forget implements [contract.Keeper]. The samples stay: the averages of the template are made of them.
func (usageKeeper) Forget(context.Context, contract.Owner) error { return nil }

// workspace is the row of o while usage is recorded; none for a shared instance.
func (k usageKeeper) workspace(ctx context.Context, o contract.Owner) (db.Workspace, bool) {
	if o.Shared || !k.c.recording() {
		return db.Workspace{}, false
	}

	row, err := k.c.store.Q().GetWorkspaceByID(ctx, o.ID)

	return row, err == nil
}

// recordMemory measures the units that ran long enough, of the workspaces whose memory was not recorded lately, and
// records each one's memory under its workspace's template.
func (c *Core) recordMemory(ctx context.Context, byID map[string]db.Workspace, units []db.Unit) error {
	var owned []db.Unit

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
			owned = append(owned, u)
		}
	}

	_, measured := c.measureAll(ctx, owned)
	samples := make([]db.InsertUsageSampleParams, 0, len(measured))
	at := now()

	for _, m := range measured {
		samples = append(samples, db.InsertUsageSampleParams{
			At: at, Template: byID[m.Owner].Template, WorkspaceID: m.Owner, Unit: m.Unit,
			Kind: contract.UsageMemory, Bytes: int64(m.Memory), //nolint:gosec // resident memory fits
		})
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

// due reports whether workspace id has no sample of kind newer than every.
func (c *Core) due(ctx context.Context, id, kind string, every time.Duration) bool {
	cutoff := time.Now().UTC().Add(-every).Format(time.RFC3339)

	recent, err := c.store.Q().HasUsageSampleSince(
		ctx, db.HasUsageSampleSinceParams{WorkspaceID: id, Kind: kind, At: cutoff})

	return err == nil && !recent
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
	if !c.recording() {
		return map[string]averages{}, nil // with recording off nothing is shown or asked
	}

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
	u := contract.TemplateUsage{Units: []contract.UnitAverage{}}

	// take adds what was recorded of a unit to the usage and returns its average.
	take := func(kind, name string) uint64 {
		a, ok := avg[kind][name]
		if ok {
			u.Units = append(u.Units, a)
		}

		return a.Average
	}

	for _, v := range s.Services {
		u.Memory += take(contract.UsageMemory, v.Name)
	}

	for _, r := range s.Resources {
		u.Memory += take(contract.UsageMemory, r.Name)
	}

	for _, r := range s.Resources {
		u.Disk += take(contract.UsageVolume, r.Name)
	}

	for _, repo := range s.Repos {
		u.Disk += take(contract.UsageWorktree, repo)
	}

	if len(u.Units) == 0 {
		return nil
	}

	return &u
}

// StartNeed implements [contract.Core].
func (c *Core) StartNeed(ctx context.Context, r contract.UpRequest) (contract.StartNeed, error) {
	l, err := c.loadWorkspace(ctx, r.Name)
	if err != nil {
		return contract.StartNeed{}, err
	}

	// What a service the workspace does not have yet takes is not known before it is added.
	named := lo.Without(r.Services, absent(l.base, l.full)...)
	if len(named) == 0 && len(r.Services) > 0 {
		return contract.StartNeed{Workspace: l.row.Name, Template: l.row.Template}, nil
	}

	services, resources, err := selection(l.t, named)
	if err != nil {
		return contract.StartNeed{}, err
	}

	return c.startNeed(ctx, l, named, services, resources)
}

// startNeed is what starting services and resources of l takes on average: the memory of its own units that do
// not run, and the disk of worktrees and volumes not made yet; named are the services the start was asked for.
func (c *Core) startNeed(
	ctx context.Context,
	l *loaded,
	named, services, resources []string,
) (contract.StartNeed, error) {
	need := contract.StartNeed{Workspace: l.row.Name, Template: l.row.Template}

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

	for _, r := range []struct {
		what       string
		need, free uint64
	}{{"memory", need.Memory, need.MemoryFree}, {"disk", need.Disk, need.DiskFree}} {
		if r.need > r.free {
			short = append(short, fmt.Sprintf("%s of %s on average and %s is free",
				bytesSize(r.need), r.what, bytesSize(r.free)))
		}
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

func bytesSize(n uint64) string { return units.BytesSize(float64(n)) }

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
	if err := c.settings.SaveUsage(config.UsageSettings{Record: &u.Record}); err != nil {
		return contract.Settings{}, err
	}

	return c.Settings(ctx)
}
