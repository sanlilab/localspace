package ui_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"testing/synctest"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/ui"
	"github.com/sanlilab/localspace/internal/selfupdate"
)

// The page follows an update that runs on after the request that started it, a second click starts no second one,
// and a failure tells why and can be tried again.
func TestAnUpdateFromThePageShowsItsProgressAndItsFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32

		fail := make(chan error)
		updates := &ui.Updates{
			Version: "v0.9.0",
			News:    func() []contract.Release { return []contract.Release{{Version: "v0.10.0"}} },
			Run: func(_ context.Context, progress func(contract.UpdateProgress)) (selfupdate.Result, error) {
				runs.Add(1)
				progress(contract.UpdateProgress{Step: contract.UpdateDownload, Percent: 42})

				return selfupdate.Result{}, <-fail
			},
		}
		h := ui.NewHandler(ui.Options{
			Port: 7090, Token: token, Dist: fstest.MapFS{"index.html": {}}, Context: t.Context(), Updates: updates,
		})

		session := withSession(signInWithToken(t, h, "127.0.0.1:7090"))

		ask := func(method string) contract.Update {
			t.Helper()

			resp := call(t, h, method, "127.0.0.1:7090", "/api/update", "", session)

			var u contract.Update
			if err := json.UnmarshalRead(resp.Body, &u); err != nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("%s /api/update: %s (%v)", method, resp.Status, err)
			}

			synctest.Wait()

			return u
		}

		if u := ask(http.MethodGet); u.Progress != nil || len(u.News) != 1 || u.Current != "v0.9.0" {
			t.Fatalf("before the update: %+v", u)
		}

		ask(http.MethodPost)
		ask(http.MethodPost)

		if u := ask(http.MethodGet); u.Progress == nil || u.Progress.Percent != 42 || runs.Load() != 1 {
			t.Fatalf("while it runs: %+v after %d runs, want 42 percent of one run", u.Progress, runs.Load())
		}

		fail <- errors.New("no network")

		synctest.Wait()

		if u := ask(http.MethodGet); u.Progress != nil || u.Error != "no network" {
			t.Fatalf("after the failure: %+v", u)
		}

		if u := ask(http.MethodPost); u.Progress == nil || u.Error != "" {
			t.Fatalf("the second try: %+v", u)
		}

		fail <- nil

		h.Wait()
	})
}
