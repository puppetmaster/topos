# topo — conception

Outil en ligne de commande pour écrire des topos d'escalade sous forme de
**données** (YAML + Markdown + photos) et produire, à partir de la même source :

- un **PDF** imprimable (rendu par Typst) ;
- un **site web statique** (HTML/CSS/JS sans framework, hébergeable n'importe où) ;
- un **éditeur local** dans le navigateur pour tracer les voies sur les photos.

Référence visuelle : `misc/bouilland.a4.paysage.pdf` (A4 paysage, photos à bords
arrondis, titres manuscrits Kalam, listes de voies en Open Sans, pastilles de
cotation colorées par niveau, ouvreur aligné à droite, filet coloré sous chaque voie).

## Principes

1. **La donnée est la source de vérité.** Les tracés ne sont plus « cuits » dans
   les photos : ce sont des points normalisés (0..1) stockés dans le YAML. On peut
   changer de photo, de couleur, de mise en page sans retoucher d'image.
2. **Simple.** Un binaire Go unique, aucun runtime JS côté build. Seule dépendance
   externe : `typst` dans le PATH pour le PDF.
3. **Extensible.** Thèmes surchargeables fichier par fichier, systèmes de cotation
   déclaratifs, rendus derrière une interface `Renderer`.
4. **Beau par défaut.** Le thème par défaut reproduit l'esprit du topo de Bouilland.

## Arborescence du dépôt

```
cmd/topo/main.go            CLI (init, new-sector, check, build, serve)
internal/model/             types, chargement YAML, validation
internal/grade/             systèmes de cotation (rang, bande de couleur)
internal/geom/              lissage Catmull-Rom -> Bézier cubiques, utilitaires
internal/imgproc/           redimensionnement JPEG (web: srcset, pdf: ≤ 300 dpi)
internal/render/            interface Renderer + contexte commun
internal/render/pdf/        génère build/pdf/data.json + appelle typst
internal/render/site/       génère build/site/ via html/template
internal/editor/            serveur HTTP de l'éditeur + API JSON (phase 2)
themes/default/             thème embarqué (go:embed)
  theme.yaml                couleurs, polices, bandes de cotation
  fonts/                    Kalam, Open Sans (OFL) — copiés dans le site et passés à typst
  typst/topo.typ            gabarit Typst principal (lit data.json)
  web/*.html.tmpl, web/assets/{style.css, topo.js}
examples/bouilland/         topo d'exemple (2 secteurs repris du PDF)
```

## Format d'un topo (projet utilisateur)

```
mon-topo/
  topo.yaml
  intro.md                  (optionnel, Markdown)
  sectors/01-petites-voies.yaml ...   (ordre = ordre alphabétique des fichiers, ou liste explicite dans topo.yaml)
  images/
```

### `topo.yaml`

```yaml
title: Bouilland
subtitle: Falaise de Côte-d'Or
date: 2025-10            # parution
lang: fr
grading: french          # french | uiaa | yds | font
theme: default           # nom embarqué ou chemin relatif vers un dossier de thème
cover: images/cover.jpg
panorama:                # image d'ensemble optionnelle (page de présentation)
  image: images/panorama.jpg
  caption: Vue d'ensemble des secteurs
location: { lat: 47.21, lon: 4.78 }   # optionnel → lien carte OSM sur le site
authors:
  - { role: Auteur, names: [Jean-Yves Salin] }
  - { role: Édition, names: [Philippe Caseiro] }
license: CC BY-NC-SA 4.0
intro: intro.md
pdf: { paper: a4, orientation: landscape }   # a4|a5 , landscape|portrait
sectors: []              # optionnel : ordre explicite (noms de fichiers)
```

### `sectors/<slug>.yaml`

```yaml
name: Les enfants rois
description: |           # Markdown, optionnel
  Petit secteur idéal pour les enfants.
approach: 5 min depuis le parking   # optionnel
orientation: S                       # optionnel
photos:
  - id: main
    file: ../images/enfants-rois.jpg
    caption: ""
    credit: ""
    overlay: full        # optionnel : full (défaut) | badges | none — voir « Superposition »
    references:          # optionnel : calques de calage, ÉDITEUR SEULEMENT (ni PDF ni site)
      - file: ../images/refs/td-ouvreur.jpg
        label: Tracé de René Hopf
        opacity: 0.5                      # 0..1, défaut 0.5
        transform: [0.0, 0.0, 1.0, 0.0]   # [dx, dy, échelle, rotation°] ; défaut identité
illustrations:           # images décoratives (comblent l'espace libre dans le PDF)
  - { file: ../images/phiphi.jpg, caption: "Phi-Phi assure", credit: "@sebrandoescalade" }
routes:
  - num: "1"             # chaîne : "2'", "21b" sont valides
    name: Turlututu
    grade: 6c+           # "?" ou absent = inconnu ; "7a+/b" accepté
    description: Petit pilier ardu.     # Markdown inline
    openers: [Luc Pillet]               # vide = « Inconnu »
    status: project                     # optionnel : project | closed
    length: 25                          # m, optionnel
    pitches:                            # optionnel (grandes voies)
      - { grade: 6a, length: 30 }
      - { grade: 6c, length: 25 }
    line:                               # optionnel : tracé sur une photo
      photo: main
      points: [[0.12, 0.95], [0.13, 0.60], [0.15, 0.20]]   # x,y normalisés, origine haut-gauche, du pied au sommet
      belays: [2]                       # indices de points = relais (marqueur rond) ; le dernier point est toujours un relais
      label: [0.11, 0.97]               # optionnel : position du numéro (défaut = 1er point)
      grade_pos: [0.12, 0.5]            # optionnel : position de la cotation (défaut = automatique)
      name: true                        # optionnel : écrire le nom de la voie le long du tracé (défaut false)
      name_at: 0.6                      # optionnel : centre du texte, fraction de la longueur du tracé ]0,1[ (défaut 0.62)
      name_side: left                   # optionnel : left (défaut) | right | on — à gauche / à droite du trait (en allant du pied au sommet), ou dessus
```

### Nom le long du tracé (`line.name`)

Comme sur les topos peints à la main, le nom de la voie peut être écrit le long de son tracé, en Kalam gras, à la couleur
de la voie, halo blanc, lu du pied vers le haut. Géométrie unique, en Go :

- `geom.OffsetAlong(segs, aspect, centre, décalage, longueurTexte)` renvoie le tronçon de courbe parallèle (polyligne
  normalisée, pas ≈ 0,008 de la largeur) ; longueurs en fraction de la **largeur** de la photo, décalage > 0 = à gauche
  quand on suit le tracé ; `geom.Length` mesure le tracé.
- `render.Layout` (`name.go`) estime la longueur du texte (`nombre de caractères × 0,0084`, corps 1,75 % de la largeur
  comme les cotations), réduit le corps (`NameScale`, mini 0,45) si le texte dépasse 80 % du tracé, borne le centre pour que
  le texte tienne, décale la ligne de base du côté voulu (les lettres s'élèvent à gauche de la ligne de base ; décalage
  recalculé si le sens est inversé) et **retourne le chemin** si le tracé part vers la gauche/le bas (texte jamais la tête
  en bas). `LineGeom` expose `NameText`, `NamePath` (ligne de base, sens de lecture), `NameScale`. Les boîtes du texte
  servent d'obstacles à `placeGrades` : les cotations glissent le long du tracé pour éviter le nom.
- Site : `<g class="name-tag" data-route data-band>` dans le SVG de la photo, avec un `<path id="name-…">` invisible et
  `<text><textPath href startOffset="50%" text-anchor="middle">` ; corps en unités du viewBox (1000 de large, même rapport
  que la photo : pas de déformation). Mêmes règles d'estompage / filtre que les tracés ; masqué avec `badges` et `none`
  (révélé pour la voie active).
- PDF : Typst n'a pas de texte sur chemin ; `topo.typ` mesure chaque lettre, la place sur `name_path` (abscisse
  curviligne, centrée) et la tourne selon la tangente (`calc.atan2`) ; halos blancs d'abord, couleur ensuite. Uniquement
  en `overlay: full`. Pas de crénage entre lettres.
