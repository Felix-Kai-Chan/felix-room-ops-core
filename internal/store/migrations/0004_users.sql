-- M5.4: OIDC-linked user accounts. Sessions are still stateless HMAC tokens;
-- this table is the durable identity map for real accounts.

CREATE TABLE IF NOT EXISTS users (
    user_id       text PRIMARY KEY,
    provider      text NOT NULL,
    subject       text NOT NULL,
    email         text NOT NULL DEFAULT '',
    name          text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_login_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject)
);

CREATE INDEX IF NOT EXISTS users_email_idx ON users (email);
