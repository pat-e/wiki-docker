-- Recycle bin: deleted pages keep their row (and attachments) until they are restored or purged
ALTER TABLE pages ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;
ALTER TABLE pages ADD COLUMN IF NOT EXISTS deleted_by UUID REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_pages_deleted_at ON pages(deleted_at) WHERE deleted_at IS NOT NULL;

-- A page in the recycle bin must not reserve its slug
ALTER TABLE pages DROP CONSTRAINT IF EXISTS pages_space_id_slug_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_pages_space_slug_active ON pages (space_id, slug) WHERE deleted_at IS NULL;

-- 0 keeps deleted pages forever
INSERT INTO app_settings (key, value) VALUES ('trash_retention_days', '0')
ON CONFLICT (key) DO NOTHING;
