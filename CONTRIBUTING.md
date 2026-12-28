# Contribuer à croquis

Merci de vouloir améliorer croquis ! Corriger une faute dans la doc, signaler un défaut, ajouter un style de PDF ou une
fonction de l'éditeur : toute aide compte. Ce guide explique comment installer l'environnement, comment le projet
est organisé, et ce qu'on attend d'une contribution.

Pour s'y retrouver :

- l'usage : le [README](README.md) et les guides de [docs/guide/](docs/guide/) ;
- le format des fichiers : [docs/format.md](docs/format.md) ;
- la structure du code : [docs/architecture.md](docs/architecture.md) ;
- la spécification détaillée de chaque fonction : [DESIGN.md](DESIGN.md).

## Une première contribution

1. Choisissez une issue (celles marquées « bon premier sujet », s'il y en a), ou ouvrez-en une pour décrire ce que
   vous voulez faire : on en discute avant que vous ne passiez du temps à coder.
2. Installez les [prérequis](#prérequis), puis `task dev` : si tout passe, votre environnement est prêt.
3. Faites votre modification sur une branche, avec ses tests, et une ligne dans le CHANGELOG si elle se voit.
4. `task ci`, puis ouvrez une pull request. La CI et une relecture suivent ; n'hésitez pas à poser des questions dans
   la PR.

## Prérequis

| Outil | Version | Pour quoi |
|---|---|---|
| [Go](https://go.dev/dl/) | celle de `go.mod` (1.27.5) | compiler, tester |
| [Task](https://taskfile.dev) | 3.45.5 (celle de la CI) | toutes les commandes du projet |
| [Typst](https://typst.app) | celle de `scripts/typst-release.env` (0.15.1) | PDF et ses tests ; `bash scripts/install-typst.sh ~/.local/bin` (Linux x86_64) |
| Node.js + Chromium (ou Chrome) | récents | test de l'éditeur dans un navigateur sans fenêtre ; variable `CHROMIUM` si le binaire n'est pas dans le `PATH` |
| [golangci-lint](https://golangci-lint.run) | v2.15.0 | `task lint` (la CI utilise la même version) |
| npm (avec Node.js) | récent | `task js` : ESLint et contrôle de types TypeScript du JavaScript (versions figées dans `tools/js/package-lock.json`, outils de développement seulement) |

Sans Typst, Node ou Chromium, les tests qui en ont besoin sont **sautés** localement ; la CI, elle, les exécute tous.

## Démarrer

```bash
task deps          # dépendances Go
task dev           # format, vet, tests, build : la boucle rapide
task topo:serve    # éditeur sur le topo de démonstration (examples/demo), http://127.0.0.1:8080
task ci            # tout ce que fait la CI, avant de proposer une PR
```

`task` seul liste toutes les tâches. Les plus utiles :

| Tâche | Rôle |
|---|---|
| `task dev` | format, vet, tests, build : la boucle rapide |
| `task ci` | toutes les vérifications de la CI (et de l'exemple compilé) |
| `task build` / `task install` | binaire dans `bin/` / dans `$GOBIN` |
| `task topo:serve [TOPO=…]` | éditeur sur un topo (défaut : `examples/demo`) |
| `task topo:check` / `topo:build` / `topo:pdf` / `topo:site` | vérification et génération ; `TOPO` peut être une bibliothèque ou `<biblio>/topos/x` ; `OUT` vide : `<topo>/build` |
| `task topo:sector NAME=… [SITE=…]` | nouveau secteur |
| `task desktop:run [DIR=…]` | application de bureau (voir [desktop/README.md](desktop/README.md)) |
| `task publish:pages PAGES_REMOTE=…` / `task publish:rsync DEST=…` | publier un site à la main (voir [publication manuelle](docs/guide/publication-manuelle.md)) |
| `task release VERSION=v0.1.0` | tag, binaires multi-plateformes, release GitHub |
| `task docker:build` | images `croquis:dev` et `croquis-host:dev` |

### Cache d'images

Les photos redimensionnées sont mises en cache hors du dossier de sortie, dans le dossier de cache de l'utilisateur
(`~/.cache/topo/img` sous Linux), partagé par `build` et `serve` : un `rm -rf build` ne repart pas de zéro.
`TOPO_CACHE_DIR` choisit un autre dossier. Les images sont calculées en parallèle (8 tâches au plus) avec un budget
mémoire d'un quart de la mémoire disponible (entre 128 Mo et 1,25 Go), pour ne pas faire tomber un téléphone ;
`TOPO_IMG_WORKERS` et `TOPO_IMG_BUDGET_MB` les forcent. Le cache se purge seul (variantes inutilisées depuis 60 jours,
puis les plus anciennes au-delà de 4 Gio) ; le supprimer à la main est sans danger.

### Versionner un topo

`croquis init` et `new-topo` ne créent pas de `.gitignore`. Pour versionner un topo ou une bibliothèque à la main,
ajoutez au moins :

```
build/
.corbeille/
*.bak
```

(« Activer l'historique » dans l'éditeur, et la première publication, créent ce fichier eux-mêmes.)

### Service hébergé (`croquis-host`)

Il faut Docker en plus. Une commande lance tout : PostgreSQL et un stockage S3 (SeaweedFS) de développement, le
schéma, l'espace d'essai `demo` (le topo de démonstration) et trois comptes, puis le service.

```bash
task host:dev      # http://topos.localhost:8080 ; l'espace : http://demo.topos.localhost:8080
```

| Compte | Rôle |
|---|---|
| `admin@exemple.org` | administrateur du service, propriétaire de `demo` |
| `editeur@exemple.org` | éditeur |
| `lecteur@exemple.org` | lecteur |

Mot de passe de ces trois comptes : `topo-dev-motdepasse` (base locale seulement). Les navigateurs résolvent
`*.localhost` d'eux-mêmes. Pour travailler à deux, ouvrez le second compte dans une fenêtre privée.

| Tâche | Effet |
|---|---|
| `task host:up` / `task host:down` | démarre / arrête les conteneurs (données gardées) |
| `task host:seed` | schéma, espace et comptes d'essai (relancer ne casse rien ; `TOPO=…` : un autre topo) |
| `task host:serve` | le service seul |
| `task host:serve2` | seconde instance sur `http://topos.localhost:8090`, même base (synchronisation, présence) |
| `task host:worker` | worker de publication seul |
| `task host:cli -- …` | une commande `croquis-host` sur la base de développement (`task host:cli -- user reset editeur@exemple.org`) |
| `task host:psql` | console SQL |
| `task host:reset` | efface tout (base, S3, miroirs) |
| `task test:host` | tests du mode hébergé contre une base et un S3 jetables |

**Tout en conteneurs** (`compose.yaml`) : `task docker:dev`, c'est-à-dire `docker compose up --build --watch`. Il
lance la base, le stockage S3, l'initialisation (schéma, espace, comptes) et le service dans son image. Le service est
reconstruit et relancé à chaque modification du code Go, des thèmes ou de l'éditeur. Mêmes adresses et mêmes comptes
que `task host:dev` (n'en lancez qu'un à la fois : même port 8080). `task docker:logs` affiche les journaux ;
`docker compose --profile worker up` ajoute un worker de publication à part.

**Images** (`Dockerfile`, cibles `croquis` et `croquis-host`) : `task docker:build` les construit en local. Chaque tag `v*`
les publie sur ghcr.io en multi-architecture (`.github/workflows/docker.yml`), et la CI les construit et les essaie à
chaque poussée. `task docker:publish` pousse à la main (après `docker login`). Exemple de déploiement :
[deploy/production/](deploy/production/README.md).

Les données réelles d'un topo vivent dans un dépôt à part : le dépôt de code ne
contient que `examples/demo`, à garder petit et représentatif (il sert aux tests et à la CI).

## Organisation du travail

1. Une **issue** décrit le besoin ou le défaut (modèles fournis dans `.github/ISSUE_TEMPLATE`).
2. Une **branche** par sujet, à partir de `main` : `feat/…`, `fix/…`, `docs/…`, `chore/…`.
3. Une **pull request** vers `main` ; la CI doit être verte et une autre personne relit avant la fusion
   (fusion par « squash » : un commit par PR). Personne ne pousse directement sur `main`.
4. Toute PR qui change un comportement visible ajoute une ligne à [CHANGELOG.md](CHANGELOG.md) (« Non publié »).

## Conventions

- **Langue** : documentation, commentaires, messages d'erreur, interface et messages de commit en **français**
  (accents compris ; l'interface est traduite, voir « Traductions ») ; identifiants de code en anglais ou en français selon le paquet, comme l'existant.
- **Commits** : un titre court à l'impératif ou nominal (« Éditeur : prolonger un tracé par le pied »), préfixé du
  domaine quand c'est utile (`PDF :`, `Site :`, `Éditeur :`, `CI :`), puis un corps qui explique le pourquoi.
- **Go** : `gofmt`, `go vet` et `golangci-lint` propres ; erreurs enveloppées avec `%w` ; pas de dépendance nouvelle
  sans justification dans la PR (le binaire est autonome, sans CGO).
- **Fichiers** : toute écriture passe par `internal/safefs` (écriture atomique, confinement au dossier du topo) ;
  les fichiers YAML sont réécrits en conservant commentaires et ordre des clés (voir `internal/model/save.go`).
- **JavaScript** (éditeur et site) : sans framework ni dépendance livrée, sans `innerHTML` (éléments construits par
  `h()` / `sv()`), compatible avec la CSP stricte de l'éditeur. `task js` (ESLint + TypeScript en `checkJs`) doit
  passer ; les scripts de l'éditeur partagent une portée globale : ESLint relève leurs déclarations de premier niveau
  (`tools/js/eslint.config.mjs`), TypeScript les vérifie ensemble (`tools/js/jsconfig.json`, déclarations dans `tools/types/`). Le site
  publié garde le style ES5 (`var`).
  Sous Termux (Android), ESLint tourne mais pas TypeScript (pas de binaire natif pour Android) : `task js` s'arrête après
  ESLint ; `node --check` sur chaque fichier de `internal/editor/web/` vérifie au moins la syntaxe.
- **Traductions** : le texte français sert de clé. En Go, `i18n.T(lang, "…")` (ou `i18n.S` pour la langue du
  processus, `i18n.R(r, …)` pour celle d'une requête) et `i18n.Errorf` / `i18n.New` pour les erreurs, traduites à
  l'affichage ; en JavaScript, `tr('…')` et `trn(n, 'singulier', 'pluriel')` ; dans le HTML statique, l'attribut
  `data-t`. Les catalogues sont dans `internal/i18n/locales/<langue>/*.json` (`{"français": "traduction"}`, un
  tableau de formes pour un pluriel). `go test ./internal/i18n` échoue sur une clé manquante, inutilisée ou dont les
  paramètres diffèrent ; `I18N_DUMP=fichier.json go test ./internal/i18n -run TestKeys` écrit les clés manquantes.
  Ajouter une langue : copier `locales/en/` sous son code (`de`, `es`…), traduire les valeurs, puis
  `values-<code>/strings.xml` pour Android ; elle apparaît alors dans le choix de la langue et dans `lang`.
- **Rendus** : un calcul partagé entre PDF, site et éditeur vit une seule fois en Go (`internal/render`,
  `internal/geom`) ; l'éditeur le demande au serveur plutôt que de le refaire.
- **Format des fichiers** : une clé ou une valeur nouvelle, qu'une version plus ancienne de croquis ne saurait pas lire,
  augmente la version du format (`model.FormatVersion`) ; la marche à suivre est dans
  [docs/format.md](docs/format.md#quand-le-format-change).
- **Documentation** : une fonction visible se documente dans le guide qui la concerne ([docs/guide/](docs/guide/)),
  en phrases simples, pour quelqu'un qui grimpe plus qu'il ne code ; les détails d'implémentation vont dans
  [DESIGN.md](DESIGN.md).

## Tests

- Tout correctif arrive avec un test qui échouait avant ; toute fonctionnalité avec ses tests.
- **Recette manuelle** : [docs/recette.md](docs/recette.md), le plan de test de ce que les tests automatiques ne voient
  pas (vrais hébergeurs GitHub et Codeberg, application de bureau, site sur téléphone), avant de fusionner une branche
  qui y touche et avant une version.
- Tests de table, `t.TempDir()` pour les fichiers ; images de test fabriquées par `internal/testimg`.
- `go test -short ./...` saute les tests lents (géométrie exhaustive, navigateur). La CI exécute tout (`task test`), puis les tests rapides avec `-race` (`task test:race`).
- Mode hébergé : les tests qui demandent PostgreSQL ou S3 sont ignorés sans `TOPO_TEST_PG` / `TOPO_TEST_S3` ;
  `task test:host` les lance avec des conteneurs jetables (la CI aussi, job `host`).
- **Mise en page du PDF** : `TestPDFLayout` (`internal/render/pdf`) génère le PDF du topo de démonstration et d'un
  topo dense, puis compare le nombre de pages et les pages peu remplies à `testdata/layout.golden`. Si votre
  changement modifie la mise en page exprès : `go test ./internal/render/pdf -run TestPDFLayout -update`, relisez les
  pages (`TOPO_LAYOUT_KEEP=/tmp/pages` garde leurs images) et commitez le fichier de référence avec la PR.
- `task cover` produit `coverage.html`. La couverture est de 60 à 99 % selon les paquets (le service
  hébergé se mesure avec `task test:host`) : on ne la fait pas baisser.

## Publier une version

Une PR déplace les lignes « Non publié » du CHANGELOG sous le nouveau numéro. À sa fusion, le workflow
[release](.github/workflows/release.yml) attend la CI de `main`, puis **l'accord d'une personne** : GitHub la prévient, elle
ouvre le run et touche « Review deployments » › « publication » › « Approve and deploy ». Il crée alors le tag, les binaires
(Linux, macOS, Windows) et la release GitHub, et lance les workflows des paquets de bureau, de l'APK Android et des images
Docker. Pour une version déjà fusionnée mais pas étiquetée : onglet *Actions* › *release* › *Run workflow*. Après un échec :
« Re-run failed jobs » reprend où il s'est arrêté.

Réglage à faire une fois : Settings › Environments › *New environment* « publication », cocher « Required reviewers » et y
mettre les personnes qui peuvent publier (laisser « Prevent self-review » décoché si l'on publie seul), puis limiter
« Deployment branches » à `main`. Sans cet accord exigé, le workflow refuse de publier.

Ou depuis un ordinateur, sur `main` à jour. Le tag posé, le workflow n'a plus rien à publier : refusez sa demande d'accord
si elle est en attente.

```bash
task release VERSION=v0.2.0
```

La tâche reprend le résultat de la CI GitHub du commit (elle attend sa fin si elle tourne encore) ; sans CI GitHub
pour ce commit, ou avec `LOCAL_CI=1`, elle lance `task ci` en local. Puis elle crée le tag, construit les binaires
(Linux, macOS, Windows) et la release GitHub ; les paquets de l'application de bureau, l'APK Android et le dépôt
pacman suivent dans les workflows lancés par le tag.
Après la release, mettre à jour les liens de téléchargement de la vitrine avec `scripts/vitrine-version.py` ([vitrine/README.md](vitrine/README.md#nouvelle-version-de-croquis)). Les paquets macOS
attendent parfois longtemps un runner : ils ne retiennent pas les autres, et la vitrine garde leur version précédente.
Versionnage sémantique ; en 0.x, un changement de format YAML est permis d'une version mineure à l'autre s'il
s'accompagne d'une conversion (`croquis migrate`).

## Sécurité

Ne signalez pas une faille dans une issue publique : voir [SECURITY.md](SECURITY.md).

## Licence

En contribuant, vous acceptez que votre contribution soit publiée sous la licence du projet :
[GNU AGPL v3 ou ultérieure](LICENSE) pour le code, [MIT](themes/default/LICENSE) pour les thèmes fournis (`themes/`).
