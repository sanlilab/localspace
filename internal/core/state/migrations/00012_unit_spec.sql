-- +goose Up
-- What the unit started with, as JSON: the command, setup, image, env (a secret as a hash), ports, mounts and external
-- sources of its service when its current run started. '' before the unit first starts. lo diff compares it to what
-- the template gives the service now.
ALTER TABLE units ADD COLUMN spec TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE units DROP COLUMN spec;
