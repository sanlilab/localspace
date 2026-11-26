-- +goose Up
-- When the unit's current run started; its log is kept under that name when the next run replaces it.
ALTER TABLE units ADD COLUMN started_at TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE units DROP COLUMN started_at;
