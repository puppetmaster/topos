# Déployer croquis-host

Exemple de déploiement sur un serveur avec Docker. Caddy (TLS automatique) est devant `croquis-host`, avec un worker de
publication, PostgreSQL et SeaweedFS (stockage S3). La conception et la sécurité sont dans
[docs/hebergement.md](../../docs/hebergement.md).

## Préparer

- **DNS** : `topos.example.org` et `*.topos.example.org` pointent vers le serveur. Les espaces sont des sous-domaines
  (`club.topos.example.org`, aperçu : `club--pages.topos.example.org`). Les certificats sont obtenus à la première
  visite.
- **Configuration** : copiez `.env.example` en `.env` et remplissez-le. Mettez au moins `TOPO_DOMAIN` et un
  `POSTGRES_PASSWORD` long et aléatoire.

## Lancer

```bash
docker compose up -d
docker compose exec host croquis-host user add moi@example.org "Mon nom" --admin   # affiche le lien du mot de passe
```

Ouvrez le lien, choisissez le mot de passe, puis créez les espaces depuis `https://topos.example.org/admin`. Pour
importer un topo existant (dossier monté dans le conteneur) :

```bash
docker compose run --rm -v /chemin/du/topo:/topo:ro host import club /topo
```

## Exploiter

- **Mise à jour** : changez `TOPO_VERSION`, puis `docker compose pull && docker compose up -d`. Le service `migrate`
  met le schéma à jour avant le reste.
- **Santé** : `https://topos.example.org/sante`. Métriques Prometheus : `/metrics`, avec l'en-tête
  `Authorization: Bearer <TOPO_METRICS_TOKEN>`.
- **Sauvegarde** :
  - base : `docker compose exec db pg_dump -U topo topo > topo.sql` ;
  - fichiers du stockage S3 : volume `s3` ;
  - copie lisible de chaque espace : `docker compose run --rm -v "$PWD/sauvegarde:/out" host backup /out`.
- **Plus de publications en parallèle** : `docker compose up -d --scale worker=2`, ou des workers sur d'autres
  machines reliés à la même base et au même S3.
