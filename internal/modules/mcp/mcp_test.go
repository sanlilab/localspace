package mcp_test

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sanlilab/localspace/internal/config"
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

	if err := config.SaveMCP(config.MCPSettings{Enabled: true}); err != nil {
		t.Fatal(err)
	}

	session := startMCP(t)

	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}

	if !slices.Contains(names, "env_secret") || !slices.Contains(names, "workspaces") {
		t.Fatalf("tools %v, want env_secret and lo's own", names)
	}

	call := func(args map[string]any) (string, bool) {
		res, callErr := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "env_secret", Arguments: args})
		if callErr != nil {
			t.Fatal(callErr)
		}

		text, _ := res.Content[0].(*mcp.TextContent)

		return text.Text, res.IsError
	}

	if text, failed := call(map[string]any{"path": "strapi/app_keys"}); failed ||
		text != `{"variable":"LOCALSPACE_SECRET_STRAPI_APP_KEYS","set":true}` {
		t.Errorf("env_secret: %s (error %v)", text, failed)
	}

	if text, failed := call(map[string]any{}); !failed || !strings.Contains(text, `"code":"invalid"`) {
		t.Errorf("env_secret without a path: %s (error %v), want an invalid error", text, failed)
	}

	if err = config.SaveMCP(config.MCPSettings{Enabled: false}); err != nil {
		t.Fatal(err)
	}

	if text, failed := call(map[string]any{"path": "strapi/app_keys"}); !failed ||
		!strings.Contains(text, `"code":"conflict"`) {
		t.Errorf("env_secret after turning the server off: %s (error %v), want a conflict", text, failed)
	}
}

// refusedWhileOff checks that lo mcp does not start under the machine settings' defaults.
func refusedWhileOff(t *testing.T) {
	t.Helper()

	var out bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &out}, lomcp.Module{})
	if err != nil {
		t.Fatal(err)
	}

	if code := k.Run(t.Context(), []string{"mcp"}); code == 0 || !strings.Contains(out.String(), "is off") {
		t.Fatalf("lo mcp while off: exit %d, %q", code, out.String())
	}
}

// startMCP runs `lo mcp` with the envsecret example plugin installed and connects a client to it; the session ends
// with the test, and lo mcp must then exit cleanly.
func startMCP(t *testing.T) *mcp.ClientSession {
	t.Helper()

	dir := t.TempDir()

	build := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, "lo-plugin-envsecret"),
		"./examples/envsecret")
	build.Dir = filepath.Join("..", "..", "..", "sdk")

	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build plugin: %v\n%s", err, out)
	}

	toServer, fromClient := io.Pipe()
	toClient, fromServer := io.Pipe()

	var stderr bytes.Buffer

	k, err := kernel.New(kernel.Options{Stdin: toServer, Stdout: fromServer, Stderr: &stderr}, lomcp.Module{},
		pluginhost.Module{Dir: dir, Env: []string{"LOCALSPACE_SECRET_STRAPI_APP_KEYS=k1"}})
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
