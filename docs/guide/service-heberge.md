# Le service hébergé (croquis-host)

Un club, un comité ou une fédération peut faire tourner croquis en ligne : ses membres éditent leurs topos dans le
navigateur, à plusieurs, sans rien installer, et les topos sont publiés par le service. C'est `croquis-host`.

Le fonctionnement sur votre machine (application, `croquis serve`) n'en dépend pas : il reste sans compte, sans base de
données et sans réseau. Un espace hébergé s'exporte en un dossier que `croquis serve` ouvre tel quel, et inversement.

La conception détaillée (stockage, schéma, sécurité) est dans [docs/hebergement.md](../hebergement.md).

## Pour les membres

### Se connecter

On rejoint le service **sur invitation** : vous recevez un lien (par e-mail, ou transmis par l'administrateur) qui
vous fait choisir votre mot de passe et vous donne accès à un espace. La page de votre compte, à l'adresse du service
(par exemple `https://topos.example.org`), liste vos **espaces**.

### Les espaces et les rôles

Un **espace** est une bibliothèque en ligne : ses topos et ses sites, avec sa propre adresse
(`https://club.topos.example.org`). Chaque membre y a un rôle :

| Rôle | Peut… |
|---|---|
| **lecteur** (`viewer`) | tout consulter : topos, aperçu PDF, historique |
| **éditeur** (`editor`) | modifier les secteurs, photos, tracés et pages des sites |
| **administrateur** (`admin`) | créer, renommer, supprimer topos et sites ; régler l'apparence ; publier ; gérer les membres |
| **propriétaire** (`owner`) | tout, y compris les administrateurs et la suppression de l'espace |

Un rôle peut ne valoir que pour **un topo ou un site** : un équipeur peut être éditeur du seul site qu'il équipe. En ligne de commande, le rôle s'écrit `viewer`, `editor`, `admin` ou `owner`, et `--topo t` ou `--site s` le restreint.

### Travailler à plusieurs

L'éditeur est le même que sur votre machine (voir le [guide de l'éditeur](editeur.md)), avec en plus la **présence** :
on voit qui travaille sur quel secteur (« Marie édite aussi ce secteur »), et les modifications des autres
apparaissent toutes seules. Si deux personnes modifient le même secteur au même moment, rien n'est perdu : l'éditeur
propose de recharger ou de garder sa version.

Le menu « Mes topos » liste vos espaces ; « Tous mes espaces » ramène à la page de votre compte.

### Publier

Le bouton **Publier** met le topo en ligne par le service, sans compte GitHub ni Codeberg : le site est servi à
l'adresse des sites du service (par exemple `https://sites.topos.example.org/club/mon-topo/`), ou sur un domaine
propre au club si l'administrateur en a déclaré un.

### Membres

Les administrateurs d'un espace gèrent ses membres depuis la page **Membres** : inviter quelqu'un, changer un rôle,
retirer un accès.

## Pour les administrateurs du service

### Installer

L'exemple complet, avec Docker, est dans [deploy/production/](../../deploy/production/README.md) : `croquis-host`, un
worker de publication, PostgreSQL, un stockage S3 (SeaweedFS) et Caddy devant, pour le HTTPS automatique.

Il faut un nom de domaine avec un joker : `topos.example.org` et `*.topos.example.org` pointent vers le serveur. Chaque
espace est un sous-domaine (`club.topos.example.org`, et `club--pages.topos.example.org` pour son aperçu).

```bash
docker compose up -d
docker compose exec host croquis-host user add moi@example.org "Mon nom" --admin   # affiche le lien du mot de passe
```

### Créer un espace

Depuis la page **Administration** (`https://topos.example.org/admin`), « Créer un espace » : un nom, une adresse
courte (`club`) et l'adresse e-mail du propriétaire, qui reçoit une invitation.

L'espace peut partir de zéro, ou d'un topo existant :

- **depuis un dépôt** GitHub ou Codeberg : donnez l'adresse `https://…` du dépôt des données, et son jeton s'il est
  privé (il ne sert qu'à la copie, il n'est jamais gardé) ;
- **depuis un dossier** du serveur : `croquis-host import club /chemin/du/topo`.

### Le quotidien

| Besoin | Comment |
|---|---|
| inviter quelqu'un | page Membres de l'espace, ou `croquis-host invite <espace> <adresse> <rôle> [--topo t \| --site s]` (rôle : `viewer`, `editor`, `admin`, `owner`) |
| redonner un mot de passe | `croquis-host user reset <adresse>` (nouveau lien) |
| changer le quota d'un espace | page Administration |
| désactiver un compte | page Administration |
| domaine propre pour un site | `croquis-host domain add topo.club.fr club mon-topo` (le domaine pointe vers le service) |
| récupérer un espace en dossier | `croquis-host export <espace> <dossier>` |
| sauvegarder | `pg_dump` de la base, le stockage S3, et `croquis-host backup <dossier>` pour une copie lisible de chaque espace |
| mettre à jour | changer `TOPO_VERSION`, puis `docker compose pull && docker compose up -d` |
| surveiller | `/sante`, et les métriques Prometheus sur `/metrics` (avec `TOPO_HOST_METRICS_TOKEN`) |

Sans serveur d'e-mails (`TOPO_HOST_SMTP`), les liens d'invitation et de mot de passe s'affichent à l'écran : transmettez-
les vous-même, à la bonne personne.

### Configuration

Par variables d'environnement ; `croquis-host` sans argument les liste toutes. Les principales :

| Variable | Rôle |
|---|---|
| `TOPO_HOST_DB` | base PostgreSQL (obligatoire) |
| `TOPO_HOST_URL` | adresse publique du service ; les espaces en sont des sous-domaines |
| `TOPO_HOST_SITES_URL` | adresse des sites publiés, sur une origine à part (recommandé en production) |
| `TOPO_HOST_S3`, `…_BUCKET`, `…_KEY`, `…_SECRET` | stockage des photos (absent : photos en base) |
| `TOPO_HOST_SMTP` | envoi des e-mails |
| `TOPO_HOST_METRICS_TOKEN` | accès aux métriques |

### Sécurité

- L'aperçu web et les sites publiés sont servis sur d'autres origines que l'éditeur : le JavaScript d'un topo ne peut
  pas agir au nom d'un membre.
- Les sites publiés sont construits avec le thème intégré seulement.
- Ce qui touche le disque du serveur (ouvrir un dossier, copier un dépôt depuis l'éditeur) est fermé ; la création
  d'un espace depuis un dépôt n'accepte qu'une adresse `https` vers un hôte public.
- Le reste est décrit dans [docs/hebergement.md](../hebergement.md) (§ 9) et le guide [Sécurité](securite.md).

## Essayer en local

Avec Docker et [Task](https://taskfile.dev) :

```bash
task host:dev     # http://topos.localhost:8080 ; l'espace d'essai : http://demo.topos.localhost:8080
```

Trois comptes sont prêts, avec le mot de passe `topo-dev-motdepasse` : `admin@exemple.org` (administrateur),
`editeur@exemple.org` et `lecteur@exemple.org`. Pour travailler à deux, ouvrez le second compte dans une fenêtre
privée. Les autres tâches sont décrites dans [CONTRIBUTING.md](../../CONTRIBUTING.md#service-hébergé-croquis-host).
