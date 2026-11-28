-- name: PutCheckout :exec
INSERT OR REPLACE INTO checkouts (port, workspace_id, unit, handle) VALUES (?, ?, ?, ?);

-- name: GetCheckout :one
SELECT port, workspace_id, unit, handle FROM checkouts WHERE port = ?;

-- name: ListCheckoutsOf :many
SELECT port, workspace_id, unit, handle FROM checkouts WHERE workspace_id = ? ORDER BY port;

-- name: ListCheckouts :many
SELECT port, workspace_id, unit, handle FROM checkouts ORDER BY port;

-- name: DeleteCheckout :exec
DELETE FROM checkouts WHERE port = ?;
