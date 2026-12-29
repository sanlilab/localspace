package ui_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/ui"
)

// checkoutCore makes shop-a-backend from the profile checkout. The machine looks short for a start.
type checkoutCore struct {
	pageCore
}

func (checkoutCore) Templates(context.Context) ([]contract.TemplateSummary, error) { return nil, nil }

func (checkoutCore) Profiles(context.Context) ([]contract.Profile, error) {
	return []contract.Profile{{Name: "checkout"}}, nil
}

func (checkoutCore) NewFromProfile(
	_ context.Context,
	profile string,
	r contract.NewRequest,
) ([]contract.Workspace, error) {
	return []contract.Workspace{{Name: r.Name + "-backend", Context: r.Name + " of " + profile}}, nil
}

func (checkoutCore) UpContext(
	_ context.Context,
	devContext string,
	r contract.UpRequest,
) ([]contract.UpResult, error) {
	if !r.AllowDomains {
		return nil, errors.New("the answer about the domains is lost")
	}

	if !r.Anyway {
		return nil, contract.Errorf(
			contract.Conflict,
			"%w",
			&contract.ShortError{
				Need: contract.StartNeed{Workspace: devContext + "-backend", Memory: 3 << 30, Short: true},
			},
		)
	}

	return []contract.UpResult{{Workspace: contract.Workspace{Name: devContext + "-backend"}}}, nil
}

func (checkoutCore) DownContext(_ context.Context, devContext string, force bool) ([]contract.Workspace, error) {
	if !force {
		return nil, contract.Forceable(contract.Errorf(contract.Conflict, "%s-backend is in use", devContext))
	}

	return []contract.Workspace{{Name: devContext + "-backend", Status: contract.StatusDown}}, nil
}

// The page makes the workspaces of a profile, and starts and stops their context. A refusal must carry what the page
// asks the user about it.
func TestThePageMakesStartsAndStopsTheWorkspacesOfAProfile(t *testing.T) {
	t.Parallel()

	h := ui.NewHandler(ui.Options{Core: checkoutCore{}, Port: 7090, Token: token, Dist: fstest.MapFS{}})
	secret := signInWithToken(t, h, "127.0.0.1:7090")

	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{http.MethodGet, "/api/profiles", "", http.StatusOK, `[{"name":"checkout"`},
		{http.MethodGet, "/api/preload?path=/templates", "", http.StatusOK, `{"key":["profiles"],"data":[{"name":"checkout"`},
		{
			http.MethodGet, "/api/preload?path=/profiles/checkout", "", http.StatusOK,
			`{"key":["profiles"],"data":[{"name":"checkout"`,
		},
		{
			http.MethodPost, "/api/profiles/checkout/workspaces", `{"name":"shop-a"}`, http.StatusOK,
			`"context":"shop-a of checkout"`,
		},
		{
			http.MethodPost, "/api/contexts/shop-a/up", `{"allowDomains":true}`, http.StatusConflict,
			`"short":{"workspace":"shop-a-backend"`,
		},
		{
			http.MethodPost, "/api/contexts/shop-a/up", `{"allowDomains":true,"anyway":true}`, http.StatusOK,
			`"name":"shop-a-backend"`,
		},
		{http.MethodPost, "/api/contexts/shop-a/down", `{}`, http.StatusConflict, `"forceable":true`},
		{http.MethodPost, "/api/contexts/shop-a/down", `{"force":true}`, http.StatusOK, `"status":"down"`},
	} {
		res := call(t, h, tc.method, "127.0.0.1:7090", tc.path, tc.body, withSession(secret))

		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}

		if got := string(body); res.StatusCode != tc.status || !strings.Contains(got, tc.want) {
			t.Errorf(
				"%s %s %s: %s %s, want %d with %s",
				tc.method,
				tc.path,
				tc.body,
				res.Status,
				got,
				tc.status,
				tc.want,
			)
		}
	}
}
