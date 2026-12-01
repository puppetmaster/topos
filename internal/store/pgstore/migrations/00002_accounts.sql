-- +goose Up
-- Comptes, sessions, rôles et invitations (docs/hebergement.md § 5). Les espaces sont
-- créés par un administrateur du service ; un compte naît d'une invitation.
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email             citext UNIQUE NOT NULL,
  name              text NOT NULL,
  password_hash     text,                 -- argon2id (PHC) ; NULL : pas encore choisi
  service_admin     boolean NOT NULL DEFAULT false,
  disabled_at       timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now()
);

-- sessions : le cookie porte un jeton aléatoire, la base son empreinte (sha256)
CREATE TABLE sessions (
  token_hash  bytea PRIMARY KEY,
  user_id     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  created_at  timestamptz NOT NULL DEFAULT now(),
  expires_at  timestamptz NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);

-- rôles : sur l'espace entier (scope_kind workspace, scope_slug ''), ou sur un topo / un site
CREATE TABLE memberships (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  user_id      uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  role         text NOT NULL CHECK (role IN ('owner', 'admin', 'editor', 'viewer')),
  scope_kind   text NOT NULL DEFAULT 'workspace' CHECK (scope_kind IN ('workspace', 'topo', 'site')),
  scope_slug   text NOT NULL DEFAULT '',
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, user_id, scope_kind, scope_slug),
  CHECK ((scope_kind = 'workspace') = (scope_slug = ''))
);

-- invitations et réinitialisations : lien à usage unique (empreinte du jeton en base)
CREATE TABLE invitations (
  token_hash   bytea PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  email        citext NOT NULL,
  role         text NOT NULL CHECK (role IN ('owner', 'admin', 'editor', 'viewer')),
  scope_kind   text NOT NULL DEFAULT 'workspace',
  scope_slug   text NOT NULL DEFAULT '',
  invited_by   uuid REFERENCES users ON DELETE SET NULL,
  expires_at   timestamptz NOT NULL,
  used_at      timestamptz
);
CREATE TABLE password_resets (
  token_hash bytea PRIMARY KEY,
  user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  used_at    timestamptz
);

CREATE TABLE audit_log (
  id           bigserial PRIMARY KEY,
  workspace_id uuid REFERENCES workspaces ON DELETE CASCADE,
  user_id      uuid REFERENCES users ON DELETE SET NULL,
  action       text NOT NULL,
  target       text NOT NULL DEFAULT '',
  at           timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE audit_log;
DROP TABLE password_resets;
DROP TABLE invitations;
DROP TABLE memberships;
DROP TABLE sessions;
DROP TABLE users;
