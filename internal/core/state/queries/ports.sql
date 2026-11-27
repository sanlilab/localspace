-- name: GetPort :one
SELECT port FROM ports WHERE owner = ? AND name = ?;

-- name: ListPorts :many
SELECT port FROM ports ORDER BY port;

-- name: InsertPort :exec
INSERT INTO ports (port, owner, name) VALUES (?, ?, ?);

-- name: DeletePortsByOwner :exec
DELETE FROM ports WHERE owner = ?;

-- name: DeletePort :exec
DELETE FROM ports WHERE owner = ? AND name = ?;
