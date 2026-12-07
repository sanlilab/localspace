package core_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core"
)

// heardKeeper is a keeper of a module that tells heard each step it hears of, and fails a step with the error set
// for it.
type heardKeeper struct {
	heard   func(step string, o contract.Owner, units []string)
	release error
	forget  error
}

func (k heardKeeper) Stopping(_ context.Context, o contract.Owner, units []string) {
	k.heard("stopping", o, units)
}

func (k heardKeeper) Release(_ context.Context, o contract.Owner) error {
	k.heard("release", o, nil)

	return k.release
}

func (k heardKeeper) Forget(_ context.Context, o contract.Owner) error {
	k.heard("forget", o, nil)

	return k.forget
}

// provideKeeper provides k as the keeper name of a module, as a module's Register does.
func provideKeeper(i do.Injector, name string, k contract.Keeper) {
	do.ProvideNamedValue(i, contract.KeeperPrefix+name, k)
}

// A module joins the life of a workspace by providing a keeper, also one that a plugin installed while lo runs
// provides. The keeper hears of a stop with the units that stop. It hears of a removal three times: while the
// workspace is whole, as its units are about to go, and when only its records are left, which a keeper can still
// read.
func TestAKeeperOfAModuleHearsOfAStopAndOfARemoval(t *testing.T) {
	t.Parallel()

	i := withProcessEngine()
	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "app")))
	ctx := t.Context()

	created, err := c.New(ctx, contract.NewRequest{Name: "shop-a", Template: "shopping"})
	if err != nil {
		t.Fatal(err)
	}

	want := contract.Owner{ID: created.ID, Name: "shop-a", Slug: "shop-a"}

	var (
		worktree string
		heard    []string
	)

	provideKeeper(i, "probe", heardKeeper{heard: func(step string, o contract.Owner, units []string) {
		if o != want {
			t.Errorf("%s of %+v, want %+v", step, o, want)
		}

		_, getErr := c.Get(ctx, o.Name)
		_, statErr := os.Stat(worktree)
		heard = append(heard, fmt.Sprintf("%s %v worktree=%v recorded=%v", step, units, statErr == nil, getErr == nil))
	}})

	down := func() {
		t.Helper()

		if _, downErr := c.Down(ctx, "shop-a", nil, false); downErr != nil {
			t.Fatal(downErr)
		}
	}

	if down(); len(heard) != 0 {
		t.Fatalf("a down of a workspace that never started told the keeper %q, want nothing: no unit stops", heard)
	}

	upAll(t, c, "shop-a")

	ws, err := c.Get(ctx, "shop-a")
	if err != nil {
		t.Fatal(err)
	}

	worktree = ws.Sources[0].Path

	if down(); !slices.Equal(heard, []string{"stopping [app] worktree=true recorded=true"}) {
		t.Fatalf("a down told the keeper %q, want the stop of app", heard)
	}

	upAll(t, c, "shop-a")

	heard = nil

	// A restart tells the keeper once, before the units stop, as a down does.
	if _, err = c.Restart(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(heard, []string{"stopping [app] worktree=true recorded=true"}) {
		t.Fatalf("a restart told the keeper %q, want the stop of app once", heard)
	}

	heard = nil

	if _, err = c.Remove(ctx, "shop-a", false); err != nil {
		t.Fatal(err)
	}

	if want := []string{
		"release [] worktree=true recorded=true",
		"stopping [app] worktree=true recorded=true",
		"forget [] worktree=false recorded=true",
	}; !slices.Equal(heard, want) {
		t.Errorf("a removal told the keeper %q, want %q", heard, want)
	}

	if _, err = c.Get(ctx, "shop-a"); err == nil {
		t.Error("the workspace is still recorded after the removal")
	}
}

