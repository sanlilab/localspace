package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/state/db"
)

const (
	snapshotsDir  = "snapshots"
	manifestFile  = "manifest.json"
	dumpExt       = ".dump"
	snapshotStamp = "20060102-150405"
	privateDir    = 0o700
	privateFile   = 0o600
)

var snapshotName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// snapshotRoot holds the snapshots of one workspace, a directory each: the manifest and one dump per resource.
func (c *Core) snapshotRoot(id string) string {
	return filepath.Join(c.home, snapshotsDir, id)
}

// Snapshot implements [contract.Core]: the dumps and the manifest are written into a directory of their own that
// is renamed to the snapshot's name once everything is saved, so a failed snapshot leaves nothing behind.
func (c *Core) Snapshot(ctx context.Context, r contract.SnapshotRequest) (contract.Snapshot, error) {
	row, err := c.workspaceRow(ctx, r.Workspace)
	if err != nil {
		return contract.Snapshot{}, err
	}

	now := time.Now().UTC()

	name := r.Name
	if name == "" {
		name = now.Format(snapshotStamp)
	}

	if !snapshotName.MatchString(name) {
		return contract.Snapshot{}, contract.Errorf(contract.Invalid,
			"snapshot name %q must hold lowercase letters, digits, dots, dashes and underscores", name)
	}

	h, err := c.lock(ctx, row)
	if err != nil {
		return contract.Snapshot{}, err
	}
	defer h.release()

	root := c.snapshotRoot(row.ID)
	if r.Name == "" {
		name = unusedName(root, name)
	}

	final := filepath.Join(root, name)

	if exists(final) {
		return contract.Snapshot{}, contract.Errorf(contract.Conflict,
			"workspace %s already has a snapshot %s; remove it first", row.Name, name)
	}

	l, err := c.load(ctx, row)
	if err != nil {
		return contract.Snapshot{}, err
	}

	if err = os.MkdirAll(root, privateDir); err != nil {
		return contract.Snapshot{}, fmt.Errorf("create %s: %w", root, err)
	}

	tmp, err := os.MkdirTemp(root, ".saving-")
	if err != nil {
		return contract.Snapshot{}, fmt.Errorf("create a snapshot directory: %w", err)
	}

	defer func() { _ = os.RemoveAll(tmp) }()

	snap := contract.Snapshot{Workspace: row.Name, Name: name, Created: now}

	if snap.Resources, err = c.saveResources(ctx, l, tmp, r.Resources); err != nil {
		return contract.Snapshot{}, err
	}

	if err = writeManifest(tmp, &snap); err != nil {
		return contract.Snapshot{}, err
	}

	if err = os.Rename(tmp, final); err != nil {
		return contract.Snapshot{}, fmt.Errorf("keep snapshot %s: %w", name, err)
	}

	msg := fmt.Sprintf("snapshot %s of %s saved", name, strings.Join(savedNames(snap.Resources), ", "))
	_ = c.change(ctx, nil, row.ID, contract.EventResourceSnapshot, "", msg, noop)

	return snap, nil
}

// unusedName is stamp, or stamp-2, stamp-3, ... when root already holds a snapshot of that name: unnamed snapshots
// asked for in the same second each get their own. The caller holds the workspace's lock.
func unusedName(root, stamp string) string {
	name := stamp
	for n := 2; exists(filepath.Join(root, name)); n++ {
		name = fmt.Sprintf("%s-%d", stamp, n)
	}

	return name
}

// saveResources dumps the picked resources of l (every resource when none are named) into dir, and reports each:
// saved, or skipped with the reason. It saves nothing when every resource is skipped.
func (c *Core) saveResources(
	ctx context.Context,
	l *loaded,
	dir string,
	picked []string,
) ([]contract.SnapshotResource, error) {
	names, err := pickResources(l, picked)
	if err != nil {
		return nil, err
	}

	out := make([]contract.SnapshotResource, 0, len(names))

	for _, res := range names {
		entry, saveErr := c.saveResource(ctx, l, dir, res)
		if saveErr != nil {
			return nil, saveErr
		}

		out = append(out, entry)
	}

	if len(savedNames(out)) == 0 {
		return nil, contract.Errorf(contract.Invalid, "nothing to snapshot: %s", skippedList(out))
	}

	return out, nil
}

// pickResources are the resources of l's template named in picked, sorted; all of them when picked is empty.
func pickResources(l *loaded, picked []string) ([]string, error) {
	if len(picked) == 0 {
		return slices.Sorted(maps.Keys(l.t.Resources)), nil
	}

	for _, name := range picked {
		if _, ok := l.t.Resources[name]; !ok {
			return nil, contract.Errorf(contract.NotFound, "workspace %s has no resource %s", l.row.Name, name)
		}
	}

	return slices.Compact(slices.Sorted(slices.Values(picked))), nil
}

