// Package resourcekit holds what the built-in resources, which run a server in a container, have in common: how
// that container and its shared server are described, how a resource waits for its server, and how a name is made
// safe for it. It is plain code the resource modules call; they never import each other.
package resourcekit

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sanlilab/localspace/internal/contract"
)

const (
	// ReadyTimeout and ReadyPoll are how long, and how often, a resource asks its server before giving up.
	ReadyTimeout = 60 * time.Second
	ReadyPoll    = 300 * time.Millisecond
)

// ServerIsolations gives a resource that runs a server, when embedded in it, the isolations such a resource offers:
// its own instance, or a database on a shared one.
type ServerIsolations struct{}

// Isolations implements [contract.Resource].
func (ServerIsolations) Isolations() []contract.Isolation {
	return []contract.Isolation{contract.Instance, contract.Database}
}

// Container is the server a resource runs: the same description serves a workspace's own instance and the shared
// server of a kind.
type Container struct {
	Image string
	Port  int
	// Data is where the image keeps its data, which a volume holds.
	Data string
	Env  map[string]string
}

// Instance is the container of r's own server, on its workspace's network.
func (c Container) Instance(r contract.ResourceSpec) *contract.Unit {
	image := c.Image
	if r.Image != "" {
		image = r.Image
	}

	return &contract.Unit{
		Owner: r.Owner, Name: r.Name, Image: image, Port: c.Port, Env: c.Env,
		Mounts: []contract.Mount{{Source: contract.DataVolume(r.Owner, r.Name), Target: c.Data}},
	}
}

// Shared is the container of the server localspace runs, under name, for every workspace that wants a database on
// it, on the network they all reach it by.
func (c Container) Shared(name string) *contract.Unit {
	return &contract.Unit{
		Owner: contract.ServerOwner, Name: name, Image: c.Image, Port: c.Port, Network: contract.ServerNetwork,
		Env:    c.Env,
		Mounts: []contract.Mount{{Source: contract.DataVolume(contract.ServerOwner, name), Target: c.Data}},
	}
}

// Release is one version of a kind's official image.
type Release struct {
	Version int
	// Image is the image to run, such as postgres:16.
	Image string
	// Server is the name of the shared server for this version, such as postgres-16.
	Server string
}

// NewRelease is version v of kind, or def when v is 0.
func NewRelease(kind string, v, def int) Release {
	if v == 0 {
		v = def
	}

	tag := strconv.Itoa(v)

	return Release{Version: v, Image: kind + ":" + tag, Server: kind + "-" + tag}
}

// WaitReady calls attempt until it succeeds, pausing poll between calls, for at most timeout; what names the
// server in the errors. A server that stays down is unavailable; a cancelled ctx ends the wait at once.
func WaitReady(
	ctx context.Context, what string, timeout, poll time.Duration, attempt func(context.Context) error,
) error {
	deadline := time.Now().Add(timeout)

	for {
		err := attempt(ctx)
		if err == nil {
			return nil
		}

		if time.Now().After(deadline) {
			return contract.Errorf(contract.Unavailable, "%s did not answer within %s: %w", what, timeout, err)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for %s: %w", what, ctx.Err())
		case <-time.After(poll):
		}
	}
}

// Slug lowercases s, replaces each run of characters matching unsafe with sep, and trims sep from both ends.
func Slug(s string, unsafe *regexp.Regexp, sep string) string {
	return strings.Trim(unsafe.ReplaceAllString(strings.ToLower(s), sep), sep)
}
