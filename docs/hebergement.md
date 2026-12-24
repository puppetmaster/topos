# Conception : croquis en service hébergé

> Statut : **réalisé** (`cmd/croquis-host`, `internal/hosting`, `internal/store`). Ce document garde la conception et
> ses choix ; le mode d'emploi, pour les membres et les administrateurs, est le guide
> [Le service hébergé](guide/service-heberge.md). Les questions encore ouvertes sont au § 13.

Objectif : proposer croquis comme service en ligne (édition à plusieurs, comptes, rôles, hébergement des topos publiés)
**sans rien retirer au fonctionnement autonome** : `croquis` (ligne de commande, `croquis serve`, application de bureau)
continue de travailler sur un dossier de fichiers, sans base de données, sans compte, sans réseau.

Contraintes :

- **Logiciels libres** uniquement, code en **Go**.
- **Autonomie totale** : le binaire `croquis` n'embarque aucune dépendance du mode hébergé. CI : `go list -deps ./cmd/croquis`
  ne doit contenir ni `pgx`, ni `minio`, ni `river`.
- **Un seul format** : le YAML d'aujourd'hui reste la forme canonique d'un topo, en ligne comme sur disque. Exporter un
  espace hébergé donne un dossier que `croquis serve` ouvre tel quel, et inversement.
- Licence du projet : AGPL-3.0. Un service en ligne doit offrir son code source à ses utilisateurs (lien « Code
  source » dans l'interface ; il vise aujourd'hui le dépôt du projet (`SourceURL`, `internal/editor/server.go`), sans
  numéro de version : le lien vers la version exacte déployée reste à faire).

## 1. Choix du modèle de stockage

Deux options ont été comparées.

