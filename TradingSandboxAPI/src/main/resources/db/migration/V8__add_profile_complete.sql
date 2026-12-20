-- Track whether a user has completed their profile setup (e.g. chosen a username after Google signup)
ALTER TABLE users ADD COLUMN profile_complete BOOLEAN NOT NULL DEFAULT TRUE;
