-- +goose Up
-- What watching a unit found. health is '' while unknown, or when the unit has no check, else healthy or unhealthy,
-- with the reason of the last failure. restarts counts the starts lo made by itself since the user last started the
-- unit.
ALTER TABLE units ADD COLUMN health TEXT NOT NULL DEFAULT '';
ALTER TABLE units ADD COLUMN health_reason TEXT NOT NULL DEFAULT '';
-- Unix milliseconds of the last change of health.
ALTER TABLE units ADD COLUMN health_at INTEGER;
ALTER TABLE units ADD COLUMN restarts INTEGER NOT NULL DEFAULT 0;
-- Unix milliseconds of the last start lo made by itself.
ALTER TABLE units ADD COLUMN restarted_at INTEGER;

-- +goose Down
ALTER TABLE units DROP COLUMN restarted_at;
ALTER TABLE units DROP COLUMN restarts;
ALTER TABLE units DROP COLUMN health_at;
ALTER TABLE units DROP COLUMN health_reason;
ALTER TABLE units DROP COLUMN health;
