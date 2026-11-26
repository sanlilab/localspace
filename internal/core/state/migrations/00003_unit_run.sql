-- +goose Up
-- How a service runs, fixed when its source is chosen: the template's command and setup, or what discovery found
-- in the source, and the framework discovery recognized.
ALTER TABLE units ADD COLUMN command TEXT NOT NULL DEFAULT '';
ALTER TABLE units ADD COLUMN setup TEXT NOT NULL DEFAULT '';
ALTER TABLE units ADD COLUMN framework TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE units DROP COLUMN framework;
ALTER TABLE units DROP COLUMN setup;
ALTER TABLE units DROP COLUMN command;
