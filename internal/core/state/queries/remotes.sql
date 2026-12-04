-- name: SetRemoteChoice :exec
INSERT INTO remote_choices (workspace_id, unit, remote, url, workspace) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (workspace_id, unit) DO UPDATE SET remote = excluded.remote, url = excluded.url,
  workspace = excluded.workspace;

-- name: ListRemoteChoices :many
SELECT unit, remote, url, workspace FROM remote_choices WHERE workspace_id = ? ORDER BY unit;

-- name: DeleteRemoteChoice :exec
DELETE FROM remote_choices WHERE workspace_id = ? AND unit = ?;

-- name: SetRemoteAttr :exec
INSERT INTO remote_attrs (workspace_id, unit, attr, value) VALUES (?, ?, ?, ?)
ON CONFLICT (workspace_id, unit, attr) DO UPDATE SET value = excluded.value;

-- name: ListRemoteAttrs :many
SELECT unit, attr, value FROM remote_attrs WHERE workspace_id = ? ORDER BY unit, attr;

-- name: DeleteRemoteAttrs :exec
DELETE FROM remote_attrs WHERE workspace_id = ? AND unit = ?;

-- name: SetExternalUse :exec
INSERT INTO external_uses (workspace_id, service, part, source, target_id, target_service) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (workspace_id, service, part) DO UPDATE SET source = excluded.source, target_id = excluded.target_id,
  target_service = excluded.target_service;

-- name: ListExternalUses :many
SELECT service, part, source FROM external_uses WHERE workspace_id = ? ORDER BY service, part;

-- name: DeleteExternalUses :exec
DELETE FROM external_uses WHERE workspace_id = ? AND service = ?;

-- name: ListExternalUsers :many
SELECT w.name AS workspace, e.service, e.part, e.target_service, u.status
FROM external_uses e
JOIN workspaces w ON w.id = e.workspace_id
JOIN units u ON u.owner = e.workspace_id AND u.name = e.service
WHERE e.target_id = ? AND e.workspace_id != e.target_id
ORDER BY w.name, e.service, e.part;
