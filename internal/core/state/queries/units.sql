-- name: InsertUnit :exec
INSERT INTO units (owner, name, kind, run, engine, endpoint, status, shared_id, command, setup, framework)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListUnits :many
SELECT owner, name, kind, run, engine, endpoint, host_port, loopback, handle, status, shared_id, command, setup,
  framework, started_at, public_url
FROM units WHERE owner = ? ORDER BY kind DESC, name;

-- name: GetUnit :one
SELECT owner, name, kind, run, engine, endpoint, host_port, loopback, handle, status, shared_id, command, setup,
  framework, started_at, public_url
FROM units WHERE owner = ? AND name = ?;

-- name: SetUnitRun :exec
UPDATE units SET run = ?, engine = ?, endpoint = ?, command = ?, setup = ?, framework = ?
WHERE owner = ? AND name = ?;

-- name: SetUnitStartedAt :exec
UPDATE units SET started_at = ? WHERE owner = ? AND name = ?;

-- name: SetUnitPublicURL :exec
UPDATE units SET public_url = ? WHERE owner = ? AND name = ?;

-- name: SetUnitFramework :exec
UPDATE units SET framework = ? WHERE owner = ? AND name = ?;

-- name: ListRunningUnits :many
SELECT owner, name, kind, run, engine, endpoint, host_port, loopback, handle, status, shared_id, command, setup,
  framework, started_at, public_url
FROM units WHERE status = 'running' AND handle IS NOT NULL ORDER BY owner, name;

-- name: SetUnitStatus :exec
UPDATE units SET status = ? WHERE owner = ? AND name = ?;

-- name: SetUnitStarted :exec
UPDATE units SET status = ?, handle = ?, host_port = ?, loopback = ? WHERE owner = ? AND name = ?;

-- name: SetUnitHandle :exec
UPDATE units SET handle = ? WHERE owner = ? AND name = ?;

-- name: SetUnitHostPort :exec
UPDATE units SET host_port = ? WHERE owner = ? AND name = ?;

-- name: DeleteUnit :exec
DELETE FROM units WHERE owner = ? AND name = ?;

-- name: DeleteUnits :exec
DELETE FROM units WHERE owner = ?;

-- name: InsertResource :exec
INSERT INTO resources (owner, name, kind, version, isolation, server, provider, status)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListResources :many
SELECT owner, name, kind, version, isolation, server, provider, details, status, seeded_at
FROM resources WHERE owner = ? ORDER BY name;

-- name: ListResourcesOnServer :many
SELECT owner, name, kind, version, isolation, server, provider, details, status, seeded_at
FROM resources WHERE kind = ? AND isolation = 'database' AND server = ?;

-- name: SetResourceProvided :exec
UPDATE resources SET details = ?, status = ? WHERE owner = ? AND name = ?;

-- name: SetResourceStatus :exec
UPDATE resources SET status = ? WHERE owner = ? AND name = ?;

-- name: SetResourceSeeded :exec
UPDATE resources SET seeded_at = ? WHERE owner = ? AND name = ?;

-- name: DeleteResources :exec
DELETE FROM resources WHERE owner = ?;