// whyNot says why resource res of l has no data of its own to save or restore, or "" when it has.
func whyNot(l *loaded, res string) string {
	switch {
	case l.away(res):
		return "runs elsewhere in this workspace"
	case l.shared[res].isResource:
		return "belongs to a shared instance"
	}

	if _, ok := l.resources[res]; !ok {
		return "workspace has not been up yet"
	}

	return ""
}

// snapshotterOf is the provider of res's kind as a [contract.Snapshotter], or the reason it is none.
func (c *Core) snapshotterOf(l *loaded, res string) (contract.Resource, contract.Snapshotter, string) {
	provider, err := c.resource(l.resources[res].Kind)
	if err != nil {
		return nil, nil, err.Error()
	}

	snapper, ok := provider.(contract.Snapshotter)
	if !ok {
		return provider, nil, "kind " + l.resources[res].Kind + " cannot be snapshotted"
	}

	return provider, snapper, ""
}

func (c *Core) saveResource(ctx context.Context, l *loaded, dir, res string) (contract.SnapshotResource, error) {
	entry := contract.SnapshotResource{Name: res, Kind: l.t.Resources[res].Kind, Version: l.t.Resources[res].Version}

	if reason := whyNot(l, res); reason != "" {
		entry.Skipped = reason

		return entry, nil
	}

	provider, snapper, reason := c.snapshotterOf(l, res)
	if snapper == nil {
		entry.Skipped = reason

		return entry, nil
	}

	prov, err := c.liveProvision(ctx, l, res, provider)
	if err != nil {
		return entry, err
	}

	path := filepath.Join(dir, res+dumpExt)

	if err = writeFile(path, func(f *os.File) error {
		return snapper.Snapshot(ctx, l.spec(res), prov, details(l.resources[res]), f)
	}); err != nil {
		return entry, fmt.Errorf("snapshot %s: %w", res, err)
	}

	info, err := os.Stat(path)
	if err != nil {
		return entry, fmt.Errorf("read %s: %w", path, err)
	}

	entry.Bytes = info.Size()

	return entry, nil
}

func writeFile(path string, fill func(*os.File) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFile)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}

	if err = fill(f); err != nil {
		_ = f.Close()

		return err
	}

	return f.Close()
}

func savedNames(entries []contract.SnapshotResource) []string {
	var out []string

	for _, e := range entries {
		if e.Skipped == "" {
			out = append(out, e.Name)
		}
	}

	return out
}

func skippedList(entries []contract.SnapshotResource) string {
	var out []string

	for _, e := range entries {
		if e.Skipped != "" {
			out = append(out, e.Name+": "+e.Skipped)
		}
	}

	return strings.Join(out, "; ")
}

// liveProvision is where resource res of l lives now. A resource that runs a server must run it already: a
// snapshot or restore starts nothing, because a stopped server holds data that was never ready.
func (c *Core) liveProvision(
	ctx context.Context,
	l *loaded,
	res string,
	provider contract.Resource,
) (contract.Provision, error) {
	return c.provisionWith(ctx, l, res, provider, l.spec(res),
		func(engine contract.Engine, _ db.Unit, u contract.Unit, h contract.Handle) (contract.Handle, error) {
			if !running(ctx, engine, u, h) {
				return h, contract.Errorf(
					contract.Conflict,
					"resource %s does not run; run lo up %s first",
					res,
					l.row.Name,
				)
			}

			return h, nil
		})
}

func writeManifest(dir string, snap *contract.Snapshot) error {
	// Size is the dumps' bytes, which is what removing the snapshot frees.
	for _, e := range snap.Resources {
		snap.Size += e.Bytes
	}

	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the manifest: %w", err)
	}

	path := filepath.Join(dir, manifestFile)
	if err = os.WriteFile(path, data, privateFile); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

