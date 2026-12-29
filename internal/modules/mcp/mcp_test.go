package mcp_test

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/guide"
	"github.com/sanlilab/localspace/internal/kernel"
	lomcp "github.com/sanlilab/localspace/internal/modules/mcp"
	"github.com/sanlilab/localspace/internal/modules/pluginhost"
)

// An agent reaches a plugin's tool through `lo mcp` beside lo's own, and reads a refusal as the tool's error with
// its code, as `lo --json` prints one, rather than as a broken call. Turned off, the server gives an agent nothing:
// lo mcp does not start, and a session already running refuses every call.
func TestAgentCallsPluginToolsThroughLoMCP(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	refusedWhileOff(t)
	turnOn(t, true)

	session := startMCP(t, envsecretPlugin(t))

	if _, ok := tools(t, session)["workspaces"]; !ok {
		t.Fatal("lo's own tools are missing beside the plugin's")
	}

	if text, failed := call(t, session, "env_secret", map[string]any{"path": "strapi/app_keys"}); failed ||
		text != `{"variable":"LOCALSPACE_SECRET_STRAPI_APP_KEYS","set":true}` {
		t.Errorf("env_secret: %s (error %v)", text, failed)
	}

	if text, failed := call(t, session, "env_secret", map[string]any{}); !failed ||
		!strings.Contains(text, `"code":"invalid"`) {
		t.Errorf("env_secret without a path: %s (error %v), want an invalid error", text, failed)
	}

	turnOn(t, false)

	if text, failed := call(t, session, "env_secret", map[string]any{"path": "strapi/app_keys"}); !failed ||
		!strings.Contains(text, `"code":"conflict"`) {
		t.Errorf("env_secret after turning the server off: %s (error %v), want a conflict", text, failed)
	}
}

// lo's own tools answer as an agent reads them: an empty list is [], which null once was; a refusal keeps the
// core's code; arguments the schema does not allow are refused before the core is called; and a tool that may lose
// data is marked so, which clients read to ask before calling it.
func TestLoToolsAnswerAsAgentsReadThem(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	turnOn(t, true)

	session := startMCP(t, coreModule{})
	marks := tools(t, session)

	if a := marks["workspaces"]; a == nil || !a.ReadOnlyHint || !a.IdempotentHint {
		t.Errorf("workspaces annotations %+v, want read only", a)
	}

	if a := marks["remove_workspace"]; a == nil || a.ReadOnlyHint || a.DestructiveHint == nil || !*a.DestructiveHint {
		t.Errorf("remove_workspace annotations %+v, want destructive", a)
	}

	if text, failed := call(t, session, "workspaces", map[string]any{}); failed || text != "[]" {
		t.Errorf("workspaces with none: %s (error %v), want []", text, failed)
	}

	if text, failed := call(t, session, "workspaces", map[string]any{"workspace": "nope"}); !failed ||
		!strings.Contains(text, `"code":"not_found"`) {
		t.Errorf("an unknown workspace: %s (error %v), want not_found", text, failed)
	}

	if text, failed := call(t, session, "logs", map[string]any{"workspace": "ws", "follow": true}); !failed ||
		!strings.Contains(text, `"code":"invalid"`) {
		t.Errorf("logs with an argument it does not take: %s (error %v), want invalid", text, failed)
	}
}

