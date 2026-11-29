package ui

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	eventsPoll      = 250 * time.Millisecond
	eventsBatch     = 500
	eventsBacklog   = 50
	heartbeatPeriod = 15 * time.Second
)

// api holds the handlers; each calls the core and writes what it returns.
type api struct {
	core    contract.Core
	plugins contract.Plugins
	mcp     contract.MCP
	sampler *sampler
}

func (a *api) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces", a.list)
	mux.HandleFunc("POST /api/workspaces", a.create)
	mux.HandleFunc("GET /api/workspaces/{ws}", a.get)
	mux.HandleFunc("DELETE /api/workspaces/{ws}", a.remove)
	mux.HandleFunc("POST /api/workspaces/{ws}/up", a.up)
	mux.HandleFunc("GET /api/workspaces/{ws}/need", a.need)
	mux.HandleFunc("POST /api/workspaces/{ws}/down", a.down)
	mux.HandleFunc("POST /api/workspaces/{ws}/set", a.set)
	mux.HandleFunc("POST /api/workspaces/{ws}/checkout", a.checkout)
	mux.HandleFunc("GET /api/workspaces/{ws}/checkout", a.checkoutPlan)
	mux.HandleFunc("GET /api/checkouts", a.checkouts)
	mux.HandleFunc("DELETE /api/checkouts", a.releaseCheckout)
	mux.HandleFunc("POST /api/workspaces/{ws}/resources/{res}/reset", a.reset)
	mux.HandleFunc("GET /api/workspaces/{ws}/data-sizes", a.dataSizes)
	mux.HandleFunc("GET /api/workspaces/{ws}/services/{svc}/env", a.env)
	mux.HandleFunc("GET /api/workspaces/{ws}/services/{svc}/source", a.serviceSource)
	mux.HandleFunc("GET /api/workspaces/{ws}/services/{svc}/commits/{sha}", a.serviceCommit)
	mux.HandleFunc("POST /api/workspaces/{ws}/services/{svc}/restart", a.restart)
	mux.HandleFunc("POST /api/workspaces/{ws}/restart", a.restartSome)
	mux.HandleFunc("GET /api/workspaces/{ws}/services/{svc}/shell", a.shell)
	mux.HandleFunc("GET /api/workspaces/{ws}/services/{svc}/editors", a.editors)
	mux.HandleFunc("POST /api/workspaces/{ws}/services/{svc}/open", a.openIn)
	mux.HandleFunc("GET /api/workspaces/{ws}/units/{unit}/runs", a.runs)
	mux.HandleFunc("GET /api/workspaces/{ws}/units/{unit}/runs/{run}", a.run)
	mux.HandleFunc("DELETE /api/workspaces/{ws}/units/{unit}/runs", a.removeRuns)
	mux.HandleFunc("DELETE /api/workspaces/{ws}/units/{unit}/runs/{run}", a.removeRuns)
	mux.HandleFunc("GET /api/workspaces/{ws}/logs", a.logs)
	mux.HandleFunc("GET /api/shared", a.sharedList)
	mux.HandleFunc("DELETE /api/shared/{name}", a.sharedRemove)
	mux.HandleFunc("GET /api/graph", a.graph)
	mux.HandleFunc("GET /api/templates", a.templates)
	mux.HandleFunc("GET /api/templates/{t}/validate", a.validate)
	mux.HandleFunc("GET /api/templates/{t}/branches", a.branches)
	mux.HandleFunc("GET /api/secrets", a.secrets)
	mux.HandleFunc("PUT /api/secrets/{path...}", a.setSecret)
	mux.HandleFunc("GET /api/events", a.events)
	mux.HandleFunc("GET /api/usage", a.usage)
	mux.HandleFunc("GET /api/settings", a.settings)
	mux.HandleFunc("PUT /api/settings/proxy", a.setProxy)
	mux.HandleFunc("PUT /api/settings/usage", a.setUsage)
	mux.HandleFunc("POST /api/settings/proxy/restart", a.restartProxy)
	mux.HandleFunc("GET /api/settings/dns/setup", a.dnsSetup)
	mux.HandleFunc("GET /api/settings/ca/trust", a.caTrust)
	mux.HandleFunc("GET /api/settings/setup", a.setup)
	mux.HandleFunc("GET /api/about", a.about)
	mux.HandleFunc("GET /api/plugins", a.pluginList)
	mux.HandleFunc("POST /api/plugins", a.pluginInstall)
	mux.HandleFunc("DELETE /api/plugins/{name}", a.pluginRemove)
	mux.HandleFunc("GET /api/mcp", a.mcpInfo)
	mux.HandleFunc("PUT /api/mcp", a.setMCP)
}

