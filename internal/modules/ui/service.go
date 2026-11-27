package ui

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/sanlilab/localspace/internal/contract"
)

// defaultCommits is how many commits a service page shows unless ?limit= says otherwise.
const (
	defaultCommits = 30
	maxCommits     = 500
)

func (a *api) serviceSource(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 || limit > maxCommits {
		limit = defaultCommits
	}

	v, err := a.core.ServiceSource(r.Context(), r.PathValue("ws"), r.PathValue("svc"), limit)
	respond(w, v, err)
}

// serviceCommit is GET /api/workspaces/{ws}/services/{svc}/commits/{sha}: one commit, `lo commit`.
func (a *api) serviceCommit(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.ServiceCommit(r.Context(), r.PathValue("ws"), r.PathValue("svc"), r.PathValue("sha"))
	respond(w, v, err)
}

// restart stops a service and starts it again, `lo restart --service`.
func (a *api) restart(w http.ResponseWriter, r *http.Request) {
	a.restartServices(w, r, []string{r.PathValue("svc")})
}

// restartSome is POST /api/workspaces/{ws}/restart?service=a&service=b: those services stop and start again in one
// down and one up, as the dashboard restarts the services still at their old public URLs.
func (a *api) restartSome(w http.ResponseWriter, r *http.Request) {
	services := r.URL.Query()["service"]
	if len(services) == 0 {
		respond(w, nil, contract.Errorf(contract.Invalid, "name the services to restart"))

		return
	}

	a.restartServices(w, r, services)
}

func (a *api) restartServices(w http.ResponseWriter, r *http.Request, services []string) {
	ctx, name := detached(r), r.PathValue("ws")

	if _, err := a.core.Down(ctx, name, services); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.core.Up(ctx, contract.UpRequest{Name: name, Services: services})
	respond(w, v, err)
}

func (a *api) runs(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.LogRuns(r.Context(), r.PathValue("ws"), r.PathValue("unit"))
	respond(w, v, err)
}

// run sends one kept run's log as plain text, which the browser can also save.
func (a *api) run(w http.ResponseWriter, r *http.Request) {
	ws, unit, id := r.PathValue("ws"), r.PathValue("unit"), r.PathValue("run")

	// Check first, so a missing run is a JSON error rather than an empty text body.
	runs, err := a.core.LogRuns(r.Context(), ws, unit)
	if err == nil && !hasRun(runs, id) {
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

func hasRun(runs []contract.LogRun, id string) bool {
	for _, r := range runs {
		if r.ID == id {
			return true
		}
	}

	return false
}

// runsRemoved is what deleting kept runs returns.
type runsRemoved struct {
	Removed int `json:"removed"`
}

// removeRuns deletes one kept run, or every run of the unit when none is named.
func (a *api) removeRuns(w http.ResponseWriter, r *http.Request) {
	var ids []string
	if id := r.PathValue("run"); id != "" {
		ids = []string{id}
	}

	n, err := a.core.RemoveLogRuns(r.Context(), r.PathValue("ws"), r.PathValue("unit"), ids)
	respond(w, runsRemoved{Removed: n}, err)
}

func (a *api) editors(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Editors(r.Context(), r.PathValue("ws"), r.PathValue("svc"))
	respond(w, v, err)
}

// openIn is lo edit: ?editor= names the app, else the suggested IDE opens.
func (a *api) openIn(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.OpenIn(r.Context(), r.PathValue("ws"), r.PathValue("svc"), r.URL.Query().Get("editor"))
	respond(w, v, err)
}
