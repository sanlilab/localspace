package ui_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

const (
	token  = "secret"
	remote = "devbox.example.ts.net"
)

// call sends one request to h as a browser or lo would, from loopback unless mutate says otherwise.
func call(t *testing.T, h http.Handler, method, host, path, body string, mutate func(*http.Request)) *http.Response {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Host, req.RemoteAddr = host, "127.0.0.1:50000"

	if mutate != nil {
		mutate(req)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec.Result()
}

func bearer(req *http.Request) { req.Header.Set("Authorization", "Bearer "+token) }

// sessionFrom is the session secret a sign-in answered with; empty when it gave none.
func sessionFrom(resp *http.Response) string {
	var body struct {
		Session string `json:"session"`
	}

	if resp.StatusCode != http.StatusOK || json.UnmarshalRead(resp.Body, &body) != nil {
		return ""
	}

	return body.Session
}

// withSession sends secret as the page does: in its header.
func withSession(secret string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("X-Lo-Session", secret) }
}

// signInWithToken signs in as lo ui does, from this machine, and returns the session secret.
func signInWithToken(t *testing.T, h http.Handler, host string) string {
	t.Helper()

	resp := call(t, h, http.MethodPost, host, "/api/session", `{"token":"`+token+`"}`, nil)
	if secret := sessionFrom(resp); secret != "" {
		return secret
	}

	t.Fatalf("sign-in with the token: %s", resp.Status)

	return ""
}

// newCode asks for a sign-in code as lo ui code does.
func newCode(t *testing.T, h http.Handler) string {
	t.Helper()

	resp := call(t, h, http.MethodPost, "127.0.0.1:7090", "/api/admin/codes", "", bearer)

	var c ui.SignInCode
	if err := json.UnmarshalRead(resp.Body, &c); err != nil || c.Code == "" {
		t.Fatalf("new code: %s, %v", resp.Status, err)
	}

	return c.Code
}

// The install token never leaves this machine for another one: it opens a session only for a request made here,
// not through a reverse proxy, or anyone who saw it could sign in again after being signed out.
func TestTheInstallTokenSignsInOnlyOnThisMachine(t *testing.T) {
	t.Parallel()

	h := ui.NewHandler(ui.Options{Port: 7090, Hosts: []string{remote}, Token: token, Dist: fstest.MapFS{}})
	body := `{"token":"` + token + `"}`

	for _, tc := range []struct {
		name   string
		host   string
		mutate func(*http.Request)
		want   int
	}{
		{"lo ui on this machine", "127.0.0.1:7090", nil, http.StatusOK},
		{"through the proxy's host", remote, nil, http.StatusUnauthorized},
		{"forwarded by a proxy", "127.0.0.1:7090", func(r *http.Request) {
			r.Header.Set("X-Forwarded-For", "100.64.0.7")
		}, http.StatusUnauthorized},
		{"from another machine", "127.0.0.1:7090", func(r *http.Request) {
			r.RemoteAddr = "192.0.2.10:50000"
		}, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if resp := call(
				t,
				h,
				http.MethodPost,
				tc.host,
				"/api/session",
				body,
				tc.mutate,
			); resp.StatusCode != tc.want {
				t.Fatalf("got %s, want %d", resp.Status, tc.want)
			}
		})
	}
}

// listCore has no workspaces; the test only reads the list.
type listCore struct {
	eventsCore
}

func (listCore) List(context.Context) ([]contract.Workspace, error) { return nil, nil }

// Browsers do not tell cookies apart by port: a session cookie of the dashboard on 127.0.0.1:7090 went to every
// service of a workspace that the browser opened on 127.0.0.1, and one in a container could use it for the
// dashboard's shell. The session is a secret the page keeps in its own storage and sends in a header, or for a
// WebSocket, which takes no header from a page, as a subprotocol. A cookie carries nothing, and neither does the
// URL, which reverse proxies log and the browser keeps in its history.
func TestASessionTravelsInAHeaderNotInACookie(t *testing.T) {
	t.Parallel()

	h := ui.NewHandler(ui.Options{Core: listCore{}, Port: 7090, Token: token, Dist: fstest.MapFS{}})

	resp := call(t, h, http.MethodPost, "127.0.0.1:7090", "/api/session", `{"token":"`+token+`"}`, nil)
	if cookies := resp.Cookies(); len(cookies) > 0 {
		t.Fatalf("the sign-in set cookies %v", cookies)
	}

	secret := sessionFrom(resp)
	if secret == "" {
		t.Fatalf("the sign-in gave no session: %s", resp.Status)
	}

	for name, tc := range map[string]struct {
		path   string
		mutate func(*http.Request)
		want   int
	}{
		"header": {"/api/workspaces", withSession(secret), http.StatusOK},
		"subprotocol": {"/api/workspaces", func(r *http.Request) {
			r.Header.Set("Sec-WebSocket-Protocol", "lo.shell, lo.session."+secret)
		}, http.StatusOK},
		"another subprotocol": {"/api/workspaces", func(r *http.Request) {
			r.Header.Set("Sec-WebSocket-Protocol", "lo.shell, "+secret)
		}, http.StatusUnauthorized},
		"query": {"/api/workspaces?session=" + secret, nil, http.StatusUnauthorized},
		"cookie": {"/api/workspaces", func(r *http.Request) {
			r.Header.Set("Cookie", "lo_session="+secret)
		}, http.StatusUnauthorized},
	} {
		if got := call(t, h, http.MethodGet, "127.0.0.1:7090", tc.path, "", tc.mutate); got.StatusCode != tc.want {
			t.Errorf("%s: %s, want %d", name, got.Status, tc.want)
		}
	}
}