- Éditeur : `/api/smooth` reçoit `name`, `name_at`, `name_side` par tracé et renvoie `name_path` (pixels) et
  `name_scale` ; le JS ne recalcule aucune géométrie. Case, côté et curseur dans le formulaire ; glisser le nom le
  déplace (projection sur le tracé affiché → `name_at`) ; annulable ; `H` le masque avec les tracés.
- `topo check` : `name_at` dans ]0,1[, `name_side` ∈ left|right|on. Sauvegarde : clés omises quand elles valent le défaut.

### Taille du texte (`text`, `text_scale`, `name_size`)

Facteurs **multiplicatifs** (pas des points), bornes `[0,3 ; 3]` (`model.MinTextScale`/`MaxTextScale`), trois niveaux :
`theme.yaml: text: {grade, name, badge}` (fusion par clé, validé par `theme.validate`), `photos[].text_scale`
(`model.TextScale`, `UnmarshalYAML` : nombre → les trois, table → clés absentes = 1, clé inconnue = erreur) et
`line.name_size` (nom seul). Effectif = thème × photo (× voie pour le nom) : `render.PhotoScales(theme, photo)`.

- `render.Layout(in, aspect, Scales)` : `Scales{Grade, Name, Badge}` (thème × photo, 0 = 1) ; `LineInput.NameSize` est le
  facteur de la voie. `gradeBox` / `badgeBox` multiplient leurs dimensions ; le nom utilise `facteur = Name × NameSize` :
  longueur estimée, réduction automatique (`nameMaxFill`, mini `nameMinScale` relatif au facteur) et écart au trait
  `nameGap × facteur` (le nom continue de toucher le tracé). `LineGeom`/`LineView` exposent `GradeScale`, `BadgeScale`,
  `NameFactor` (part utilisateur) et `NameScale` (corps relatif à `NameFontSize` = facteur × réduction auto).
- PDF : `photos[].text_scale {grade,name,badge}` et `lines[].name_factor` dans `data.json` ; `name_size` reste le corps de
  base (réduction auto comprise). `topo.typ` applique le facteur **après** les bornes de la taille de base (`gs` 8 pt…13 pt,
  nom ≥ 6 pt, pastille `bw` et sa police) : un facteur 2 double vraiment le texte.
- Site : `.photo-wrap` reçoit `--grade-scale` et `--badge-scale` (style en ligne, déjà autorisé par la CSP) ; `style.css`
  les multiplie dans `calc()` après les `clamp()` de `.grade-tag` et `.badge` (dimensions et corps). Le nom est un `<text>`
  SVG dont `font-size` (unités du viewBox, calculé côté serveur) intègre déjà le facteur.
- Éditeur : `/api/topo` renvoie `text` (défauts du thème) ; le secteur porte `photos[].text_scale` et `line.name_size`
  (GET/POST, validés) ; `/api/smooth` reçoit `text_scale` (de la photo) et `name_size` par tracé, combine avec le thème
  et renvoie `grade_scale`, `badge_scale`, `name_scale`. Le JS multiplie lui-même cotation et pastille (thème × photo)
  pour les dessiner ; le nom vient du serveur. Annulation : `text_scale` est dans l'instantané de l'historique.
- `topo check` signale chaque facteur hors bornes. Sauvegarde : `setTextScale` écrit la forme scalaire si les trois
  facteurs (arrondis à 2 décimales) sont égaux, une table sinon, retire la clé s'ils valent tous 1, laisse intact (forme et
  commentaires) un réglage inchangé ; `name_size` est omis s'il vaut 1.

