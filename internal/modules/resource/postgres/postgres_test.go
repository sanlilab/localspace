//go:build integration

package postgres_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/engine/docker"
	"github.com/sanlilab/localspace/internal/modules/resource/postgres"
)

func freePort(t *testing.T) int {
	t.Helper()

	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer l.Close()

	return l.Addr().(*net.TCPAddr).Port
}

// payment reads booking's tables through ${booking-db.readonly_url}; that login must read and never write.
func TestReadonlyRoleSelectsButCannotInsert(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	seed := filepath.Join(t.TempDir(), "booking.sql")

	if err := os.WriteFile(seed, []byte("CREATE TABLE bookings (id serial PRIMARY KEY, note text);\n"+
		"INSERT INTO bookings (note) VALUES ('seeded');\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var (
		engine docker.Engine
		pg     postgres.Resource
	)

	endpoint, err := engine.Endpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	spec := contract.ResourceSpec{
		Owner: "test0002", Name: "booking-db", Kind: "postgres", Version: 16, Seed: seed, ReadonlyRole: true,
		Isolation: contract.Instance,
	}

	u, err := pg.Instance(spec, home)
	if err != nil {
		t.Fatal(err)
	}

	u.Endpoint, u.HostPort = endpoint, freePort(t)

	h, err := engine.Start(t.Context(), *u)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context())
		_ = engine.Remove(ctx, *u, h)
		_ = engine.RemoveOwner(ctx, endpoint, spec.Owner)
	})

	server := contract.Server{Host: "127.0.0.1", Port: u.HostPort}

	details, err := pg.Provide(t.Context(), spec, contract.Provision{
		Engine: engine, Endpoint: endpoint,
		Server: server, Unit: *u, Handle: h,
	})
	if err != nil {
		t.Fatal(err)
	}

	refs := pg.References(spec, details, contract.Address{Host: "127.0.0.1", Port: u.HostPort})

	conn, err := pgx.Connect(t.Context(), refs["readonly_url"])
	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close(t.Context())

	var n int
	if err = conn.QueryRow(t.Context(), "SELECT count(*) FROM bookings").Scan(&n); err != nil || n != 1 {
		t.Fatalf("select: %d rows, %v", n, err)
	}

	if _, err = conn.Exec(t.Context(), "INSERT INTO bookings (note) VALUES ('nope')"); err == nil {
		t.Fatal("the readonly role could insert")
	}
}
