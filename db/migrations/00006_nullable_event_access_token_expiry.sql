-- +goose Up
ALTER TABLE event_access_tokens ALTER COLUMN expires_at DROP NOT NULL;

-- +goose Down
DELETE FROM event_access_tokens WHERE expires_at IS NULL;
ALTER TABLE event_access_tokens ALTER COLUMN expires_at SET NOT NULL;
