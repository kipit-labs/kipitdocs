-- +goose Up
-- Whether the document has a thumbnail, a file beside its own.
ALTER TABLE documents ADD COLUMN thumb INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE documents DROP COLUMN thumb;