// readSnapshot reads the manifest of snapshot name of workspace row.
func (c *Core) readSnapshot(row db.Workspace, name string) (contract.Snapshot, error) {
	if !snapshotName.MatchString(name) {
		return contract.Snapshot{}, contract.Errorf(
			contract.NotFound,
			"workspace %s has no snapshot %s",
			row.Name,
			name,
		)
	}

	data, err := os.ReadFile(filepath.Join(c.snapshotRoot(row.ID), name, manifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		return contract.Snapshot{}, contract.Errorf(
			contract.NotFound,
			"workspace %s has no snapshot %s",
			row.Name,
			name,
		)
	}

	if err != nil {
		return contract.Snapshot{}, fmt.Errorf("read snapshot %s: %w", name, err)
	}

	var snap contract.Snapshot
	if err = json.Unmarshal(data, &snap); err != nil {
		return contract.Snapshot{}, fmt.Errorf("read the manifest of snapshot %s: %w", name, err)
	}

	snap.Workspace, snap.Name = row.Name, name

	return snap, nil
}

// Snapshots implements [contract.Core].
func (c *Core) Snapshots(ctx context.Context, workspace string) ([]contract.Snapshot, error) {
	var rows []db.Workspace

	if workspace == "" {
		all, err := c.store.Q().ListWorkspaces(ctx)
		if err != nil {
			return nil, fmt.Errorf("read workspaces: %w", err)
		}

		rows = all
	} else {
		row, err := c.workspaceRow(ctx, workspace)
		if err != nil {
			return nil, err
		}

		rows = []db.Workspace{row}
	}

	out := []contract.Snapshot{}

	for _, row := range rows {
		entries, err := os.ReadDir(c.snapshotRoot(row.ID))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("read the snapshots of %s: %w", row.Name, err)
		}

		for _, e := range entries {
			if snap, readErr := c.readSnapshot(row, e.Name()); readErr == nil {
				out = append(out, snap)
			}
		}
	}

	slices.SortStableFunc(out, func(a, b contract.Snapshot) int { return b.Created.Compare(a.Created) })

	return out, nil
}

// SnapshotRemove implements [contract.Core].
func (c *Core) SnapshotRemove(ctx context.Context, workspace, name string) error {
	row, err := c.workspaceRow(ctx, workspace)
	if err != nil {
		return err
	}

	h, err := c.lock(ctx, row)
	if err != nil {
		return err
	}
	defer h.release()

	if _, err = c.readSnapshot(row, name); err != nil {
		return err
	}

	if err = os.RemoveAll(filepath.Join(c.snapshotRoot(row.ID), name)); err != nil {
		return fmt.Errorf("remove snapshot %s: %w", name, err)
	}

	return nil
}

// snapshotKeeper keeps the snapshots of a workspace; see [Core.snapshotRoot].
type snapshotKeeper struct{ c *Core }

// Forget implements [contract.Keeper].
func (k snapshotKeeper) Forget(_ context.Context, o contract.Owner) error {
	return os.RemoveAll(k.c.snapshotRoot(o.ID))
}

// Restore implements [contract.Core]. Everything that can refuse does so before a service stops: the snapshot, the
// resources and where they run. The services that use the resources go down, the data is put back, and the services
// that ran start again.
func (c *Core) Restore(ctx context.Context, r contract.RestoreRequest) (contract.Snapshot, error) {
	h, err := c.hold(ctx, r.Workspace)
	if err != nil {
		return contract.Snapshot{}, err
	}
	defer h.release()

	snap, err := c.readSnapshot(h.row, r.Name)
	if err != nil {
		return snap, err
	}

	l, err := c.load(ctx, h.row)
	if err != nil {
		return snap, err
	}

	plan, err := c.planRestore(ctx, l, snap, r.Resources)
	if err != nil {
		return snap, err
	}

	if len(plan.steps) == 0 {
		return plan.result(snap), contract.Errorf(contract.Invalid, "nothing to restore: %s", skippedList(plan.skipped))
	}

	if err = c.restoreSteps(ctx, h, l, plan, snap.Name); err != nil {
		return snap, err
	}

	return plan.result(snap), nil
}

// restoreStep is one resource to put back.
type restoreStep struct {
	res     string
	dump    string
	snapper contract.Snapshotter
	prov    contract.Provision
}

// restorePlan is what a restore does: the resources it puts back, the services that use them and run now, and the
// resources it skips with their reasons.
type restorePlan struct {
	steps     []restoreStep
	consumers []string
	skipped   []contract.SnapshotResource
	restored  []contract.SnapshotResource
}

// result is snap reduced to the resources the restore put back or skipped.
func (p restorePlan) result(snap contract.Snapshot) contract.Snapshot {
	snap.Resources = append(slices.Clone(p.restored), p.skipped...)
	snap.Size = 0

	for _, e := range p.restored {
		snap.Size += e.Bytes
	}

	return snap
}

func (c *Core) planRestore(
	ctx context.Context,
	l *loaded,
	snap contract.Snapshot,
	picked []string,
) (restorePlan, error) {
	var plan restorePlan

	inSnapshot := map[string]contract.SnapshotResource{}
	for _, e := range snap.Resources {
		inSnapshot[e.Name] = e
	}

	names := picked
	if len(names) == 0 {
		names = slices.Sorted(maps.Keys(inSnapshot))
	}

	for _, res := range slices.Compact(slices.Sorted(slices.Values(names))) {
		entry, saved := inSnapshot[res]

		switch {
		case !saved:
			return plan, contract.Errorf(contract.NotFound, "snapshot %s holds no resource %s", snap.Name, res)
		case entry.Skipped != "":
			plan.skipped = append(plan.skipped, entry)

			continue
		}

		step, reason, err := c.restoreStep(ctx, l, snap, entry)
		if err != nil {
			return plan, err
		}

		if reason != "" {
			if len(picked) > 0 {
				return plan, contract.Errorf(contract.Conflict, "cannot restore %s: %s", res, reason)
			}

			entry.Skipped = reason
			plan.skipped = append(plan.skipped, entry)

			continue
		}

		plan.steps = append(plan.steps, step)
		plan.restored = append(plan.restored, entry)
	}

	plan.consumers = c.runningUsers(l, plan.restored)

	return plan, nil
}

