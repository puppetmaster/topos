# topo

Écrivez vos topos d'escalade comme des **données** (YAML + Markdown + photos) et générez
un **PDF** (via [Typst](https://typst.app)) et un **site web statique** à partir de la même source.
Spécification complète : [DESIGN.md](DESIGN.md).

## Installation

```sh
go install github.com/puppetmaster/topos/cmd/topo@latest   # ou : go build -o topo ./cmd/topo
```
Pour le PDF, `typst` (≥ 0.13) doit être dans le `PATH`. Les polices (Kalam, Open Sans, licence OFL) sont embarquées.

## Démarrage rapide

```sh
topo init mon-topo                 # squelette
topo new-sector mon-topo "Petit mur"
topo check mon-topo                # valide numéros, images, cotations, points
topo build mon-topo                # -> mon-topo/build/pdf/<slug>.pdf et mon-topo/build/site/
topo build mon-topo --site -o /tmp/out
```
Exemple complet : `go run ./cmd/topo build examples/bouilland` (ouvrez `build/site/index.html`, aucun serveur requis).
Pour tracer les voies à la souris : `topo serve` (voir « Éditeur » ci-dessous).

## Éditeur et aperçu : `topo serve`

```sh
topo serve mon-topo                       # http://127.0.0.1:8080/ (aperçu) et /edit (éditeur)
topo serve mon-topo --addr 127.0.0.1:9000 --pdf   # --pdf : reconstruit aussi le PDF (/topo.pdf, typst requis)
```
- **Aperçu** : le site est reconstruit à chaque modification d'un fichier du topo (surveillance toutes les
  500 ms, `build/` ignoré) et les pages ouvertes se rechargent seules.
- **Éditeur** (`/edit`) : choisir un secteur, puis photo en grand à gauche, voies à droite (pastille de
  cotation, repère « ∅ » si la voie n'a pas de tracé), formulaire de la voie sélectionnée (num, nom, cotation,
  description, ouvreurs, statut, longueur), ajout / suppression / déplacement de voies, nom et description du
  secteur, ajout d'une photo (`+ Photo`, JPEG/PNG, copiée dans `images/`). Les tracés sont lissés par le serveur
  avec le même code que le PDF et le site.
- **Enregistrer** (`Ctrl+S`) réécrit le YAML du secteur en conservant au mieux l'ordre des clés, les
  commentaires et les champs non édités ; points écrits sur une ligne, arrondis à 4 décimales. Écriture atomique,
  ancienne version gardée dans `<secteur>.yaml.bak`. Si le fichier a changé sur le disque depuis son chargement,
  l'enregistrement est refusé et l'éditeur propose de recharger. Un avertissement apparaît si l'on quitte avec des
  modifications non enregistrées.
- **Sécurité** : écoute sur 127.0.0.1 par défaut, sans authentification (ne pas exposer sur un réseau) ; seuls
  les YAML de secteurs et `images/` sont écrits, tout chemin sortant du dossier du topo est refusé.

| Raccourci | Action |
|---|---|
| clic sur la photo | ajouter un point (du pied au sommet) à la voie sélectionnée |
| `Maj`+clic | insérer un point sur le segment le plus proche |
| glisser un point / la pastille | déplacer le point / le numéro (`label`) |
| clic droit, `Suppr`, `←` (retour arrière) | retirer le point survolé ou sélectionné |
| `B` | relais oui/non sur le point survolé ou sélectionné |
| numéro puis `Entrée` | sélectionner une voie ; `↑`/`↓` : voie précédente/suivante |
| `Alt`+clic sur un tracé | sélectionner cette voie |
| `Échap` | désélectionner (point, puis voie) |
| molette ; `Espace`+glisser ou bouton du milieu | zoom ; déplacement de la photo |
| `F`, `+`, `-` | ajuster, zoomer, dézoomer |
| `Ctrl+Z`, `Ctrl+Maj+Z` | annuler, rétablir (historique de la session) |
| `Ctrl+S` | enregistrer |
| `?` | aide des raccourcis |

## Format

```
mon-topo/ topo.yaml  intro.md  sectors/01-xxx.yaml  images/
```
- `topo.yaml` : titre, cotation (`french|uiaa|yds|font`), thème, couverture, panorama, crédits, licence,
  `cover_title: false` si l'image de couverture contient déjà son titre.
- `sectors/*.yaml` : photos, illustrations, voies. Une voie porte un tracé `line` : points normalisés
  (0..1, origine en haut à gauche, du pied au sommet), `belays` (relais), `label` (position du numéro).
  Une photo avec `no_title: true` n'a pas de titre incrusté (PDF).
- Les tracés sont lissés (Catmull-Rom centripète) et identiques dans le PDF et le site.

## Thèmes

`theme: ./mon-theme` : tout fichier absent est repris du thème embarqué (`themes/default`).
Fichiers surchargeables : `theme.yaml` (couleurs par bande, polices), `typst/topo.typ` (PDF),
`web/*.html.tmpl`, `web/assets/style.css`, `web/assets/topo.js`, `fonts/*`.
Le plus simple : copier `themes/default` et ne garder que ce que l'on modifie.

## Développement

Les tâches courantes passent par [Task](https://taskfile.dev) (`task` pour la liste complète) :

| Tâche | Rôle |
|---|---|
| `task dev` | format, vet, tests, build — boucle rapide |
| `task ci` | toutes les vérifications + génération de l'exemple |
| `task build` / `task install` | binaire dans `bin/` / dans `$GOBIN` |
| `task topo:serve [TOPO=…]` | éditeur + aperçu (défaut : `examples/bouilland`) |
| `task topo:build` / `topo:pdf` / `topo:site` | génération |
| `task publish:pages` | publie le site du topo sur la branche `gh-pages` |
| `task publish:rsync DEST=user@hote:/chemin` | publie le site sur un serveur |
| `task release VERSION=v0.1.0` | tag, binaires multi-plateformes, release GitHub |

Images redimensionnées mises en cache dans `build/.cache`.
