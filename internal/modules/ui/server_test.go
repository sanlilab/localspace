package ui_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

// Any web page the user opens can send requests to 127.0.0.1; the API must refuse a foreign Host (DNS rebinding),
// a request without the session, and a state change from another origin, or a page could drive `lo rm`.
func TestAPIRefusesRequestsFromOtherPages(t *testing.T) {
	t.Parallel()

	h := ui.NewHandler(ui.Options{Port: 7090, Token: "secret", Dist: fstest.MapFS{"index.html": {}}})

	cases := []struct {
		name    string
		host    string
		session bool
		origin  string
		want    int
	}{
		{"foreign host", "evil.example:7090", true, "", http.StatusForbidden},
		{"no session", "127.0.0.1:7090", false, "", http.StatusUnauthorized},
		{"foreign origin", "127.0.0.1:7090", true, "http://localhost:3000", http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/workspaces/shop-a",
				strings.NewReader(""))
			req.Host = tc.host

			if tc.session {
				req.Header.Set("X-Lo-Session", "secret")
			}

			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

// pageCore holds one workspace and events 1 to 4; only the reads of a page's first data are called.
type pageCore struct {
	eventsCore
}

// Events answers a negative after as the core does: with the newest events.
func (c pageCore) Events(ctx context.Context, after int64, limit int) ([]contract.Event, error) {
	if after < 0 {
		return []contract.Event{{Seq: 4, Type: contract.EventUnitReady, Owner: "ws"}}, nil
	}

	return c.eventsCore.Events(ctx, after, limit)
}

func (pageCore) List(context.Context) ([]contract.Workspace, error) {
	return []contract.Workspace{{Name: "shop"}}, nil
}

func (pageCore) Get(_ context.Context, name string) (contract.Workspace, error) {
	return contract.Workspace{Name: name}, nil
}

func (pageCore) SharedList(context.Context) ([]contract.SharedInstance, error) { return nil, nil }

func (pageCore) Settings(context.Context) (contract.Settings, error) { return contract.Settings{}, nil }

// The page asks for its first data in one request while its script loads: what the layout reads and what the page
// at the path reads, under the page's query keys, with the newest event that the data already holds. Only a
// session gets it, as with every other read.
func TestPreloadIsThePagesFirstDataAndNeedsASession(t *testing.T) {
	t.Parallel()

	h := ui.NewHandler(ui.Options{Core: pageCore{}, Port: 7090, Token: token, Dist: fstest.MapFS{}})
	secret := signInWithToken(t, h, "127.0.0.1:7090")
	path := "/api/preload?path=" + url.QueryEscape("/workspaces/shop")

	if resp := call(t, h, http.MethodGet, "127.0.0.1:7090", path, "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("preload without a session: %s, want 401", resp.Status)
	}

	resp := call(t, h, http.MethodGet, "127.0.0.1:7090", path, "", withSession(secret))

	var got struct {
		Seq     int64 `json:"seq"`
		Queries []struct {
			Key  []string       `json:"key"`
			Data jsontext.Value `json:"data"`
		} `json:"queries"`
	}

	if err := json.UnmarshalRead(resp.Body, &got); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("preload: %s, %v", resp.Status, err)
	}

	if got.Seq != 4 {
		t.Errorf("seq = %d, want 4, the newest event", got.Seq)
	}

	data := map[string]string{}
	for _, q := range got.Queries {
		data[strings.Join(q.Key, "/")] = string(q.Data)
	}

	for key, want := range map[string]string{
		"workspaces": `"name":"shop"`, "workspaces/shop": `"name":"shop"`, "shared": "[]", "settings": `"proxy"`,
	} {
		if !strings.Contains(data[key], want) {
			t.Errorf("query %s = %s, want it to hold %s", key, data[key], want)
		}
	}
}

// Loading a page sends no credential, now that the session is not a cookie, so index.html carries no data, also
// not to a browser that has a session: the page reads its data through the API with its session.
func TestThePageCarriesNoData(t *testing.T) {
	t.Parallel()

	index := "<html><head></head><body></body></html>"
	h := ui.NewHandler(ui.Options{
		Core: eventsCore{}, Port: 7090, Token: token, Dist: fstest.MapFS{"index.html": {Data: []byte(index)}},
	})
	secret := signInWithToken(t, h, "127.0.0.1:7090")

	for _, mutate := range []func(*http.Request){nil, withSession(secret)} {
		resp := call(t, h, http.MethodGet, "127.0.0.1:7090", "/workspaces/shop", "", mutate)
		if b, _ := io.ReadAll(resp.Body); string(b) != index {
			t.Fatalf("the page is not index.html as built: %s", b)
		}
	}
}

// refusingCore refuses to remove a workspace: "unsaved" for work that force deletes, any other for a reason force
// does not override.
type refusingCore struct {
	eventsCore
}

func (refusingCore) Remove(_ context.Context, name string, _ bool) (contract.Removal, error) {
	if name == "unsaved" {
		return contract.Removal{}, contract.Forceable(contract.Errorf(contract.Conflict, "%s has unsaved work", name))
	}

	return contract.Removal{}, contract.Errorf(contract.Conflict, "%s/repo is not a clone of the repo", name)
}

// The page offers to force a refused change only when force overrides that refusal. Force skips every such check, so
// after another refusal, such as a clone directory that holds another repository, it would delete unsaved work that
// the user was never shown.
func TestOnlyARefusalThatForceOverridesIsMarkedForceable(t *testing.T) {
	t.Parallel()

	var lc net.ListenConfig

	l, err := lc.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	port := l.Addr().(*net.TCPAddr).Port
	srv := httptest.NewUnstartedServer(ui.NewHandler(ui.Options{
		Core: refusingCore{}, Port: port, Token: "secret", Dist: fstest.MapFS{},
	}))
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)

	client := signIn(t, port, "secret")

	for name, want := range map[string]bool{"unsaved": true, "clone": false} {
		req, reqErr := http.NewRequestWithContext(
			t.Context(),
			http.MethodDelete,
			dashboard(port, "/api/workspaces/"+name),
			nil,
		)
		if reqErr != nil {
			t.Fatal(reqErr)
		}

		res, doErr := client.Do(req)
		if doErr != nil {
			t.Fatal(doErr)
		}

		var body struct {
			Forceable bool `json:"forceable"`
		}

		decodeErr := json.UnmarshalRead(res.Body, &body)
		_ = res.Body.Close()

		if decodeErr != nil || res.StatusCode != http.StatusConflict || body.Forceable != want {
			t.Errorf("%s: status %d, forceable %v (%v), want 409 and forceable %v", name, res.StatusCode,
				body.Forceable, decodeErr, want)
		}
	}
}

// The session lives in the page's localStorage, which any script running in the page can read; the policy lets only
// the dashboard's own scripts run there and no other site frame it.
func TestEveryResponseCarriesTheContentSecurityPolicy(t *testing.T) {
	t.Parallel()

	h := ui.NewHandler(ui.Options{
		Core: eventsCore{}, Port: 7090, Token: token,
		Dist: fstest.MapFS{"index.html": {Data: []byte("<html></html>")}, "assets/app.js": {Data: []byte("")}},
	})

	for _, path := range []string{"/", "/workspaces/shop", "/assets/app.js", "/api/health", "/api/workspaces"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			policy := call(t, h, http.MethodGet, "127.0.0.1:7090", path, "", nil).Header.Get("Content-Security-Policy")
			directives := strings.Split(policy, "; ")

			for _, want := range []string{
				"default-src 'self'", "script-src 'self'", "connect-src 'self'", "object-src 'none'",
				"base-uri 'none'", "frame-ancestors 'none'",
			} {
				if !slices.Contains(directives, want) {
					t.Errorf("Content-Security-Policy %q lacks %q", policy, want)
				}
			}
		})
	}
}
