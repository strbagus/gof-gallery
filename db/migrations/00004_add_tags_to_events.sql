-- +goose Up
ALTER TABLE events
    ADD COLUMN tags TEXT[] NOT NULL DEFAULT '{}';

CREATE INDEX idx_events_tags ON events USING GIN (tags);

-- +goose Down
DROP INDEX IF EXISTS idx_events_tags;

ALTER TABLE events
    DROP COLUMN IF EXISTS tags;
