package ui_test

import (
	"context"
	"encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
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
		name   string
		host   string
		cookie bool
		origin string
		want   int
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

			if tc.cookie {
				req.AddCookie(&http.Cookie{Name: "lo_session", Value: "secret"})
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

// pageCore holds one workspace whose name could end a script element; only the layout's reads are called.
type pageCore struct {
	eventsCore
}

func (pageCore) List(context.Context) ([]contract.Workspace, error) {
	return []contract.Workspace{{Name: "</script><script>alert(1)</script>"}}, nil
}

func (pageCore) SharedList(context.Context) ([]contract.SharedInstance, error) { return nil, nil }

func (pageCore) Settings(context.Context) (contract.Settings, error) { return contract.Settings{}, nil }

// index.html carries the page's data only for a signed-in browser, or any local page could read the workspaces by
// loading it; and a value in that data must not end its script element, or a workspace name could run a script.
func TestPageCarriesDataOnlyWithASession(t *testing.T) {
	t.Parallel()

	h := ui.NewHandler(ui.Options{
		Core: pageCore{}, Port: 7090, Token: token,
		Dist: fstest.MapFS{"index.html": {Data: []byte("<html><head></head><body></body></html>")}},
	})
	cookie := signInWithToken(t, h, "127.0.0.1:7090")

	get := func(signedIn bool) string {
		resp := call(t, h, http.MethodGet, "127.0.0.1:7090", "/", "", func(r *http.Request) {
			if signedIn {
				r.AddCookie(cookie)
			}
		})
		b, _ := io.ReadAll(resp.Body)

		return string(b)
	}

	if page := get(false); strings.Contains(page, "lo-preload") {
		t.Fatalf("page without a session carries data: %s", page)
	}

	page := get(true)
	if !strings.Contains(page, `\u003c/script\u003e\u003cscript\u003ealert(1)`) {
		t.Fatalf("page lacks its data: %s", page)
	}

	if strings.Count(page, "</script>") != 1 {
		t.Fatalf("a value ends the script element: %s", page)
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
