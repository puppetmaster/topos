# Conception : topo en service hébergé

> Statut : **proposition**, rien n'est codé. Branche `hosted-store`. À valider avant toute implémentation.

Objectif : proposer topo comme service en ligne (édition à plusieurs, comptes, rôles, hébergement des topos publiés)
**sans rien retirer au fonctionnement autonome** : `topo` (ligne de commande, `topo serve`, application de bureau)
continue de travailler sur un dossier de fichiers, sans base de données, sans compte, sans réseau.

Contraintes :

- **Logiciels libres** uniquement, code en **Go**.
- **Autonomie totale** : le binaire `topo` n'embarque aucune dépendance du mode hébergé. CI : `go list -deps ./cmd/topo`
  ne doit contenir ni `pgx`, ni `minio`, ni `river`.
- **Un seul format** : le YAML d'aujourd'hui reste la forme canonique d'un topo, en ligne comme sur disque. Exporter un
  espace hébergé donne un dossier que `topo serve` ouvre tel quel, et inversement.
- Licence du projet : AGPL-3.0. Un service en ligne doit offrir son code source à ses utilisateurs (lien « Code
  source » dans l'interface, vers la version exacte déployée).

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
                 │ CLI, topo serve, bureau → store/fsstore → dossier    │
                 └──────────────────────────────────────────────────────┘

 navigateur ──HTTPS──▶ Caddy ──▶ topo-host (N instances)
                                  │  editor (même code) + auth + authz
                                  │  store/pgstore ─────▶ PostgreSQL (documents, révisions, comptes, rôles, tâches)
                                  │  blob/s3 ───────────▶ SeaweedFS (photos, PDF, sites publiés)
                                  └─ jobs (River) ──────▶ workers Typst/images (même binaire, autre rôle)
 visiteurs ─────────▶ Caddy ──▶ sites publiés (statiques, depuis S3), domaines des clubs
```

Nouveaux paquets (aucun n'est importé par `cmd/topo`) :

| Paquet | Rôle |
|---|---|
| `internal/store` | interface `Store` (documents versionnés), erreurs, tests de conformité communs |
| `internal/store/fsstore` | implémentation fichiers : le comportement actuel (`writeBytes`, `.bak`, date de modification) |
| `internal/store/pgstore` | implémentation PostgreSQL (pgx) |
| `internal/blob` | interface `Blobs` (photos, fichiers binaires) ; `blob/fsblob` (disque), `blob/s3blob` (minio-go) |
| `internal/auth` | comptes, sessions, mots de passe, OIDC |
| `internal/authz` | rôles, décision « tel utilisateur peut-il faire telle action sur telle ressource » |
| `internal/jobs` | rendus PDF et site en tâches de fond (River) |
| `cmd/topo-host` | binaire du service : `serve`, `worker`, `migrate-db`, `import`, `export`, `user` |

`internal/model`, `internal/render`, `internal/editor` sont **partagés** : ils reçoivent un `Store`, des `Blobs` et un
`Authorizer` au lieu d'un chemin de dossier.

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
	// List : entrées directes d'un dossier logique, triées.
	List(ctx context.Context, dir string) ([]Entry, error)
	// Tx : plusieurs écritures tout ou rien (renommer un site touche plusieurs topos).
	// Fichiers : verrou de l'espace + journal d'annulation au mieux (comme aujourd'hui) ;
	// PostgreSQL : vraie transaction.
	Tx(ctx context.Context, fn func(Store) error) error
}

// Blobs : fichiers binaires (photos, illustrations, polices d'un thème local).
type Blobs interface {
	Open(ctx context.Context, path string) (io.ReadCloser, BlobInfo, error)
	Put(ctx context.Context, path string, r io.Reader, size int64, contentType string) (BlobInfo, error)
	Delete(ctx context.Context, path string) error
	// LocalPath : fichier local lisible par Typst et le cache d'images (téléchargé dans le
	// cache du serveur au besoin) ; fsblob renvoie le fichier lui-même.
	LocalPath(ctx context.Context, path string) (string, error)
}
```

Comment le code existant s'y branche :
- **Lecture** : `model.Load(dir)` devient `model.LoadFrom(ctx, st, blobs, root)`. `model.Load(dir)` reste comme
  raccourci (`fsstore` sur `dir`) : la CLI et les tests ne changent pas.
- **Écriture** : `readDoc` et `writeBytes` (`model/save.go`) sont les deux seuls points de passage des écritures YAML ;
  ils appellent `st.Read` et `st.Write`. Les éditions « nœud par nœud » qui conservent les commentaires ne bougent pas.
- **Spécifique au disque** : la sauvegarde `.bak`, la date strictement croissante, le renommage atomique et le refus
  des liens sont propres au disque. Ils passent dans `fsstore` sans changer de comportement : les tests actuels
  (`save_test.go`, `security_test.go`) deviennent ses tests.
- **Taille du chantier** : environ 150 accès directs au disque dans `model` et `editor` (`os.*`, `safefs.*`), à
  convertir dossier par dossier. `safefs` reste l'outil de `fsstore` et des dossiers de rendu.
- **Concurrence entre processus** : `LockSector` (verrou par fichier dans un processus) reste dans `fsstore`. En
  hébergé, la comparaison de version dans `UPDATE … WHERE version = $base` suffit, sur plusieurs instances.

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
  déjà.
- Mise en œuvre : une interface `Authorizer` interrogée par un intermédiaire HTTP qui associe chaque route à une action
  et une ressource. Le serveur autonome reçoit un `Authorizer` « jeton », qui reprend le comportement actuel (jeton =
  tous les droits) : aucun changement pour `topo serve`.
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

- Typst et le cache d'images lisent des fichiers locaux. Avant un rendu, l'espace (topo, sites, versions) est
  **matérialisé** dans le cache du serveur, dans un dossier par jeu de versions, réutilisé tant qu'aucune version ne
  change. Les blobs sont téléchargés une fois (`Blobs.LocalPath`).
- `pdf.Renderer` et `site` ne changent pas : ils reçoivent ce dossier, comme aujourd'hui `build/`.
- Aperçu et mesure (`/api/preview`, `/api/photo-widths`) restent synchrones, avec un sémaphore global (N Typst à la
  fois par instance) en plus de la limite par client.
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
  l'éditeur, par exemple `*.topos-pages.example`. La séparation en deux ports de `topo serve` (éditeur / pages web)
  applique déjà ce principe en local.

## 9. Sécurité propre au multi-utilisateur

- **Thèmes** : un thème est du code (gabarits HTML, JS, Typst). En hébergé, seul le thème embarqué est autorisé, avec
  les surcharges de la page Apparence (couleurs, polices du thème, tailles). Les fichiers de thème personnalisés sont
  refusés (en local, un thème hors du dossier du topo l'est déjà sans `--allow-external-theme`).
- **Typst** : dans des workers sans réseau (déjà le cas), avec délai, mémoire et CPU limités (cgroups ou conteneur).
  Même règle pour l'aperçu.
- **Chemins** : les chemins logiques sont validés à l'entrée de `Store` (pas de `..`, pas d'absolu, liste blanche de
  caractères). La garde `os.Root`/`safefs` reste pour `fsstore` et les dossiers matérialisés.
- **Limites** : débit par compte et par adresse, quotas d'espace et de rendus, taille des corps (déjà bornée).
- CSRF : contrôle d'`Origin` déjà en place sur les écritures. Le jeton d'URL disparaît au profit de la session.
- Sauvegardes : `pg_dump` et réplication S3 ; l'export d'un espace en archive est aussi une sauvegarde utilisateur.

## 10. Passage de l'un à l'autre

- `topo-host import <dossier> --workspace club-x` : charge une bibliothèque ou un topo autonome (validé par
  `model.Check`).
- `topo-host export club-x <dossier>` : produit un dossier que `topo serve` ouvre tel quel. Les révisions peuvent
  devenir un dépôt Git (un commit par révision).
- Dans l'interface : « Télécharger l'espace (.zip) » pour les propriétaires, « Importer un dossier (.zip) » à la
  création.

## 11. Étapes

Chaque étape se termine avec la suite de tests actuelle au vert et `topo` inchangé pour l'utilisateur.

1. **Interface `Store`/`Blobs` et `fsstore`/`fsblob`.** *En cours* : `internal/store`, `fsstore` (toutes les écritures
   YAML/Markdown de `model` y passent), `storetest`, garde-fou `cmd/topo/deps_test.go` faits ; restent la lecture
   (`model.Load`), les créations, suppressions, renommages et l'éditeur, puis `Blobs`.
   - Refactor de `model` (lecture et écriture) et `editor`, sans changement visible.
   - Tests de conformité communs (`store/storetest`) joués sur `fsstore`.
   - Vérification CI des dépendances de `cmd/topo`.
2. **`pgstore`, `s3blob`, `cmd/topo-host` mono-utilisateur.**
   - Import, export, édition d'un espace en base.
   - Tests de conformité joués sur PostgreSQL (conteneur en CI).
3. **Comptes, sessions, `Authorizer`, rôles, invitations.** Page de connexion, gestion des membres.
4. **Présence et événements** (SSE, `LISTEN/NOTIFY`) ; rechargement à chaud dans l'éditeur.
5. **Tâches River, matérialisation, publication S3 + Caddy**, domaines personnalisés.
6. Recherche transverse (projection `meta`), quotas, page d'administration, exploitation (métriques, sauvegardes).

## 12. Logiciels retenus (tous libres)

| Besoin | Choix | Licence | Écrit en |
|---|---|---|---|
| Base | PostgreSQL ≥ 15 | PostgreSQL | C (service) |
| Pilote, requêtes, migrations | pgx, sqlc, goose | MIT | Go |
| Stockage objet | SeaweedFS (Garage en alternative) | Apache-2.0 (AGPL) | Go (Rust) |
| Client S3 | minio-go | Apache-2.0 | Go |
| Sessions | scs + pgxstore | MIT | Go |
| Mots de passe | golang.org/x/crypto (argon2id) | BSD-3 | Go |
| OIDC | coreos/go-oidc | Apache-2.0 | Go |
| Tâches | River | MPL-2.0 | Go |
| Frontal, TLS | Caddy | Apache-2.0 | Go |
| Autorisation avancée (plus tard) | OpenFGA | Apache-2.0 | Go |
| Identité déléguée (plus tard) | Zitadel / Ory Kratos | AGPL-3.0 / Apache-2.0 | Go |

## 13. Questions ouvertes

1. Adresse des espaces : chemin (`/w/<slug>`) ou sous-domaine (`<slug>.topos.example`) ? Le chemin est plus simple
   (un seul certificat, un seul cookie).
2. Inscription libre, ou sur invitation seulement au début ?
3. Un utilisateur sans espace peut-il en créer un librement, et avec quel quota ?
4. Faut-il un rôle « relecteur » avec validation avant publication ? Il demande un état « brouillon / publié » par
   topo, absent aujourd'hui.
5. L'application de bureau doit-elle pouvoir se synchroniser avec un espace hébergé (travail hors ligne puis envoi) ?
   Le format commun le permet, mais c'est un chantier à part.