// The keepers of modules hear of each step by name, and before lo's own: a module's keeper still finds what lo keeps
// for the workspace, here its snapshots.
func TestKeepersOfModulesHearOfAStepByNameAndBeforeLosOwn(t *testing.T) {
	t.Parallel()

	i := do.New()
	c, home := shopWithASnapshot(t, i)

	var heard []string

	for _, name := range []string{"b", "a"} {
		provideKeeper(i, name, heardKeeper{heard: func(step string, o contract.Owner, _ []string) {
			_, statErr := os.Stat(filepath.Join(home, "snapshots", o.ID))
			heard = append(heard, fmt.Sprintf("%s %s snapshots=%v", name, step, statErr == nil))
		}})
	}

	if _, err := c.Remove(t.Context(), "shop-a", false); err != nil {
		t.Fatal(err)
	}

	if want := []string{
		"a release snapshots=true", "b release snapshots=true",
		"a stopping snapshots=true", "b stopping snapshots=true",
		"a forget snapshots=true", "b forget snapshots=true",
	}; !slices.Equal(heard, want) {
		t.Errorf("the removal told the keepers %q, want %q", heard, want)
	}
}

// A keeper that refuses a removal keeps the workspace as it was, with --force too: its front still runs and the
// checkout still holds its port, as lo lets go of nothing before the keepers of every module agreed.
func TestAKeeperThatRefusesARemovalKeepsTheWorkspaceWhole(t *testing.T) {
	t.Parallel()

	s := newAliasShop(t)
	s.checkout("shop-2", false)

	inUse := errors.New("the tunnel of the workspace is in use")
	provideKeeper(s.i, "tunnel", heardKeeper{heard: func(string, contract.Owner, []string) {}, release: inUse})

	for _, force := range []bool{false, true} {
		_, err := s.c.Remove(t.Context(), "shop-2", force)
		if !errors.Is(err, inUse) || !strings.Contains(err.Error(), "keeper.tunnel: ") {
			t.Fatalf("removal with force %v: %v, want the refusal of keeper.tunnel", force, err)
		}

		held, err := s.c.Checkouts(t.Context())
		if err != nil || len(held.Ports) != 1 {
			t.Errorf(
				"after the refused removal with force %v the checkout holds %+v (%v), want its port",
				force,
				held,
				err,
			)
		}

		units, err := s.store.Q().ListUnits(t.Context(), s.ids["shop-2"])
		if err != nil || len(units) != 1 || units[0].Status != contract.UnitRunning {
			t.Errorf(
				"after the refused removal with force %v: units %+v (%v), want the front running",
				force,
				units,
				err,
			)
		}

		s.wantAlias("shop-2")
	}
}

// A keeper that cannot forget a workspace does not keep it: the workspace is removed, the proxy drops its routes and
// every other keeper forgets it. The removal is returned, with what the keeper left, and fails as unavailable: a
// conflict would offer to remove the workspace again with force, and it is gone already.
func TestAKeeperThatCannotForgetDoesNotKeepTheWorkspace(t *testing.T) {
	t.Parallel()

	s := newAliasShop(t)
	s.checkout("shop-2", true)

	denied := contract.Errorf(contract.Conflict, "the cache of the workspace is in use")
	provideKeeper(s.i, "cache", heardKeeper{heard: func(string, contract.Owner, []string) {}, forget: denied})

	var after []string

	provideKeeper(s.i, "later", heardKeeper{heard: func(step string, _ contract.Owner, _ []string) {
		after = append(after, step)
	}})

	removal, err := s.c.Remove(t.Context(), "shop-2", false)
	if err != nil {
		t.Fatalf("removal: %v, want the removal with what is left", err)
	}

	if want := []string{"keeper.cache: " + denied.Error()}; removal.Workspace != "shop-2" ||
		!slices.Equal(removal.Leftovers, want) {
		t.Errorf("removal %+v, want shop-2 with leftovers %q", removal, want)
	}

	var e *contract.Error
	if failure := removal.Failure(); !errors.As(failure, &e) || e.Code != contract.Unavailable ||
		!strings.Contains(e.Message, "removed shop-2, but: keeper.cache: ") {
		t.Errorf("failure %v, want unavailable: removed shop-2, but: keeper.cache: ...", failure)
	}

	if !slices.Contains(after, "forget") {
		t.Errorf("the keeper after the one that failed heard %q, want forget among them", after)
	}

	if held, heldErr := s.c.Checkouts(t.Context()); heldErr != nil || !held.Empty() {
		t.Errorf("the checkout still holds %+v (%v): lo's own keepers did not forget the workspace", held, heldErr)
	}

	if _, err = s.c.Get(t.Context(), "shop-2"); err == nil {
		t.Error("the workspace is still recorded")
	}

	s.wantAlias("")

	if got := s.proxy.upstreamOf("front.shop-2.lo"); got != 0 {
		t.Errorf("the proxy still sends front.shop-2.lo to %d", got)
	}
}

