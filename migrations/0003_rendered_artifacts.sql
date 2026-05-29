CREATE TABLE rendered_artifacts (
    id TEXT PRIMARY KEY,
    letter_id TEXT NOT NULL REFERENCES letters(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    format TEXT NOT NULL,
    content_hash TEXT NOT NULL,
    page_count INTEGER NOT NULL CHECK (page_count > 0),
    byte_count INTEGER NOT NULL CHECK (byte_count >= 0),
    content BYTEA NOT NULL,
    preview_lines JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (letter_id, content_hash)
);

CREATE INDEX rendered_artifacts_letter_id_created_at_idx ON rendered_artifacts(letter_id, created_at DESC);
CREATE INDEX rendered_artifacts_user_id_created_at_idx ON rendered_artifacts(user_id, created_at DESC);
CREATE INDEX rendered_artifacts_content_hash_idx ON rendered_artifacts(content_hash);