// An agent reads the guides over MCP, as it has no shell for lo skill, validates the .localspace.yaml of a worktree
// as well as a template, and gives lo new every option the CLI has.
func TestAgentUsesGuidesValidationAndNewOptions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	turnOn(t, true)

	var created contract.NewRequest

	session := startMCP(t, coreModule{created: &created})

	for topic, args := range map[string]map[string]any{"use": {}, "template": {"topic": "template"}} {
		want, err := guide.Get(strings.TrimPrefix(topic, "use"))
		if err != nil {
			t.Fatal(err)
		}

		if text, failed := call(t, session, "guide", args); failed || text != want {
			t.Errorf(
				"guide %s: error %v, got %d bytes, want the %d bytes of the guide",
				topic,
				failed,
				len(text),
				len(want),
			)
		}
	}

	if text, failed := call(t, session, "guide", map[string]any{"topic": "nope"}); !failed ||
		!strings.Contains(text, `"code":"invalid"`) {
		t.Errorf("guide with an unknown topic: %s (error %v), want invalid", text, failed)
	}

	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"dir": "/work/repo"}, `"file":"/work/repo"`},
		{map[string]any{"template": "shop"}, `"template":"shop"`},
	} {
		if text, failed := call(t, session, "templates", tc.args); failed || !strings.Contains(text, tc.want) {
			t.Errorf("templates %v: %s (error %v), want %s", tc.args, text, failed, tc.want)
		}
	}

	if text, failed := call(
		t,
		session,
		"templates",
		map[string]any{"template": "shop", "dir": "/work/repo"},
	); !failed ||
		!strings.Contains(text, `"code":"invalid"`) {
		t.Errorf("templates with a template and a dir: %s (error %v), want invalid", text, failed)
	}

	// The fake core refuses the template's domains; the request it saw is what the test reads.
	_, _ = call(t, session, "new_workspace", map[string]any{
		"name": "shop-a", "template": "shop", "match": "feature", "own": []string{"api"}, "share": []string{"db"},
		"env":       map[string]any{"web": map[string]any{"LOG_LEVEL": "debug"}},
		"isolation": map[string]any{"pg": "database"},
	})

	want := contract.NewRequest{
		Name:     "shop-a",
		Template: "shop",
		Match:    "feature",
		Own:      []string{"api"},
		Share:    []string{"db"},
		Env: map[string]map[string]string{
			"web": {"LOG_LEVEL": "debug"},
		},
		Isolation: map[string]contract.Isolation{"pg": "database"},
	}
	if !reflect.DeepEqual(created, want) {
		t.Errorf("new_workspace gave the core %+v, want %+v", created, want)
	}

	if text, failed := call(t, session, "new_workspace", map[string]any{
		"name": "x", "template": "shop", "isolation": map[string]any{"pg": "shared"},
	}); !failed || !strings.Contains(text, `"code":"invalid"`) {
		t.Errorf("new_workspace with an isolation that does not exist: %s (error %v), want invalid", text, failed)
	}
}

// With a profile or a context the agent works on several workspaces with one call. A second name beside them could mean
// two things, so the tools refuse it.
func TestAgentWorksOnTheWorkspacesOfAProfile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	turnOn(t, true)

	session := startMCP(t, coreModule{})

	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"profiles", map[string]any{}, `[{"name":"checkout","templates":[{"template":"backend","services":["booking"],"all":false}]}]`},
		{"profiles", map[string]any{"profile": "checkout"}, `"needs":[{"name":"orders","kind":"service","by":["booking"]}]`},
		{"new_workspace", map[string]any{"name": "shop-a", "profile": "checkout"}, `[{"name":"shop-a-backend"`},
		{"new_workspace", map[string]any{"name": "shop-a"}, `"code":"invalid","message":"give a template or a profile`},
		{"new_workspace_plan", map[string]any{}, `"code":"invalid","message":"arguments: validating root: required`},
		{"new_workspace_plan", map[string]any{"template": "shop", "profile": "checkout"}, `"code":"invalid"`},
		{"up", map[string]any{"context": "shop-a", "anyway": true}, `[{"workspace":{"name":"shop-a-backend"`},
		{"down", map[string]any{"context": "shop-a", "force": true}, `[{"name":"shop-a-backend"`},
		{"up", map[string]any{"context": "shop-a", "workspace": "shop-b"}, `"code":"invalid"`},
		{"up", map[string]any{"context": "shop-a", "services": []string{"booking"}}, `"code":"invalid"`},
		{"down", map[string]any{"context": "shop-a", "dir": "/work/repo"}, `"code":"invalid"`},
	} {
		text, failed := call(t, session, tc.tool, tc.args)
		if failed != strings.Contains(tc.want, "invalid") ||
			!strings.Contains(strings.ReplaceAll(text, `"id":"",`, ""), tc.want) {
			t.Errorf("%s %v: %s (error %v), want %s", tc.tool, tc.args, text, failed, tc.want)
		}
	}
}