// A keeper that lo cannot build refuses a removal, as lo cannot tell it that the workspace goes, and keeps no
// workspace from stopping. One provided as another type than contract.Keeper is one of those: its module finds
// out at the first removal. A forced removal goes ahead and names the keeper that never heard of it, so a broken
// module does not keep its workspaces for good.
func TestAKeeperThatDoesNotBuildRefusesARemovalUntilForced(t *testing.T) {
	t.Parallel()

	broken := errors.New("the module has no directory")

	for name, provide := range map[string]func(do.Injector){
		"its provider fails": func(i do.Injector) {
			do.ProvideNamed(i, contract.KeeperPrefix+"cache", func(do.Injector) (contract.Keeper, error) {
				return nil, broken
			})
		},
		"provided as its own type": func(i do.Injector) {
			do.ProvideNamedValue(i, contract.KeeperPrefix+"cache", heardKeeper{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			i := withProcessEngine()
			provide(i)

			c := newCore(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "app")))

			startShop(t, c, "shop-a")

			if _, err := c.Down(t.Context(), "shop-a", nil, false); err != nil {
				t.Errorf("down: %v, want the workspace stopped", err)
			}

			_, err := c.Remove(t.Context(), "shop-a", false)
			if err == nil || !strings.Contains(err.Error(), "keeper.cache: ") {
				t.Fatalf("removal: %v, want the refusal of keeper.cache", err)
			}

			if _, err = c.Get(t.Context(), "shop-a"); err != nil {
				t.Errorf("after the refused removal: %v, want the workspace in place", err)
			}

			removal, err := c.Remove(t.Context(), "shop-a", true)
			if err != nil || removal.Failure() == nil ||
				!strings.Contains(removal.Failure().Error(), "removed shop-a, but: keeper.cache: ") {
				t.Errorf("forced removal: %v, %+v, want it to say that keeper.cache did not hear of it", err, removal)
			}

			if _, err = c.Get(t.Context(), "shop-a"); err == nil {
				t.Error("the workspace is still recorded after the forced removal")
			}
		})
	}
}

// A removed workspace frees the port that a checkout holds for it: no forwarder stays for a workspace that is gone.
func TestRemoveFreesThePortThatACheckoutHolds(t *testing.T) {
	t.Parallel()

	s := newAliasShop(t)

	if r := s.checkout("shop-2", false); len(r.Ports) != 1 {
		t.Fatalf("checkout: %+v, want the port of front held", r)
	}

	if _, err := s.c.Remove(t.Context(), "shop-2", false); err != nil {
		t.Fatal(err)
	}

	if held, err := s.c.Checkouts(t.Context()); err != nil || !held.Empty() {
		t.Errorf("after the removal the checkout still holds %+v (%v)", held, err)
	}
}

