-- +goose Up
ALTER TABLE events
    ADD COLUMN thumbnail VARCHAR(255),
    ADD COLUMN camera VARCHAR(255);

-- +goose Down
ALTER TABLE events
    DROP COLUMN IF EXISTS camera,
    DROP COLUMN IF EXISTS thumbnail;
