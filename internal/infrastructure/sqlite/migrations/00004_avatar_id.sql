-- +goose Up
-- The person's id (subject) at kipitid, '' for none: their generated avatar is drawn from it, the same in every app.
-- People already here get theirs at start (People.FillAvatarIDs): only there is the issuer known to be kipitid.
ALTER TABLE users ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN avatar_id;