// restoreStep prepares to put resource entry back: the reason it cannot, or where it lives.
func (c *Core) restoreStep(
	ctx context.Context,
	l *loaded,
	snap contract.Snapshot,
	entry contract.SnapshotResource,
) (restoreStep, string, error) {
	res := entry.Name
	if _, ok := l.t.Resources[res]; !ok {
		return restoreStep{}, "the template has no such resource", nil
	}

	if reason := whyNot(l, res); reason != "" {
		return restoreStep{}, reason, nil
	}

	if kind := l.resources[res].Kind; kind != entry.Kind {
		return restoreStep{}, "", contract.Errorf(contract.Conflict,
			"snapshot %s holds %s as a %s, the workspace has a %s", snap.Name, res, entry.Kind, kind)
	}

	provider, snapper, reason := c.snapshotterOf(l, res)
	if snapper == nil {
		return restoreStep{}, reason, nil
	}

	prov, err := c.liveProvision(ctx, l, res, provider)
	if err != nil {
		return restoreStep{}, "", err
	}

	dump := filepath.Join(c.snapshotRoot(l.row.ID), snap.Name, res+dumpExt)
	if !exists(dump) {
		return restoreStep{}, "", fmt.Errorf("snapshot %s lost the file of %s", snap.Name, res)
	}

	return restoreStep{res: res, dump: dump, snapper: snapper, prov: prov}, "", nil
}

// runningUsers are the services of l that run now and reach one of the restored resources.
func (c *Core) runningUsers(l *loaded, restored []contract.SnapshotResource) []string {
	var out []string

	for _, name := range slices.Sorted(maps.Keys(l.units)) {
		u := l.units[name]
		if _, isService := l.t.Services[name]; !isService || u.Status != contract.UnitRunning {
			continue
		}

		reaches := l.t.Services[name].Reaches()

		if slices.ContainsFunc(restored, func(e contract.SnapshotResource) bool { return reaches[e.Name] }) {
			out = append(out, name)
		}
	}

	return out
}

// restoreSteps stops the plan's services, puts each resource back and starts the services again.
func (c *Core) restoreSteps(ctx context.Context, h hold, l *loaded, plan restorePlan, snapshot string) error {
	row := h.row

	var restarting map[string]bool

	if len(plan.consumers) > 0 {
		if err := c.tellStopping(ctx, h, plan.consumers); err != nil {
			return err
		}

		var err error

		restarting, err = c.markRestarting(ctx, row, plan.consumers, nil)
		// However the restore ends, no unit is left reading restarting; it reads what its engine says.
		defer c.settleRestarting(context.WithoutCancel(ctx), row)

		if err != nil {
			return err
		}

		if err = c.stopHeld(ctx, h, plan.consumers); err != nil {
			return err
		}
	}

	for _, step := range plan.steps {
		if err := c.restoreOne(ctx, l, step); err != nil {
			return afterFailedRestore(err, plan)
		}

		msg := fmt.Sprintf("%s restored from snapshot %s", step.res, snapshot)
		_ = c.change(ctx, nil, row.ID, contract.EventResourceRestored, step.res, msg, noop)
	}

	if len(plan.consumers) == 0 {
		return nil
	}

	res, err := c.upHeld(ctx, h, contract.UpRequest{Name: row.Name, Services: plan.consumers}, restarting)
	if err != nil {
		return err
	}

	if len(res.Failed) > 0 {
		return fmt.Errorf("restored, but %s did not start again", strings.Join(res.Failed, ", "))
	}

	return nil
}

func afterFailedRestore(err error, plan restorePlan) error {
	if len(plan.consumers) == 0 {
		return err
	}

	return fmt.Errorf("%w; %s stay stopped, start them with lo up", err, strings.Join(plan.consumers, ", "))
}

func (c *Core) restoreOne(ctx context.Context, l *loaded, step restoreStep) error {
	f, err := os.Open(step.dump)
	if err != nil {
		return fmt.Errorf("read %s: %w", step.dump, err)
	}

	defer func() { _ = f.Close() }()

	if err = step.snapper.Restore(ctx, l.spec(step.res), step.prov, details(l.resources[step.res]), f); err != nil {
		return fmt.Errorf("restore %s: %w", step.res, err)
	}

	return nil
}
