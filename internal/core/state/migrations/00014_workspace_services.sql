-- +goose Up
-- The services of its template that a workspace has. A workspace with no row has every service of its template.
CREATE TABLE workspace_services (
  workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  service TEXT NOT NULL,
  PRIMARY KEY (workspace_id, service)
);

-- +goose Down
DROP TABLE workspace_services;
