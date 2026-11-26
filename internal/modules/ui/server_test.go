package ui_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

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
