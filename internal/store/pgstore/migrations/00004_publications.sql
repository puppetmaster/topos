-- +goose Up
-- Publication des sites (docs/hebergement.md § 8) : l'état de la dernière publication
-- de chaque topo, les fichiers du site en ligne (contenu dans le stockage objet, par
-- empreinte) et les domaines propres. Les noms d'espace ne peuvent pas être des
-- chemins des pages de comptes (les sites sont servis sur domaine/<espace>/<topo>/).
ALTER TABLE workspaces DROP CONSTRAINT workspaces_slug_reserved;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_slug_reserved
  CHECK (position('--' in slug) = 0 AND slug NOT LIKE '%-' AND slug NOT IN
    ('www', 'api', 'admin', 'static', 'mail', 'connexion', 'deconnexion', 'invitation', 'compte',
     'mot-de-passe-oublie', 'tls', 'aide', 'sites'));

CREATE TABLE publications (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  topo         text NOT NULL,
  state        text NOT NULL CHECK (state IN ('queued', 'running', 'done', 'error')),
  step         text NOT NULL DEFAULT '',
  pdf          boolean NOT NULL DEFAULT true,
  requested_by uuid REFERENCES users ON DELETE SET NULL,
  started_at   timestamptz NOT NULL DEFAULT now(),
  finished_at  timestamptz,
  error        text NOT NULL DEFAULT '',
  files        int NOT NULL DEFAULT 0,
  bytes        bigint NOT NULL DEFAULT 0,
  published_at timestamptz,               -- dernière publication réussie (le site en ligne)
  PRIMARY KEY (workspace_id, topo)
);

CREATE TABLE published_files (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  topo         text NOT NULL,
  path         text NOT NULL,             -- « index.html », « secteurs/vigie.html »…
  blob_key     text NOT NULL,
  content_type text NOT NULL,
  size         bigint NOT NULL,
  PRIMARY KEY (workspace_id, topo, path)
);

-- domaine propre d'un topo (« topo.club-alpin.fr ») : servi à la racine
CREATE TABLE domains (
  domain       text PRIMARY KEY CHECK (domain ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$'),
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  topo         text NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);

-- binaires sans stockage objet (S3 absent) : en base
CREATE TABLE blob_data (
  key  text PRIMARY KEY,
  data bytea NOT NULL
);

-- +goose Down
DROP TABLE blob_data;
DROP TABLE domains;
DROP TABLE published_files;
DROP TABLE publications;
ALTER TABLE workspaces DROP CONSTRAINT workspaces_slug_reserved;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_slug_reserved
  CHECK (position('--' in slug) = 0 AND slug NOT LIKE '%-' AND slug NOT IN ('www', 'api', 'admin', 'static', 'mail'));
