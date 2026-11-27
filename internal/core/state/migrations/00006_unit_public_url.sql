-- +goose Up
-- The public URL a service unit was started with, the one in its env: public URLs are the ones of the
-- last start, not computed live from the settings. Empty for units started before it was recorded.
ALTER TABLE units ADD COLUMN public_url TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE units DROP COLUMN public_url;
