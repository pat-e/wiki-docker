-- Make user email optional (informational only); keep uniqueness for non-empty emails
ALTER TABLE users ALTER COLUMN email SET DEFAULT '';
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_email_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_unique_nonempty
    ON users (lower(email))
    WHERE email <> '';
