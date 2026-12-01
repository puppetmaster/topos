-- +goose Up
-- « <espace>--pages » est l'hôte de l'aperçu d'un espace : « -- » est réservé, et
-- quelques noms aussi (hôtes du service).
ALTER TABLE workspaces ADD CONSTRAINT workspaces_slug_reserved
  CHECK (position('--' in slug) = 0 AND slug NOT LIKE '%-' AND slug NOT IN ('www', 'api', 'admin', 'static', 'mail'));

-- +goose Down
ALTER TABLE workspaces DROP CONSTRAINT workspaces_slug_reserved;