// A template's domains change how names resolve on this machine, so only its owner approves them: the agent reads
// the refusal as one it must pass to the user, and no argument of the tools lets it approve.
func TestAgentCannotApproveTemplateDomains(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	turnOn(t, true)

	session := startMCP(t, coreModule{})

	for tool, args := range map[string]map[string]any{
		"new_workspace": {"name": "shop-a", "template": "shop"},
		"up":            {"workspace": "shop-a"},
	} {
		text, failed := call(t, session, tool, args)
		if !failed || !strings.Contains(text, `"code":"conflict"`) || !strings.Contains(text, "acme.com") ||
			!strings.Contains(text, "Ask the user") {
			t.Errorf("%s: %s (error %v), want a conflict that tells the agent to ask the user", tool, text, failed)
		}

		args["allowDomains"] = true

		if text, failed = call(t, session, tool, args); !failed || !strings.Contains(text, `"code":"invalid"`) {
			t.Errorf("%s with allowDomains: %s (error %v), want the argument refused", tool, text, failed)
		}
	}
}

// A checkout moves the template's aliases with its ports, or only the aliases when the agent says hosts, and its plan
// says which aliases it would take.
func TestAgentMovesOnlyAliasesWithHosts(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	turnOn(t, true)

	session := startMCP(t, coreModule{})

	for tool, tc := range map[string]struct {
		args map[string]any
		want []string
	}{
		"checkout":      {map[string]any{"workspace": "shop-a"}, []string{`"ports":[{"port":3000`, `"host":"sso.acme.com"`}},
		"checkout_plan": {map[string]any{"workspace": "shop-a"}, []string{`"ports":[{"port":3000`, `"host":"sso.acme.com"`}},
	} {
		text, failed := call(t, session, tool, tc.args)
		if failed {
			t.Fatalf("%s: %s", tool, text)
		}

		for _, want := range tc.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s: %s, want %s", tool, text, want)
			}
		}

		tc.args["hosts"] = true

		text, failed = call(t, session, tool, tc.args)
		if failed || !strings.Contains(text, `"ports":[]`) || !strings.Contains(text, `"host":"sso.acme.com"`) {
			t.Errorf("%s with hosts: %s (error %v), want the alias and no port", tool, text, failed)
		}
	}
}

// lo mcp records usage and supervises in the background while an agent works. When the agent goes, the command
// returns, and the kernel then shuts down what the command built, the store among them. A record or a supervisor's
// tick still running would write to a closed store, so lo mcp returns only once that work has ended.
func TestLoMCPReturnsOnceItsBackgroundWorkHasEnded(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	turnOn(t, true)

	var ended atomic.Int32

	k, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard},
		config.Module{}, lomcp.Module{}, lingeringModule{ended: &ended})
	if err != nil {
		t.Fatal(err)
	}

	if code := k.Run(t.Context(), []string{"mcp"}); code != 0 {
		t.Fatalf("lo mcp: exit %d", code)
	}

	if n := ended.Load(); n != 2 {
		t.Errorf("lo mcp returned while %d of its 2 background jobs still ran", 2-n)
	}
}

// lingeringCore is a core whose usage record and supervisor end a moment after the command lets them go, as one
// that finishes its write does.
type lingeringCore struct {
	contract.Core

	ended *atomic.Int32
}

func (c lingeringCore) RecordUsage(ctx context.Context) error {
	c.linger(ctx)

	return nil
}

func (c lingeringCore) Supervise(ctx context.Context) error {
	c.linger(ctx)

	return nil
}

func (c lingeringCore) linger(ctx context.Context) {
	<-ctx.Done()
	time.Sleep(50 * time.Millisecond)
	c.ended.Add(1)
}

// lingeringModule provides lingeringCore as the core.
type lingeringModule struct{ ended *atomic.Int32 }

func (lingeringModule) Name() string { return contract.CoreService }

func (m lingeringModule) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Core](r.Injector(), contract.CoreService, lingeringCore{ended: m.ended})

	return nil
}

// fakeCore is a core with no workspaces; the tests call nothing else.
type fakeCore struct {
	contract.Core

	// created is the last request New got.
	created *contract.NewRequest
}

