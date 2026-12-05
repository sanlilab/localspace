package postgres

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/sanlilab/localspace/internal/contract"
	"github.com/sanlilab/localspace/internal/resourcekit"
)

const (
	seedMarker  = "localspace:seed"
	hashLen     = 8
	versionUnit = 10000
)

var unsafeName = regexp.MustCompile(`[^a-z0-9]+`)

func safe(s string) string {
	return resourcekit.Slug(s, unsafeName, "_")
}

// provideDatabase gives the workspace its own database on the shared server: cloned from a seed database made
// once per seed file, marked with the workspace's marker, with a read-only role.
func provideDatabase(ctx context.Context, r contract.ResourceSpec, p contract.Provision) (map[string]string, error) {
	admin, err := connect(ctx, serverURL(p.Server, superuser))
	if err != nil {
		return nil, err
	}

	defer func() { _ = admin.Close(ctx) }()

	if err = checkVersion(ctx, admin, r.Version); err != nil {
		return nil, err
	}

	db := "ls_" + r.Owner + "_" + safe(r.Name)
	role := db + "_ro"
	d := map[string]string{"db": db, "role": role, "marker": r.Marker()}

	comment, found, err := databaseComment(ctx, admin, db)

	switch {
	case err != nil:
		return nil, err
	case found && comment == r.Marker():
		return d, nil
	case found:
		return nil, contract.Errorf(contract.Conflict, "database %s exists without the marker %s; left untouched",
			db, r.Marker())
	}

	create := "CREATE DATABASE " + quote(db)

	if r.Seed != "" {
		seedDB, seedErr := ensureSeed(ctx, admin, r, p)
		if seedErr != nil {
			return nil, seedErr
		}

		create += " TEMPLATE " + quote(seedDB)
	}

	if _, err = admin.Exec(ctx, create); err != nil {
		return nil, fmt.Errorf("create database %s: %w", db, err)
	}

	if _, err = admin.Exec(ctx, fmt.Sprintf("COMMENT ON DATABASE %s IS '%s'", quote(db), r.Marker())); err != nil {
		return nil, fmt.Errorf("mark database %s: %w", db, err)
	}

	if r.ReadonlyRole {
		if err = readonlyRole(ctx, p, db, role); err != nil {
			return nil, err
		}
	}

	return d, nil
}

func checkVersion(ctx context.Context, conn *pgx.Conn, want int) error {
	if want == 0 {
		return nil
	}

	var num string
	if err := conn.QueryRow(ctx, "SHOW server_version_num").Scan(&num); err != nil {
		return fmt.Errorf("read the server version: %w", err)
	}

	n, _ := strconv.Atoi(num)
	if got := n / versionUnit; got != want {
		return contract.Errorf(contract.Invalid, "server is postgres %d, template wants %d", got, want)
	}

	return nil
}

func databaseComment(ctx context.Context, conn *pgx.Conn, db string) (string, bool, error) {
	var comment *string

	err := conn.QueryRow(ctx,
		"SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = $1", db).Scan(&comment)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("read database %s: %w", db, err)
	}

	if comment == nil {
		return "", true, nil
	}

	return *comment, true, nil
}

// ensureSeed returns the seed database of r's seed file, creating and loading it on first use. Nobody connects
// to it, so it can serve as a template.
func ensureSeed(ctx context.Context, admin *pgx.Conn, r contract.ResourceSpec, p contract.Provision) (string, error) {
	sum, err := fileHash(r.Seed)
	if err != nil {
		return "", err
	}

	seedDB := "ls_seed_" + safe(r.Template) + "_" + safe(r.Name) + "_" + sum

	comment, found, err := databaseComment(ctx, admin, seedDB)
	if err != nil {
		return "", err
	}

	if !found || comment != seedMarker {
		if found {
			_, _ = admin.Exec(ctx, "DROP DATABASE "+quote(seedDB)+" WITH (FORCE)") // a load that did not finish
		}

		if err = loadSeed(ctx, admin, r.Seed, seedDB, p); err != nil {
			_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+quote(seedDB))

			return "", err
		}
	}

	var active int
	if err = admin.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = $1", seedDB).
		Scan(&active); err != nil {
		return "", fmt.Errorf("read connections to %s: %w", seedDB, err)
	}

	if active > 0 {
		return "", contract.Errorf(contract.Conflict,
			"seed database %s has %d connections; close them so it can be cloned", seedDB, active)
	}

	return seedDB, nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read seed: %w", err)
	}

	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", fmt.Errorf("read seed: %w", err)
	}

	return hex.EncodeToString(h.Sum(nil))[:hashLen], nil
}

