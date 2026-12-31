-- +goose Up
-- What documents, their tags and rules belong to. A person's own has their id and goes with them (owner_id); a shared
-- one has no owner_id and goes with its last member.
CREATE TABLE spaces (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    owner_id   TEXT UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL
) STRICT;

CREATE TABLE space_members (
    space_id   TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role       TEXT NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
    created_at TEXT NOT NULL,
    PRIMARY KEY (space_id, user_id)
) STRICT;
CREATE INDEX space_members_user ON space_members (user_id);

INSERT INTO spaces SELECT id, '', id, created_at FROM users;
INSERT INTO space_members SELECT id, id, 'owner', created_at FROM users;

-- However a user is made, they have a space of their own.
-- +goose StatementBegin
CREATE TRIGGER users_space AFTER INSERT ON users BEGIN
    INSERT INTO spaces (id, name, owner_id, created_at) VALUES (new.id, '', new.id, new.created_at);
    INSERT INTO space_members (space_id, user_id, role, created_at) VALUES (new.id, new.id, 'owner', new.created_at);
END;
-- +goose StatementEnd

-- However a member goes, their account too: the last one takes the shared space along, and the last owner leaves it to
-- the first editor, else the first viewer.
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

-- Documents and rules belong to a space instead of a user. SQLite changes no foreign key in place, and dropping a table
-- deletes what refers to its rows: the tags and shares are set aside first. The search index stays: it goes by seq.
CREATE TABLE tags_aside AS SELECT * FROM document_tags;
CREATE TABLE shares_aside AS SELECT * FROM document_shares;
DROP TRIGGER friendships_ended;
DROP TABLE document_tags;
DROP TABLE document_shares;

CREATE TABLE documents_new (
    seq        INTEGER PRIMARY KEY AUTOINCREMENT,
    id         TEXT NOT NULL UNIQUE,
    space_id   TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    type       TEXT NOT NULL,
    size       INTEGER NOT NULL,
    pages      INTEGER NOT NULL DEFAULT 0,
    -- The day on it, YYYY-MM-DD, '' for none.
    date       TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL CHECK (status IN ('waiting', 'read', 'failed')),
    text       TEXT NOT NULL DEFAULT '',
    -- The file's SHA-256: a space keeps a file once.
    hash       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    thumb      INTEGER NOT NULL DEFAULT 0,
    deleted_at TEXT,
    sorted     INTEGER NOT NULL DEFAULT 0,
    UNIQUE (space_id, hash)
) STRICT;
INSERT INTO documents_new (seq, id, space_id, title, type, size, pages, date, status, text, hash, created_at, thumb, deleted_at, sorted)
    SELECT seq, id, owner_id, title, type, size, pages, date, status, text, hash, created_at, thumb, deleted_at, sorted FROM documents;
DROP TABLE documents;
ALTER TABLE documents_new RENAME TO documents;
CREATE INDEX documents_waiting ON documents (seq) WHERE status = 'waiting';
CREATE INDEX documents_deleted_at ON documents (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose StatementBegin
CREATE TRIGGER documents_added AFTER INSERT ON documents BEGIN
    INSERT INTO documents_fts (rowid, title, text) VALUES (new.seq, new.title, new.text);
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER documents_changed AFTER UPDATE OF title, text ON documents BEGIN
    INSERT INTO documents_fts (documents_fts, rowid, title, text) VALUES ('delete', old.seq, old.title, old.text);
    INSERT INTO documents_fts (rowid, title, text) VALUES (new.seq, new.title, new.text);
END;
-- +goose StatementEnd
-- Whatever deletes a document, its space or an account too, its file goes.
-- +goose StatementBegin
CREATE TRIGGER documents_deleted AFTER DELETE ON documents BEGIN
    INSERT INTO documents_fts (documents_fts, rowid, title, text) VALUES ('delete', old.seq, old.title, old.text);
    INSERT OR REPLACE INTO loose_files (id, due_at) VALUES (old.id, '');
END;
-- +goose StatementEnd

CREATE TABLE document_tags (
    document_id TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    PRIMARY KEY (document_id, name)
) STRICT;
INSERT INTO document_tags (document_id, name) SELECT document_id, name FROM tags_aside;
DROP TABLE tags_aside;

-- A document of a person's own space, which they show a friend. It holds while they are friends (areFriends).
CREATE TABLE document_shares (
    document_id TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('viewer', 'editor')),
    created_at  TEXT NOT NULL,
    PRIMARY KEY (document_id, user_id)
) STRICT;
CREATE INDEX document_shares_user ON document_shares (user_id);
INSERT INTO document_shares (document_id, user_id, role, created_at) SELECT document_id, user_id, role, created_at FROM shares_aside;
DROP TABLE shares_aside;

-- However a friendship ends, what the two shared does: friends again, they start from nothing.
-- +goose StatementBegin
CREATE TRIGGER friendships_ended AFTER DELETE ON friendships BEGIN
    DELETE FROM document_shares
    WHERE (user_id = old.user_a AND document_id IN (SELECT id FROM documents WHERE space_id = old.user_b))
       OR (user_id = old.user_b AND document_id IN (SELECT id FROM documents WHERE space_id = old.user_a));
END;
-- +goose StatementEnd

CREATE TABLE rules_new (
    id       TEXT PRIMARY KEY,
    space_id TEXT NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    text     TEXT NOT NULL,
    tag      TEXT NOT NULL,
    UNIQUE (space_id, text, tag)
) STRICT;
INSERT INTO rules_new (id, space_id, text, tag) SELECT id, owner_id, text, tag FROM tag_rules;
DROP TABLE tag_rules;
ALTER TABLE rules_new RENAME TO tag_rules;

-- +goose Down
-- Shared spaces have no place in the schema before: go back with the snapshot taken before this migration.
SELECT * FROM shared_spaces_cannot_be_undone;