| | **A. Documents YAML en base** (retenu) | B. Schéma relationnel |
|---|---|---|
| Principe | une ligne par fichier du dossier (`topo.yaml`, `sites/x/sectors/y.yaml`…), avec un numéro de version | tables topos, sites, secteurs, voies, photos, tracés ; YAML en import/export |
| Écriture d'un secteur | réécrit le document (quelques Ko, 100 Ko pour un très gros secteur) en une requête | met à jour seulement les lignes touchées |
| Lecture d'un topo | lit et analyse N documents YAML ; cache mémoire par version | jointures, objets déjà structurés |
| Recherches transverses (toutes les voies en 6a d'une région…) | via une **projection JSONB** indexée, recalculée à chaque écriture | natives (SQL) |
| Concurrence | version par document, comparée en transaction | version par ligne ; les modifications de deux voies d'un même secteur ne se gênent plus |
| Code de l'éditeur | **inchangé** : les écritures « nœud par nœud » de `model/save.go` (commentaires conservés) s'appliquent au document | deuxième chemin d'écriture complet à écrire et maintenir |
| Autonomie, export | identiques par construction | conversion à maintenir dans les deux sens |

**Performance.** Sur le chemin critique (enregistrer, ouvrir un secteur), B est plus fin en théorie. En pratique, les
deux sont bien en dessous de la milliseconde côté base pour des documents de cette taille : un secteur de la démo fait
1,4 Ko, un gros secteur réel quelques dizaines de Ko. Analyser le YAML coûte moins d'une milliseconde, et un cache par
version l'évite à la relecture.

Les vrais coûts du service sont ailleurs :
- Typst (de 0,2 s pour une mesure à quelques secondes pour un PDF) ;
- le traitement des photos ;
- l'envoi des images.

B ne gagne nettement que sur les **requêtes transverses** (recherche, statistiques, carte de toutes les voies). La
projection JSONB de A les couvre :
- colonnes `meta jsonb` par document : titre, type, nombre de voies, cotations, coordonnées ;
- index GIN sur ces colonnes, et `tsvector` pour la recherche plein texte.

Le grain de concurrence est le secteur (comme aujourd'hui), et c'est acceptable : l'éditeur fusionne déjà une
modification concurrente (dialogue « Garder ma version », diff par voie). La présence en direct (§ 6) rend ces
conflits rares.

**Décision proposée : A**, avec la projection JSONB. On pourra passer à B plus tard pour une partie précise si une
mesure le justifie. A ne ferme pas cette porte.

## 2. Vue d'ensemble

```
                 ┌───────────── topo (autonome, inchangé) ─────────────┐
                 │ CLI, croquis serve, bureau → store/fsstore → dossier    │
                 └──────────────────────────────────────────────────────┘

 navigateur ──HTTPS──▶ Caddy ──▶ croquis-host (N instances)
                                  │  editor (même code) + auth + authz
                                  │  store/pgstore ─────▶ PostgreSQL (documents, révisions, comptes, rôles, tâches)
                                  │  (binaires) ────────▶ SeaweedFS (photos, PDF, sites publiés)
                                  └─ jobs (River) ──────▶ workers Typst/images (même binaire, autre rôle)
 visiteurs ─────────▶ Caddy ──▶ sites publiés (statiques, depuis S3), domaines des clubs
```

Nouveaux paquets (aucun n'est importé par `cmd/croquis`) :

| Paquet | Rôle |
|---|---|
| `internal/store` | interface `Store` (documents versionnés), erreurs, tests de conformité communs |
| `internal/store/fsstore` | implémentation fichiers : le comportement actuel (`writeBytes`, `.bak`, date de modification) |
| `internal/store/memstore` | implémentation en mémoire : référence des tests (versions en nanosecondes, comme la base) |
| `internal/store/mirror` | `Store` hébergé : écrit le `Store` distant puis la copie locale (date = version) |
| `internal/store/pgstore` | implémentation PostgreSQL (pgx) |
| `internal/store/pgstore` + S3 | binaires (photos) rangés en S3 par l'implémentation hébergée, même interface |
| `internal/auth` | comptes, sessions, mots de passe, OIDC |
| `internal/authz` | rôles, décision « tel utilisateur peut-il faire telle action sur telle ressource » |
| `internal/jobs` | rendus PDF et site en tâches de fond (River) |
| `cmd/croquis-host` | binaire du service : `serve`, `worker`, `migrate-db`, `import`, `export`, `user` |

`internal/model`, `internal/render`, `internal/editor` sont **partagés** : ils lisent toujours un dossier (le miroir en
hébergé), écrivent par le `Store` monté sur ce dossier et reçoivent un `Authorizer`.

## 3. Interface de stockage

Toute la donnée d'un topo s'exprime déjà en chemins relatifs à la racine d'une bibliothèque :
- `library.yaml` ;
- `sites/<s>/site.yaml`, `sites/<s>/sectors/*.yaml`, `sites/<s>/pages/*.md`, `sites/<s>/images/…` ;
- `topos/<t>/topo.yaml`…

Un topo autonome est présenté comme une bibliothèque virtuelle (`Workspace.Standalone`), donc **un espace hébergé est
une bibliothèque**.

```go
package store

// Version : jeton opaque de la version d'un document. Fichiers : date de modification en
// nanosecondes (comme le champ mtime d'aujourd'hui) ; PostgreSQL : numéro de version.
// L'éditeur le transporte déjà en chaîne (json:"mtime,string") : rien ne change côté client.
type Version string

type Entry struct {
	Path    string // relatif à la racine, séparateur « / », déjà validé (pas de « .. », pas d'absolu)
	Dir     bool
	Size    int64
	Version Version
}

// Store : documents texte (YAML, Markdown) d'un espace.
type Store interface {
	// Read : contenu et version ; ErrNotFound si absent.
	Read(ctx context.Context, path string) ([]byte, Version, error)
	// Write : remplace le document si sa version est encore base (ErrConflict sinon).
	// base == "" : création seulement (ErrExists si présent). Contenu identique : rien n'est
	// écrit, la version reste celle lue (règle actuelle de writeBytes).
	Write(ctx context.Context, path string, data []byte, base Version) (Version, error)
	Delete(ctx context.Context, path string, base Version) error
	// Rename : déplace un document ou un dossier (corbeille, renommage) ; ErrExists si la cible existe.
	Rename(ctx context.Context, from, to string) error
	// RemoveAll : supprime un dossier et son contenu (annulation d'une création).
	RemoveAll(ctx context.Context, dir string) error
	// Mkdir : crée un dossier et ses parents (sans effet en base, où les dossiers sont implicites).
	Mkdir(ctx context.Context, dir string) error
	// List : entrées directes d'un dossier logique, triées.
	List(ctx context.Context, dir string) ([]Entry, error)
	// Tx : plusieurs écritures tout ou rien (renommer un site touche plusieurs topos).
	// Fichiers : verrou de l'espace + journal d'annulation au mieux (comme aujourd'hui) ;
	// PostgreSQL : vraie transaction.
	Tx(ctx context.Context, fn func(Store) error) error
}
```

Comment le code existant s'y branche — **miroir local** (décision du 2026-12-01) :

- **Lecture : inchangée.** En hébergé, chaque instance garde une copie locale de chaque espace ouvert (le
  « miroir »), dans son cache. `model.Load`, le rendu, Typst, le cache d'images et l'éditeur lisent ces fichiers
  comme aujourd'hui : aucun accès disque en lecture n'est converti, aucun champ de chemin absolu ne change.
- **Écriture : par `Store`.** Toute modification de l'espace (document, photo, création, suppression, renommage)
  passe par le `Store` enregistré pour ce dossier (`model.Mount`). En autonome, aucun n'est enregistré : le code
  actuel (`fsstore`, `safefs`) écrit le disque, à l'identique. En hébergé, le `Store` du miroir (`store/mirror`)
  écrit d'abord la base (contrôle de version, transaction), puis la copie locale.
- **Une seule version.** La version d'un document en base est une date en nanosecondes, strictement croissante par
  document ; le miroir pose cette date comme date de modification du fichier. Version de la base et `mtime` du
  disque sont donc le même jeton : l'éditeur, les conflits et `readDoc`/`writeBytes` ne changent pas.
- **Binaires** (photos, illustrations) : même interface ; l'implémentation hébergée range les binaires en S3 et le
  reste en base. Il n'y a donc pas d'interface `Blobs` séparée.
- **Entre instances** : une écriture faite ailleurs arrive par `NOTIFY` ; l'instance met son miroir à jour (fichier
  et date). Une écriture fondée sur un miroir en retard échoue en conflit en base (409) : rien n'est perdu, l'éditeur
  propose de recharger comme aujourd'hui. Au démarrage ou à l'ouverture d'un espace, le miroir est synchronisé
  (comparaison des versions, seuls les documents changés sont copiés).
- **Spécifique au disque** : la sauvegarde `.bak`, la date strictement croissante, le renommage atomique et le refus
  des liens restent dans `fsstore`/`safefs`, utilisés par le mode autonome et pour écrire le miroir.
- **Ce que l'on gagne** : environ deux fois moins de refactor qu'un modèle lu depuis la base, et le rendu n'a rien à
  matérialiser (le miroir est déjà un dossier). **Ce que l'on paie** : l'espace disque du miroir sur chaque instance,
  et un court délai de propagation entre instances (couvert par le contrôle de version).

## 4. Schéma PostgreSQL (pgstore, auth, authz)

```sql
-- espaces : une bibliothèque par club, comité, personne
CREATE TABLE workspaces (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug        text UNIQUE NOT NULL,           -- adresse : /w/<slug>/…
  name        text NOT NULL,
  quota_bytes bigint NOT NULL DEFAULT 2147483648,
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- documents : un fichier texte du dossier
CREATE TABLE documents (
  workspace_id uuid REFERENCES workspaces ON DELETE CASCADE,
  path         text NOT NULL,                 -- « sites/demo/sectors/01-a.yaml »
  version      bigint NOT NULL,
  data         bytea NOT NULL,
  meta         jsonb NOT NULL DEFAULT '{}',   -- projection : type, titre, voies, cotations, coordonnées
  updated_by   uuid,
  updated_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, path)
);
CREATE INDEX documents_meta ON documents USING gin (meta);

-- historique : chaque version écrite (remplace Git en hébergé)
CREATE TABLE revisions (
  workspace_id uuid, path text, version bigint,
  data   bytea,                               -- NULL : suppression
  author uuid, at timestamptz NOT NULL DEFAULT now(), message text,
  PRIMARY KEY (workspace_id, path, version)
);

-- binaires : la donnée est dans S3, adressée par contenu (déduplication)
CREATE TABLE blobs (
  workspace_id uuid, path text,
  sha256 bytea NOT NULL, size bigint NOT NULL, content_type text NOT NULL,
  width int, height int,
  PRIMARY KEY (workspace_id, path)
);

CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email citext UNIQUE NOT NULL, name text NOT NULL,
  password_hash text,                         -- argon2id ; NULL : connexion OIDC seulement
  email_verified_at timestamptz, disabled_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE identities (user_id uuid REFERENCES users ON DELETE CASCADE, provider text, subject text,
  PRIMARY KEY (provider, subject));
CREATE TABLE sessions (token text PRIMARY KEY, data bytea NOT NULL, expiry timestamptz NOT NULL); -- schéma de scs

-- rôles : sur l'espace entier, ou restreints à un topo ou un site
CREATE TABLE memberships (
  workspace_id uuid REFERENCES workspaces ON DELETE CASCADE,
  user_id      uuid REFERENCES users ON DELETE CASCADE,
  role         text NOT NULL CHECK (role IN ('owner','admin','editor','viewer')),
  scope_kind   text NOT NULL DEFAULT 'workspace' CHECK (scope_kind IN ('workspace','topo','site')),
  scope_slug   text NOT NULL DEFAULT '',
  PRIMARY KEY (workspace_id, user_id, scope_kind, scope_slug)
);
CREATE TABLE invitations (token_hash bytea PRIMARY KEY, workspace_id uuid, email citext, role text,
  scope_kind text, scope_slug text, expires_at timestamptz, invited_by uuid);
CREATE TABLE audit_log (id bigserial PRIMARY KEY, workspace_id uuid, user_id uuid, action text,
  target text, at timestamptz NOT NULL DEFAULT now(), detail jsonb);
```

Écriture concurrente (une requête, sans verrou applicatif) :

```sql
UPDATE documents SET data = $4, meta = $5, version = version + 1, updated_by = $6, updated_at = now()
 WHERE workspace_id = $1 AND path = $2 AND version = $3
RETURNING version;          -- aucune ligne : ErrConflict
```

La révision est insérée dans la même transaction, puis `NOTIFY topo_doc, '<workspace>:<path>:<version>'` part au
commit. Migrations : goose. Requêtes : sqlc.

L'historique est borné : une tâche récurrente (River, toutes les 6 h, `PruneRevisions`) garde les 30 dernières
révisions de chaque document (`Config.RevisionsKeep`) et supprime les plus anciennes après 30 jours
(`Config.RevisionsMaxAge`), puis les binaires du stockage objet que ni un document ni une révision ne désigne plus
(photo remplacée). Un espace ouvert sur une instance et sans requête depuis 30 minutes (`Config.IdleSpaceTTL`) est
refermé (éditeur, goroutines, miroir) ; il se rouvre à la demande. L'ouverture d'un espace ne tient aucun verrou
commun : les autres espaces répondent pendant la synchronisation, et deux demandes simultanées n'en font qu'une.
Une panique dans une tâche de fond (rendu, publication, notification) est journalisée et n'arrête pas le service.

## 5. Comptes, rôles, droits

**Authentification** (intégrée au départ) :
- mot de passe argon2id (`golang.org/x/crypto/argon2`), vérification de l'adresse, réinitialisation par lien à usage
  unique ;
- sessions en base (`alexedwards/scs` + `pgxstore`), cookie `HttpOnly`, `Secure`, `SameSite=Lax` ;
- connexion externe optionnelle par OIDC (`coreos/go-oidc`) : Google, GitHub, Nextcloud, ou le fournisseur d'une
  fédération ;
- plus tard si besoin (organisations, 2FA avancée) : déléguer à Zitadel ou Ory Kratos, tous deux en Go.

**Rôles :**

| Action (routes actuelles de l'éditeur) | viewer | editor | admin | owner |
|---|:-:|:-:|:-:|:-:|
| lire, aperçu PDF, historique (`GET …`, `/preview`, `/photo-widths`) | ✓ | ✓ | ✓ | ✓ |
| modifier secteurs, photos, tracés, pages de site (`POST /sector`, `/photo`…) | | ✓ | ✓ | ✓ |
| créer, renommer, supprimer topo ou site ; apparence (thème) ; publier | | | ✓ | ✓ |
| membres, invitations, quotas, supprimer l'espace | | | ✓ (sauf owner) | ✓ |

- Un rôle restreint (`scope_kind = topo|site`) ne vaut que pour ce topo ou ce site. Exemple : un équipeur `editor` du
  seul site « Vigie ».
- Un site partagé entre deux topos se modifie avec un droit sur le **site** : le modèle « bibliothèque » s'y prête
  déjà. L'éditeur le fait respecter : pour chaque écriture, il résout le site visé (celui de l'adresse, ou celui du
  secteur pour `/api/t/<topo>/sector/<secteur>`) et signale à l'`Authorizer` s'il est utilisé par plusieurs topos
  (`Access.Shared`) ; un droit limité à un topo n'y suffit alors pas. L'envoi d'une image de site passe par
  `/api/t/<topo>/site/<site>/upload` (le site est dans l'adresse, jamais dans le formulaire).
- Mise en œuvre : une interface `Authorizer` interrogée par un intermédiaire HTTP qui associe chaque route à une action
  et une ressource. Le serveur autonome reçoit un `Authorizer` « jeton », qui reprend le comportement actuel (jeton =
  tous les droits) : aucun changement pour `croquis serve`.
- Tables simples au départ. **OpenFGA** (Go, Apache-2.0) seulement si les partages entre espaces deviennent riches.
- Journal `audit_log` : connexions, changements de rôle, publications, suppressions.

## 6. Concurrence et présence

- Conflit d'écriture : réponse 409 (déjà gérée), même dialogue qu'aujourd'hui. La version transite dans le champ
  `mtime`.
- **Présence** : en hébergé, le sondage de 4 s (`pollExternal`) est remplacé par un flux SSE
  (`GET /api/w/<slug>/events`). Il est alimenté par `LISTEN topo_doc` et par la présence (« Marie édite le secteur
  Vigie », gardée en mémoire avec un battement de cœur, et partagée entre instances par `NOTIFY topo_presence`).
- L'éditeur recharge un secteur modifié ailleurs s'il n'a pas de modification locale. Sinon, il montre le bandeau de
  conflit actuel.
- Le mode autonome garde le sondage : un seul utilisateur, pas de base.
- Plus tard, en option : édition simultanée du même secteur par CRDT. C'est hors périmètre, l'enregistrement par
  secteur suffit pour des équipes de club.

## 7. Rendus (PDF, site, aperçu) et photos

- Typst et le cache d'images lisent des fichiers locaux : ceux du miroir (§ 3). Un worker de rendu synchronise le
  miroir de l'espace à la version demandée avant de lancer Typst.
- `pdf.Renderer` et `site` ne changent pas : ils lisent le miroir et écrivent dans un dossier de sortie.
- Aperçu et mesure (`/api/preview`, `/api/photo-widths`) restent synchrones. Chaque espace garde son verrou (un aperçu
  à la fois) et la limite de débit par compte. En plus, un **plafond global** borne les appels à Typst de tout le
  processus, tous espaces confondus : N Typst à la fois, N étant `--typst-max` (de `serve` et `worker`), sinon
  `TOPO_TYPST_MAX`, sinon le nombre de processeurs. Les aperçus, les mesures, les PDF et les publications passent tous
  par lui. Le jeton ne se garde que le temps d'un appel à Typst, jamais en attendant un autre : pas d'interblocage. Une
  requête qui attend son tour s'en va si le client part ; le délai de Typst ne compte que l'exécution, pas l'attente.
  Une publication longue occupe un jeton à la fois, donc ralentit les aperçus sans les bloquer.
- Construction complète (PDF, site publié) : tâche **River** (Go, MPL-2.0, file dans PostgreSQL, sans Redis). Une
  construction à la fois par topo, relances, délai maximal. Le résultat va dans S3, la progression est poussée par SSE.
- Photos : envoi direct au serveur (pas d'URL présignée au départ), quota par espace, contrôle du type réel. Les
  dérivés (miniatures, version PDF) sont calculés par les workers et rangés dans S3.

## 8. Publication et hébergement des sites

- Site publié : fichiers statiques dans S3 (`published/<workspace>/<topo>/…`), servis par **Caddy** (Go, Apache-2.0).
  Le TLS est automatique, y compris pour le domaine propre d'un club (« on-demand TLS », autorisé par une requête au
  service qui vérifie le domaine déclaré).
- La publication Git actuelle (`gh-pages`) reste disponible pour qui la veut.
- **Isolation** : le contenu des utilisateurs (pages publiées, aperçu web) est servi depuis un **domaine distinct** de
  l'éditeur, par exemple `*.topos-pages.example`. La séparation en deux ports de `croquis serve` (éditeur / pages web)
  applique déjà ce principe en local.

## 9. Sécurité propre au multi-utilisateur

- **Thèmes** : un thème est du code (gabarits HTML, JS, Typst). En hébergé, seul le thème embarqué est autorisé, avec
  les surcharges de la page Apparence (couleurs, polices du thème, tailles) : la publication refuse un topo qui
  déclare un thème de code (`BuildOptions.EmbeddedThemeOnly`). Sont permis : le thème intégré, ses variantes
  (`sobre`, `compact`) et le thème local créé par la page Apparence (`theme/theme.yaml`, sans gabarit ni script ;
  règle commune `theme.HostedOK`). La page Apparence écrit ce fichier par le `Store`, comme tout le reste. Les fichiers de thème personnalisés sont
  refusés (en local, un thème hors du dossier du topo l'est déjà sans `--allow-external-theme`).
- **Typst** : dans des workers sans réseau (déjà le cas), avec délai, mémoire et CPU limités (cgroups ou conteneur).
  Même règle pour l'aperçu.
- **Chemins** : les chemins logiques sont validés à l'entrée de `Store` (pas de `..`, pas d'absolu, liste blanche de
  caractères). La garde `os.Root`/`safefs` reste pour `fsstore` et les dossiers matérialisés.
- **Limites** : débit par compte et par adresse, quotas d'espace et de rendus, taille des corps (déjà bornée).
  - Échecs de connexion : par adresse IP (30) et par compte (10) sur 15 minutes. Réinitialisation et invitation : 20
    demandes par adresse IP sur 15 minutes. « Mot de passe oublié » : 10 par adresse IP et 3 envois par compte.
  - **Limite connue** : ces compteurs sont en mémoire et propres à chaque instance. Avec N instances derrière Caddy,
    le plafond réel est au plus N fois plus haut (et repart à zéro au redémarrage). Pour un plafond strict, limiter
    aussi au frontal (Caddy) ou, plus tard, partager les compteurs en base.
  - Le jeton d'un lien de réinitialisation est contrôlé avant tout calcul argon2id. Une réinitialisation réussie
    révoque les autres liens du compte. Les liens, invitations et sessions expirés sont purgés chaque heure.
- CSRF : contrôle d'`Origin` déjà en place sur les écritures. Le jeton d'URL disparaît au profit de la session.
- Sauvegardes : `pg_dump` et réplication S3 ; l'export d'un espace en archive est aussi une sauvegarde utilisateur.

## 10. Passage de l'un à l'autre

- `croquis-host import <dossier> --workspace club-x` : charge une bibliothèque ou un topo autonome (validé par
  `model.Check`).
- `croquis-host export club-x <dossier>` : produit un dossier que `croquis serve` ouvre tel quel. Les révisions peuvent
  devenir un dépôt Git (un commit par révision).
- Dans l'interface : « Télécharger l'espace (.zip) » pour les propriétaires, « Importer un dossier (.zip) » à la
  création.
- **Depuis un dépôt** (page Administration, « Créer un espace ») : adresse `https://` du dépôt des données d'un topo ou
  d'une bibliothèque (GitHub, Codeberg…), et son jeton s'il est privé. Le serveur en fait une copie (hôte public
  seulement : ni fichier local, ni réseau interne, ni redirection ; le jeton ne sert qu'à la copie, jamais gardé ni
  journalisé), vérifie que c'est un topo ou une bibliothèque, puis la charge dans l'espace comme `croquis-host import`.
- **Navigation** : le menu « Mes topos » de l'éditeur d'un espace liste les espaces du compte (liens vers leur
  éditeur) et mène à la page de tous les espaces ; il n'ouvre rien sur le disque du serveur.

## 11. Étapes

Chaque étape se termine avec la suite de tests actuelle au vert et `croquis` inchangé pour l'utilisateur.

1. **Interface `Store`, `fsstore`, miroir.** *Fait* : `internal/store` (+ `Rename`, `RemoveAll`, `Mkdir`),
   `fsstore`, `memstore`, `mirror` (`Sync`, `Seed`, `Check`), `mount` ; toutes les écritures de l'espace par `model`
   et l'éditeur passent par `mount` (aucun changement en autonome) ; tests de conformité sur les trois
   implémentations ; tests de l'éditeur sur miroir monté (secteur, conflit entre instances, photo, création,
   corbeille, ordre ; bibliothèque : topos, sites, pages) ; garde-fou `internal/cli/deps_test.go`. Hors aiguillage :
   l'historique Git (remplacé par les révisions en hébergé) et la conversion `croquis migrate` (ligne de commande).
2. **`pgstore`, binaires S3, `cmd/croquis-host` mono-utilisateur.** *Fait* : schéma (migration goose embarquée :
   espaces, documents, dossiers, révisions), `pgstore` (version = date en ns, `SELECT … FOR UPDATE`, révisions,
   `NOTIFY topo_doc`, `Tx` avec verrou consultatif, `Listen`), `blob` + `s3blob` (photos par empreinte ; sans S3, en
   base), `croquis-host migrate-db | create | import | export | serve` (miroir dans le cache, synchronisé au démarrage
   puis à chaque notification). Tests : conformité sur PostgreSQL (dont miroir), S3 contre SeaweedFS
   (`task test:host`) ; essai à deux instances (une écriture sur l'une arrive dans le miroir de l'autre, date =
   version).
3. **Comptes, sessions, `Authorizer`, rôles, invitations.** *Fait* (décisions du 2026-12-01 : un sous-domaine par
   espace, comptes sur invitation, espaces créés par l'administrateur du service, SMTP facultatif) : schéma des
   comptes, `internal/auth`, autorisation par route dans l'éditeur (`editor.Authorizer`, `editor.Start`, origines
   hébergées ; historique Git et conversions refusés), `internal/hosting` (connexion, invitation, mot de passe
   oublié, page des membres, cookie de session du domaine), `croquis-host serve | user | member | invite`.
4. **Présence et événements.** *Fait* : flux SSE `GET /api/events?where=…` de l'éditeur (`events.go`), aussi en
   autonome (deux onglets, fichier modifié à la main) : `change` à chaque modification de l'espace (surveillance des
   fichiers ; en hébergé, la synchro du miroir), la page relit aussitôt. Sans modification locale en attente, le
   secteur ou le site prend la nouvelle version sans rien demander (voie et photo affichées conservées) ; sinon, la
   bannière de conflit habituelle. Présence (hébergé : `Options.Identify`) : badge « Marie est aussi sur cette page »
   dans l'en-tête ; entre instances par `Options.Presence` (`NOTIFY topo_presence`, rappel toutes les 30 s, oubli
   après 70 s, un nouvel arrivant demande l'état des autres). Le sondage reste en secours.
5. **Tâches River, publication, domaines propres.** *Fait* (décisions du 2026-12-01 : sites sur
   `domaine/<espace>/<topo>/`, River tout de suite) : « Publier le site » de l'éditeur hébergé met une tâche
   `topo_publish` dans la file River (PostgreSQL ; une seule en attente ou en cours par topo). Un worker
   (`croquis-host serve --workers n`, ou `croquis-host worker` sur une autre machine) copie l'espace, construit le site et
   le PDF (`editor.BuildSite`, thème intégré seulement), range les fichiers dans le stockage objet par empreinte et
   remplace d'un coup la liste des fichiers en ligne (`published_files`). État dans `publications` (affiché par
   l'éditeur). Sites servis sur `TOPO_HOST_URL/<espace>/<topo>/` (ou `TOPO_HOST_SITES_URL`, origine séparée,
   recommandée en production) et sur les domaines propres (`croquis-host domain add`) ; `GET /tls/permis?domain=` pour
   le TLS à la demande de Caddy. Sans S3, binaires et sites en base (`blob_data`).