### Superposition (`photos[].overlay`)

Pour une photo qui porte déjà des tracés peints, `overlay` règle ce que les rendus dessinent par-dessus
(vide = `full`, toute autre valeur est une erreur de `topo check`). Les tracés restent dans le YAML.

| valeur | PDF (Typst) | site | éditeur |
|---|---|---|---|
| `full` | tracés, relais, cotations, pastilles | idem | tout, modifiable |
| `badges` | pastilles seules | pastilles seules ; tracés masqués, révélés pour la voie active | tout (avec avertissement) |
| `none` | photo nue | rien de visible ; tracés et pastilles révélés pour la voie active | tout (avec avertissement) |

- PDF : `data.json` porte `photos[].overlay` ; c'est le gabarit qui décide quoi dessiner.
- Site : les tracés, relais, cotations et pastilles sont toujours émis dans le HTML ; `.photo-wrap` reçoit la classe
  `overlay-badges` ou `overlay-none` et le CSS les met en `visibility: hidden`, sauf `.is-active` (voie survolée,
  touchée ou ayant le focus dans la liste ; pastille survolée en `badges`) avec la logique d'estompage habituelle.
  Sans JS rien n'est visible ; les puces de bande ne rendent rien visible. L'indication « Touchez une voie… » n'apparaît que
  si le secteur a au moins un tracé.