func (a *api) graph(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Graph(r.Context())
	respond(w, v, err)
}

func (a *api) settings(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Settings(r.Context())
	respond(w, v, err)
}

// about is GET /api/about[?check=true]: the version and paths, and with check, the newest release.
func (a *api) about(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.About(r.Context(), r.URL.Query().Get("check") == "true")
	respond(w, v, err)
}

func (a *api) setProxy(w http.ResponseWriter, r *http.Request) {
	var req contract.ProxyConfig
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.core.SetProxy(detached(r), req)
	respond(w, v, err)
}

// setUsage is PUT /api/settings/usage: whether what workspaces use is recorded.
func (a *api) setUsage(w http.ResponseWriter, r *http.Request) {
	var req contract.UsageConfig
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.core.SetUsage(detached(r), req)
	respond(w, v, err)
}

// need is GET /api/workspaces/{ws}/need[?service=...]: what up would take on average and what the machine has free,
// for the dialog that asks before a start the machine looks short for.
func (a *api) need(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.StartNeed(r.Context(), contract.UpRequest{
		Name: r.PathValue("ws"), Services: r.URL.Query()["service"],
	})
	respond(w, v, err)
}

// restartProxy is POST /api/settings/proxy/restart: `lo proxy restart`.
func (a *api) restartProxy(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.RestartProxy(detached(r))
	respond(w, v, err)
}

// pluginList is GET /api/plugins: `lo plugin ls`.
func (a *api) pluginList(w http.ResponseWriter, r *http.Request) {
	v, err := a.plugins.List(r.Context())
	respond(w, v, err)
}

// pluginInstall is POST /api/plugins: `lo plugin install`. What it provides is usable at once.
func (a *api) pluginInstall(w http.ResponseWriter, r *http.Request) {
	var req contract.PluginInstall
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.plugins.Install(detached(r), req)
	respond(w, v, err)
}

// pluginRemove is DELETE /api/plugins/{name}: `lo plugin rm`. What it provided stops being usable at once.
func (a *api) pluginRemove(w http.ResponseWriter, r *http.Request) {
	v, err := a.plugins.Remove(detached(r), r.PathValue("name"))
	respond(w, v, err)
}

// mcpInfo is GET /api/mcp: how to register `lo mcp` in an agent's client, and the tools it offers.
func (a *api) mcpInfo(w http.ResponseWriter, r *http.Request) {
	v, err := a.mcp.Info(r.Context())
	respond(w, v, err)
}

// mcpState is what PUT /api/mcp takes.
type mcpState struct {
	Enabled bool `json:"enabled"`
}

// setMCP is PUT /api/mcp: turn `lo mcp` on or off.
func (a *api) setMCP(w http.ResponseWriter, r *http.Request) {
	var req mcpState
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.mcp.SetEnabled(detached(r), req.Enabled)
	respond(w, v, err)
}

// respond writes v, or the error with the status its code maps to.
func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		writeError(w, err, statusOf(err))

		return
	}

	writeJSON(w, v)
}

// decode reads a JSON body into v; an empty body leaves v as it is.
func decode(r *http.Request, v any) error {
	b, err := io.ReadAll(r.Body)
	if err == nil && len(b) > 0 {
		err = json.Unmarshal(b, v)
	}

	if err != nil {
		return contract.Errorf(contract.Invalid, "request body: %w", err)
	}

	return nil
}