// shopWithASnapshot returns a core whose workspace shop-a is up and has one snapshot, and the home of the core.
func shopWithASnapshot(t *testing.T, i do.Injector) (*core.Core, string) {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	do.ProvideNamedValue[contract.Engine](i, "engine.native", processEngine{})
	do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, containerEngine{})
	do.ProvideNamedValue[contract.Resource](
		i, "resource.volume", savedResource{data: map[string]string{"files": "v1"}},
	)

	c, home := newCoreAt(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true", env: {FILES: "${files.name}"}}
resources:
  files: {kind: volume}
`, newRepo(t, root, "app")))
	ctx := t.Context()

	if _, err = c.New(ctx, contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if _, err = c.Snapshot(ctx, contract.SnapshotRequest{Workspace: "shop-a", Name: "before"}); err != nil {
		t.Fatal(err)
	}

	return c, home
}

// A removed workspace takes its snapshots with it: nothing of them stays in the localspace home.
func TestRemoveDeletesTheSnapshotsOfTheWorkspace(t *testing.T) {
	t.Parallel()

	c, home := shopWithASnapshot(t, do.New())
	ctx := t.Context()

	other, err := c.New(ctx, contract.NewRequest{Name: "shop-b", Template: "shopping"})
	if err != nil {
		t.Fatal(err)
	}

	upAll(t, c, "shop-b")

	if _, err = c.Snapshot(ctx, contract.SnapshotRequest{Workspace: "shop-b", Name: "before"}); err != nil {
		t.Fatal(err)
	}

	snapshots := filepath.Join(home, "snapshots")
	if kept, _ := os.ReadDir(snapshots); len(kept) != 2 {
		t.Fatalf("%s holds the snapshots of %d workspaces, want those of shop-a and shop-b", snapshots, len(kept))
	}

	if _, err = c.Remove(ctx, "shop-a", false); err != nil {
		t.Fatal(err)
	}

	left, _ := os.ReadDir(snapshots)
	if len(left) != 1 || left[0].Name() != other.ID {
		t.Errorf(
			"%s holds %v after the removal of shop-a, want the snapshots of shop-b (%s) only",
			snapshots,
			left,
			other.ID,
		)
	}
}

// What a workspace takes on disk is recorded a last time when it is removed: a template whose workspaces never ran
// under a lo that records still shows what one of them takes.
func TestRemoveRecordsWhatTheWorkspaceTookOnDisk(t *testing.T) {
	t.Parallel()

	c := newCore(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "app")))
	ctx := t.Context()

	if _, err := c.New(ctx, contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	// The start makes the worktree, which is what the workspace takes on disk.
	if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if got := diskOf(t, c, "shopping"); got != 0 {
		t.Fatalf("%d bytes recorded before the removal, want nothing recorded yet", got)
	}

	if _, err := c.Remove(ctx, "shop-a", false); err != nil {
		t.Fatal(err)
	}

	if diskOf(t, c, "shopping") == 0 {
		t.Error("nothing recorded of what the removed workspace took on disk")
	}
}

// diskOf is what the workspaces of template name took on disk on average; 0 while nothing was recorded.
func diskOf(t *testing.T, c *core.Core, name string) uint64 {
	t.Helper()

	templates, err := c.Templates(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, tmpl := range templates {
		if tmpl.Name == name && tmpl.Usage != nil {
			return tmpl.Usage.Disk
		}
	}

	return 0
}

// lo down records the memory of what it stops, so a machine where no lo runs for long still learns what the
// workspaces of a template use: the next start of one that the machine is short for asks first.
func TestDownRecordsTheMemoryOfWhatItStops(t *testing.T) {
	t.Parallel()

	engine := &hungryEngine{watchedEngine{onStop: func() {}}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c, home := newCoreAt(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "booking-service")))
	ctx := t.Context()

	for _, name := range []string{"shop-a", "shop-b"} {
		if _, err := c.New(ctx, contract.NewRequest{Name: name, Template: "shopping"}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	startedLongAgo(t, c, home, "shop-a", "booking")

	if _, err := c.Down(ctx, "shop-a", nil, false); err != nil {
		t.Fatal(err)
	}

	_, err := c.Up(ctx, contract.UpRequest{Name: "shop-b"})
	if _, short := errors.AsType[*contract.ShortError](err); !short {
		t.Errorf(
			"up of shop-b after the down of shop-a: %v, want a ShortError for the memory that the down recorded",
			err,
		)
	}
}

// lo restart and lo restore record the memory of what they stop, as lo down does: they mark the units restarting
// first, and a unit that reads restarting was not measured.
func TestARestartRecordsTheMemoryOfWhatItStops(t *testing.T) {
	t.Parallel()

	for name, stopAndStart := range map[string]func(c *core.Core) error{
		"restart": func(c *core.Core) error {
			_, err := c.Restart(t.Context(), contract.UpRequest{Name: "shop-a"})

			return err
		},
		"restore": func(c *core.Core) error {
			if _, err := c.Snapshot(t.Context(), contract.SnapshotRequest{Workspace: "shop-a", Name: "before"}); err != nil {
				return err
			}

			_, err := c.Restore(t.Context(), contract.RestoreRequest{Workspace: "shop-a", Name: "before"})

			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			i := do.New()
			do.ProvideNamedValue[contract.Engine](i, "engine.native", &hungryEngine{watchedEngine{onStop: func() {}}})
			do.ProvideNamedValue[contract.Engine](i, contract.DockerEngineService, containerEngine{})
			do.ProvideNamedValue[contract.Resource](i, "resource.volume", savedResource{data: map[string]string{}})

			c, home := newCoreAt(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {booking-service: %s}
services:
  booking: {repo: booking-service, run: process, command: "true", env: {FILES: "${files.name}"}}
resources:
  files: {kind: volume}
`, newRepo(t, t.TempDir(), "booking-service")))
			ctx := t.Context()

			for _, ws := range []string{"shop-a", "shop-b"} {
				if _, err := c.New(ctx, contract.NewRequest{Name: ws, Template: "shopping"}); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
				t.Fatal(err)
			}

			startedLongAgo(t, c, home, "shop-a", "booking")

			if err := stopAndStart(c); err != nil {
				t.Fatalf("%s: %v", name, err)
			}

			_, err := c.Up(ctx, contract.UpRequest{Name: "shop-b"})
			if _, short := errors.AsType[*contract.ShortError](err); !short {
				t.Errorf(
					"up of shop-b after the %s of shop-a: %v, want a ShortError for the memory it recorded",
					name,
					err,
				)
			}
		})
	}
}

