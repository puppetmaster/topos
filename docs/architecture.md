# Architecture de croquis

Vue d'ensemble pour qui reprend le code. Le détail de chaque fonctionnalité (format exact, règles de rendu, cas
limites) est dans [DESIGN.md](../DESIGN.md) ; l'usage dans le [README](../README.md) et les [guides](guide/) ; la façon de contribuer dans
[CONTRIBUTING.md](../CONTRIBUTING.md).

## En une phrase

Un topo est un **dossier de données** (YAML, Markdown, photos) ; `croquis` le **charge** en un modèle Go, le **valide**,
puis le **rend** en PDF (via Typst) et en site web statique ; l'éditeur `croquis serve` **réécrit ces mêmes fichiers**
depuis le navigateur. Aucune base de données : les fichiers sont la source de vérité, versionnables avec Git.

```
                       ┌──────────────── croquis serve (internal/editor) ────────────────┐
                       │  navigateur : web/*.js  ──JSON──▶  API  ──▶ model.Save*      │
                       └──────────────────────────────────────────────┬───────────────┘
                                                                      │ réécrit (commentaires conservés)
  dossier du topo ──▶ model.Load ──▶ model.Check ──▶ render.Context ──┼──▶ render/pdf  ──▶ data.json + topo.typ ──▶ typst ──▶ PDF
  (YAML, md, jpg)      (internal/model)                (calculs        └──▶ render/site ──▶ HTML/CSS/JS + images ──▶ site/
                                                        communs)
```

## Paquets

