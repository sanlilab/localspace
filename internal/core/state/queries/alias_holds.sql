-- name: PutAliasHold :exec
INSERT OR REPLACE INTO alias_holds (host, template, workspace_id, service) VALUES (?, ?, ?, ?);

-- name: ListAliasHolds :many
SELECT host, template, workspace_id, service FROM alias_holds ORDER BY host;

-- name: ListAliasHoldsOf :many
SELECT host, template, workspace_id, service FROM alias_holds WHERE workspace_id = ? ORDER BY host;

-- name: DeleteAliasHold :exec
DELETE FROM alias_holds WHERE host = ?;

-- name: DeleteAliasHolds :exec
DELETE FROM alias_holds;
