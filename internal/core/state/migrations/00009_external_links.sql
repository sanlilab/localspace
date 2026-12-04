-- +goose Up
-- A workspace can pin an external part to a service of another workspace: the id of that workspace. Exactly one of
-- remote, url and workspace is set.
ALTER TABLE remote_choices ADD COLUMN workspace TEXT NOT NULL DEFAULT '';

-- Which source each external part a service reads resolved to when the service last started: source is
-- workspace:<id>/<service>, remote:<name> or url:<url>; target_id and target_service are set for a workspace source.
-- A running service whose part resolves elsewhere now needs a restart, and a workspace that a running service uses
-- is not stopped without force.
CREATE TABLE external_uses (
  workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  service TEXT NOT NULL,
  part TEXT NOT NULL,
  source TEXT NOT NULL,
  target_id TEXT NOT NULL DEFAULT '',
  target_service TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (workspace_id, service, part)
);

CREATE INDEX external_uses_target ON external_uses (target_id);

-- +goose Down
DROP TABLE external_uses;
ALTER TABLE remote_choices DROP COLUMN workspace;