func (fakeCore) List(context.Context) ([]contract.Workspace, error) { return nil, nil }

func (fakeCore) RecordUsage(context.Context) error { return nil }

func (fakeCore) Supervise(ctx context.Context) error {
	<-ctx.Done()

	return nil
}

// New and Up refuse a template with a domain this machine does not answer, as the core does, and approve it when
// asked to: a tool that passed AllowDomains would make these calls succeed.
func (f fakeCore) New(_ context.Context, r contract.NewRequest) (contract.Workspace, error) {
	*f.created = r

	if r.AllowDomains {
		return contract.Workspace{Name: r.Name}, nil
	}

	return contract.Workspace{}, contract.Errorf(contract.Conflict, "%w",
		&contract.DomainsError{Template: r.Template, Domains: []string{"acme.com"}})
}

func (fakeCore) Up(_ context.Context, r contract.UpRequest) (contract.UpResult, error) {
	if r.AllowDomains {
		return contract.UpResult{}, nil
	}

	return contract.UpResult{}, contract.Errorf(contract.Conflict, "%w",
		&contract.DomainsError{Template: "shop", Domains: []string{"acme.com"}})
}

func (fakeCore) Profiles(context.Context) ([]contract.Profile, error) {
	return []contract.Profile{{Name: "checkout", Templates: []contract.ProfileTemplate{
		{Template: "backend", Services: []string{"booking"}},
	}}}, nil
}

func (fakeCore) Profile(_ context.Context, name string) (contract.Profile, error) {
	return contract.Profile{Name: name, Templates: []contract.ProfileTemplate{{
		Template: "backend", Services: []string{"booking"},
		Needs: []contract.ProfileNeed{{Name: "orders", Kind: "service", By: []string{"booking"}}},
	}}}, nil
}

// NewFromProfile, UpContext and DownContext answer for the one workspace of the profile checkout and its context.
func (fakeCore) NewFromProfile(_ context.Context, profile string, r contract.NewRequest) ([]contract.Workspace, error) {
	if profile != "checkout" || r.Name != "shop-a" {
		return nil, contract.Errorf(contract.NotFound, "no profile %q for %s", profile, r.Name)
	}

	return []contract.Workspace{{Name: "shop-a-backend"}}, nil
}

func (fakeCore) UpContext(_ context.Context, name string, r contract.UpRequest) ([]contract.UpResult, error) {
	if name != "shop-a" || !r.Anyway {
		return nil, contract.Errorf(contract.NotFound, "no workspace in context %q", name)
	}

	return []contract.UpResult{{Workspace: contract.Workspace{Name: "shop-a-backend"}}}, nil
}

func (fakeCore) DownContext(_ context.Context, name string, force bool) ([]contract.Workspace, error) {
	if name != "shop-a" || !force {
		return nil, contract.Errorf(contract.NotFound, "no workspace in context %q", name)
	}

	return []contract.Workspace{{Name: "shop-a-backend"}}, nil
}

// Checkout and CheckoutPlan answer with the port of the template and its alias; hostsOnly leaves the port out.
func (fakeCore) Checkout(_ context.Context, name string, hostsOnly bool) (contract.CheckoutResult, error) {
	r := contract.CheckoutResult{
		Workspace: name,
		Ports:     []contract.CheckoutPort{},
		Aliases:   []contract.CheckoutAlias{{Host: "sso.acme.com", Service: "front"}},
	}
	if !hostsOnly {
		r.Ports = append(r.Ports, contract.CheckoutPort{Port: 3000, Unit: "front"})
	}

	return r, nil
}

func (fakeCore) CheckoutPlan(_ context.Context, name string, hostsOnly bool) (contract.CheckoutPlan, error) {
	r := contract.CheckoutPlan{
		Workspace: name,
		Ports:     []contract.PlannedPort{},
		Aliases:   []contract.PlannedAlias{{Host: "sso.acme.com", Service: "front"}},
	}
	if !hostsOnly {
		r.Ports = append(r.Ports, contract.PlannedPort{Port: 3000, Unit: "front"})
	}

	return r, nil
}

