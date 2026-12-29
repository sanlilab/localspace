package ui

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/samber/do/v2"
	"github.com/samber/lo"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
	"github.com/sanlilab/localspace/internal/release"
	"github.com/sanlilab/localspace/internal/selfupdate"
)

// lookEvery is how often the dashboard considers a look for a newer release; [release.Refresh] asks once a day.
const lookEvery = time.Hour

// Updates tell the page of a newer lo and update to it.
type Updates struct {
	// Version is that of the running lo, and Homebrew says who installed it.
	Version  string
	Homebrew bool
	// News are the releases newer than Version that the last look found.
	News func() []contract.Release
	// Run updates lo and tells how far it is. The new lo then takes the place of this server, so when all goes well
	// the page sees this server end rather than Run return.
	Run func(ctx context.Context, progress func(contract.UpdateProgress)) (selfupdate.Result, error)

	mu       sync.Mutex
	progress *contract.UpdateProgress
	failed   string
	notes    []string
}

// state is what the page shows of the updates now.
func (u *Updates) state() contract.Update {
	u.mu.Lock()
	defer u.mu.Unlock()

	return contract.Update{
		Current: u.Version, News: u.News(), Homebrew: u.Homebrew, Progress: u.progress, Error: u.failed, Notes: u.notes,
	}
}

// start begins the update on w and returns; a second start while one runs changes nothing.
func (u *Updates) start(w *work) error {
	u.mu.Lock()
	defer u.mu.Unlock()

	if u.progress != nil {
		return nil
	}

	done, ok := w.start()
	if !ok {
		return contract.Errorf(contract.Unavailable, "the dashboard is stopping")
	}

	u.failed, u.notes = "", nil
	u.progress = &contract.UpdateProgress{Step: contract.UpdateDownload}

	go func() {
		defer done()

		res, err := u.Run(w.ctx, u.tell)
		u.end(res, err)
	}()

	return nil
}

func (u *Updates) tell(p contract.UpdateProgress) {
	u.mu.Lock()
	defer u.mu.Unlock()

	u.progress = &p
}

// end keeps why the update failed, or, when this server still serves after it, what the user has left to do.
func (u *Updates) end(res selfupdate.Result, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	u.progress, u.notes = nil, res.Notes
	if err != nil {
		u.failed = err.Error()
	}
}

// updateRoutes are the newer releases with how far an update is, and the update itself, `lo self-update`.
func (a *api) updateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/update", handle(func(*http.Request) (any, error) { return a.updates.state(), nil }))
	mux.HandleFunc("POST /api/update", handle(func(*http.Request) (any, error) {
		if err := a.updates.start(a.work); err != nil {
			return nil, err
		}

		return a.updates.state(), nil
	}))
}

// updatesOf are the updates of the running lo.
func updatesOf(i do.Injector, home string, plugins contract.Plugins) (*Updates, error) {
	v, err := do.InvokeNamed[kernel.VersionInfo](i, kernel.VersionService)
	if err != nil {
		return nil, err
	}

	return &Updates{
		Version:  v.Version,
		Homebrew: selfupdate.Homebrew(),
		News:     func() []contract.Release { return release.ReadCache(home).NewsFor(v.Version) },
		Run: func(ctx context.Context, progress func(contract.UpdateProgress)) (selfupdate.Result, error) {
			// Without the list lo updates alone, and the plugins stay as they are.
			installed, _ := plugins.List(ctx)

			return selfupdate.Run(ctx, selfupdate.Options{
				Version: v.Version, Home: home, Progress: progress, Dashboard: dashboard{i: i}.Restart,
				Plugins: lo.Map(installed, func(p contract.Plugin, _ int) string { return p.Name }),
			})
		},
	}, nil
}

// lookForUpdates looks for a newer release while the dashboard runs, unless the settings turn it off.
func lookForUpdates(ctx context.Context, live *config.Live, home, version string) {
	look := func() {
		if live.Get().Updates.Checks() {
			release.Refresh(ctx, release.API, home, version, time.Now())
		}
	}

	look()
	kernel.Every(ctx, lookEvery, look)
}
