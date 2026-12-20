-- Add Google OAuth2 support fields to users table

ALTER TABLE users ADD COLUMN google_id VARCHAR(255) UNIQUE;
ALTER TABLE users ADD COLUMN auth_provider VARCHAR(20) NOT NULL DEFAULT 'LOCAL';
ALTER TABLE users ALTER COLUMN password DROP NOT NULL;

CREATE INDEX idx_users_google_id ON users(google_id);
