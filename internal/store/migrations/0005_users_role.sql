-- M6.1: platform RBAC role on OIDC-linked accounts.
ALTER TABLE users ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'player';
CREATE INDEX IF NOT EXISTS users_role_idx ON users (role);
