-- +goose Up
-- The accounts become the shared accounts module's (kipitid's accounts): groups, identities, second factors, the
-- audit log. Accounts, passwords, passkeys, invites, reset links, kipitid links and admins carry over; sessions don't
-- (their shape changed): everyone signs in again.

-- Admins are the 'admin' group.
CREATE TABLE user_groups (
    user_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name    TEXT NOT NULL,
    PRIMARY KEY (user_id, name)
) STRICT;
INSERT INTO user_groups (user_id, name) SELECT id, 'admin' FROM users WHERE is_admin = 1;
ALTER TABLE users DROP COLUMN is_admin;

-- A person at the sign-in provider (kipitid), (issuer, subject), linked to an account; the people of kipitid not on
-- kipitfit yet have one too. An account had at most one: it keeps it, under the account's id.
CREATE TABLE identities (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    issuer       TEXT NOT NULL,
    subject      TEXT NOT NULL,
    -- What the provider last said, for the person to tell their identities apart; never trusted.
    email        TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    UNIQUE (issuer, subject)
) STRICT;
CREATE INDEX identities_user_id ON identities (user_id);
INSERT INTO identities (id, user_id, issuer, subject, email, created_at)
    SELECT id, id, issuer, subject, coalesce(email, ''), created_at FROM users WHERE subject IS NOT NULL;
DROP INDEX users_subject;
ALTER TABLE users DROP COLUMN subject;
ALTER TABLE users DROP COLUMN issuer;

-- A linked account owing kipitid its friendships (the module's Account.LinkOwed), and kipitid's ban as its sync keeps
-- it, apart from a ban here (banned_at).
ALTER TABLE users RENAME COLUMN kipitid_owed TO link_owed;
ALTER TABLE users RENAME COLUMN banned TO kipitid_banned;
-- When the email was shown to reach its owner: none of the accounts from before.
ALTER TABLE users ADD COLUMN email_verified_at TEXT;
ALTER TABLE users ADD COLUMN banned_at TEXT;
ALTER TABLE users ADD COLUMN ban_reason TEXT NOT NULL DEFAULT '';
-- The authenticator app's key, sealed, '' while TOTP is off, and the last time step a code was accepted for.
ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN totp_step INTEGER NOT NULL DEFAULT 0;
-- Usernames are off in kipitfit: the module's storage keeps them all the same. usernames keeps each name an account
-- ever held, with that account, so a name never passes to someone else.
ALTER TABLE users ADD COLUMN username TEXT;
CREATE UNIQUE INDEX users_username ON users (username) WHERE username IS NOT NULL;
CREATE TABLE usernames (
    name       TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    claimed_at TEXT NOT NULL
) STRICT;

-- Only a SHA-256 of the session token is stored; id names it and grants nothing. amr is how it signed in
-- (space-separated), mfa_at when a second factor last passed, confirmed_at when an account with no password last
-- proved it's them at the provider; id_token, sid and admin are the provider's sign-in.
DROP TABLE sessions;
CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    token_hash   TEXT NOT NULL UNIQUE,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_agent   TEXT NOT NULL DEFAULT '',
    ip           TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    last_used_at TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    amr          TEXT NOT NULL DEFAULT '',
    mfa_at       TEXT,
    confirmed_at TEXT,
    id_token     TEXT NOT NULL DEFAULT '',
    sid          TEXT NOT NULL DEFAULT '',
    admin        INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1))
) STRICT;
CREATE INDEX sessions_user_id ON sessions (user_id);

-- A passkey the device may back up or sync counts as a software key: the library's record says so.
ALTER TABLE passkeys ADD COLUMN synced INTEGER NOT NULL DEFAULT 0;
UPDATE passkeys SET synced = coalesce(json_extract(credential, '$.flags.backupEligible'), 0);

