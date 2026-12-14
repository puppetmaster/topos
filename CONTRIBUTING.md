# Contribuer à topo

Ce guide s'adresse aux développeurs. Le [README](README.md) décrit l'usage (format des topos, éditeur, publication),
[docs/architecture.md](docs/architecture.md) la structure du code et [DESIGN.md](DESIGN.md) la spécification détaillée
de chaque fonctionnalité.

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

`task` seul liste toutes les tâches.

### Service hébergé (`topo-host`)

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
| `task host:cli -- …` | une commande `topo-host` sur la base de développement (`task host:cli -- user reset editeur@exemple.org`) |
| `task host:psql` | console SQL |
| `task host:reset` | efface tout (base, S3, miroirs) |
| `task test:host` | tests du mode hébergé contre une base et un S3 jetables |

**Tout en conteneurs** (`compose.yaml`) : `task docker:dev`, c'est-à-dire `docker compose up --build --watch`. Il
lance la base, le stockage S3, l'initialisation (schéma, espace, comptes) et le service dans son image. Le service est
reconstruit et relancé à chaque modification du code Go, des thèmes ou de l'éditeur. Mêmes adresses et mêmes comptes
que `task host:dev` (n'en lancez qu'un à la fois : même port 8080). `task docker:logs` affiche les journaux ;
`docker compose --profile worker up` ajoute un worker de publication à part.

**Images** (`Dockerfile`, cibles `topo` et `topo-host`) : `task docker:build` les construit en local. Chaque tag `v*`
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
  (accents compris) ; identifiants de code en anglais ou en français selon le paquet, comme l'existant.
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
- **Rendus** : un calcul partagé entre PDF, site et éditeur vit une seule fois en Go (`internal/render`,
  `internal/geom`) ; l'éditeur le demande au serveur plutôt que de le refaire.

## Tests

- Tout correctif arrive avec un test qui échouait avant ; toute fonctionnalité avec ses tests.
- **Recette manuelle** : [docs/recette.md](docs/recette.md), le plan de test de ce que les tests automatiques ne voient
  pas (vrais hébergeurs GitHub et Codeberg, application de bureau, site sur téléphone), avant de fusionner une branche
  qui y touche et avant une version.
- Tests de table, `t.TempDir()` pour les fichiers ; images de test fabriquées par `internal/testimg`.
- `go test -short ./...` saute les tests lents (géométrie exhaustive, navigateur) ; la CI exécute tout, avec `-race`.
- Mode hébergé : les tests qui demandent PostgreSQL ou S3 sont ignorés sans `TOPO_TEST_PG` / `TOPO_TEST_S3` ;
  `task test:host` les lance avec des conteneurs jetables.
- **Mise en page du PDF** : `TestPDFLayout` (`internal/render/pdf`) génère le PDF du topo de démonstration et d'un
  topo dense, puis compare le nombre de pages et les pages peu remplies à `testdata/layout.golden`. Si votre
  changement modifie la mise en page exprès : `go test ./internal/render/pdf -run TestPDFLayout -update`, relisez les
  pages (`TOPO_LAYOUT_KEEP=/tmp/pages` garde leurs images) et commitez le fichier de référence avec la PR.
- `task cover` produit `coverage.html`. La couverture est de 70 à 99 % selon les paquets : on ne la fait pas baisser.

## Publier une version

Sur `main` à jour, CI verte, après avoir déplacé les lignes « Non publié » du CHANGELOG sous le nouveau numéro :

```bash
task release VERSION=v0.2.0
```

La tâche relance `task ci`, crée le tag, construit les binaires (Linux, macOS, Windows) et la release GitHub.
Versionnage sémantique ; en 0.x, un changement de format YAML est permis d'une version mineure à l'autre s'il
s'accompagne d'une conversion (`topo migrate`).

## Sécurité

Ne signalez pas une faille dans une issue publique : voir [SECURITY.md](SECURITY.md).

## Licence

En contribuant, vous acceptez que votre contribution soit publiée sous la licence du projet :
[GNU AGPL v3 ou ultérieure](LICENSE) pour le code, [MIT](themes/default/LICENSE) pour le thème par défaut.
