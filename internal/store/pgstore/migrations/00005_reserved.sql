-- +goose Up
-- Noms réservés : pages du service (recherche, santé, métriques, administration).
ALTER TABLE workspaces DROP CONSTRAINT workspaces_slug_reserved;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_slug_reserved
  CHECK (position('--' in slug) = 0 AND slug NOT LIKE '%-' AND slug NOT IN
    ('www', 'api', 'admin', 'static', 'mail', 'connexion', 'deconnexion', 'invitation', 'compte',
     'mot-de-passe-oublie', 'tls', 'aide', 'sites', 'recherche', 'sante', 'metrics'));

-- +goose Down
ALTER TABLE workspaces DROP CONSTRAINT workspaces_slug_reserved;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_slug_reserved
  CHECK (position('--' in slug) = 0 AND slug NOT LIKE '%-' AND slug NOT IN
    ('www', 'api', 'admin', 'static', 'mail', 'connexion', 'deconnexion', 'invitation', 'compte',
     'mot-de-passe-oublie', 'tls', 'aide', 'sites'));