6. **Recherche, quotas, administration, exploitation.** *Fait* :
   - résumé de chaque topo, site et secteur en base (`documents.meta` : titre, coordonnées, voies, texte sans
     accents), recalculé à chaque écriture ; `Reindex` dans `migrate-db` ;
   - recherche (`/recherche`, aussi sur la page d'accueil) dans les espaces du compte, avec liens vers l'éditeur et
     la voie ;
   - quota par espace vérifié dans la transaction d'écriture (507 « espace de stockage plein ») ;
   - page `/admin` des administrateurs du service : espaces (membres, place, publication, quota modifiable),
     création d'un espace et de son propriétaire (toujours par invitation, même pour un compte existant), comptes (désactivation : sessions
     fermées) ;
   - `/sante` (base joignable), `/metrics` au format texte de Prometheus (jeton `TOPO_HOST_METRICS_TOKEN`) ;
   - `croquis-host backup <dossier>` : chaque espace en dossier ouvrable par `croquis serve` (un espace en échec n'arrête
     pas les autres) ; la base entière : `pg_dump`, les binaires : copie du seau S3 ;
   - sans S3, binaires et sites publiés sont rangés en base (`blob_data`).
   Reste : ménage des binaires orphelins (anciennes versions de photos et de sites).

## Essayer croquis-host

