-- +goose Up
-- A document its owner shows a friend. It holds while they are friends (areFriends).
CREATE TABLE document_shares (
    document_id TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('viewer', 'editor')),
    created_at  TEXT NOT NULL,
    PRIMARY KEY (document_id, user_id)
) STRICT;
CREATE INDEX document_shares_user ON document_shares (user_id);

-- However a friendship ends, what the two shared does: friends again, they start from nothing.
-- +goose StatementBegin
CREATE TRIGGER friendships_ended AFTER DELETE ON friendships BEGIN
    DELETE FROM document_shares
    WHERE (user_id = old.user_a AND document_id IN (SELECT id FROM documents WHERE owner_id = old.user_b))
       OR (user_id = old.user_b AND document_id IN (SELECT id FROM documents WHERE owner_id = old.user_a));
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER friendships_ended;
DROP TABLE document_shares;
