-- name: InsertUnit :exec
INSERT INTO units (owner, name, kind, run, engine, endpoint, status, shared_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListUnits :many
SELECT owner, name, kind, run, engine, endpoint, host_port, loopback, handle, status, shared_id
FROM units WHERE owner = ? ORDER BY kind DESC, name;

-- name: GetUnit :one
SELECT owner, name, kind, run, engine, endpoint, host_port, loopback, handle, status, shared_id
FROM units WHERE owner = ? AND name = ?;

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
SELECT owner, name, kind, version, isolation, server, provider, details, status
FROM resources WHERE owner = ? ORDER BY name;

-- name: ListResourcesOnServer :many
SELECT owner, name, kind, version, isolation, server, provider, details, status
FROM resources WHERE kind = ? AND isolation = 'database' AND server = ?;

-- name: SetResourceProvided :exec
UPDATE resources SET details = ?, status = ? WHERE owner = ? AND name = ?;

-- name: SetResourceStatus :exec
UPDATE resources SET status = ? WHERE owner = ? AND name = ?;

-- name: DeleteResources :exec
DELETE FROM resources WHERE owner = ?;
