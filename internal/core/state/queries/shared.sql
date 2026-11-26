-- name: InsertSharedInstance :exec
INSERT INTO shared_instances (id, template, service, ref, status) VALUES (?, ?, ?, ?, ?);

-- name: GetSharedInstance :one
SELECT id, template, service, ref, status FROM shared_instances WHERE template = ? AND service = ? AND ref = ?;

-- name: GetSharedInstanceByID :one
SELECT id, template, service, ref, status FROM shared_instances WHERE id = ?;

-- name: ListSharedInstances :many
SELECT id, template, service, ref, status FROM shared_instances ORDER BY template, service, ref;

-- name: FindSharedInstances :many
SELECT id, template, service, ref, status FROM shared_instances WHERE service = ? AND ref = ? ORDER BY template;

-- name: SetSharedStatus :execrows
UPDATE shared_instances SET status = sqlc.arg(status) WHERE id = sqlc.arg(id) AND status != sqlc.arg(status);

-- name: DeleteSharedInstance :exec
DELETE FROM shared_instances WHERE id = ?;

-- name: InsertSharedUser :exec
INSERT INTO shared_users (shared_id, workspace_id) VALUES (?, ?);

-- name: ListSharedOf :many
SELECT s.id, s.template, s.service, s.ref, s.status
FROM shared_instances s JOIN shared_users u ON u.shared_id = s.id
WHERE u.workspace_id = ? ORDER BY s.service;

-- name: ListSharedUsers :many
SELECT w.id, w.name, w.status
FROM workspaces w JOIN shared_users u ON u.workspace_id = w.id
WHERE u.shared_id = ? ORDER BY w.name;
