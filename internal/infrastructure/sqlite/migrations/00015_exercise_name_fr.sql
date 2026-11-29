-- +goose Up
-- A library exercise's French name, '' for none: the web app falls back to name.
ALTER TABLE exercises ADD COLUMN name_fr TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE exercises DROP COLUMN name_fr;
