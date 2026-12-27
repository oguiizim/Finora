ALTER TABLE users ADD COLUMN refresh_expires_at INTEGER;
UPDATE users SET refresh_token=NULL, refresh_expires_at=NULL;