| Paquet | Rôle |
|---|---|
| `cmd/croquis`, `cmd/topo` | points d'entrée de trois lignes ; `cmd/topo` est l'ancien nom, gardé pour les workflows de publication déjà installés |
| `internal/cli` | la ligne de commande : `init`, `new-*`, `migrate`, `check`, `build`, `serve`, `clone`, `translations`, `version` |
| `internal/model` | types (topo, site, secteur, voie, photo, tracé, annotation), chargement, validation (`Check`), **écritures** qui conservent commentaires et ordre des clés (`save.go`, `sites.go`, `topo_edit.go`…), bibliothèque de sites partagés, migration |
| `internal/render` | calculs communs au PDF, au site et à l'éditeur : géométrie des tracés, pastilles, noms le long du tracé, relais, grandes voies, avertissements, annotations |
| `internal/render/pdf` | produit `data.json` et lance Typst sur le gabarit du thème |
| `internal/render/site` | génère le site statique (gabarits HTML, images responsives, hors ligne, CSP) |
| `internal/editor` | serveur de `croquis serve` : API JSON, pages de l'éditeur (`web/`), aperçu PDF, sécurité (Host, Origin, jeton) |
| `internal/schema` | dessin au trait d'une falaise (schéma d'une photo) en SVG, et ébauche d'après la photo |
| `internal/geom` | géométrie pure : lissage Catmull-Rom, Bézier, simplification, décalages |
| `internal/theme` | chargement d'un thème (embarqué ou dossier du topo), couleurs, polices, palettes |
| `internal/imgproc` | redimensionnement avec cache durable, limites mémoire |
| `internal/store` | stockage des documents d'un espace (chemin logique + version) : `fsstore` (le dossier sur disque, règles d'écriture de l'éditeur), `memstore` (en mémoire, référence des tests), `mirror` (service hébergé : Store distant puis copie locale, date = version), `mount` (aiguillage des écritures de `model` et de l'éditeur vers le Store monté sur un dossier ; rien de monté en autonome = disque comme avant), `storetest` (conformité). Voir [hebergement.md](hebergement.md) |
| `internal/store/pgstore`, `internal/store/blob` | service hébergé seulement : espace en PostgreSQL (pgx, migrations goose embarquées, révisions, `NOTIFY`), binaires en S3 (`blob/s3blob`, minio-go). Jamais importés par `cmd/croquis` (`internal/cli/deps_test.go`) |
| `internal/auth` | service hébergé seulement : comptes, sessions, mots de passe argon2id, rôles (propriétaire, administrateur, éditeur, lecteur ; sur l'espace ou restreints à un topo ou un site), invitations, journal ; décision `Allow` |
| `internal/hosting` | service hébergé seulement : aiguillage par sous-domaine (comptes sur la base, éditeur sur `<espace>.`, aperçu sur `<espace>--pages.`), pages de connexion, d'invitation, de mot de passe et des membres, éditeurs embarqués (`editor.Start` + `Authorizer`), synchronisation des miroirs et présence par `NOTIFY`, publication des sites par la file River (worker, fichiers par empreinte, domaines propres, TLS à la demande), recherche, quotas, page d'administration, santé et métriques, e-mails SMTP facultatifs |
| `Dockerfile`, `compose.yaml`, `deploy/` | images `croquis` et `croquis-host` (Typst inclus), environnement de développement en conteneurs, exemple de production (Caddy) |
| `cmd/croquis-host` | binaire du service hébergé : `migrate-db`, `create`, `import`, `export`, `user`, `member`, `invite`, `domain`, `backup`, `serve`, `worker` |
| `internal/safefs`, `pathlock` | toutes les opérations de fichiers sûres : écriture atomique, confinement, refus des liens ; un verrou par fichier |
| `internal/grade`, `belay`, `picto`, `qr`, `mdtypst`, `urlpolicy` | cotations, types de relais, pictogrammes, codes QR, Markdown → Typst, liens autorisés |
| `internal/i18n` | traduction de l'interface et des libellés générés (catalogues `locales/<langue>/*.json`, le texte français sert de clé) |
| `internal/forge`, `github`, `history`, `pages`, `recent` | hébergeurs de dépôts git (GitHub, Codeberg, Forgejo), connexion à GitHub (par code, ou sans code sur Android), historique des topos par Git, publication d'un site sur une branche de dépôt, dossiers ouverts récemment |
| `internal/fonts`, `sysdns`, `cipublication`, `testimg` | polices utilisables sur les couvertures, résolution DNS sans libc (Android), vérification du modèle de workflow de publication, images de test |
| `desktop/`, `android/` | l'application de bureau (module Go séparé) et l'application Android (Termux/WebView), qui embarquent `croquis` : voir leurs README |
| `themes/default` | thème embarqué : `typst/topo.typ` (gabarit PDF), `web/` (gabarits, CSS, JS du site), polices |
| `tools/shiroa`, `tools/fonts` | import des anciens topos Inkscape ; sous-ensembles WOFF2 des polices |

## Principes structurants

- **Un seul calcul, trois rendus.** Ce qui doit être identique dans le PDF, le site et l'éditeur (position des
  pastilles, nom le long d'un tracé, lissage, annotations…) est calculé une fois en Go. L'éditeur interroge le
  serveur (`/api/smooth`, `/api/simplify`…) au lieu de refaire le calcul en JavaScript.
- **Les fichiers restent lisibles et éditables à la main.** Les écritures passent par l'arbre `yaml.v3` : une valeur
  inchangée n'est pas réécrite, commentaires et clés inconnues sont conservés, l'écriture est atomique avec `.bak`, et
  un conflit (fichier modifié entre-temps) est détecté par la date de modification.
- **Topo reçu = donnée non fiable, thème = code.** Chemins confinés au dossier du topo, liens symboliques refusés,
  images bornées, Typst sans réseau, CSP stricte sur le site et l'éditeur, jeton d'accès dès que l'éditeur écoute
  hors loopback. Voir le guide [Sécurité](guide/securite.md) et `docs/audit-*`.
- **Pas de dépendance côté navigateur.** Le site et l'éditeur sont en JavaScript sans framework ni étape de build ;
  le DOM est construit par `h()` / `sv()` (jamais `innerHTML`).
- **Binaire autonome.** Un seul exécutable Go (thème embarqué, sans CGO) ; seul Typst est externe, pour le PDF.

## L'éditeur (`internal/editor/web`)

Pages servies statiquement, scripts chargés dans l'ordre de `edit.html` et partageant une portée globale :
d'abord les utilitaires (`i18n.js`, `align.js`, `renum.js`, `orient.js`, `mdser.js`, `geomap.js`, `pts.js`), puis
`common.js` (DOM, API, boîtes de dialogue), `manage.js`, `autosave.js`, `preview.js`, `history.js`, `publish.js`, puis une
page par domaine (`library.js`, `topo.js`, `site.js`, `theme.js`, `pages.js`, `translate.js`, `cover-editor.js`) et l'éditeur
de secteur découpé en `sector-*.js` (état et historique, rendu SVG, pointeur et clavier, outils, poignées, photos,
grandes voies, voies choisies, dessin de la falaise dans `sector-schema.js`, mode terrain dans `sector-field.js`, pied de la vue d'ensemble dans `sector-overview.js`), jusqu'à `edit.js`. S'y ajoutent `openrepo.js`
(ouvrir un topo depuis un compte en ligne), `sortable.js` (ordonner une liste), `linestyle.js` (style d'un trait),
`choice-zoom.js` et `pdf-blocks.js` (aperçus de mise en page). L'accueil (`home.js`) est une page à part. `annot.js` porte les annotations libres,
partagées par l'éditeur de secteur et celui des panoramas. Le flux d'une modification :

1. l'action change l'état `S` après `pushHistory()` (annuler / rétablir) ;
2. `renderSvg()` / `renderForm()` redessinent ;
3. `AS.touch()` (enregistrement automatique) envoie l'état complet du secteur à l'API, qui le valide et réécrit le YAML.

`TestEditorPagesChromium` charge toutes les pages dans Chromium sans fenêtre et rejoue un parcours d'édition.

**Sans construction** (`Options.Remote`, `publish_remote.go`) : dans l'application Android, l'éditeur ne construit ni site ni
PDF ; « Publier » envoie les données et GitHub Actions construit (`github_actions.go`).

**Carnet personnel** : il n'est pas dans l'éditeur mais dans le site publié (`themes/default/web/assets/topo.js`), et ne quitte
pas le navigateur du visiteur. Il suit chaque voie par son identifiant caché (`internal/model/routeid.go`).

## Le PDF

`render/pdf` sérialise tout ce dont le gabarit a besoin dans `data.json` (coordonnées normalisées, couleurs, textes
déjà convertis en balisage Typst) ; `themes/default/typst/topo.typ` fait la mise en page : couverture, présentation,
tables, pages d'ouverture des sites, secteurs (photo et liste côte à côte, listes réparties en « (suite) »), index.
Les mesures (`measure()`) servent à choisir la meilleure disposition pour remplir les pages.

## Build, CI et release

`task ci` (format, vet, tests avec `-race`, build, vérification de l'exemple) est ce que la CI GitHub (`.github/workflows/ci.yml` :
tests, `ci`, `host`, `docker`, `desktop`) rejoue à chaque poussée. Le workflow `release.yml`, à
l'arrivée d'une version dans le CHANGELOG et après un délai pour annuler, crée le tag et la release (`task release
VERSION=vX.Y.Z` fait de même depuis un ordinateur) ; les paquets de bureau, l'APK Android et le dépôt pacman viennent des
workflows lancés sur ce tag. Voir
[CONTRIBUTING.md](../CONTRIBUTING.md#publier-une-version).

## Décisions

Les choix structurants, avec leur raison, pour ne pas les rouvrir par mégarde.

| Décision | Pourquoi | Alternative écartée |
|---|---|---|
| Données en fichiers YAML + Markdown | lisibles, versionnables, éditables sans l'outil ; pas de serveur à maintenir | base de données, format binaire |
| PDF par Typst | mise en page programmable, rapide, polices embarquées, un seul binaire | LaTeX (lourd), HTML→PDF (pagination faible) |
| Écritures YAML par l'arbre `yaml.v3` | conserver commentaires et mise en forme des fichiers écrits à la main | re-sérialiser la structure Go (perd tout) |
| Calculs géométriques côté Go seulement | PDF, site et éditeur identiques au pixel près | dupliquer en JavaScript |
| JavaScript sans framework | aucune chaîne de build, CSP stricte, maintenance minimale | React/Vue + bundler |
| Coordonnées normalisées (0–1) sur les photos | indépendantes de la résolution ; la photo peut être remplacée | pixels |
| Données réelles dans un dépôt séparé | dépôt de code léger, données privées | données dans le dépôt de code |
| Licence AGPL v3 (code), MIT (thème) | l'éditeur est une application web : un service hébergé modifié doit publier ses sources ; les topos produits restent libres de licence | GPL (ne couvre pas l'usage réseau), MIT pour tout |

Une nouvelle décision de ce type s'ajoute à ce tableau dans la PR qui l'introduit.
