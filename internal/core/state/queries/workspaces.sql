-- name: InsertWorkspace :exec
INSERT INTO workspaces (id, name, slug, template, template_dir, template_file, mode, status, created_at, updated_at, context)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetWorkspaceByName :one
SELECT id, name, slug, template, template_dir, template_file, mode, status, created_at, updated_at, context
FROM workspaces WHERE name = ?;

-- name: GetWorkspaceBySlug :one
SELECT id, name, slug, template, template_dir, template_file, mode, status, created_at, updated_at, context
FROM workspaces WHERE slug = ?;

-- name: GetWorkspaceByID :one
SELECT id, name, slug, template, template_dir, template_file, mode, status, created_at, updated_at, context
FROM workspaces WHERE id = ?;

-- name: ListWorkspaces :many
SELECT id, name, slug, template, template_dir, template_file, mode, status, created_at, updated_at, context
FROM workspaces ORDER BY name;

-- name: SetWorkspaceStatus :execrows
UPDATE workspaces SET status = sqlc.arg(status), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND status != sqlc.arg(status);

-- name: DeleteWorkspace :exec
DELETE FROM workspaces WHERE id = ?;

-- name: InsertSource :exec
INSERT INTO sources (owner, repo, services, ref, chosen_by, location, worktree, commit_sha, path, owned, repo_dir)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListSources :many
SELECT owner, repo, services, ref, chosen_by, location, worktree, commit_sha, path, owned, repo_dir
FROM sources WHERE owner = ? ORDER BY repo;

-- name: ListAllSources :many
SELECT owner, repo, services, ref, chosen_by, location, worktree, commit_sha, path, owned, repo_dir
FROM sources ORDER BY owner, repo;

-- name: SetSourcePath :exec
UPDATE sources SET path = ?, owned = ? WHERE owner = ? AND repo = ?;

-- name: SetSourceServices :exec
UPDATE sources SET services = ? WHERE owner = ? AND repo = ?;

-- name: ReplaceSource :exec
UPDATE sources SET ref = ?, chosen_by = ?, location = ?, worktree = ?, commit_sha = ?, path = ?, owned = ?
WHERE owner = ? AND repo = ?;

-- name: DeleteSources :exec
DELETE FROM sources WHERE owner = ?;

-- name: InsertEnvOverride :exec
INSERT INTO env_overrides (workspace_id, service, key, value) VALUES (?, ?, ?, ?);

-- name: ListEnvOverrides :many
SELECT service, key, value FROM env_overrides WHERE workspace_id = ? ORDER BY service, key;

-- name: InsertEvent :one
INSERT INTO events (at, owner, type, unit, message) VALUES (?, ?, ?, ?, ?) RETURNING seq;

-- name: ListEventsAfter :many
SELECT seq, at, owner, type, unit, message FROM events WHERE seq > ? ORDER BY seq LIMIT ?;

-- name: ListRecentEvents :many
SELECT seq, at, owner, type, unit, message FROM events ORDER BY seq DESC LIMIT ?;

-- name: SetWorkspaceTemplatePath :exec
UPDATE workspaces SET template_dir = ?, template_file = ? WHERE id = ?;

-- name: SetWorkspaceContext :exec
UPDATE workspaces SET context = ?, updated_at = ? WHERE id = ?;

-- name: AddWorkspaceService :exec
INSERT INTO workspace_services (workspace_id, service) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: ListWorkspaceServices :many
SELECT service FROM workspace_services WHERE workspace_id = ? ORDER BY service;
