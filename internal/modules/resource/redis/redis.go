// Package redis is the built-in redis resource: a container per workspace, or a numbered logical DB on
// a shared server, claimed with a key naming the workspace and recorded with the server's run ID.
package redis

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the resource is provided under.
const ServiceName = "resource.redis"

const (
	defaultPort    = 6379
	defaultVersion = 7
	ownerKey       = "localspace:owner"
	lastDB         = 15
	readyTimeout   = 60 * time.Second
	readyPoll      = 300 * time.Millisecond
)

// Module plugs the resource into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the resource.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Resource](r.Injector(), ServiceName, Resource{})

	return nil
}

// Resource implements [contract.Resource] for redis.
type Resource struct{}

// Isolations implements [contract.Resource].
func (Resource) Isolations() []contract.Isolation {
	return []contract.Isolation{contract.Instance, contract.Database}
}

// DefaultPort implements [contract.Resource].
func (Resource) DefaultPort() int { return defaultPort }

func image(v int) string {
	if v == 0 {
		v = defaultVersion
	}

	return "redis:" + strconv.Itoa(v)
}

// Instance implements [contract.Resource].
func (Resource) Instance(r contract.ResourceSpec, _ string) (*contract.Unit, error) {
	return &contract.Unit{
		Owner: r.Owner, Name: r.Name, Image: image(r.Version), Port: defaultPort,
		Mounts: []contract.Mount{{Source: "ls-" + r.Owner + "-" + r.Name + "-data", Target: "/data"}},
	}, nil
}

// SharedServer implements [contract.Resource].
func (Resource) SharedServer(v int) (*contract.Unit, error) {
	if v == 0 {
		v = defaultVersion
	}

	name := "redis-" + strconv.Itoa(v)

	return &contract.Unit{
		Owner: "server", Name: name, Image: image(v), Port: defaultPort, Network: "localspace-servers",
		Mounts: []contract.Mount{{Source: "ls-server-" + name + "-data", Target: "/data"}},
	}, nil
}

func options(s contract.Server, db int) (*goredis.Options, error) {
	if s.URL != "" {
		opts, err := goredis.ParseURL(s.URL)
		if err != nil {
			return nil, contract.Errorf(contract.Invalid, "redis server %s: %w", s.URL, err)
		}

		opts.DB = db

		return opts, nil
	}

	return &goredis.Options{Addr: net.JoinHostPort(s.Host, strconv.Itoa(s.Port)), DB: db}, nil
}

// client connects to db on the server, waiting until it answers.
func client(ctx context.Context, s contract.Server, db int) (*goredis.Client, error) {
	opts, err := options(s, db)
	if err != nil {
		return nil, err
	}

	c := goredis.NewClient(opts)
	deadline := time.Now().Add(readyTimeout)

	for {
		err = c.Ping(ctx).Err()
		if err == nil {
			return c, nil
		}

		if time.Now().After(deadline) {
			_ = c.Close()

			return nil, contract.Errorf(contract.Unavailable, "redis did not answer within %s: %w", readyTimeout, err)
		}

		select {
		case <-ctx.Done():
			_ = c.Close()

			return nil, fmt.Errorf("wait for redis: %w", ctx.Err())
		case <-time.After(readyPoll):
		}
	}
}

func runID(ctx context.Context, c *goredis.Client) (string, error) {
	info, err := c.Info(ctx, "server").Result()
	if err != nil {
		return "", fmt.Errorf("read redis INFO: %w", err)
	}

	for line := range strings.SplitSeq(info, "\n") {
		if id, ok := strings.CutPrefix(strings.TrimSpace(line), "run_id:"); ok {
			return id, nil
		}
	}

	return "", errors.New("redis INFO has no run_id")
}

func owner(r contract.ResourceSpec) string {
	return r.Owner + ":" + r.Name
}

// Provide implements [contract.Resource]. With database isolation the workspace claims the lowest empty DB
// number 1-15 by setting its owner key there.
func (Resource) Provide(ctx context.Context, r contract.ResourceSpec, p contract.Provision) (map[string]string, error) {
	c, err := client(ctx, p.Server, 0)
	if err != nil {
		return nil, err
	}

	defer func() { _ = c.Close() }()

	if r.Isolation != contract.Database {
		return map[string]string{"db": "0"}, nil
	}

	id, err := runID(ctx, c)
	if err != nil {
		return nil, err
	}

	for db := 1; db <= lastDB; db++ {
		claimed, claimErr := claim(ctx, p.Server, db, owner(r))
		if claimErr != nil {
			return nil, claimErr
		}

		if claimed {
			return map[string]string{"db": strconv.Itoa(db), "runId": id}, nil
		}
	}

	return nil, contract.Errorf(contract.Unavailable, "every redis DB 1-%d on the server is in use", lastDB)
}

// claim reports whether db belongs to who now: already, or because it was empty and who set its owner key.
func claim(ctx context.Context, s contract.Server, db int, who string) (bool, error) {
	c, err := client(ctx, s, db)
	if err != nil {
		return false, err
	}

	defer func() { _ = c.Close() }()

	current, err := c.Get(ctx, ownerKey).Result()

	switch {
	case err == nil:
		return current == who, nil
	case !errors.Is(err, goredis.Nil):
		return false, fmt.Errorf("read redis DB %d: %w", db, err)
	}

	size, err := c.DBSize(ctx).Result()
	if err != nil || size > 0 {
		return false, err
	}

	return c.SetNX(ctx, ownerKey, who, 0).Result()
}

// Attributes implements [contract.Resource].
func (Resource) Attributes() []string { return []string{"url"} }

// References implements [contract.Resource].
func (Resource) References(_ contract.ResourceSpec, d map[string]string, a contract.Address) map[string]string {
	db := d["db"]
	if db == "" {
		db = "0"
	}

	u := url.URL{Scheme: "redis", Host: net.JoinHostPort(a.Host, strconv.Itoa(a.Port)), Path: "/" + db}

	return map[string]string{"url": u.String()}
}

// Drop implements [contract.Resource]: a database is flushed only while its owner key names the workspace. A DB
// that lost the key and holds nothing is already gone; one that holds someone else's data is left alone.
func (Resource) Drop(ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string) error {
	if r.Isolation != contract.Database || d["db"] == "" {
		return nil
	}

	db, err := strconv.Atoi(d["db"])
	if err != nil {
		return fmt.Errorf("redis DB %q: %w", d["db"], err)
	}

	c, err := client(ctx, p.Server, db)
	if err != nil {
		return err
	}

	defer func() { _ = c.Close() }()

	current, err := c.Get(ctx, ownerKey).Result()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return fmt.Errorf("read redis DB %d: %w", db, err)
	}

	if current != owner(r) {
		size, sizeErr := c.DBSize(ctx).Result()
		if sizeErr == nil && size == 0 {
			return nil
		}

		id, _ := runID(ctx, c)

		return contract.Errorf(contract.Conflict,
			"redis DB %d is no longer %s's (owner %q, server run %s, recorded run %s); left untouched",
			db, owner(r), current, id, d["runId"])
	}

	if err = c.FlushDB(ctx).Err(); err != nil {
		return fmt.Errorf("flush redis DB %d: %w", db, err)
	}

	return nil
}
