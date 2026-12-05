// Package ready waits until a unit answers: its port on 127.0.0.1 or ::1, an HTTP path, or a command. A unit that
// runs elsewhere answers at its URL.
package ready

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/hostproc"
)

const (
	// DefaultTimeout is how long a unit has to become ready.
	DefaultTimeout = 120 * time.Second
	poll           = 250 * time.Millisecond
	probe          = 150 * time.Millisecond
	httpStatusMax  = 400
)

// Loopbacks are the addresses a ready port is looked for on, in order of preference.
var loopbacks = []string{"127.0.0.1", "::1"} //nolint:gochecknoglobals // a constant list

// Check is what readiness waits for.
type Check struct {
	// Port is a host port that must answer; 0 when the unit listens on none.
	Port int
	// URL is the address of a unit that runs elsewhere. Ready is asked of it, and no port: with no Ready there is
	// nothing to check.
	URL string
	// Ready is the template's ready: "" for the port, "/path" for an HTTP GET, anything else a shell command.
	Ready string
	// Dir and Env are where a ready command runs.
	Dir string
	Env map[string]string
	// Timeout is how long Wait waits in all.
	Timeout time.Duration
	// Request is how long one HTTP request may take; a second when it is zero.
	Request time.Duration
}

// IsCommand reports whether ready, the template's ready, is a shell command rather than an HTTP path or nothing.
func IsCommand(ready string) bool {
	return ready != "" && !strings.HasPrefix(ready, "/")
}

// Wait returns once c holds, with the loopback address the port answered on ("" when there is no port), or fails
// with the last reason after c.Timeout.
func Wait(ctx context.Context, c Check) (string, error) {
	if c.Timeout == 0 {
		c.Timeout = DefaultTimeout
	}

	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()

	var last error

	for {
		loopback, err := once(ctx, c)
		if err == nil {
			return loopback, nil
		}

		last = err

		select {
		case <-ctx.Done():
			return "", contract.Errorf(contract.Unavailable, "not ready after %s: %w", c.Timeout, last)
		case <-time.After(poll):
		}
	}
}

// Probe asks c once, with no wait, and returns why it does not hold.
func Probe(ctx context.Context, c Check) error {
	_, err := once(ctx, c)

	return err
}

func once(ctx context.Context, c Check) (string, error) {
	if IsCommand(c.Ready) {
		return "", command(ctx, c)
	}

	if c.URL != "" {
		if c.Ready == "" {
			return "", nil
		}

		return "", get(ctx, strings.TrimRight(c.URL, "/")+c.Ready, c.Request)
	}

	if c.Port == 0 {
		return "", nil
	}

	loopback, err := Answering(ctx, c.Port)
	if err != nil || c.Ready == "" {
		return loopback, err
	}

	return loopback, get(ctx, "http://"+net.JoinHostPort(loopback, strconv.Itoa(c.Port))+c.Ready, c.Request)
}

// Answering dials port on both loopback addresses at once and returns the first that answers. A connection that
// is closed at once does not count: a container's published port accepts before the container listens.
func Answering(ctx context.Context, port int) (string, error) {
	type result struct {
		addr string
		err  error
	}

	results := make(chan result, len(loopbacks))

	for _, addr := range loopbacks {
		go func() { results <- result{addr, dial(ctx, addr, port)} }()
	}

	var errs []error

	answered := map[string]bool{}

	for range loopbacks {
		r := <-results
		if r.err == nil {
			answered[r.addr] = true
		} else {
			errs = append(errs, r.err)
		}
	}

	for _, addr := range loopbacks {
		if answered[addr] {
			return addr, nil
		}
	}

	return "", errors.Join(errs...)
}

func dial(ctx context.Context, addr string, port int) error {
	var d net.Dialer

	target := net.JoinHostPort(addr, strconv.Itoa(port))

	conn, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		return fmt.Errorf("%s: %w", target, err)
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetReadDeadline(time.Now().Add(probe))

	if _, err = conn.Read(make([]byte, 1)); err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil // the server waits for us to speak: it is listening
		}

		return fmt.Errorf("%s closed the connection: %w", target, err)
	}

	return nil
}

func get(ctx context.Context, url string, request time.Duration) error {
	if request == 0 {
		request = poll * 4 //nolint:mnd // a slow ready endpoint still answers within a second
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("ready %s: %w", url, err)
	}

	client := http.Client{
		Timeout:       request,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	if resp.StatusCode >= httpStatusMax {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}

	return nil
}

func command(ctx context.Context, c Check) error {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", c.Ready) //nolint:gosec // G204: the template's ready command.
	cmd.Dir = c.Dir
	cmd.Env = hostproc.Environ(c.Env)

	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("command %q: %w: %s", c.Ready, err, strings.TrimSpace(string(out)))
	}

	return nil
}