// talkingEngine is a [processEngine] whose every unit printed one line.
type talkingEngine struct{ processEngine }

func (talkingEngine) Logs(_ context.Context, _ contract.Unit, _ contract.Handle, _ bool, w io.Writer) error {
	_, err := io.WriteString(w, "listening\n")

	return err
}

// A removed workspace takes its logs with it: a new workspace of its name starts with no earlier run to show, and
// nothing of the old one stays in the localspace home.
func TestRemoveDeletesTheLogsOfTheWorkspace(t *testing.T) {
	t.Parallel()

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", talkingEngine{})

	c, home := newCoreWith(t, i, config.Settings{Logs: config.LogSettings{Keep: 5}}, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "app")))
	ctx := t.Context()

	create := func(name string) {
		t.Helper()

		if _, err := c.New(ctx, contract.NewRequest{Name: name, Template: "shopping"}); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"shop-a", "shop-b"} {
		create(name)

		if _, err := c.Up(ctx, contract.UpRequest{Name: name}); err != nil {
			t.Fatal(err)
		}

		// The second start keeps the log of the first run.
		if _, err := c.Restart(ctx, contract.UpRequest{Name: name}); err != nil {
			t.Fatal(err)
		}

		if runs, err := c.LogRuns(ctx, name, "app"); err != nil || len(runs) != 1 {
			t.Fatalf(
				"%s before the removal: %d earlier runs (%v), want the one of the first start",
				name,
				len(runs),
				err,
			)
		}
	}

	if _, err := c.Remove(ctx, "shop-a", false); err != nil {
		t.Fatal(err)
	}

	left, _ := os.ReadDir(filepath.Join(home, "logs"))
	if len(left) != 1 || left[0].Name() != "shop-b" {
		t.Errorf(
			"%s holds %v after the removal of shop-a, want the logs of shop-b only",
			filepath.Join(home, "logs"),
			left,
		)
	}

	if runs, err := c.LogRuns(ctx, "shop-b", "app"); err != nil || len(runs) != 1 {
		t.Errorf("shop-b shows %d earlier runs (%v) after the removal of shop-a, want its own one", len(runs), err)
	}

	create("shop-a")

	if runs, err := c.LogRuns(ctx, "shop-a", "app"); err != nil || len(runs) != 0 {
		t.Errorf("a new workspace of the name shows %d earlier runs (%v), want none: it never ran", len(runs), err)
	}
}

