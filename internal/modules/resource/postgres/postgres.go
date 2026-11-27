// Package postgres is the built-in postgres resource. With instance isolation each workspace gets a
// container seeded from a dump on first start, with a marker comment and an optional read-only role; with database
// isolation each gets a database cloned from a seeded template database on a shared server.
package postgres

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/samber/do/v2"

	"github.com/sanlilab/localspace/internal/config"
	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/kernel"
)

// ServiceName is the name the resource is provided under.
const ServiceName = "resource.postgres"

const (
	defaultPort    = 5432
	defaultVersion = 16
	readyTimeout   = 120 * time.Second
	readyPoll      = 500 * time.Millisecond
	// attemptTimeout bounds one connection attempt: a published port can accept the TCP connection before postgres
	// listens behind it, and then nothing ever answers pgx's startup message.
	attemptTimeout = 5 * time.Second
	dirMode        = 0o700
	// scriptMode lets the container's postgres user read a bind-mounted script; they hold no secrets.
	scriptMode = 0o644
	superuser  = "postgres"
	initDir    = "/docker-entrypoint-initdb.d/"
)

// Module plugs the resource into the kernel.
type Module struct{}

// Name implements [kernel.Module].
func (Module) Name() string { return ServiceName }

// Register provides the resource and its doctor check.
func (Module) Register(r *kernel.Registrar) error {
	do.ProvideNamedValue[contract.Resource](r.Injector(), ServiceName, Resource{})

	r.Check("psql", func(context.Context, do.Injector) error {
		settings, err := config.Load()
		if err != nil || settings.Resources["postgres"].Server == "" {
			return err // seeds on a server localspace runs are loaded with that server's own psql
		}

		if _, err = exec.LookPath("psql"); err != nil {
			return fmt.Errorf("psql is needed to seed databases on %s: %w", settings.Resources["postgres"].Server,
				err)
		}

		return nil
	})

	return nil
}

// Resource implements [contract.Resource] for postgres.
type Resource struct{}

// Isolations implements [contract.Resource].
func (Resource) Isolations() []contract.Isolation {
	return []contract.Isolation{contract.Instance, contract.Database}
}

// DefaultPort implements [contract.Resource].
func (Resource) DefaultPort() int { return defaultPort }

func version(v int) int {
	if v == 0 {
		return defaultVersion
	}

	return v
}

// dbName is the database a resource gets inside its own server.
func dbName(r contract.ResourceSpec) string {
	return strings.ReplaceAll(r.Name, "-", "_")
}

func marker(r contract.ResourceSpec) string {
	return "localspace:" + r.Owner + ":" + r.Name
}

// dataDir is where the image keeps its data; postgres 18 moved it up one level.
func dataDir(v int) string {
	const movedIn = 18
	if v >= movedIn {
		return "/var/lib/postgresql"
	}

	return "/var/lib/postgresql/data"
}

// Instance implements [contract.Resource]: a postgres container whose init directory holds the marker, the seed
// and the read-only role, in that order.
func (Resource) Instance(r contract.ResourceSpec, home string) (*contract.Unit, error) {
	v, db := version(r.Version), dbName(r)
	scripts := filepath.Join(home, "workspaces", r.Owner, "init", r.Name)

	if err := os.MkdirAll(scripts, dirMode); err != nil {
		return nil, fmt.Errorf("create %s: %w", scripts, err)
	}

	files := map[string]string{
		"05-marker.sql": fmt.Sprintf("COMMENT ON DATABASE %s IS '%s';\n", quote(db), marker(r)),
	}

	if r.ReadonlyRole {
		files["20-readonly.sql"] = grants("readonly", db, "CREATE ROLE readonly LOGIN;\n")
	}

	u := &contract.Unit{
		Owner: r.Owner, Name: r.Name, Image: "postgres:" + strconv.Itoa(v), Port: defaultPort,
		Env: map[string]string{"POSTGRES_HOST_AUTH_METHOD": "trust", "POSTGRES_DB": db},
		Mounts: []contract.Mount{
			{Source: "ls-" + r.Owner + "-" + r.Name + "-data", Target: dataDir(v)},
		},
	}

	for name, sql := range files {
		path := filepath.Join(scripts, name)
		if err := os.WriteFile(path, []byte(sql), scriptMode); err != nil {
			return nil, fmt.Errorf("write %s: %w", path, err)
		}

		u.Mounts = append(u.Mounts, contract.Mount{Source: path, Target: initDir + name, Bind: true, ReadOnly: true})
	}

	if r.Seed != "" {
		target := initDir + "10-seed.sql"
		if strings.HasSuffix(r.Seed, ".gz") {
			target += ".gz"
		}

		u.Mounts = append(u.Mounts, contract.Mount{Source: r.Seed, Target: target, Bind: true, ReadOnly: true})
	}

	return u, nil
}

