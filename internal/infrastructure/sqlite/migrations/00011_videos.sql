-- +goose Up
-- How long a video lasts; 0 for a photo, or one that doesn't say. A video is a photo whose type is video/….
ALTER TABLE photos ADD COLUMN seconds INTEGER NOT NULL DEFAULT 0;

-- The videos coming in pieces. Its file is noted in loose_files from the start: once that is swept the row goes too, and
-- becoming a photo takes both away.
CREATE TABLE video_uploads (
    id       TEXT PRIMARY KEY REFERENCES loose_files (id) ON DELETE CASCADE,
    space_id TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    user_id  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    size     INTEGER NOT NULL,
    -- The time zone it was taken in: most phones write a video's time in UTC alone.
    zone     TEXT NOT NULL,
    -- The same one picked again goes on.
    UNIQUE (space_id, user_id, name, size)
) STRICT;
CREATE INDEX video_uploads_user ON video_uploads (user_id);

-- Whatever deletes one, its space too, its file goes.
-- +goose StatementBegin
CREATE TRIGGER video_uploads_deleted AFTER DELETE ON video_uploads BEGIN
    UPDATE loose_files SET due_at = '' WHERE id = old.id;
END;
-- +goose StatementEnd
-- As a photo does (00010): a space still waiting may be deleted for another.
-- +goose StatementBegin
CREATE TRIGGER video_uploads_use_space AFTER INSERT ON video_uploads BEGIN
    UPDATE spaces SET waiting = 0 WHERE id = new.space_id AND waiting = 1;
END;
-- +goose StatementEnd

-- +goose Down
DROP TABLE video_uploads;
DELETE FROM photos WHERE type LIKE 'video/%';
ALTER TABLE photos DROP COLUMN seconds;