// A removed shared instance takes its logs with it, as a workspace does: nothing of them stays in the localspace
// home.
func TestSharedRemoveDeletesTheLogsOfTheInstance(t *testing.T) {
	t.Parallel()

	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", talkingEngine{})

	c, home := newCoreWith(t, i, config.Settings{Logs: config.LogSettings{Keep: 5}}, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  db: {repo: app, run: process, command: "true", port: 5432, ready: "true", shared: true}
  cms: {repo: app, run: process, command: "true", port: 8081, ready: "true", depends_on: [db]}
`, newRepo(t, t.TempDir(), "app")))
	ctx := t.Context()

	startShop(t, c, "shop-a")

	// The second start of db keeps the log of its first run.
	if _, err := c.Down(ctx, "shop-a", nil, false); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Up(ctx, contract.UpRequest{Name: "shop-a"}); err != nil {
		t.Fatal(err)
	}

	if runs, err := c.LogRuns(ctx, "shop-a", "db"); err != nil || len(runs) != 1 {
		t.Fatalf("before the removal: %d earlier runs of db (%v), want the one of its first start", len(runs), err)
	}

	if _, err := c.Remove(ctx, "shop-a", false); err != nil {
		t.Fatal(err)
	}

	if _, err := c.SharedRemove(ctx, "db@develop", false); err != nil {
		t.Fatal(err)
	}

	if left, _ := os.ReadDir(filepath.Join(home, "logs")); len(left) != 0 {
		t.Errorf("%s still holds %s after the removal", filepath.Join(home, "logs"), left[0].Name())
	}
}

// lo down of one service records the memory of that service only: the others keep running, and what they use is
// recorded when they stop.
func TestDownOfAServiceRecordsTheMemoryOfThatServiceOnly(t *testing.T) {
	t.Parallel()

	engine := &hungryEngine{watchedEngine{onStop: func() {}}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	c, home := newCoreAt(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  booking: {repo: app, run: process, command: "true"}
  cms: {repo: app, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "app")))
	ctx := t.Context()

	if _, err := c.New(ctx, contract.NewRequest{Name: "shop-b", Template: "shopping"}); err != nil {
		t.Fatal(err)
	}

	upAll(t, c, "shop-b")

	for _, unit := range []string{"booking", "cms"} {
		startedLongAgo(t, c, home, "shop-b", unit)
	}

	if _, err := c.Down(ctx, "shop-b", []string{"cms"}, false); err != nil {
		t.Fatal(err)
	}

	templates, err := c.Templates(ctx)
	if err != nil || len(templates) != 1 || templates[0].Usage == nil {
		t.Fatalf("templates %+v (%v), want the usage of shopping recorded", templates, err)
	}

	var measured []string

	for _, u := range templates[0].Usage.Units {
		if u.Kind == contract.UsageMemory {
			measured = append(measured, u.Unit)
		}
	}

	if !slices.Equal(measured, []string{"cms"}) {
		t.Errorf("the memory of %q is recorded, want that of cms only", measured)
	}
}

// A checkout that another lo takes for a workspace while its removal runs does not outlive the workspace. The keeper
// here stands for that other lo: it takes the checkout once lo has let go of the first one.
func TestACheckoutTakenWhileTheRemovalRunsGoesWithTheWorkspace(t *testing.T) {
	t.Parallel()

	s := newAliasShop(t)
	s.checkout("shop-2", false)

	provideKeeper(s.i, "other-lo", heardKeeper{heard: func(step string, o contract.Owner, _ []string) {
		if step != "stopping" {
			return
		}

		if _, err := s.c.Checkout(t.Context(), o.Name, false); err != nil {
			t.Errorf("checkout while the removal runs: %v", err)
		}
	}})

	if _, err := s.c.Remove(t.Context(), "shop-2", false); err != nil {
		t.Fatal(err)
	}

	if held, err := s.c.Checkouts(t.Context()); err != nil || !held.Empty() {
		t.Errorf("after the removal the checkout still holds %+v (%v)", held, err)
	}
}

// stuckForwarders is a [liveEngine] that cannot remove a forwarder of lo checkout.
type stuckForwarders struct {
	liveEngine

	err error
}

func (e stuckForwarders) Remove(ctx context.Context, u contract.Unit, h contract.Handle) error {
	if strings.HasPrefix(u.Owner, "checkout") {
		return e.err
	}

	return e.liveEngine.Remove(ctx, u, h)
}

// A forwarder of lo checkout that does not go refuses the removal of its workspace before anything of the workspace
// goes, with --force too.
func TestAForwarderThatDoesNotGoRefusesTheRemoval(t *testing.T) {
	t.Parallel()

	s := newAliasShop(t)
	s.checkout("shop-2", false)

	stuck := errors.New("the forwarder does not stop")
	for _, engine := range []string{"engine.native", "engine.docker"} {
		do.OverrideNamedValue[contract.Engine](s.i, engine, stuckForwarders{err: stuck})
	}

	for _, force := range []bool{false, true} {
		if _, err := s.c.Remove(t.Context(), "shop-2", force); !errors.Is(err, stuck) {
			t.Fatalf("removal with force %v: %v, want it refused for the forwarder", force, err)
		}

		units, err := s.store.Q().ListUnits(t.Context(), s.ids["shop-2"])
		if err != nil || len(units) != 1 || units[0].Status != contract.UnitRunning {
			t.Errorf(
				"after the refused removal with force %v: units %+v (%v), want the front running",
				force,
				units,
				err,
			)
		}
	}
}

// A shared instance is an owner as a workspace is one: a keeper of a module hears when the last workspace that uses
// it stops it, and when lo shared rm removes it.
func TestAKeeperOfAModuleHearsOfASharedInstance(t *testing.T) {
	t.Parallel()

	i := withProcessEngine()
	c := newCore(t, i, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  db: {repo: app, run: process, command: "true", shared: true}
  cms: {repo: app, run: process, command: "true", depends_on: [db]}
`, newRepo(t, t.TempDir(), "app")))
	ctx := t.Context()

	startShop(t, c, "shop-a")

	var heard []string

	provideKeeper(i, "probe", heardKeeper{heard: func(step string, o contract.Owner, units []string) {
		if !o.Shared {
			return
		}

		if o.Name != "db@develop" || !strings.HasPrefix(o.ID, "s-") || !strings.HasPrefix(o.Slug, "shared-") {
			t.Errorf("%s of %+v, want the shared instance db@develop", step, o)
		}

		heard = append(heard, fmt.Sprintf("%s %v", step, units))
	}})

	if _, err := c.Down(ctx, "shop-a", nil, false); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(heard, []string{"stopping [db]"}) {
		t.Fatalf("the down of its last user told the keeper %q, want the stop of db", heard)
	}

	if _, err := c.Remove(ctx, "shop-a", false); err != nil {
		t.Fatal(err)
	}

	heard = nil

	if _, err := c.SharedRemove(ctx, "db@develop", false); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(heard, []string{"release []", "stopping [db]", "forget []"}) {
		t.Errorf("the removal told the keeper %q, want release, the stop of db and forget", heard)
	}
}

