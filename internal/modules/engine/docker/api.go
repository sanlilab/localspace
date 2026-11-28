package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/sanlilab/localspace/internal/contract"
)

// Container reads are the calls lo makes most: every `lo ls` and every refresh of the dashboard inspects each
// container. They go to the Docker Engine API over the context's unix socket, on a kept-alive connection (about
// 2 ms), instead of starting the CLI (10–20 ms). Everything that changes something, and logs and exec, stays on the
// CLI. A context whose host is not a unix socket (ssh://, tcp:// with TLS), or a CLI without `docker context`
// (Podman's), keeps reading through the CLI.

const (
	unixScheme = "unix://"
	// apiIdleConns keeps a connection per container a dashboard refresh inspects at once.
	apiIdleConns = 16
	// maxErrorBody bounds the error message read from a failed API call.
	maxErrorBody = 64 << 10
)

// apiClients maps a Docker context to the client of its socket; a nil client reads through the CLI.
type apiClients struct {
	mu         sync.Mutex
	byEndpoint map[string]*http.Client
}

func (a *apiClients) get(endpoint string) (*http.Client, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	c, ok := a.byEndpoint[endpoint]

	return c, ok
}

func (a *apiClients) set(endpoint string, c *http.Client) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.byEndpoint[endpoint] = c
}

// forget drops endpoint's client after its socket failed, so the next read resolves the context again.
func (a *apiClients) forget(endpoint string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.byEndpoint, endpoint)
}

// apiClient returns the client of endpoint's socket, or nil to use the CLI.
func (e Engine) apiClient(ctx context.Context, endpoint string) *http.Client {
	if e.api == nil {
		return nil
	}

	if c, ok := e.api.get(endpoint); ok {
		return c
	}

	args := []string{"context", "inspect", formatFlag, "{{.Endpoints.docker.Host}}"}
	if endpoint != "" {
		args = append(args, endpoint)
	}

	host, err := e.run(ctx, "", nil, nil, args...)
	if ctx.Err() != nil {
		return nil // cancelled before it knew: decide next time
	}

	var c *http.Client
	if path, isUnix := strings.CutPrefix(host, unixScheme); err == nil && isUnix {
		c = socketClient(path)
	}

	e.api.set(endpoint, c)

	return c
}

func socketClient(path string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer

			return d.DialContext(ctx, "unix", path)
		},
		MaxIdleConnsPerHost: apiIdleConns,
	}}
}

// inspectAPI returns the container called ref through the Engine API, or nil when there is none.
func (e Engine) inspectAPI(ctx context.Context, c *http.Client, endpoint, ref string) (*container, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://docker/containers/"+url.PathEscape(ref)+"/json", http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("docker inspect %s: %w", ref, err)
	}

	resp, err := c.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("docker inspect %s: %w", ref, ctx.Err())
		}

		e.api.forget(endpoint)

		return nil, contract.Errorf(contract.Unavailable, "docker is not available: %v", err)
	}

	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
		var ct container
		if err = json.NewDecoder(resp.Body).Decode(&ct); err != nil {
			return nil, fmt.Errorf("read docker inspect of %s: %w", ref, err)
		}

		return &ct, nil
	case http.StatusNotFound:
		return nil, nil //nolint:nilnil // no container is an answer, not a failure
	default:
		var body struct {
			Message string `json:"message"`
		}

		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		if json.Unmarshal(raw, &body) != nil || body.Message == "" {
			body.Message = strings.TrimSpace(string(raw))
		}

		return nil, fmt.Errorf("docker inspect %s: %s: %s", ref, resp.Status, body.Message)
	}
}
