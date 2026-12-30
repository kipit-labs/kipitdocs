-- +goose Up
-- When it went to the trash, NULL for a document that isn't there.
ALTER TABLE documents ADD COLUMN deleted_at TEXT;
-- Its owner wants it as it is: without a tag or a date, it still isn't to sort.
ALTER TABLE documents ADD COLUMN sorted INTEGER NOT NULL DEFAULT 0;
CREATE INDEX documents_deleted_at ON documents (deleted_at) WHERE deleted_at IS NOT NULL;

-- A document whose title or text has these words, one after the other, gets the tag when it is read.
CREATE TABLE tag_rules (
    id       TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    text     TEXT NOT NULL,
    tag      TEXT NOT NULL,
    UNIQUE (owner_id, text, tag)
) STRICT;

-- +goose Down
DROP TABLE tag_rules;
DROP INDEX documents_deleted_at;
ALTER TABLE documents DROP COLUMN sorted;
ALTER TABLE documents DROP COLUMN deleted_at;