// coreReader is a keeper that was built with the core, as one that reads through it is.
type coreReader struct{ c contract.Core }

func (k coreReader) Forget(ctx context.Context, o contract.Owner) error {
	_, err := k.c.Get(ctx, o.Name)

	return err
}

// A keeper whose provider asks the injector for the core is built when a removal needs it, in a lo where the
// injector builds the core too, as the kernel's does.
func TestAKeeperThatIsBuiltWithTheCoreHearsOfARemoval(t *testing.T) {
	t.Parallel()

	i := withProcessEngine()
	do.ProvideNamed(i, contract.CoreService, func(scope do.Injector) (contract.Core, error) {
		return newCore(t, scope, "shop", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "app"))), nil
	})
	do.ProvideNamed(i, contract.KeeperPrefix+"reader", func(scope do.Injector) (contract.Keeper, error) {
		c, err := do.InvokeNamed[contract.Core](scope, contract.CoreService)

		return coreReader{c: c}, err
	})

	c := do.MustInvokeNamed[contract.Core](i, contract.CoreService)
	ctx := t.Context()

	if _, err := c.New(ctx, contract.NewRequest{Name: "shop-a", Template: "shop"}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.Remove(ctx, "shop-a", false); err != nil {
		t.Errorf("removal: %v, want the workspace removed", err)
	}
}

