package ui

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/sanlilab/localspace/internal/contract"
)

// defaultCommits is how many commits a service page shows unless ?limit= says otherwise.
const (
	defaultCommits = 30
	maxCommits     = 500
)

func (a *api) serviceSource(r *http.Request) (any, error) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 || limit > maxCommits {
		limit = defaultCommits
	}

	return a.core.ServiceSource(r.Context(), r.PathValue("ws"), r.PathValue("svc"), limit)
}

func (a *api) restartServices(r *http.Request, services []string) (any, error) {
	return a.core.Restart(detached(r), contract.UpRequest{Name: r.PathValue("ws"), Services: services})
}

// run sends one kept run's log as plain text, which the browser can also save.
func (a *api) run(w http.ResponseWriter, r *http.Request) {
	ws, unit, id := r.PathValue("ws"), r.PathValue("unit"), r.PathValue("run")

	// Check first, so a missing run is a JSON error rather than an empty text body.
	runs, err := a.core.LogRuns(r.Context(), ws, unit)
	if err == nil && !slices.ContainsFunc(runs, func(lr contract.LogRun) bool { return lr.ID == id }) {
		err = contract.Errorf(contract.NotFound, "%s has no run %s", unit, id)
	}

	if err != nil {
		respond(w, nil, err)

		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", unit+"-"+id+".log"))

	_ = a.core.LogRun(r.Context(), ws, unit, id, func(line contract.LogLine) error {
		_, writeErr := fmt.Fprintln(w, line.Line)

		return writeErr
	})
}

// runsRemoved is what deleting kept runs returns.
type runsRemoved struct {
	Removed int `json:"removed"`
}

// removeRuns deletes one kept run, or every run of the unit when none is named.
func (a *api) removeRuns(r *http.Request) (any, error) {
	var ids []string
	if id := r.PathValue("run"); id != "" {
		ids = []string{id}
	}

	n, err := a.core.RemoveLogRuns(r.Context(), r.PathValue("ws"), r.PathValue("unit"), ids)

	return runsRemoved{Removed: n}, err
}
