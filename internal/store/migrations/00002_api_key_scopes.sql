-- +goose Up
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS scopes TEXT[] NOT NULL DEFAULT '{admin}';

-- +goose Down
ALTER TABLE api_keys DROP COLUMN IF EXISTS scopes;