func loadSeed(ctx context.Context, admin *pgx.Conn, seed, seedDB string, p contract.Provision) error {
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+quote(seedDB)); err != nil {
		return fmt.Errorf("create seed database %s: %w", seedDB, err)
	}

	f, err := os.Open(seed)
	if err != nil {
		return fmt.Errorf("read seed: %w", err)
	}

	defer func() { _ = f.Close() }()

	var dump io.Reader = f

	if strings.HasSuffix(seed, ".gz") {
		gz, gzErr := gzip.NewReader(f)
		if gzErr != nil {
			return fmt.Errorf("read seed %s: %w", seed, gzErr)
		}

		defer func() { _ = gz.Close() }()

		dump = gz
	}

	if err = psql(ctx, p, seedDB, dump); err != nil {
		return err
	}

	if _, err = admin.Exec(ctx, fmt.Sprintf("COMMENT ON DATABASE %s IS '%s'", quote(seedDB), seedMarker)); err != nil {
		return fmt.Errorf("mark seed database %s: %w", seedDB, err)
	}

	return nil
}

// psql streams sql into db: inside the server's container when localspace runs it, else with the host's psql.
func psql(ctx context.Context, p contract.Provision, db string, sql io.Reader) error {
	args := []string{"psql", "-v", "ON_ERROR_STOP=1", "-q", "-U", superuser, "-d", db}

	return pgTool(ctx, p, "load seed into "+db, args, sql, io.Discard)
}

// pgTool runs a postgres client program, argv, against the server: inside the server's container when localspace
// runs it, else with the host's copy. what says what it does, for the errors.
func pgTool(
	ctx context.Context,
	p contract.Provision,
	what string,
	argv []string,
	in io.Reader,
	out io.Writer,
) error {
	var stderr bytes.Buffer

	if p.Handle != nil {
		code, err := p.Engine.Exec(ctx, p.Unit, p.Handle, argv, contract.Stdio{In: in, Out: out, Err: &stderr})
		if err != nil {
			return err
		}

		if code != 0 {
			return fmt.Errorf("%s: %s", what, strings.TrimSpace(stderr.String()))
		}

		return nil
	}

	if _, err := exec.LookPath(argv[0]); err != nil {
		return contract.Errorf(contract.Unavailable, "%s is needed to %s", argv[0], what)
	}

	argv = append(argv, "-h", p.Server.Host, "-p", strconv.Itoa(p.Server.Port))
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // G204: fixed arguments.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w: %s", what, err, strings.TrimSpace(stderr.String()))
	}

	return nil
}

func readonlyRole(ctx context.Context, p contract.Provision, db, role string) error {
	conn, err := connect(ctx, serverURL(p.Server, db))
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close(ctx) }()

	create := fmt.Sprintf("DO $$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '%s') THEN "+
		"CREATE ROLE %s LOGIN; END IF; END $$;\n", role, quote(role))

	if _, err = conn.Exec(ctx, grants(role, db, create)); err != nil {
		return fmt.Errorf("create read-only role %s: %w", role, err)
	}

	return nil
}

// dropDatabase drops the workspace's database once the live one still carries its marker.
func dropDatabase(ctx context.Context, r contract.ResourceSpec, p contract.Provision, d map[string]string) error {
	db := d["db"]
	if db == "" {
		return nil
	}

	admin, err := connect(ctx, serverURL(p.Server, superuser))
	if err != nil {
		return err
	}

	defer func() { _ = admin.Close(ctx) }()

	comment, found, err := databaseComment(ctx, admin, db)

	switch {
	case err != nil:
		return err
	case !found:
		return nil
	case comment != r.Marker():
		return contract.Errorf(contract.Conflict,
			"database %s carries %q, not localspace's marker %s; left untouched", db, comment, r.Marker())
	}

	if _, err = admin.Exec(ctx, "DROP DATABASE "+quote(db)+" WITH (FORCE)"); err != nil {
		return fmt.Errorf("drop database %s: %w", db, err)
	}

	if d["role"] != "" {
		if _, err = admin.Exec(ctx, "DROP ROLE IF EXISTS "+quote(d["role"])); err != nil {
			return fmt.Errorf("drop role %s: %w", d["role"], err)
		}
	}

	return nil
}
