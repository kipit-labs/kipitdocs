-- +goose Up
-- A space's photos, apart from its documents: never read for their text, searched nor sorted.
CREATE TABLE photos (
    id         TEXT PRIMARY KEY,
    space_id   TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    -- NULL once their account is gone.
    added_by   TEXT REFERENCES users (id) ON DELETE SET NULL,
    type       TEXT NOT NULL,
    size       INTEGER NOT NULL,
    -- As it is seen: turned the way it was taken.
    width      INTEGER NOT NULL,
    height     INTEGER NOT NULL,
    -- What its camera's clock said, 2027-06-12T12:48:00, and how far from UTC it was, +02:00: '' for what it didn't say.
    taken_at   TEXT NOT NULL DEFAULT '',
    utc_offset TEXT NOT NULL DEFAULT '',
    lat        REAL,
    lon        REAL,
    -- The file's SHA-256: a space keeps a photo once.
    hash       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (space_id, hash)
) STRICT;
CREATE INDEX photos_added_by ON photos (added_by);

CREATE TABLE photo_likes (
    photo_id TEXT NOT NULL REFERENCES photos (id) ON DELETE CASCADE,
    user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (photo_id, user_id)
) STRICT;
CREATE INDEX photo_likes_user ON photo_likes (user_id);

-- Whatever deletes a photo, its space too, its file goes.
-- +goose StatementBegin
CREATE TRIGGER photos_deleted AFTER DELETE ON photos BEGIN
    INSERT OR REPLACE INTO loose_files (id, due_at) VALUES (old.id, '');
END;
-- +goose StatementEnd
-- As a first document does (00009): a space still waiting may be deleted for another.
-- +goose StatementBegin
CREATE TRIGGER photos_use_space AFTER INSERT ON photos BEGIN
    UPDATE spaces SET waiting = 0 WHERE id = new.space_id AND waiting = 1;
END;
-- +goose StatementEnd

-- +goose Down
DROP TABLE photo_likes;
DROP TABLE photos;