- Éditeur : l'API porte `overlay` (GET et POST, validé côté serveur) ; les tracés sont toujours dessinés. Le raccourci
  `H` masque temporairement tracés, pastilles et cotations (état d'interface, jamais enregistré).

## Cotation et couleurs

`internal/grade` : chaque système fournit `Parse(s) (Grade, ok)` avec un **rang**
numérique comparable entre voies, et la **bande** (`"3"`, `"4"`, ... `"9"`, `"?"`).
`theme.yaml` associe une couleur à chaque bande. Défaut (inspiré du PDF) :
3 → violet clair, 4 → jaune, 5 → vert, 6 → bleu, 7 → orange, 8 → rouge, 9 → noir, ? → gris.
Les grades composés (`6b+/c`, `5c+/6a`) prennent la bande du premier.
Un projet (`status: project`) est tracé en pointillés.

## Géométrie partagée PDF / web

`internal/geom.Smooth(points) []Bezier` : spline Catmull-Rom centripète convertie
en segments cubiques, en coordonnées normalisées. Le **même** résultat alimente :

- le web : `<svg viewBox="0 0 W H">` superposé à la photo (W/H = ratio de l'image),
  chaque voie = `<path>` avec contour blanc sous le trait coloré (lisibilité sur rocher),
  pastille numérotée en bas, relais en cercles blancs ;
- le PDF : `data.json` contient les segments ; le gabarit Typst les dessine
  nativement avec `curve()` par-dessus l'image (`place`), mêmes styles.

## Rendu PDF (Typst)

`topo build --pdf` :
1. prépare `build/pdf/` : images redimensionnées (max ~3000 px de large, JPEG q85 —
   corrige le PDF de 30 Mo), `data.json` (tout le modèle résolu : couleurs, Béziers,
   textes en Markdown converti en sous-ensemble Typst : gras, italique, liens).
2. copie le gabarit du thème, lance `typst compile --font-path <theme>/fonts topo.typ out.pdf`.

Mise en page par défaut (A4 paysage) :
- couverture pleine page (photo + titre Kalam vertical comme l'original, auteurs) ;
- page de présentation : intro, panorama, liste des ouvreurs (agrégée depuis les voies),
  crédits, licence ;
- table des secteurs avec histogramme des cotations ;
- par secteur : page photo (photo arrondie, titre Kalam incrusté, tracés) puis
  liste des voies en 2 colonnes ; si ≤ ~8 voies et place disponible, photo + liste
  sur la même page ; illustrations placées dans l'espace libre ;
- index alphabétique des voies en fin de document ;
- pied de page `n/total`.

Entrée de voie : `num - Nom` (gras italique) … pastille de cotation (fond = couleur
de bande, texte blanc/noir selon contraste) ; description ; ouvreurs alignés à droite
en italique ; filet de 1 pt de la couleur de bande.

## Site web statique

`topo build --site` → `build/site/` :
- `index.html` : couverture plein écran, intro, panorama, cartes des secteurs
  (vignette, nombre de voies, mini-histogramme), lien carte ;
- `secteurs/<slug>.html` : photo + overlay SVG interactif ; liste des voies.
  Survol/tap d'une voie dans la liste ↔ mise en évidence du tracé (les autres
  s'estompent) et inversement ; filtre par bande de cotation ; lien direct
  `#voie-12` ; navigation secteur précédent/suivant ;
- `voies.html` : index de toutes les voies, recherche instantanée et tri ;
- images responsives (`srcset` 800/1600/2400 px), `loading=lazy` ;
- mobile d'abord, mode sombre automatique, CSS d'impression ;
- aucun framework, `topo.js` < 10 Ko, fonctionne sans JS (tracés statiques visibles).

## Éditeur (phase 2)

`topo serve [dir]` : serveur local (éditeur sur 127.0.0.1:8080) qui
- sert le site reconstruit à chaque modification (watch fichiers, rechargement auto) sur un second port (8081,
  autre origine : le JavaScript du thème ne peut pas appeler l'API d'écriture) ;
- `/edit` : choix du secteur → photo en grand, liste des voies à côté.
  Sélectionner une voie, cliquer sur la photo pour ajouter des points (du pied
  au sommet), glisser pour déplacer, clic droit/Suppr pour retirer, `R` marquer
  relais, déplacer la pastille ; formulaire pour les champs de la voie ; ajout
  de voie ; images de référence superposées pour tracer d'après le dessin
  d'un autre ouvreur (calage manuel ou sur 2 points, `internal/geom/align.go`) ;
  annuler (Ctrl+Z) ; enregistrer → réécrit le YAML du secteur en
  préservant au mieux l'ordre et les commentaires (yaml.v3 `Node`).

## Commandes

```
topo init <dir>                 squelette de topo
topo new-sector <dir> <nom>     nouveau fichier secteur
topo check [dir]                validation : numéros en double, images manquantes,
                                cotations illisibles, points hors [0,1], photo inconnue
topo build [dir] [--pdf] [--site] [-o build]   (par défaut les deux)
topo serve [dir] [--addr]       éditeur + aperçu (phase 2)
```

## Extensibilité

- **Thèmes** : `theme: ./mon-theme` ; tout fichier absent du thème utilisateur
  est pris dans le thème embarqué (surcharge fichier par fichier).
- **Cotations** : ajouter un système = un fichier dans `internal/grade`
  implémentant l'interface `System`.
- **Sorties** : `render.Renderer { Name() string; Render(ctx, *model.Topo, outDir) error }`
  — un futur rendu (EPUB, JSON public, carte…) s'ajoute sans toucher au reste.