// grants is SQL that lets role read every table of db's public schema, now and later.
func grants(role, db, create string) string {
	r := quote(role)

	return create +
		fmt.Sprintf("GRANT CONNECT ON DATABASE %s TO %s;\n", quote(db), r) +
		fmt.Sprintf("GRANT USAGE ON SCHEMA public TO %s;\n", r) +
		fmt.Sprintf("GRANT SELECT ON ALL TABLES IN SCHEMA public TO %s;\n", r) +
		fmt.Sprintf("ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO %s;\n", r)
}

func quote(ident string) string {
	return pgx.Identifier{ident}.Sanitize()
}

// SharedServer implements [contract.Resource]: one postgres per major version on the localspace-servers network.
func (Resource) SharedServer(v int) (*contract.Unit, error) {
	v = version(v)
	name := "postgres-" + strconv.Itoa(v)

	return &contract.Unit{
		Owner: "server", Name: name, Image: "postgres:" + strconv.Itoa(v), Port: defaultPort,
		Network: "localspace-servers",
		Env:     map[string]string{"POSTGRES_HOST_AUTH_METHOD": "trust"},
		Mounts:  []contract.Mount{{Source: "ls-server-" + name + "-data", Target: dataDir(v)}},
	}, nil
}

// Provide implements [contract.Resource]. An instance is ready once its seeded database answers; with database
// isolation the workspace's database is cloned on the shared server.
func (Resource) Provide(ctx context.Context, r contract.ResourceSpec, p contract.Provision) (map[string]string, error) {
	if r.Isolation == contract.Database {
		return provideDatabase(ctx, r, p)
	}

	db := dbName(r)

	conn, err := connect(ctx, serverURL(p.Server, db))
	if err != nil {
		return nil, err
	}

	_ = conn.Close(ctx)

	return map[string]string{"db": db, "role": "readonly"}, nil
}

// connect retries until the server accepts a connection: a container's published port accepts before postgres
// does, and its first start runs the init scripts on a socket only.
func connect(ctx context.Context, dsn string) (*pgx.Conn, error) {
	deadline := time.Now().Add(readyTimeout)

	for {
		attempt, cancel := context.WithTimeout(ctx, attemptTimeout)
		conn, err := pgx.Connect(attempt, dsn)

		cancel()

		if err == nil {
			return conn, nil
		}

		if time.Now().After(deadline) {
			return nil, contract.Errorf(contract.Unavailable, "postgres did not answer within %s: %w",
				readyTimeout, err)
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for postgres: %w", ctx.Err())
		case <-time.After(readyPoll):
		}
	}
}

// serverURL connects to db on the server as the superuser: the server's own URL with db as its path, or the
// address localspace published.
func serverURL(s contract.Server, db string) string {
	if s.URL != "" {
		u, err := url.Parse(s.URL)
		if err == nil {
			u.Path = "/" + db
			if u.User == nil {
				u.User = url.User(superuser)
			}

			return u.String()
		}
	}

	return dsn(superuser, s.Host, s.Port, db)
}

func dsn(user, host string, port int, db string) string {
	return fmt.Sprintf("postgres://%s@%s/%s?sslmode=disable", url.User(user).String(),
		net.JoinHostPort(host, strconv.Itoa(port)), db)
}

// Attributes implements [contract.Resource]; readonly_url needs readonly_role.
func (Resource) Attributes() []string { return []string{"url", "readonly_url", "host", "port", "name"} }

// References implements [contract.Resource].
func (Resource) References(r contract.ResourceSpec, details map[string]string, a contract.Address) map[string]string {
	db := details["db"]
	if db == "" {
		db = dbName(r)
	}

	refs := map[string]string{
		"url":  dsn(superuser, a.Host, a.Port, db),
		"host": a.Host,
		"port": strconv.Itoa(a.Port),
		"name": db,
	}

	if r.ReadonlyRole {
		role := details["role"]
		if role == "" {
			role = "readonly"
		}

		refs["readonly_url"] = dsn(role, a.Host, a.Port, db)
	}

	return refs
}

// Drop implements [contract.Resource]. An instance's container and data volume are removed by the core through
// the engine, which checks their labels; a database is dropped here once its marker matches.
func (Resource) Drop(ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string) error {
	if r.Isolation == contract.Database {
		return dropDatabase(ctx, r, p, d)
	}

	return nil
}