```bash
task host:dev   # conteneurs, schéma, espace « demo », comptes d'essai, puis le service
```

Comptes : `admin@exemple.org` (administrateur du service), `editeur@exemple.org`, `lecteur@exemple.org`, mot de passe
`topo-dev-motdepasse`. Les autres tâches `host:*` (seconde instance, worker, console SQL, remise à zéro) sont
décrites dans `CONTRIBUTING.md`. À la main, sans `task` :

```bash
docker run -d --name topo-pg -e POSTGRES_PASSWORD=topo -e POSTGRES_USER=topo -e POSTGRES_DB=topo -p 127.0.0.1:5432:5432 postgres:17-alpine
export TOPO_HOST_DB=postgres://topo:topo@127.0.0.1:5432/topo
go run ./cmd/croquis-host migrate-db
go run ./cmd/croquis-host import vigie examples/demo
go run ./cmd/croquis-host user add moi@exemple.org "Moi" --admin   # lien pour choisir le mot de passe
go run ./cmd/croquis-host member add vigie moi@exemple.org owner
go run ./cmd/croquis-host serve
```

Avec ces commandes, l'espace s'ouvre sur `http://vigie.topos.localhost:8080`, son aperçu sur `http://vigie--pages.topos.localhost:8080`
(les navigateurs résolvent `*.localhost`). En production : `TOPO_HOST_URL=https://topos.example`, un DNS joker
`*.topos.example`, et Caddy devant `croquis-host serve` (TLS, certificat joker). `export` écrit un espace dans un dossier
que `croquis serve` ouvre tel quel.