-- Single-use codes for when the second factors are lost; only a SHA-256 of each is stored.
CREATE TABLE recovery_codes (
    user_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL,
    PRIMARY KEY (user_id, code_hash)
) STRICT;

-- Whether the invite went out by email (accepting it then verifies the email), and when its page first showed it.
ALTER TABLE invites ADD COLUMN emailed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE invites ADD COLUMN opened_at TEXT;
-- A recovery link removes the account's second factors.
ALTER TABLE password_resets ADD COLUMN recovery INTEGER NOT NULL DEFAULT 0;

-- A sign-up waiting for its email to be verified; only a SHA-256 of the link's token is stored.
CREATE TABLE signups (
    token_hash    TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    username      TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    expires_at    TEXT NOT NULL
) STRICT;

-- Security events. Emails are copied in, with no foreign key: the log outlives the accounts. net is the IP, or an
-- IPv6 address's /64: the sign-in lock counts by email and net.
CREATE TABLE audit_events (
    id         TEXT PRIMARY KEY,
    at         TEXT NOT NULL,
    kind       TEXT NOT NULL,
    email      TEXT NOT NULL DEFAULT '',
    actor      TEXT NOT NULL DEFAULT '',
    ip         TEXT NOT NULL DEFAULT '',
    net        TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX audit_events_email ON audit_events (email, at);
CREATE INDEX audit_events_email_kind_at ON audit_events (email, kind, at);
CREATE INDEX audit_events_kind ON audit_events (kind, id);
CREATE INDEX audit_events_net ON audit_events (net, id);
CREATE INDEX audit_events_email_nocase ON audit_events (email COLLATE NOCASE, id);
CREATE INDEX audit_events_actor_nocase ON audit_events (actor COLLATE NOCASE, id);

-- +goose Down
-- Sessions, second factors, bans here, usernames, the audit log and sign-ups waiting for their email go.
DROP TABLE audit_events;
DROP TABLE signups;
ALTER TABLE password_resets DROP COLUMN recovery;
ALTER TABLE invites DROP COLUMN opened_at;
ALTER TABLE invites DROP COLUMN emailed;
DROP TABLE recovery_codes;
ALTER TABLE passkeys DROP COLUMN synced;
DROP TABLE sessions;
CREATE TABLE sessions (
    token_hash   TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    user_agent   TEXT NOT NULL DEFAULT '',
    last_seen_at TEXT,
    id_token     TEXT NOT NULL DEFAULT '',
    auth_at      TEXT,
    admin        INTEGER NOT NULL DEFAULT 0,
    sid          TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX sessions_user_id ON sessions (user_id);
DROP TABLE usernames;
DROP INDEX users_username;
ALTER TABLE users DROP COLUMN username;
ALTER TABLE users DROP COLUMN totp_step;
ALTER TABLE users DROP COLUMN totp_secret;
ALTER TABLE users DROP COLUMN ban_reason;
ALTER TABLE users DROP COLUMN banned_at;
ALTER TABLE users DROP COLUMN email_verified_at;
ALTER TABLE users RENAME COLUMN kipitid_banned TO banned;
ALTER TABLE users RENAME COLUMN link_owed TO kipitid_owed;
ALTER TABLE users ADD COLUMN subject TEXT;
ALTER TABLE users ADD COLUMN issuer TEXT;
UPDATE users SET subject = (SELECT i.subject FROM identities AS i WHERE i.user_id = users.id ORDER BY i.id LIMIT 1),
    issuer = (SELECT i.issuer FROM identities AS i WHERE i.user_id = users.id ORDER BY i.id LIMIT 1);
CREATE UNIQUE INDEX users_subject ON users (issuer, subject);
DROP TABLE identities;
ALTER TABLE users ADD COLUMN is_admin INTEGER NOT NULL DEFAULT 0;
UPDATE users SET is_admin = 1 WHERE id IN (SELECT user_id FROM user_groups WHERE name = 'admin');
DROP TABLE user_groups;
