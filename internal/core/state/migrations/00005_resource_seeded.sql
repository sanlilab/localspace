-- +goose Up
-- When a seed command last filled the resource; empty until it runs, and again after a reset.
ALTER TABLE resources ADD COLUMN seeded_at TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE resources DROP COLUMN seeded_at;
