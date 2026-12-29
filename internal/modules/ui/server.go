// Package ui is the web dashboard: its static files, embedded in the binary, and the HTTP API they call, thin
// handlers over contract.Core that return the same JSON the CLI prints. `lo ui serve`
// runs it on loopback; `lo ui` opens it.
package ui

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// sessionHeader carries the session's secret, which the page keeps in its own storage: a cookie would reach
	// every other port of the host too, the workspaces' services among them.
	sessionHeader = "X-Lo-Session"
	// sessionProtocol carries it for a WebSocket, to which a page can add no header: the page offers the
	// subprotocol sessionProtocol+secret next to the one it speaks. The secret never goes in a URL, which reverse
	// proxies log and the browser keeps in its history.
	sessionProtocol = "lo.session."
	apiPrefix       = "/api/"
	maxBody         = 1 << 20
	// contentSecurityPolicy lets only the dashboard's own scripts run in the page, where they can read the session,
	// and no other site frame it. Styles may be inline because the UI's components set style attributes; images may
	// also come from GitHub, which serves the repositories' owner avatars.
	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: https://github.com https://avatars.githubusercontent.com; connect-src 'self'; " +
		"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
)

// Options configure the dashboard's handler.
type Options struct {
	// Context is the server's. What a page starts that outlives its request runs on it: a state change, so a closed
	// tab stops nothing halfway, and the usage samples. Its end ends them as Ctrl-C ends a command. Nil is
	// [context.Background].
	Context context.Context
	Core    contract.Core
	// Plugins lists and installs plugins.
	Plugins contract.Plugins
	// MCP is lo's MCP server, which the settings show how to register.
	MCP contract.MCP
	// Updates tell of a newer lo and update to it.
	Updates *Updates
	// Port is where the server listens on 127.0.0.1; the Host and Origin checks expect it.
	Port int
	// Hosts are the host names a reverse proxy in front of the server may carry, besides the loopback names.
	Hosts []string
	// Token is the per-install secret that opens a session from this machine.
	Token string
	// TokenFile receives a rotated token, and SessionsFile keeps the sessions; empty keeps them in memory.
	TokenFile, SessionsFile string
	// Now is the clock of sessions and codes; nil is the system's.
	Now func() time.Time
	// Dist holds the built frontend: index.html and its assets.
	Dist fs.FS
	// Stop ends the server, for `lo ui stop`; nil refuses that call.
	Stop func()
}

// Handler is the dashboard's HTTP handler: the API under /api/ and the frontend everywhere else.
type Handler struct {
	http.Handler

	work *work
}

// NewHandler returns the dashboard's HTTP handler.
func NewHandler(o Options) *Handler {
	mux := http.NewServeMux()
	w := newWork(cmp.Or(o.Context, context.Background()))
	a := &api{core: o.Core, plugins: o.Plugins, mcp: o.MCP, updates: o.Updates, work: w, sampler: newSampler(o.Core, w)}
	g := newGate(o)

	mux.HandleFunc("POST /api/session", g.signIn)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, health{OK: true}) })
	g.adminRoutes(mux)
	a.routes(mux)
	mux.Handle("/", frontend(o.Dist))

	return &Handler{Handler: withPolicy(g.guard(w.changes(mux))), work: w}
}

func withPolicy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

// Wait returns once what the pages started has ended: the state changes and the usage samples. That work ends with
// the Context of [Options]. A state change asked for after Wait begins is refused.
func (h *Handler) Wait() { h.work.wait() }

type health struct {
	OK bool `json:"ok"`
}

// gate decides who reaches the dashboard: the hosts it answers to, and the sessions that may use it.
type gate struct {
	loopback []string
	hosts    []string
	sessions *sessions
	stop     func()
}

func newGate(o Options) *gate {
	port := strconv.Itoa(o.Port)

	return &gate{
		loopback: []string{"127.0.0.1:" + port, "localhost:" + port},
		hosts:    o.Hosts,
		sessions: newSessions(o.SessionsFile, o.TokenFile, o.Token, o.Now),
		stop:     o.Stop,
	}
}

// allowed reports whether a Host header names this dashboard: a loopback name with its port, or a host of
// ui.hosts, which matches with any port when it names none.
func (g *gate) allowed(host string) bool {
	if slices.Contains(g.loopback, host) || slices.Contains(g.hosts, host) {
		return true
	}

	name, _, err := net.SplitHostPort(host)

	return err == nil && slices.Contains(g.hosts, name)
}

// local reports whether r was made on this machine without a reverse proxy: from loopback, to a loopback name,
// with none of the headers a reverse proxy adds. Only such a request may use the install token.
func (g *gate) local(r *http.Request) bool {
	if !fromLoopback(r) || !slices.Contains(g.loopback, r.Host) {
		return false
	}

	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-Ip"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}

	return true
}

func fromLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)

	return err == nil && ip != nil && ip.IsLoopback()
}

// originAllowed reports whether a page at origin is this dashboard.
func (g *gate) originAllowed(origin string) bool {
	u, err := url.Parse(origin)

	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && g.allowed(u.Host)
}

