package postgres

import (
	"context"
	"fmt"
	"io"

	"github.com/sanlilab/localspace/internal/contract"
)

// restoring is the suffix of the database a restore loads before it replaces the workspace's.
const restoring = "_restoring"

// Snapshot implements [contract.Snapshotter]: the database as the SQL pg_dump writes, from the server's own
// container or the host's pg_dump.
func (Resource) Snapshot(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string, w io.Writer,
) error {
	db := databaseOf(r, d)
	argv := []string{"pg_dump", "--no-owner", "-U", superuser, "-d", db}

	return pgTool(ctx, p, "dump "+db, argv, nil, w)
}

// Restore implements [contract.Snapshotter]. The dump is loaded into a new database first, so one that fails
// leaves the workspace's data as it was; then the new database takes the old one's place.
func (Resource) Restore(
	ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string, in io.Reader,
) error {
	db := databaseOf(r, d)
	staging := db + restoring

	// template1 is always there, and unlike postgres it is never the database being replaced. Cloning it would fail
	// while this connection holds it, so the new database copies template0.
	admin, err := connect(ctx, serverURL(p.Server, "template1"))
	if err != nil {
		return err
	}

	defer func() { _ = admin.Close(ctx) }()

	comment, found, err := databaseComment(ctx, admin, db)

	switch {
	case err != nil:
		return err
	case found && comment != r.Marker():
		return contract.Errorf(contract.Conflict,
			"database %s carries %q, not localspace's marker %s; left untouched", db, comment, r.Marker())
	}

	if _, err = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+quote(staging)+" WITH (FORCE)"); err != nil {
		return fmt.Errorf("drop database %s: %w", staging, err)
	}

	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quote(staging)+" TEMPLATE template0"); err != nil {
		return fmt.Errorf("create database %s: %w", staging, err)
	}

	argv := []string{"psql", "-v", "ON_ERROR_STOP=1", "-q", "-U", superuser, "-d", staging}
	if err = pgTool(ctx, p, "load the snapshot into "+staging, argv, in, io.Discard); err != nil {
		_, _ = admin.Exec(context.WithoutCancel(ctx), "DROP DATABASE IF EXISTS "+quote(staging)+" WITH (FORCE)")

		return err
	}

	for _, sql := range []string{
		"DROP DATABASE IF EXISTS " + quote(db) + " WITH (FORCE)",
		"ALTER DATABASE " + quote(staging) + " RENAME TO " + quote(db),
		fmt.Sprintf("COMMENT ON DATABASE %s IS '%s'", quote(db), r.Marker()),
	} {
		if _, err = admin.Exec(ctx, sql); err != nil {
			return fmt.Errorf("replace database %s: %w", db, err)
		}
	}

	return nil
}

// databaseOf is the database the resource keeps its data in.
func databaseOf(r contract.ResourceSpec, d map[string]string) string {
	if db := d["db"]; db != "" {
		return db
	}

	return dbName(r)
}
