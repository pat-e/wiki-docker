-- Completed imports; the SHA-256 of the archive warns before the same content is imported again
CREATE TABLE IF NOT EXISTS import_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_type TEXT NOT NULL,
    filename TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    file_size_bytes BIGINT NOT NULL DEFAULT 0,
    target_space_id UUID REFERENCES spaces(id) ON DELETE SET NULL,
    target_space_name TEXT NOT NULL DEFAULT '',
    pages_imported INT NOT NULL DEFAULT 0,
    attachments_imported INT NOT NULL DEFAULT 0,
    imported_by UUID REFERENCES users(id) ON DELETE SET NULL,
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_import_history_sha256 ON import_history(sha256, imported_at DESC);
