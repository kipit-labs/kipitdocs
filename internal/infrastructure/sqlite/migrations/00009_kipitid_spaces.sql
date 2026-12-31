-- +goose Up
-- The space kipitid holds that a shared space is this app's part of: NULL for one of the app's own. kipitid's sync writes
-- its name and members; the documents, tags and rules stay the app's.
ALTER TABLE spaces ADD COLUMN kipitid_space TEXT;
CREATE UNIQUE INDEX spaces_kipitid ON spaces (kipitid_space);
-- 1 for a space made in another app and not used here yet: the switcher leaves it out.
ALTER TABLE spaces ADD COLUMN waiting INTEGER NOT NULL DEFAULT 0 CHECK (waiting IN (0, 1));

-- Whatever puts the first document in it, the space is used.
-- +goose StatementBegin
CREATE TRIGGER documents_use_space AFTER INSERT ON documents BEGIN
    UPDATE spaces SET waiting = 0 WHERE id = new.space_id AND waiting = 1;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER documents_moved_use_space AFTER UPDATE OF space_id ON documents BEGIN
    UPDATE spaces SET waiting = 0 WHERE id = new.space_id AND waiting = 1;
END;
-- +goose StatementEnd

-- As in 00007, but for kipitid's spaces: who owns one and whether it goes is kipitid's to say.
DROP TRIGGER space_members_left;
-- +goose StatementBegin
CREATE TRIGGER space_members_left AFTER DELETE ON space_members
WHEN (SELECT kipitid_space IS NULL FROM spaces WHERE id = old.space_id) BEGIN
    DELETE FROM spaces WHERE id = old.space_id AND owner_id IS NULL
        AND NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = old.space_id);
    UPDATE space_members SET role = 'owner' WHERE space_id = old.space_id
        AND NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = old.space_id AND role = 'owner')
        AND user_id = (SELECT user_id FROM space_members WHERE space_id = old.space_id
            ORDER BY CASE role WHEN 'editor' THEN 0 ELSE 1 END, created_at, user_id LIMIT 1);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER space_members_left;
-- +goose StatementBegin
CREATE TRIGGER space_members_left AFTER DELETE ON space_members BEGIN
    DELETE FROM spaces WHERE id = old.space_id AND owner_id IS NULL
        AND NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = old.space_id);
    UPDATE space_members SET role = 'owner' WHERE space_id = old.space_id
        AND NOT EXISTS (SELECT 1 FROM space_members WHERE space_id = old.space_id AND role = 'owner')
        AND user_id = (SELECT user_id FROM space_members WHERE space_id = old.space_id
            ORDER BY CASE role WHEN 'editor' THEN 0 ELSE 1 END, created_at, user_id LIMIT 1);
END;
-- +goose StatementEnd
DROP TRIGGER documents_moved_use_space;
DROP TRIGGER documents_use_space;
ALTER TABLE spaces DROP COLUMN waiting;
DROP INDEX spaces_kipitid;
ALTER TABLE spaces DROP COLUMN kipitid_space;
