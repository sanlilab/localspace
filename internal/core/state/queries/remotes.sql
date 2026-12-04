-- name: SetRemoteChoice :exec
INSERT INTO remote_choices (workspace_id, unit, remote, url) VALUES (?, ?, ?, ?)
ON CONFLICT (workspace_id, unit) DO UPDATE SET remote = excluded.remote, url = excluded.url;

-- name: ListRemoteChoices :many
SELECT unit, remote, url FROM remote_choices WHERE workspace_id = ? ORDER BY unit;

-- name: DeleteRemoteChoice :exec
DELETE FROM remote_choices WHERE workspace_id = ? AND unit = ?;

-- name: SetRemoteAttr :exec
INSERT INTO remote_attrs (workspace_id, unit, attr, value) VALUES (?, ?, ?, ?)
ON CONFLICT (workspace_id, unit, attr) DO UPDATE SET value = excluded.value;

-- name: ListRemoteAttrs :many
SELECT unit, attr, value FROM remote_attrs WHERE workspace_id = ? ORDER BY unit, attr;

-- name: DeleteRemoteAttrs :exec
DELETE FROM remote_attrs WHERE workspace_id = ? AND unit = ?;
