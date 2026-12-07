//go:build integration

package acceptance_test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/core/source"
)

// env is one isolated localspace installation: its binary, home, config and template directory.
type env struct {
	t         *testing.T
	bin       string
	home      string
	config    string
	templates string
	root      string // repositories
}

func newEnv(t *testing.T) *env {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	e := &env{
		t: t, bin: filepath.Join(root, "bin", "lo"), home: filepath.Join(root, "home"),
		config: filepath.Join(root, "config"), root: filepath.Join(root, "repos"),
	}
	e.templates = filepath.Join(e.config, "localspace", "templates")

	for _, dir := range []string{e.templates, e.root} {
		if err = os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	build(t, e.bin, "./cmd/localspace", "", "")

	// Nothing here is pinned to the ports or Docker names of a localspace running on the same machine: the proxy
	// takes 80 and 443, else 7080 and 7443, else free ports of the range, and this home's Docker objects carry its own
	// suffix. They go with the test, networks too: Docker has room for about 30 bridge networks, and leftovers exhaust
	// it.
	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context())
		proxy := contract.OwnerName(config.Scope(e.home, "proxy"))

		for _, args := range [][]string{
			{"rm", "-f", proxy + "-caddy", proxy + "-dns"},
			{"network", "rm", proxy, contract.OwnerName(config.Scope(e.home, "checkout"))},
			{"volume", "rm", config.Scope(e.home, "localspace-proxy-data")},
		} {
			_ = exec.CommandContext(ctx, "docker", args...).Run()
		}
	})

	return e
}

// viaProxy sends GET path to the proxy for the public URL of service svc of workspace ws, in its scheme and at the
// port the proxy listens on, and returns the body, retrying for a while as a newly started proxy comes up, and
// failing unless it answers 2xx. An HTTPS URL must verify against this home's CA, as a browser that trusts it would.
func (e *env) viaProxy(ws, svc, path string) string {
	t := e.t
	t.Helper()

	var public string

	for _, s := range e.workspace(ws).Services {
		if s.Name == svc {
			public = s.PublicURL
		}
	}

	u, err := url.Parse(public)
	if err != nil || u.Host == "" {
		t.Fatalf("service %s of %s has no public URL: %q", svc, ws, public)
	}

	var last string

	// A URL on the standard port names none.
	port := cmp.Or(u.Port(), map[string]string{"http": "80", "https": "443"}[u.Scheme])

	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		body, getErr := e.get(u.JoinPath(path).String(), port)
		if getErr == nil {
			return body
		}

		last = getErr.Error()
	}

	t.Fatalf("GET %s%s through the proxy: %s", u.Host, path, last)

	return ""
}

// get fetches target through the proxy on 127.0.0.1:port whatever its host resolves to, as names under the test
// domain need no DNS here; HTTPS trusts the CA this home's proxy exported, which appears while lo up runs.
func (e *env) get(target, port string) (string, error) {
	roots := x509.NewCertPool()
	if pem, err := os.ReadFile(filepath.Join(e.home, "ca", "root.crt")); err == nil {
		roots.AppendCertsFromPEM(pem)
	}

	dialer := net.Dialer{}
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
		},
	}}

	req, err := http.NewRequestWithContext(e.t.Context(), http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("%s %s", resp.Status, body)
	}

	return string(body), nil
}

// build compiles pkg, relative to the repository root, for goos/goarch ("" for this machine).
func build(t *testing.T, out, pkg, goos, goarch string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, pkg)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")

	if goos != "" {
		cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH="+goarch)
	}

	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", pkg, err, b)
	}
}

// command is the binary with args, against this installation.
func (e *env) command(args ...string) *exec.Cmd {
	cmd := exec.CommandContext(context.WithoutCancel(e.t.Context()), e.bin, args...)
	cmd.Env = append(os.Environ(), "LOCALSPACE_HOME="+e.home, "XDG_CONFIG_HOME="+e.config)

	return cmd
}

// lo runs the binary and returns stdout, stderr and the exit code.
func (e *env) lo(args ...string) (string, string, int) {
	e.t.Helper()

	cmd := e.command(args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	code := 0
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			e.t.Fatalf("lo %s: %v", strings.Join(args, " "), err)
		}

		code = exitErr.ExitCode()
	}

	return stdout.String(), stderr.String(), code
}

// must runs lo and fails the test unless it exits 0.
func (e *env) must(args ...string) string {
	e.t.Helper()

	stdout, stderr, code := e.lo(args...)
	if code != 0 {
		e.t.Fatalf("lo %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
	}

	return stdout
}

type workspace struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Sources []struct {
		Repo  string `json:"repo"`
		Path  string `json:"path"`
		Owned bool   `json:"owned"`
	} `json:"sources"`
	Services []struct {
		Name      string `json:"name"`
		Status    string `json:"status"`
		PublicURL string `json:"publicUrl"`
		HostPort  int    `json:"hostPort"`
	} `json:"services"`
	Resources []struct {
		Name     string `json:"name"`
		Status   string `json:"status"`
		HostPort int    `json:"hostPort"`
	} `json:"resources"`
}

// notRunning names the units of the workspace that do not run, with their status, to tell why it is not up.
func (ws workspace) notRunning() []string {
	var down []string

	for _, s := range ws.Services {
		if s.Status != "running" {
			down = append(down, s.Name+" "+s.Status)
		}
	}

	for _, r := range ws.Resources {
		if r.Status != "running" && r.Status != "ready" {
			down = append(down, r.Name+" "+r.Status)
		}
	}

	return down
}

func (e *env) workspace(name string) workspace {
	e.t.Helper()

	var list []workspace
	if err := json.Unmarshal([]byte(e.must("ls", "--json")), &list); err != nil {
		e.t.Fatal(err)
	}

	for _, w := range list {
		if w.Name == name {
			return w
		}
	}

	e.t.Fatalf("no workspace %s", name)

	return workspace{}
}

func (ws workspace) port(service string) int {
	for _, s := range ws.Services {
		if s.Name == service {
			return s.HostPort
		}
	}

	return 0
}

func (ws workspace) source(repo string) (string, bool) {
	for _, s := range ws.Sources {
		if s.Repo == repo {
			return s.Path, s.Owned
		}
	}

	return "", false
}

// git runs git in dir with a fixed identity.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git",
		append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Env = source.GitEnv("GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// http sends a request to 127.0.0.1:port and returns the body, failing on a non-2xx status.
func call(t *testing.T, method string, port int, path string) string {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	if err != nil {
		t.Fatal(err)
	}

	client := http.Client{Timeout: 10 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}

	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		t.Fatalf("%s %s: %s %s", method, path, resp.Status, body)
	}

	return string(body)
}

// docker runs docker and returns its trimmed output.
func docker(t *testing.T, args ...string) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}

	return strings.TrimSpace(string(out))
}

// callEventually GETs path on 127.0.0.1:port until it answers 2xx, for a forwarder that has just started.
func callEventually(t *testing.T, port int, path string) string {
	t.Helper()

	client := http.Client{Timeout: 3 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)

	var last string

	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}

		resp, err := client.Do(req)
		if err != nil {
			last = err.Error()

			continue
		}

		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		if resp.StatusCode < 300 {
			return string(body)
		}

		last = resp.Status
	}

	t.Fatalf("GET %s: %s", url, last)

	return ""
}
