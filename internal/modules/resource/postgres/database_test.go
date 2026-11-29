//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/modules/engine/docker"
	"github.com/sanlilab/localspace/internal/modules/resource/postgres"
)

func count(t *testing.T, url string) int {
	t.Helper()

	conn, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close(t.Context())

	var n int
	if err = conn.QueryRow(t.Context(), "SELECT count(*) FROM bookings").Scan(&n); err != nil {
		t.Fatal(err)
	}

	return n
}

// Workspaces sharing one postgres server must not see each other's writes with database isolation,
// and a database whose marker no longer names the workspace must never be dropped.
func TestDatabasesOnASharedServerAreIsolatedAndDroppedOnlyWithTheirMarker(t *testing.T) {
	t.Parallel()

	seed := filepath.Join(t.TempDir(), "booking.sql")
	if err := os.WriteFile(
		seed,
		[]byte("CREATE TABLE bookings (id serial PRIMARY KEY, note text);\n"),
		0o600,
	); err != nil {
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

	server, err := pg.SharedServer(16)
	if err != nil {
		t.Fatal(err)
	}

	server.Owner, server.Network = "test0003", "ls-test0003"
	// The default home's server keeps its data in ls-server-postgres-16-data; never share that volume.
	server.Mounts[0].Source = "ls-test0003-postgres-data"
	server.Endpoint, server.HostPort = endpoint, freePort(t)

	h, err := engine.Start(t.Context(), *server)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context())
		_ = engine.Remove(ctx, *server, h)
		_ = engine.RemoveOwner(ctx, endpoint, server.Owner)
	})

	prov := contract.Provision{
		Engine: engine, Endpoint: endpoint, Unit: *server, Handle: h,
		Server: contract.Server{Host: "127.0.0.1", Port: server.HostPort},
	}
	addr := contract.Address{Host: "127.0.0.1", Port: server.HostPort}

	urls := map[string]string{}
	details := map[string]map[string]string{}
	specs := map[string]contract.ResourceSpec{}

	for _, owner := range []string{"aaaa0001", "bbbb0002"} {
		specs[owner] = contract.ResourceSpec{
			Owner: owner, Name: "booking-db", Kind: "postgres", Version: 16, Seed: seed, ReadonlyRole: true,
			Isolation: contract.Database, Template: "shopping",
		}

		if details[owner], err = pg.Provide(t.Context(), specs[owner], prov); err != nil {
			t.Fatal(err)
		}

		urls[owner] = pg.References(specs[owner], details[owner], addr)["url"]
	}

	conn, err := pgx.Connect(t.Context(), urls["aaaa0001"])
	if err != nil {
		t.Fatal(err)
	}

	if _, err = conn.Exec(t.Context(), "INSERT INTO bookings (note) VALUES ('a')"); err != nil {
		t.Fatal(err)
	}

	if _, err = conn.Exec(
		t.Context(),
		"COMMENT ON DATABASE "+details["aaaa0001"]["db"]+" IS 'someone else'",
	); err != nil {
		t.Fatal(err)
	}

	_ = conn.Close(t.Context())

	if a, b := count(t, urls["aaaa0001"]), count(t, urls["bbbb0002"]); a != 1 || b != 0 {
		t.Fatalf("a has %d bookings, b has %d; want 1 and 0", a, b)
	}

	err = pg.Drop(t.Context(), specs["aaaa0001"], prov, details["aaaa0001"])

	var ce *contract.Error
	if !errors.As(err, &ce) || ce.Code != contract.Conflict {
		t.Fatalf("drop with a changed marker: got %v", err)
	}

	if err = pg.Drop(t.Context(), specs["bbbb0002"], prov, details["bbbb0002"]); err != nil {
		t.Fatal(err)
	}
}