// A sign-in code works once and only for 5 minutes, and only lo on this machine can make one.
func TestACodeSignsInOnceAndExpires(t *testing.T) {
	t.Parallel()

	var (
		mu  sync.Mutex
		now = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	)

	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()

		return now
	}

	h := ui.NewHandler(ui.Options{Port: 7090, Hosts: []string{remote}, Token: token, Now: clock, Dist: fstest.MapFS{}})
	viaProxy := func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "https") }
	signIn := func(code string) *http.Response {
		return call(t, h, http.MethodPost, remote, "/api/session", `{"code":"`+code+`"}`, viaProxy)
	}

	code := newCode(t, h)

	first := signIn(code)
	if secret := sessionFrom(first); secret == "" {
		t.Fatalf("first use: %s, want a session", first.Status)
	}

	if again := signIn(code); again.StatusCode != http.StatusUnauthorized {
		t.Fatalf("second use of a code: %s, want 401", again.Status)
	}

	late := newCode(t, h)

	mu.Lock()
	now = now.Add(6 * time.Minute)
	mu.Unlock()

	if resp := signIn(late); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a code 6 minutes old: %s, want 401", resp.Status)
	}

	if resp := call(t, h, http.MethodPost, remote, "/api/admin/codes", "", bearer); resp.StatusCode !=
		http.StatusUnauthorized {
		t.Fatalf("a code asked for through the proxy: %s, want 401", resp.Status)
	}
}

// Signing a browser out ends its access at once: the next request is refused, a stream it holds open closes, and
// it cannot sign in again without a new code.
func TestASignedOutSessionLosesItsAccessAndItsOpenStreams(t *testing.T) {
	t.Parallel()

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewUnstartedServer(ui.NewHandler(ui.Options{
		Core: eventsCore{}, Port: l.Addr().(*net.TCPAddr).Port, Hosts: []string{remote}, Token: token,
		Dist: fstest.MapFS{},
	}))
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)

	send := func(method, path, body, secret string, mutate func(*http.Request)) *http.Response {
		req, reqErr := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
		if reqErr != nil {
			t.Fatal(reqErr)
		}

		if secret != "" {
			req.Host = remote
			withSession(secret)(req)
		}

		if mutate != nil {
			mutate(req)
		}

		resp, doErr := http.DefaultClient.Do(req)
		if doErr != nil {
			t.Fatal(doErr)
		}

		return resp
	}

	var c ui.SignInCode
	if err = json.UnmarshalRead(send(http.MethodPost, "/api/admin/codes", "", "", bearer).Body, &c); err != nil {
		t.Fatal(err)
	}

	signIn := send(http.MethodPost, "/api/session", `{"code":"`+c.Code+`"}`, "",
		func(r *http.Request) { r.Host = remote })
	secret := sessionFrom(signIn)

	if secret == "" {
		t.Fatalf("sign-in with a code: %s", signIn.Status)
	}

	stream := send(http.MethodGet, "/api/events", "", secret, nil)
	defer stream.Body.Close()

	if stream.StatusCode != http.StatusOK {
		t.Fatalf("events: %s", stream.Status)
	}

	var list []ui.SessionInfo
	if err = json.UnmarshalRead(send(http.MethodGet, "/api/admin/sessions", "", "", bearer).Body, &list); err != nil ||
		len(list) != 1 {
		t.Fatalf("sessions: %v, %v", list, err)
	}

	if resp := send(http.MethodDelete, "/api/admin/sessions/"+list[0].ID, "", "", bearer); resp.StatusCode !=
		http.StatusOK {
		t.Fatalf("sign out: %s", resp.Status)
	}

	ended := make(chan struct{})

	go func() {
		defer close(ended)

		for scanner := bufio.NewScanner(stream.Body); scanner.Scan(); { //nolint:revive // drain until it closes
		}
	}()

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the event stream of a signed-out session stays open")
	}

	if resp := send(http.MethodGet, "/api/events", "", secret, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a request after sign-out: %s, want 401", resp.Status)
	}

	again := send(http.MethodPost, "/api/session", `{"code":"`+c.Code+`"}`, "",
		func(r *http.Request) { r.Host = remote })
	if again.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sign-in again with the used code: %s, want 401", again.Status)
	}
}
