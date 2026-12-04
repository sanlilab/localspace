package ui_test

import (
	"bufio"
	"encoding/json/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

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

func sessionCookie(resp *http.Response) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == "lo_session" {
			return c
		}
	}

	return nil
}

// signInWithToken signs in as lo ui does, from this machine, and returns the session cookie.
func signInWithToken(t *testing.T, h http.Handler, host string) *http.Cookie {
	t.Helper()

	resp := call(t, h, http.MethodPost, host, "/api/session", `{"token":"`+token+`"}`, nil)
	if c := sessionCookie(resp); resp.StatusCode == http.StatusOK && c != nil {
		return c
	}

	t.Fatalf("sign-in with the token: %s", resp.Status)

	return nil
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

// A sign-in code works once and only for 5 minutes, and only lo on this machine can make one; the cookie a browser
// gets behind an HTTPS proxy is Secure, so it never travels in clear.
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
	if c := sessionCookie(first); first.StatusCode != http.StatusOK || c == nil || !c.Secure {
		t.Fatalf("first use: %s, cookie %+v; want a Secure session cookie", first.Status, c)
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

	send := func(method, path, body string, cookie *http.Cookie, mutate func(*http.Request)) *http.Response {
		req, reqErr := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
		if reqErr != nil {
			t.Fatal(reqErr)
		}

		if cookie != nil {
			req.Host = remote
			req.AddCookie(cookie)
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
	if err = json.UnmarshalRead(send(http.MethodPost, "/api/admin/codes", "", nil, bearer).Body, &c); err != nil {
		t.Fatal(err)
	}

	signIn := send(http.MethodPost, "/api/session", `{"code":"`+c.Code+`"}`, nil,
		func(r *http.Request) { r.Host = remote })
	cookie := sessionCookie(signIn)

	if cookie == nil {
		t.Fatalf("sign-in with a code: %s", signIn.Status)
	}

	stream := send(http.MethodGet, "/api/events", "", cookie, nil)
	defer stream.Body.Close()

	if stream.StatusCode != http.StatusOK {
		t.Fatalf("events: %s", stream.Status)
	}

	var list []ui.SessionInfo
	if err = json.UnmarshalRead(send(http.MethodGet, "/api/admin/sessions", "", nil, bearer).Body, &list); err != nil ||
		len(list) != 1 {
		t.Fatalf("sessions: %v, %v", list, err)
	}

	if resp := send(http.MethodDelete, "/api/admin/sessions/"+list[0].ID, "", nil, bearer); resp.StatusCode !=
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

	if resp := send(http.MethodGet, "/api/events", "", cookie, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a request after sign-out: %s, want 401", resp.Status)
	}

	again := send(http.MethodPost, "/api/session", `{"code":"`+c.Code+`"}`, nil,
		func(r *http.Request) { r.Host = remote })
	if again.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sign-in again with the used code: %s, want 401", again.Status)
	}
}
