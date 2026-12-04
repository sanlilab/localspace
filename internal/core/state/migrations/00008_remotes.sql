-- +goose Up
-- A workspace's services and resources that run elsewhere. remote names the template's remote that was chosen; url is
-- a URL entered instead, or a ${secret:...} reference that holds one. Exactly one of them is set.
CREATE TABLE remote_choices (
  workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  unit TEXT NOT NULL,
  remote TEXT NOT NULL DEFAULT '',
  url TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (workspace_id, unit)
);

-- Attributes a workspace gives a remote, which replace the template's. Values may be ${secret:...} references.
CREATE TABLE remote_attrs (
  workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  unit TEXT NOT NULL,
  attr TEXT NOT NULL,
  value TEXT NOT NULL,
  PRIMARY KEY (workspace_id, unit, attr)
);

-- +goose Down
DROP TABLE remote_attrs;
DROP TABLE remote_choices;