// detached keeps a state change running when the browser goes away, so closing a tab never stops an up halfway.
func detached(r *http.Request) context.Context {
	return context.WithoutCancel(r.Context())
}

func flag(r *http.Request, name string) bool {
	v, _ := strconv.ParseBool(r.URL.Query().Get(name))

	return v
}

func (a *api) list(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.List(r.Context())
	respond(w, v, err)
}

func (a *api) create(w http.ResponseWriter, r *http.Request) {
	var req contract.NewRequest
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.core.New(detached(r), req)
	respond(w, v, err)
}

func (a *api) get(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Get(r.Context(), r.PathValue("ws"))
	respond(w, v, err)
}

func (a *api) remove(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Remove(detached(r), r.PathValue("ws"), flag(r, "force"))
	respond(w, v, err)
}

// upRequest is the body of POST .../up.
type upRequest struct {
	Services []string                     `json:"services"`
	Env      map[string]map[string]string `json:"env"`
	// Anyway starts although the machine looks short for it, once the user agreed.
	Anyway bool `json:"anyway"`
}

func (a *api) up(w http.ResponseWriter, r *http.Request) {
	var req upRequest
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.core.Up(detached(r), contract.UpRequest{
		Name: r.PathValue("ws"), Services: req.Services, Env: req.Env, Anyway: req.Anyway,
	})
	respond(w, v, err)
}

// downRequest is the body of POST .../down.
type downRequest struct {
	Services []string `json:"services"`
}

func (a *api) down(w http.ResponseWriter, r *http.Request) {
	var req downRequest
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	v, err := a.core.Down(detached(r), r.PathValue("ws"), req.Services)
	respond(w, v, err)
}

func (a *api) set(w http.ResponseWriter, r *http.Request) {
	var req contract.SetRequest
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	req.Name = r.PathValue("ws")
	v, err := a.core.Set(detached(r), req)
	respond(w, v, err)
}

func (a *api) checkout(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Checkout(detached(r), r.PathValue("ws"))
	respond(w, v, err)
}

// checkoutPlan is GET /api/workspaces/{ws}/checkout: what POST would do, for the dialog that confirms it.
func (a *api) checkoutPlan(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.CheckoutPlan(r.Context(), r.PathValue("ws"))
	respond(w, v, err)
}

// checkouts is GET /api/checkouts: the canonical ports forwarded now.
func (a *api) checkouts(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Checkouts(r.Context())
	respond(w, v, err)
}

// releaseCheckout is DELETE /api/checkouts: `lo checkout --release`.
func (a *api) releaseCheckout(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.ReleaseCheckout(detached(r))
	respond(w, v, err)
}

func (a *api) reset(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.DBReset(detached(r), r.PathValue("ws"), r.PathValue("res"))
	respond(w, v, err)
}

// dataSizes is how much data each resource holds, `lo db size`; slow enough that the page asks for it on its own.
func (a *api) dataSizes(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.DataSizes(r.Context(), r.PathValue("ws"))
	respond(w, v, err)
}

func (a *api) env(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Env(r.Context(), r.PathValue("ws"), r.PathValue("svc"), flag(r, "reveal"))
	respond(w, v, err)
}

func (a *api) sharedList(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.SharedList(r.Context())
	respond(w, v, err)
}

func (a *api) sharedRemove(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.SharedRemove(detached(r), r.PathValue("name"), flag(r, "force"))
	respond(w, v, err)
}

func (a *api) templates(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Templates(r.Context())
	respond(w, v, err)
}

func (a *api) validate(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.ValidateTemplate(r.Context(), r.PathValue("t"))
	respond(w, v, err)
}

func (a *api) branches(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.TemplateBranches(r.Context(), r.PathValue("t"), r.URL.Query().Get("match"))
	respond(w, v, err)
}

