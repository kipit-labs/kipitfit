-- +goose Up
-- The bar and plate sizes a user owns, as JSON {"barG", "platesG"}; NULL is the standard set of their unit.
ALTER TABLE users ADD COLUMN plates TEXT;

-- +goose Down
ALTER TABLE users DROP COLUMN plates;