func (fakeCore) Get(_ context.Context, name string) (contract.Workspace, error) {
	return contract.Workspace{}, contract.Errorf(contract.NotFound, "no workspace %s", name)
}

func (fakeCore) ValidateTemplate(_ context.Context, name string) (contract.TemplateReport, error) {
	return contract.TemplateReport{Template: name, File: "template", Problems: []contract.Problem{}}, nil
}

func (fakeCore) ValidateRepoFile(_ context.Context, path string) (contract.TemplateReport, error) {
	return contract.TemplateReport{Template: "repo", File: path, Problems: []contract.Problem{}}, nil
}

// coreModule provides fakeCore where lo's tools invoke the core.
type coreModule struct{ created *contract.NewRequest }

func (coreModule) Name() string { return contract.CoreService }

func (m coreModule) Register(r *kernel.Registrar) error {
	created := m.created
	if created == nil {
		created = &contract.NewRequest{}
	}

	do.ProvideNamedValue[contract.Core](r.Injector(), contract.CoreService, fakeCore{created: created})

	return nil
}

// envsecretPlugin installs the sdk's example plugin in a directory of its own.
func envsecretPlugin(t *testing.T) kernel.Module {
	t.Helper()

	dir := t.TempDir()

	build := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, "lo-plugin-envsecret"),
		"./examples/envsecret")
	build.Dir = filepath.Join("..", "..", "..", "sdk")

	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build plugin: %v\n%s", err, out)
	}

	return pluginhost.Module{Dir: dir, Env: []string{"LOCALSPACE_SECRET_STRAPI_APP_KEYS=k1"}}
}

// turnOn sets the MCP switch as another lo does, such as the dashboard's.
func turnOn(t *testing.T, on bool) {
	t.Helper()

	file, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}

	settings, err := config.Open(file)
	if err != nil {
		t.Fatal(err)
	}

	if err = settings.SaveMCP(config.MCPSettings{Enabled: on}); err != nil {
		t.Fatal(err)
	}
}

// refusedWhileOff checks that lo mcp does not start under the machine settings' defaults.
func refusedWhileOff(t *testing.T) {
	t.Helper()

	var out bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &out},
		config.Module{}, lomcp.Module{})
	if err != nil {
		t.Fatal(err)
	}

	if code := k.Run(t.Context(), []string{"mcp"}); code == 0 || !strings.Contains(out.String(), "is off") {
		t.Fatalf("lo mcp while off: exit %d, %q", code, out.String())
	}
}

// tools lists the session's tools with their annotations, by name.
func tools(t *testing.T, session *mcp.ClientSession) map[string]*mcp.ToolAnnotations {
	t.Helper()

	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	out := map[string]*mcp.ToolAnnotations{}
	for _, tool := range list.Tools {
		out[tool.Name] = tool.Annotations
	}

	return out
}

// call calls a tool and returns its text and whether it is the tool's error.
func call(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()

	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}

	text, _ := res.Content[0].(*mcp.TextContent)

	return text.Text, res.IsError
}

// startMCP runs `lo mcp` with the mcp module and modules, and connects a client to it; the session ends with the
// test, and lo mcp must then exit cleanly.
func startMCP(t *testing.T, modules ...kernel.Module) *mcp.ClientSession {
	t.Helper()

	toServer, fromClient := io.Pipe()
	toClient, fromServer := io.Pipe()

	var stderr bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdin: toServer, Stdout: fromServer, Stderr: &stderr},
		append([]kernel.Module{config.Module{}, lomcp.Module{}}, modules...)...)
	if err != nil {
		t.Fatal(err)
	}

	// The session outlives t.Context(), which ends before cleanup closes it.
	ctx := context.WithoutCancel(t.Context())
	exit := make(chan int, 1)

	go func() {
		code := k.Run(ctx, []string{"mcp"})
		_ = fromServer.Close()
		exit <- code
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)

	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: toClient, Writer: fromClient}, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if closeErr := session.Close(); closeErr != nil {
			t.Error(closeErr)
		}

		if code := <-exit; code != 0 {
			t.Errorf("lo mcp: exit %d, %s", code, stderr.String())
		}
	})

	return session
}