Production : exemple complet dans [deploy/production/](../deploy/production/README.md) (images
`ghcr.io/puppetmaster/croquis-host`, Caddy, PostgreSQL, SeaweedFS, worker), avec ce Caddyfile :

```caddyfile
{
	on_demand_tls {
		ask http://host:8080/tls/permis
	}
}

https:// {
	tls {
		on_demand
	}
	reverse_proxy host:8080 {
		flush_interval -1   # flux d'événements de l'éditeur (SSE)
	}
}
```

`/sante` et `/tls/permis` répondent quel que soit l'en-tête Host : le contrôle de santé du conteneur et Caddy les
appellent par l'adresse interne du service.
`/tls/permis` n'accorde un certificat qu'à l'adresse du service, à ses espaces (`<espace>.` et
`<espace>--pages.`), à l'adresse des sites et aux domaines propres déclarés. DNS : `topos.example` et
`*.topos.example` vers le frontal ; un domaine propre (CNAME) vers `topos.example`.

Sécurité des sites publiés : ils ne sont construits qu'avec le thème intégré, et chaque page garde sa propre
politique (scripts du site seulement, aucun script en ligne). Servis sur `TOPO_HOST_URL/<espace>/<topo>/`, ils
partagent pourtant l'origine des pages de comptes : en production, donnez-leur une origine à eux
(`TOPO_HOST_SITES_URL=https://sites.topos.example`).



