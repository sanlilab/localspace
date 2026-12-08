package ui

import (
	"net/http"
	"strings"

	"github.com/sanlilab/localspace/internal/contract"
)

// adminPrefix holds the routes `lo ui code`, `lo ui sessions` and `lo ui token` call. Only a request made on this
// machine with the install token as its bearer token reaches them: a session, whatever its origin, does not.
const adminPrefix = "/api/admin/"

// removed is how many sessions a revoke ended.
type removed struct {
	Removed int `json:"removed"`
}

func (g *gate) adminRoutes(mux *http.ServeMux) {
	s := g.sessions

	mux.HandleFunc("POST /api/admin/codes", g.admin(func(*http.Request) (any, error) { return s.newCode() }))
	mux.HandleFunc("GET /api/admin/sessions", g.admin(func(*http.Request) (any, error) { return s.list(), nil }))
	mux.HandleFunc("DELETE /api/admin/sessions", g.admin(func(*http.Request) (any, error) {
		n, err := s.revoke("")

		return removed{Removed: n}, err
	}))
	mux.HandleFunc("DELETE /api/admin/sessions/{id}", g.admin(func(r *http.Request) (any, error) {
		n, err := s.revoke(r.PathValue("id"))
		if err == nil && n == 0 {
			err = contract.Errorf(contract.NotFound, "no session %s; lo ui sessions lists them", r.PathValue("id"))
		}

		return removed{Removed: n}, err
	}))
	mux.HandleFunc("POST /api/admin/token", g.admin(func(*http.Request) (any, error) {
		return health{OK: true}, s.rotate()
	}))
	mux.HandleFunc("POST /api/admin/stop", g.admin(func(*http.Request) (any, error) {
		if g.stop == nil {
			return nil, contract.Errorf(contract.Unavailable, "this dashboard cannot be stopped from lo")
		}

		// The answer still goes out: the server waits for the requests it is serving before it ends.
		g.stop()

		return health{OK: true}, nil
	}))
}

// admin answers fn's result to a request made on this machine with the install token, and refuses any other.
func (g *gate) admin(fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !g.local(r) || r.Header.Get("Origin") != "" || !g.sessions.tokenMatches(bearer) {
			writeError(w, contract.Errorf(contract.Invalid, "only lo on this machine may do this"),
				http.StatusUnauthorized)

			return
		}

		v, err := fn(r)
		if err != nil {
			writeError(w, err, statusOf(err))

			return
		}

		writeJSON(w, v)
	}
}
