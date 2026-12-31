-- +goose Up
-- Who added a document, NULL when it isn't known: their account is gone, or it was in a shared space before this.
ALTER TABLE documents ADD COLUMN added_by TEXT REFERENCES users (id) ON DELETE SET NULL;
CREATE INDEX documents_added_by ON documents (added_by);
-- A person's own space has their id, and them alone.
UPDATE documents SET added_by = space_id WHERE space_id IN (SELECT id FROM spaces WHERE owner_id IS NOT NULL);

-- +goose Down
DROP INDEX documents_added_by;
ALTER TABLE documents DROP COLUMN added_by;