// guard refuses requests that are not the dashboard's own: a Host other than the server's names (DNS rebinding), an
// API call without a session, and a state change sent from another origin. A request of a session ends when the
// session is revoked, streams and terminals included.
func (g *gate) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.allowed(r.Host) {
			writeError(w, contract.Errorf(contract.Invalid, "host %s is not this dashboard", r.Host),
				http.StatusForbidden)

			return
		}

		if origin := r.Header.Get("Origin"); origin != "" && r.Method != http.MethodGet &&
			r.Method != http.MethodHead && !g.originAllowed(origin) {
			writeError(w, contract.Errorf(contract.Invalid, "requests from %s are refused", origin),
				http.StatusForbidden)

			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxBody)

		public := r.URL.Path == "/api/session" || r.URL.Path == "/api/health" ||
			strings.HasPrefix(r.URL.Path, adminPrefix)
		if !strings.HasPrefix(r.URL.Path, apiPrefix) || public {
			next.ServeHTTP(w, r)

			return
		}

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()

		h, ok := g.sessions.use(sessionOf(r))

		var untrack func()
		if ok {
			untrack, ok = g.sessions.track(h, cancel)
		}

		if !ok {
			writeError(w, contract.Errorf(contract.Invalid, "%s", signInHint), http.StatusUnauthorized)

			return
		}

		defer untrack()

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// signInHint tells a browser without a session how to get one.
const signInHint = "open the dashboard with lo ui, or from another machine with a code from lo ui code"

// sessionOf is the secret of the session that r carries: in its header or, for a WebSocket, as a subprotocol.
func sessionOf(r *http.Request) string {
	if secret := r.Header.Get(sessionHeader); secret != "" {
		return secret
	}

	for _, offered := range r.Header.Values("Sec-WebSocket-Protocol") {
		for protocol := range strings.SplitSeq(offered, ",") {
			if secret, ok := strings.CutPrefix(strings.TrimSpace(protocol), sessionProtocol); ok {
				return secret
			}
		}
	}

	return ""
}

// signedIn is the answer to a sign-in: the secret the page sends with every request.
type signedIn struct {
	Session string `json:"session"`
}

type sessionRequest struct {
	Token string `json:"token"`
	Code  string `json:"code"`
}

// signIn opens a session for a one-time code, or for the install token when the request was made on this machine,
// and answers with its secret. The page keeps it in localStorage, which only its own origin, port included, reads.
func (g *gate) signIn(w http.ResponseWriter, r *http.Request) {
	var req sessionRequest
	if err := json.UnmarshalRead(r.Body, &req); err != nil {
		writeError(w, contract.Errorf(contract.Invalid, "read the sign-in: %v", err), http.StatusBadRequest)

		return
	}

	ok := (req.Code != "" && g.sessions.useCode(req.Code)) ||
		(req.Token != "" && g.local(r) && g.sessions.tokenMatches(req.Token))
	if !ok {
		writeError(w, contract.Errorf(contract.Invalid, "wrong or expired sign-in; "+signInHint),
			http.StatusUnauthorized)

		return
	}

	secret, err := g.sessions.create(r.Host, r.UserAgent())
	if err != nil {
		writeError(w, err, http.StatusInternalServerError)

		return
	}

	writeJSON(w, signedIn{Session: secret})
}

const notBuilt = `<!doctype html><meta charset="utf-8"><title>localspace</title>
<p>This lo was built without the dashboard. Build it with <code>make build</code>, which needs Node and pnpm.</p>`

// frontend serves the built single-page app: files that exist, and index.html for every other path so that the
// app's own routes load. index.html carries no data: loading a page sends no credential, and the page reads its data
// through the API with its session.
func frontend(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(dist, "index.html"); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(notBuilt))

			return
		}

		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" {
			if _, err := fs.Stat(dist, name); err == nil {
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}

				files.ServeHTTP(w, r)

				return
			}
		}

		w.Header().Set("Cache-Control", "no-cache")

		http.ServeFileFS(w, r, dist, "index.html")
	})
}

// writeJSON writes v with encoding/json/v2, so empty slices and maps are [] and {}, never null.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, v)
}

type errorBody struct {
	Error *contract.Error `json:"error"`
	// Domains is set when the refusal is a template's domains that this machine has not approved: the page asks
	// the user and sends the request again with allowDomains.
	Domains *contract.DomainsError `json:"domains,omitempty"`
	// Needs is set when the refusal is services that a selected one needs: the page asks the user and sends the
	// request again with deps.
	Needs *contract.NeedsError `json:"needs,omitempty"`
	// Short is set when the refusal is that the machine looks short for a start: the page asks the user and sends the
	// request again with anyway.
	Short *contract.StartNeed `json:"short,omitempty"`
	// Forceable is true when the same request with force overrides the refusal; see [contract.Forceable]. The page
	// offers force only then.
	Forceable bool `json:"forceable,omitempty"`
}

// statusOf maps an error's code to its HTTP status.
func statusOf(err error) int {
	switch asContractError(err).Code {
	case contract.Invalid:
		return http.StatusBadRequest
	case contract.NotFound:
		return http.StatusNotFound
	case contract.Conflict:
		return http.StatusConflict
	case contract.Unavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// writeError writes {"error": {"code", "message"}}, the body the CLI prints with --json, and what a refusal asks the
// user.
func writeError(w http.ResponseWriter, err error, status int) {
	e := asContractError(err)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	body := errorBody{Error: e, Forceable: contract.IsForceable(err)}
	body.Domains, _ = errors.AsType[*contract.DomainsError](err)
	body.Needs, _ = errors.AsType[*contract.NeedsError](err)

	if short, ok := errors.AsType[*contract.ShortError](err); ok {
		body.Short = &short.Need
	}

	_ = json.MarshalWrite(w, body)
}