## 12. Logiciels retenus (tous libres)

| Besoin | Choix | Licence | Écrit en |
|---|---|---|---|
| Base | PostgreSQL ≥ 15 | PostgreSQL | C (service) |
| Pilote, migrations | pgx, goose (sqlc : envisagé, non utilisé) | MIT | Go |
| Stockage objet | SeaweedFS (Garage en alternative) | Apache-2.0 (AGPL) | Go (Rust) |
| Client S3 | minio-go | Apache-2.0 | Go |
| Sessions | sessions maison dans PostgreSQL (scs + pgxstore : envisagé, non utilisé) | MIT | Go |
| Mots de passe | golang.org/x/crypto (argon2id) | BSD-3 | Go |
| OIDC | coreos/go-oidc : envisagé, non utilisé (aucun OIDC dans le service) | Apache-2.0 | Go |
| Tâches | River | MPL-2.0 | Go |
| Frontal, TLS | Caddy | Apache-2.0 | Go |
| Autorisation avancée (plus tard) | OpenFGA | Apache-2.0 | Go |
| Identité déléguée (plus tard) | Zitadel / Ory Kratos | AGPL-3.0 / Apache-2.0 | Go |

## 13. Questions ouvertes

1. ~~Adresse des espaces~~ : sous-domaine (`<espace>.topos.example`, aperçu `<espace>--pages.topos.example`).
2. ~~Inscription~~ : sur invitation.
3. ~~Création d'espaces~~ : par l'administrateur du service.
4. Faut-il un rôle « relecteur » avec validation avant publication ? Il demande un état « brouillon / publié » par
   topo, absent aujourd'hui.
5. L'application de bureau doit-elle pouvoir se synchroniser avec un espace hébergé (travail hors ligne puis envoi) ?
   Le format commun le permet, mais c'est un chantier à part.
