-- Personal "Saved for later" bookmarks
CREATE TABLE IF NOT EXISTS page_bookmarks (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, page_id)
);
CREATE INDEX IF NOT EXISTS idx_page_bookmarks_user_created ON page_bookmarks(user_id, created_at DESC);

-- "Recently worked on" looks up a user's own revisions
CREATE INDEX IF NOT EXISTS idx_page_revisions_author_created ON page_revisions(created_by, created_at DESC);
