-- +goose Up
-- The plugin host caches plugin descriptions next to the plugins, so state holds no plugin rows.
DROP TABLE plugins;

-- +goose Down
CREATE TABLE plugins (
  path TEXT PRIMARY KEY,
  mod_time TEXT NOT NULL,
  size INTEGER NOT NULL,
  describe TEXT NOT NULL
);
