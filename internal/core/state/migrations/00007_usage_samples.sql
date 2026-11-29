-- +goose Up
-- What workspaces used, sampled now and then, for each template's averages. A sample outlives its workspace: the
-- averages are the template's, so removing a workspace keeps what it taught. Samples older than a month are pruned.
CREATE TABLE usage_samples (
  at TEXT NOT NULL,
  template TEXT NOT NULL,
  workspace_id TEXT NOT NULL,
  -- unit is a service or resource for memory and volume, a repository for worktree.
  unit TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('memory', 'volume', 'worktree')),
  bytes INTEGER NOT NULL
);

CREATE INDEX usage_samples_template ON usage_samples (template, kind, unit);
CREATE INDEX usage_samples_workspace ON usage_samples (workspace_id, kind, at);
CREATE INDEX usage_samples_at ON usage_samples (at);

-- +goose Down
DROP TABLE usage_samples;
