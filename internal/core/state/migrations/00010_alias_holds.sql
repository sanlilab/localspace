-- +goose Up
-- The workspace that answers each alias of a template, a fixed host name such as sso.acme.com, and the service it
-- reaches. One workspace holds an alias at a time; its removal frees the alias.
CREATE TABLE alias_holds (
  host TEXT PRIMARY KEY,
  template TEXT NOT NULL,
  workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  service TEXT NOT NULL
);

CREATE INDEX alias_holds_workspace ON alias_holds (workspace_id);

-- +goose Down
DROP TABLE alias_holds;