// lo rm leaves nothing of the workspace in lo's home: not the directory its worktrees were in, nor the file of its
// lock. A second workspace keeps both.
func TestRemoveLeavesNoDirectoryOrLockOfTheWorkspace(t *testing.T) {
	t.Parallel()

	c, home := newCoreAt(t, withProcessEngine(), "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  app: {repo: app, run: process, command: "true"}
`, newRepo(t, t.TempDir(), "app")))
	ctx := t.Context()

	ids := map[string]string{}

	for _, name := range []string{"shop-a", "shop-b"} {
		created, err := c.New(ctx, contract.NewRequest{Name: name, Template: "shopping"})
		if err != nil {
			t.Fatal(err)
		}

		ids[name] = created.ID

		// The start makes the worktree and takes the lock.
		if _, err = c.Up(ctx, contract.UpRequest{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	dirOf := func(name string) string { return filepath.Join(home, "worktrees", name) }
	lockOf := func(name string) string { return filepath.Join(home, "locks", ids[name]+".lock") }

	for _, path := range []string{dirOf("shop-a"), lockOf("shop-a")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("before the removal: %v, want %s there", err, path)
		}
	}

	if _, err := c.Remove(ctx, "shop-a", false); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{dirOf("shop-a"), lockOf("shop-a")} {
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("after the removal: %s is still there (%v)", path, err)
		}
	}

	for _, path := range []string{dirOf("shop-b"), lockOf("shop-b")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("the other workspace lost %s: %v", path, err)
		}
	}
}

// lo set tells the keepers of the units it stops, as lo down does: the one that moves to a remote, and the ones that
// restart on the new ref of their repository. A unit that does not stop is not named.
func TestAKeeperHearsOfTheStopsOfLoSet(t *testing.T) {
	t.Parallel()

	repo := newRepo(t, t.TempDir(), "app")
	git(t, repo, "checkout", "--quiet", "-b", "feature")
	write(t, filepath.Join(repo, "main.go"), "package main\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "--message", "feature")
	git(t, repo, "push", "--quiet", "origin", "feature")

	engine := &fleetEngine{running: map[string]bool{}}
	i := do.New()
	do.ProvideNamedValue[contract.Engine](i, "engine.native", engine)

	var heard []string

	provideKeeper(i, "probe", heardKeeper{heard: func(step string, _ contract.Owner, units []string) {
		heard = append(heard, fmt.Sprintf("%s %v", step, units))
	}})

	c := newCore(t, i, "shopping", fmt.Sprintf(`
defaults: {ref: develop}
repos: {app: %s}
services:
  web: {repo: app, run: process, command: "true", ready: "true"}
  api:
    repo: app
    run: process
    command: "true"
    ready: "true"
    remotes: {staging: {url: "https://api.staging.example.test"}}
`, repo))
	ctx := t.Context()

	startShop := func() {
		t.Helper()

		if _, err := c.New(ctx, contract.NewRequest{Name: "shop-a", Template: "shopping"}); err != nil {
			t.Fatal(err)
		}

		upAll(t, c, "shop-a")
	}

	set := func(picks map[string]string) []string {
		t.Helper()

		heard = nil

		if _, err := c.Set(ctx, contract.SetRequest{Name: "shop-a", Picks: picks}); err != nil {
			t.Fatal(err)
		}

		return heard
	}

	startShop()

	if got := set(map[string]string{"api": "remote:staging"}); !slices.Equal(got, []string{"stopping [api]"}) {
		t.Errorf("the move of api to a remote told the keeper %q, want the stop of api", got)
	}

	if got := set(map[string]string{"app": "feature"}); !slices.Equal(got, []string{"stopping [web]"}) {
		t.Errorf("the switch of app to feature told the keeper %q, want the stop of web, which restarts", got)
	}
}
