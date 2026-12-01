-- +goose Up
-- Espaces et documents du service hébergé (docs/hebergement.md § 4).
CREATE TABLE workspaces (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug        text UNIQUE NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
  name        text NOT NULL,
  quota_bytes bigint NOT NULL DEFAULT 2147483648,
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- un document : texte en base, binaire (photo…) dans le stockage objet (blob_key)
CREATE TABLE documents (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  path         text NOT NULL,
  version      bigint NOT NULL,          -- date en nanosecondes, strictement croissante par document
  data         bytea,                    -- NULL : binaire, voir blob_key
  blob_key     text,
  size         bigint NOT NULL,
  meta         jsonb NOT NULL DEFAULT '{}',
  updated_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, path),
  CHECK ((data IS NULL) <> (blob_key IS NULL))
);
CREATE INDEX documents_path ON documents (workspace_id, path text_pattern_ops);

-- dossiers créés explicitement (les autres sont implicites : préfixes des documents)
CREATE TABLE dirs (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  path         text NOT NULL,
  PRIMARY KEY (workspace_id, path)
);

-- historique : chaque version écrite ; data et blob_key NULL : suppression
CREATE TABLE revisions (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  path         text NOT NULL,
  version      bigint NOT NULL,
  data         bytea,
  blob_key     text,
  at           timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, path, version)
);

-- +goose Down
DROP TABLE revisions;
DROP TABLE dirs;
DROP TABLE documents;
DROP TABLE workspaces;
