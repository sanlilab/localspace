-- +goose Up
-- The development context of a workspace, such as a ticket key: workspaces of related repositories that share it
-- pair through external sources. '' when the workspace has none.
ALTER TABLE workspaces ADD COLUMN context TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE workspaces DROP COLUMN context;