func (a *api) secrets(w http.ResponseWriter, r *http.Request) {
	v, err := a.core.Secrets(r.Context())
	respond(w, v, err)
}

// secretRequest is the body of PUT /api/secrets/{path}.
type secretRequest struct {
	Value string `json:"value"`
}

// secretSet is what PUT /api/secrets/{path} returns; never the value.
type secretSet struct {
	Path string `json:"path"`
}

func (a *api) setSecret(w http.ResponseWriter, r *http.Request) {
	var req secretRequest
	if err := decode(r, &req); err != nil {
		respond(w, nil, err)

		return
	}

	path := r.PathValue("path")
	respond(w, secretSet{Path: path}, a.core.SetSecret(r.Context(), path, req.Value))
}

// sse writes server-sent events.
type sse struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func startSSE(w http.ResponseWriter) *sse {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	s := &sse{w: w, rc: http.NewResponseController(w)}
	_ = s.rc.Flush()

	return s
}

// send writes one event; id and event are omitted when empty, and an event without a name reaches onmessage.
func (s *sse) send(id, event string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", event, err)
	}

	if id != "" {
		if _, err = fmt.Fprintf(s.w, "id: %s\n", id); err != nil {
			return fmt.Errorf("write event: %w", err)
		}
	}

	if event != "" {
		if _, err = fmt.Fprintf(s.w, "event: %s\n", event); err != nil {
			return fmt.Errorf("write event: %w", err)
		}
	}

	if _, err = fmt.Fprintf(s.w, "data: %s\n\n", data); err != nil {
		return fmt.Errorf("write event: %w", err)
	}

	if err = s.rc.Flush(); err != nil {
		return fmt.Errorf("flush event: %w", err)
	}

	return nil
}

func (s *sse) heartbeat() error {
	if _, err := io.WriteString(s.w, ": ping\n\n"); err != nil {
		return fmt.Errorf("write heartbeat: %w", err)
	}

	if err := s.rc.Flush(); err != nil {
		return fmt.Errorf("flush heartbeat: %w", err)
	}

	return nil
}

// logs streams log lines as `line` events, then `end`, or `error` when the core refuses.
func (a *api) logs(w http.ResponseWriter, r *http.Request) {
	s := startSSE(w)

	err := a.core.Logs(r.Context(), r.PathValue("ws"), r.URL.Query()["unit"], flag(r, "follow"),
		func(line contract.LogLine) error { return s.send("", "line", line) })
	if err != nil && r.Context().Err() == nil {
		_ = s.send("", "error", errorBody{Error: asContractError(err)})

		return
	}

	_ = s.send("", "end", struct{}{})
}

func asContractError(err error) *contract.Error {
	if e, ok := errors.AsType[*contract.Error](err); ok {
		return e
	}

	return &contract.Error{Message: err.Error()}
}

// events streams every recorded event as it is written, by any lo process, as unnamed messages whose data carries
// the type: the event's seq is its SSE id, so a reconnecting browser sends Last-Event-ID and misses nothing. A new
// stream starts with the newest events.
func (a *api) events(w http.ResponseWriter, r *http.Request) {
	after := int64(-1)

	for _, v := range []string{r.Header.Get("Last-Event-ID"), r.URL.Query().Get("after")} {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			after = n

			break
		}
	}

	s := startSSE(w)
	poll := time.NewTicker(eventsPoll)
	beat := time.NewTicker(heartbeatPeriod)

	defer poll.Stop()
	defer beat.Stop()

	for {
		limit := eventsBatch
		if after < 0 {
			limit = eventsBacklog
		}

		events, err := a.core.Events(r.Context(), after, limit)
		if err != nil {
			return
		}

		for _, e := range events {
			if err = s.send(strconv.FormatInt(e.Seq, 10), "", e); err != nil {
				return
			}

			after = e.Seq
		}

		if after < 0 {
			after = 0
		}

		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			if s.heartbeat() != nil {
				return
			}
		case <-poll.C:
		}
	}
}
