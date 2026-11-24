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
      belays: [2, {at: 5, type: rappel}] # relais intermédiaires : entier (type par défaut) ou {at, type}
      nodes:                            # optionnel : nœuds à poignées (voir « Nœuds à poignées ») ; absent = tous auto
        - {at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10]}
      top: moulinette                   # optionnel : type du dernier point (toujours un relais)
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

### Relais typés (`line.belays`, `line.top`, `belay.default`)

Paquet `internal/belay` : source unique des 8 types (`relais`, `moulinette`, `rappel`, `chaine`, `non_relie`,
`arbre`, `sommet`, `a_equiper`), de leurs libellés de légende (fr/en) et des symboles SVG (boîte 24 × 24, trait
`#222`, fond blanc, attributs de présentation seuls : rien à autoriser côté CSP). Le site inclut en ligne les
`<symbol>` des types utilisés (`<use href="#bel-…">`) ; l'éditeur les lit dans `/_edit/belays.svg` (généré par le
même code) ; le gabarit Typst redessine les mêmes formes avec `circle`/`polygon`/`curve` (aucune police, sauf la
lettre « R »).

- Modèle : `model.Belay{At, Type}` (YAML : entier ou `{at, type}` ; réécrit en entier quand le type est vide, donc
  les anciens fichiers restent inchangés) ; `Line.Top`. `Type` vide = `belay.default` du thème (`relais`), résolu
  au rendu par `render.ResolveRelays` : le dernier point prend `top`, sinon le type d'un relais écrit sur ce point,
  sinon le défaut. `Check` : type inconnu, indice hors des points, doublon.
- Rendu : `Layout` renvoie des `Relay{Pos, Type}` par tracé ; leur boîte (`relaySize` × facteur `badge`) est un
  obstacle du placement des cotations. `LegendTypes` donne les types à légender (rien si seul `relais` est
  utilisé) ; `data.json` porte `relays[{x,y,type}]` et `legend[{type,label}]` (vide hors `overlay: full`).
- PDF : légende centrée sous la photo, dans la zone de légende ; sa hauteur (`legend-h`) est réservée dans les
  trois dispositions (photo + liste, photo seule, photos suivantes). Site : `<ul class="belay-legend">` sous la
  figure, absente hors `overlay: full`.
- Éditeur : `B` bascule le relais, `Maj+B` fait défiler les types (le défaut du thème s'écrit « vide »), liste
  « Type de relais » pour un relais ou le dernier point ; le thème se règle dans la page Apparence
  (`overrides.belay.default`). Tout passe par l'historique et `Ctrl+S`, l'aperçu PDF suit.

### Nœuds à poignées (`line.nodes`)

Un tracé est lissé par Catmull-Rom ; chaque point peut en plus recevoir des **poignées** de Bézier, comme dans un
éditeur vectoriel. `points` ne change pas ; `nodes` est une liste facultative (modèle : `belays`) :

```yaml
line:
  points: [[0.12, 0.95], [0.13, 0.60], [0.15, 0.20]]
  nodes:
    - {at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10]}
```

- `at` : indice du point (dans `points`, doublons compris). `type` : `smooth` (poignées alignées, longueurs libres),
  `symmetric` (alignées, même longueur), `corner` (indépendantes). Pas d'entrée = nœud **auto** : tangente
  Catmull-Rom actuelle, calculée sur les positions voisines (non modifiée par les poignées des voisins). `auto`
  n'est pas une valeur écrite.
- `in` (côté point précédent) et `out` (côté point suivant) : décalages **relatifs** au nœud, en coordonnées
  normalisées (x fraction de la largeur, y fraction de la hauteur). Point de contrôle = nœud + décalage. Nœud
  intérieur `smooth`/`symmetric` : `in` et `out` obligatoires. Premier nœud : seul `out` sert ; dernier : seul `in`
  (l'autre est toléré, ignoré au rendu, conservé à l'enregistrement). `corner` : poignées facultatives ; absente =
  point de contrôle confondu avec le nœud (deux `corner` sans poignées voisins donnent un segment droit).
- Calcul (`geom.SmoothNodes`) : pour le segment i → i+1, `C1` = point i + `out` si le nœud i impose `out`, sinon
  la valeur Catmull-Rom ; `C2` = point i+1 + `in` si le nœud i+1 impose `in`. Le calcul applique les poignées telles
  quelles : alignement et longueurs ne sont jamais corrigés au rendu. Une poignée absente d'un nœud `smooth` ou
  `symmetric` retombe sur l'auto ; sur un `corner` elle est nulle. Une poignée non finie est ignorée. Les poignées
  sont converties en pixels (x × aspect) comme les positions : résultat identique bit à bit à l'ancien lissage sans nœud
  (test `TestSmoothNodesSansNoeudIdentique`). `Length`, `PointAlong`, `OffsetAlong` échantillonnent la courbe : une
  tangente nulle ou une boucle donne des échantillons confondus (gérés), jamais de NaN.
- **Points fusionnés** : les points consécutifs identiques (distance pixels ≤ 1e-9) sont fusionnés pour le lissage.
  Règle : les indices de `nodes` restent ceux de `points` d'origine ; un groupe de points fusionnés prend le premier
  nœud défini parmi ses indices (le plus petit), les autres sont ignorés. `geom.Spans` donne, par segment, `From` =
  dernier indice du groupe de départ et `To` = premier du groupe d'arrivée (`To == From+1` sans doublon).
- `Check` (`model.CheckNodes`) : erreurs : indice hors des points ou en double, type inconnu, poignée obligatoire
  manquante, valeur non finie ou |v| > 1. Avertissements : `smooth`/`symmetric` aux poignées non colinéaires et
  opposées (écart > ≈ 3° et > 3e-4 de largeur), `symmetric` aux longueurs différentes (> 2 % et > 3e-4), mesurés en
  pixels (aspect de la photo : `Photo.Width/Height`) ; ces deux contrôles sont omis si les dimensions de la photo sont
  inconnues.
- `save.go` : `setNodes`, style flux, 4 décimales, triés par indice ; liste inchangée (aux arrondis près) = nœud YAML non
  touché (commentaires gardés) ; `[]` retire la clé ; `nil` ne touche pas à la clé existante (client qui ignore les
  nœuds) mais refuse (`InvalidError`, 400) un enregistrement dont les points n'ont plus de place pour un nœud existant.
- Rendu : `render.LineInput.Nodes` → `Layout` → `LineView.Segs` : PDF, site et éditeur en profitent ; `render.GeomNodes`
  convertit le modèle en nœuds de géométrie.
- API éditeur : voir « API éditeur : nœuds », plus bas.

#### API éditeur : nœuds

`GET /api/sector/{slug}` : chaque `routes[].line` porte `"nodes"` (toujours une liste, `[]` sans nœud) :

```json
"line": {"photo":"p1","points":[[0.1,0.9],[0.2,0.5],[0.3,0.2]],"belays":[],
  "nodes":[{"at":1,"type":"smooth","in":[0.01,0.08],"out":[-0.01,-0.1]},{"at":2,"type":"corner","in":null,"out":null}], ...}
```

`POST /api/sector/{slug}` : même forme. `nodes` absent ou `null` = ne pas toucher aux nœuds du fichier ; `[]` = les
retirer. Erreurs 400 : plus de nœuds que de points, `at` hors des points ou en double, type inconnu, poignée
obligatoire manquante, valeur non finie ou |v| > 1. Les nœuds doivent suivre les points : un client qui insère ou
supprime des points DOIT renuméroter `nodes`. L'éditeur web (étape 2) renumérote `nodes` dans `insertPoint`/`removePoint` et envoie toujours la liste. Le serveur ne déplace, n'insère
ni ne supprime jamais de points de lui-même (le retrait d'une photo est refusé tant qu'un tracé s'y trouve) : pas de
nœud orphelin créé côté serveur.

`POST /api/smooth` : chaque élément de `lines` accepte en plus `"nodes": [ … ]` (même forme, optionnel ; mêmes
validations, `at` relatif au tableau `points` envoyé). La réponse, par `key`, gagne `segs` :

```json
{"a": {"d":"M100.00 450.00 C…", "grade_pos":[0.3,0.5], "grade_scale":1, "badge_scale":1,
  "segs":[{"from":0,"to":1,"p0":[0.1,0.9],"c1":[0.13,0.85],"c2":[0.28,0.65],"p1":[0.3,0.6]}, …]}}
```

`segs` : segments de Bézier **effectifs** (poignées imposées ou auto), coordonnées normalisées arrondies à 1e-6, dans
l'ordre du tracé ; `d` en est la version SVG en pixels. Les poignées d'un nœud auto se lisent donc dans `segs` :
`out` = `c1 - p0` du segment qui part du point, `in` = `c2 - p1` du segment qui y arrive. `from`/`to` : indices dans
`points` des extrémités. Sans doublon `to = from+1` et `segs[k]` va du point k au point k+1. Avec des points
consécutifs identiques fusionnés (ex. points 1 et 2 confondus : 4 points distincts → 3 segments), `from` est le dernier
indice du groupe de départ et `to` le premier du groupe d'arrivée (ex. `{0,1}`, `{2,3}`, `{3,4}`). Pour insérer un
point par de Casteljau sur `segs[k]` : scinder le segment à t, insérer le nouveau point à l'indice `to`, puis
renuméroter les `nodes` dont `at >= to` ; le nœud de l'extrémité de départ reçoit comme `out` la moitié de segment
gauche, celui d'arrivée comme `in` la moitié droite (poignées figées par la scission). Un client qui n'envoie pas
`nodes` obtient un tracé tout auto, comme avant.

#### Interface éditeur : nœuds (étape 2, `edit.js`, `edit.css`)

- **Un seul couple de fonctions** modifie les points : `insertPoint(l, at, p)` et `removePoint(l, i)` renumérotent
  `belays` et `nodes`, puis `normalizeNodes` garantit l'invariant du serveur (nœud intérieur smooth/symmetric : `in` et
  `out` ; premier : `out` ; dernier : `in`) : une poignée manquante est complétée (opposée de l'autre côté, longueur égale
  pour `symmetric`, tiers de la distance au voisin pour `smooth`, à défaut tangente du voisinage). Moins de deux
  points : plus de nœud. Clic en fin de tracé, Maj+clic, insertion sur la courbe, clic droit, Suppr passent tous par là.
- **Segments effectifs** : `ensurePaths` demande `/api/smooth` avec les `nodes` de chaque voie ; `freshSegs(r)` renvoie
  `segs` seulement si la clé de la ligne (points + nœuds) n'a pas changé depuis la requête, sinon `segsOf(r)` les redemande
  (une requête, une voie). Les poignées d'un nœud auto, l'insertion sur la courbe et le gel des poignées au changement de
  type en dépendent.
- **Poignées** : seul le nœud sélectionné (`S.selPt`) de la voie sélectionnée en montre, dans une couche au-dessus des
  cotations ; taille d'écran constante (k = 1/zoom), zone de prise de 20 px, réduite pour une poignée très courte afin
  de ne jamais recouvrir le point (zoomer la sépare). Priorité de prise : poignée > point > pastille/cotation > tracé > fond.
  Le marqueur du point suit le type ; sur un relais, une petite marque s'ajoute au symbole.
- **Glisser une poignée** : alignements calculés en pixels (S.W, S.H), bornes |v| ≤ 1, 4 décimales, une entrée d'annulation.
  Pendant le glisser aucune requête : la courbe vient d'une copie des `segs` modifiée localement (`S.local`, valable tant
  que la clé de la ligne ne change pas) ; une réponse du serveur arrivant pendant le glisser est ignorée, une seule requête
  part au relâchement.
- **Type** (`nodeFor`) : auto → autre type fige les poignées effectives (la forme ne change pas) ; symétrique moyenne
  les longueurs ; lisse aligne sur `out` ; angle garde les valeurs ; auto supprime l'entrée ; « Retirer les poignées » =
  angle sans poignée. Raccourci `N` / `Maj+N` (libre : `S`, `Z`, `Y`, `P`, `B`, `G`, `F`, `H`, `V`, `A`, `C` sont pris).
- **Insertion sans déformation** (Maj+clic à moins de 14 px écran de la courbe) : de Casteljau sur le segment `segs[k]`
  le plus proche (normalisé : l'opération est affine, l'aspect ne compte pas). Nouveau point à l'indice `to`, nœud lisse
  `in = D − P`, `out = E − P` ; voisin de départ `out = A − p0`, voisin d'arrivée `in = C − p1` (A…E : points
  intermédiaires de Casteljau). Voisin auto → lisse avec l'autre poignée figée ; symétrique → lisse ; angle reste angle.
  Écart mesuré avec la courbe d'origine < 1e-4 en normalisé. Loin de la courbe : insertion sur le segment de polyligne.
- Barre sous la photo : `.nodegrp` (boutons à `aria-pressed`, icônes seules, libellés si la place ≥ 1000 px), repliée sur
  sa propre ligne (réservée) quand la zone photo fait moins de 560 px (aperçu PDF ouvert).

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

`internal/geom.SmoothNodes(points, nodes, aspect) []Bezier` (`Smooth`/`SmoothAspect` = sans nœud) : spline
Catmull-Rom centripète convertie en segments cubiques, en coordonnées normalisées, calculée dans l'espace pixels
(x × aspect). Les points de contrôle imposés par des nœuds à poignées remplacent ceux du Catmull-Rom (voir
« Nœuds à poignées »). Le **même** résultat alimente :

- le web : `<svg viewBox="0 0 W H">` superposé à la photo (W/H = ratio de l'image),
  chaque voie = `<path>` avec contour blanc sous le trait coloré (lisibilité sur rocher),
  pastille numérotée en bas, relais en symboles selon leur type ;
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

Périmètre (`render.Context.PDFScope`, champ `scope` de `data.json`, absent pour un build complet) : `front`
(couverture, présentation, crédits ; la table des secteurs sans numéros de page), `sector:<slug>` (les pages de ce
secteur) ou `sample` (le secteur le plus représentatif : photo portant des tracés et le plus de bandes). Le gabarit lit
`data.at("scope", default: "")` : vide = document complet inchangé ; sinon couverture / présentation / crédits
(`show-front`), pages de secteurs (`show-sectors`) et index (`show-index`) sont activés à la carte et le pied de page
est « aperçu » (pas de total). `pdf.BuildData` n'écrit alors que les images utiles. `render.Context.PreviewPPI > 0`
rend des PNG (`typst compile --format png --ppi N --pages 1-12 p-{0p}.png`, numéros complétés au nombre de chiffres du
total) au lieu d'un PDF, images redimensionnées à 1800 px ; mêmes options hors-ligne et même délai que le PDF.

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
  infobulle de voie (`div.route-tip` créée par `topo.js`, clone de la fiche `li.route`, libellés via `data-see-in-list` sur
  `main`) : souris = survol, tactile = appui court (`pointer*`, appui long 450 ms / tolérance 10 px = épingle + défilement,
  clic suivant neutralisé), clavier = focus-visible + Échap ; chaque `g.line` porte un `path.hit` invisible de 22 px ;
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
  relais, déplacer la pastille ; formulaire pour les champs de la voie (dont les
  longueurs `pitches`, chaque cotation colorée par `/api/grade`) ; ajout
  de voie ; images de référence superposées pour tracer d'après le dessin
  d'un autre ouvreur (calage manuel ou sur 2 points, `internal/geom/align.go`) ;
  annuler (Ctrl+Z) ; enregistrer → réécrit le YAML du secteur en
  préservant au mieux l'ordre et les commentaires (yaml.v3 `Node`).

### Édition complète d'un secteur (étape 1)

Principe : **tout ce que le YAML d'un secteur sait faire s'édite dans `/edit`**.

- *Brouillon* (annulable, enregistré par `POST /api/sector/{slug}`, `model.SaveSector`) : `name`, `description`,
  `approach`, `orientation`, photos (`caption`, `credit`, `no_title`, ordre, retrait), illustrations (liste complète),
  longueurs des voies. Les champs sont des pointeurs / absents = « ne pas toucher » : un client qui n'envoie pas un
  champ ne l'efface jamais. Ordre et retrait des photos : `photo_order` = photos à garder dans l'ordre ; le modèle refuse
  (`lineRef`) tout enregistrement qui laisserait une voie tracée sur une photo retirée. Les nœuds YAML sont réutilisés
  par position d'origine (`orig`) : commentaires et champs inconnus survivent aux réordonnancements.
- *Envois d'images* (`POST /api/sector/{slug}/photo`, multipart, mêmes plafonds `imgproc`, noms réservés par `O_EXCL`,
  écriture `safefs`) : `kind` = `photo` (ajout immédiat au YAML), `replace` (+`photo=<id>` : nouveau fichier, le YAML
  pointe dessus, l'ancien reste), `reference` et `illustration` (fichier seul ; le client l'ajoute au brouillon).
- *Gestion des secteurs* (`internal/editor/sectors_api.go`, actions immédiates, confirmées côté client, refusées côté
  client tant que le secteur courant est modifié) : `POST /api/sectors` (création, `model.CreateSector`, partagé avec
  `topo new-sector`), `POST /api/sectors/order` et `POST /api/sector/{slug}/delete` (corbeille `<topo>/.corbeille/`,
  `model.TrashSector`, le nom exact du secteur est exigé). L'ordre vit dans `sectors:` de `topo.yaml`
  (`model.SaveTopoOrder` : édition `yaml.Node`, `.bak`, écriture atomique, conflit par date de modification
  `topo_mtime`) ; création/suppression tiennent la liste à jour si elle existe. Tout passe par le verrou de `topo.yaml`.
- *Composants communs* (`edit.js`, avant les pages) : `appHeader()` construit l'en-tête de **toutes** les pages (marque,
  onglets, contrôles de la page, état, annuler/rétablir, voir le site, aperçu PDF, enregistrer, aide) ; `ibtn()`/`ilink()`
  font des boutons icône + libellé dont le libellé se replie par *container query* sur la largeur de l'en-tête
  (classes `c1`…`c4`, `.appbar` dans `edit.css`) ; `statusEl()`/`setStatus()` l'indicateur d'état ; `kebab()` le menu ⋯ ;
  `toggleHelp()` l'aide, commune à toutes les pages (`HELP_COMMON`, complétée par `HELP_SECTOR` sur un secteur). Les
  pages à défilement utilisent `.shell` > `.pagescroll` > `.pagewrap` (largeur maximale commune, 88 rem). Éditeur de secteur :
  barre sous la photo (`.stagebar`), colonne de droite en onglets ARIA (`showTab`, `TABS`), onglet Voies = liste
  filtrable (`visibleRoutes`) ou fiche (`syncRoutesView`). Jetons d'espacement `--s1…--s6`, rayons `--r-sm/--r/--radius`,
  hauteurs `--ctl-h`; couleurs de texte sur fond d'alerte `--on-danger/--on-warn` (contraste vérifié clair et sombre).
- *Navigation* : `NAV` / `PAGES` dans `edit.js`. Une page = une entrée de `NAV` + une fonction dans `PAGES['_nom']`
  (URL `/edit/_nom`, préfixe `_` réservé : jamais un identifiant de secteur).

### Page « Topo » (étape 2)

- *Lecture* `GET /api/topo/meta` (valeurs effectives, `topo_mtime`, `intro.mtime`, ouvreurs agrégés par
  `Topo.OpenerCounts`, listes de choix) ; *écriture* `POST /api/topo` (JSON strict, champs inconnus refusés, état complet de
  la page) → `model.SaveTopo` : arbre `yaml.Node`, mêmes règles que le chargement (`TopoEdit.validate`, `Check`),
  valeur vide ou par défaut = clé retirée, valeur effective inchangée = nœud intact, rien n'est réécrit si rien n'a changé.
  Images (`cover`, `panorama.image`) : contrôlées sur le disque (`safefs.Resolve`, extension, plafonds `imgproc`) seulement
  si elles changent. L'introduction passe par le même appel (`IntroEdit`) : tout est validé avant la première écriture,
  puis fichier d'introduction, puis `topo.yaml` ; `writeBytes` (temporaire + renommage, `.bak`) ne suit aucun lien et un
  lien symbolique comme fichier d'introduction est refusé ; `intro:` absent → `intro.md` (ou `intro-2.md`…) créé avec la clé.
- *Erreurs* : `model.InvalidError` (donnée refusée) → 400 avec le message français ; `ErrConflict` → 409 ; le reste 500
  (`apiWriteError`, pour tous les enregistrements).
- *API annexes* : `GET /api/images` (niveau supérieur de `images/` seulement, fichiers ordinaires, lu par `os.Root`),
  `POST /api/topo/upload` (`kind` = cover | panorama ; même `readImageUpload`, plafonds et réservation de nom que les
  photos de secteur ; le YAML n'est pas touché), `GET /media/…?w=N` (vignette via le cache d'images),
  `GET /api/topo/grading-impact?grading=` (essai à blanc), `GET /api/license?l=` (`model.LicenseURL`, source unique du PDF,
  du site et de l'éditeur), `POST /api/markdown`.
- *Aperçu Markdown* : `site.MarkdownTree` analyse avec **le même goldmark et la même politique de liens** que le site, puis
  renvoie un arbre JSON à types fermés (`MDNode` : p, h, ul, ol, li, bq, pre, hr, br, t, em, strong, code, a). Jamais de
  HTML : le client construit ses éléments (`h()`), le HTML brut est supprimé, les images deviennent leur texte alternatif,
  seuls http, https et mailto deviennent des liens (`rel="noopener noreferrer"`), un lien relatif n'est qu'une indication.
  Différence connue : le PDF (mdtypst) affiche le HTML brut comme texte, le site et l'aperçu le suppriment.
- *Ajouter une page* (étape 3, thème) : un fichier `web/<page>.js` chargé après `edit.js` dans `edit.html`, qui fait
  `PAGES['_nom'] = async () => …` de façon synchrone ; une entrée dans `NAV` ; lecture `GET` JSON, écriture `POST` `jsonOnly`
  avec les mtimes en chaînes (409 → bandeau « Recharger ») ; modèle d'état : `F` + instantanés JSON (annuler/rétablir),
  `mount()` pour re-rendre une carte seule, aucune donnée du serveur dans `innerHTML`.

### Page « Apparence » (étape 3)

- *Cibles* (`theme.Resolve`) : `embedded` (thème `default` : la première sauvegarde crée `<topo>/theme/theme.yaml` puis règle
  `theme: theme`), `local` (dossier du thème dans le topo, sans lien symbolique, `theme.yaml` modifié sur place),
  `external` (lecture seule : hors du topo, thème embarqué autre que `default`, lien symbolique). Le thème embarqué et tout
  chemin hors du topo ne sont jamais écrits ; un `theme/theme.yaml` déjà présent mais non déclaré n'est pas écrasé (400).
- *Lecture* `GET /api/theme` : thème effectif (`theme.Load`, cache du serveur), valeurs par défaut, clés surchargées
  (`theme.ReadOverridden`, lecture par `os.Root`), bandes du système de cotation + « ? » avec une cotation d'exemple,
  familles de polices (`Theme.FontFaces` : nom lu dans la table `name` du TTF/OTF, lecture bornée), `mode`, `topo_mtime`,
  `theme_mtime`. `GET /api/theme/font/{name}` sert les polices reconnues du thème (aperçus ; `font-src 'self'`, objets `FontFace`
  sous des noms internes : aucun style en ligne, aucun `innerHTML`).
- *Écriture* `POST /api/theme` (`jsonOnly` + Origin, JSON strict) `{mode, topo_mtime, theme_mtime, overrides}` ; `overrides` =
  `model.ThemeOverrides` (`colors`, `bands`, `text`, `fonts`) ; clé absente = intacte, `null` = surcharge retirée. `theme.Save`
  valide (clés connues, `#rrggbb`, échelles 0,3 à 3, police ∈ familles disponibles) puis revalide le YAML produit avec la même
  lecture stricte que `Load` avant toute écriture. Mode `local` : `model.EditYAMLFile` (arbre `yaml.Node`, commentaires conservés,
  `.bak`, atomique, 409 si `theme_mtime` périmé, refus d'un `theme.yaml` lien). Mode `embedded` : `model.SetTopoTheme` valide
  `topo.yaml`, crée `theme/theme.yaml` (`safefs`, annulé si l'écriture de `topo.yaml` échoue) puis écrit `topo.yaml`
  (`topo_mtime`) ; aucune valeur = rien n'est créé. Un `mode` périmé côté page (le thème a changé entre-temps) est un conflit.
  Verrous : `topoLock` de l'éditeur puis ceux de `model`. `invalidateLoad()` après chaque écriture (le site se reconstruit, `themeText`
  est rafraîchi).
- *Rendu* : le site écrit les variables `--band-*`, `--accent`, `--font-*` dans `assets/theme.css` (plus des `@font-face`
  pour les polices ajoutées par le thème du topo, `Theme.FontFaceCSS`) ; le PDF reçoit couleurs, bandes et polices dans `data.json`
  et exporte `fonts/` pour Typst. Texte, fond, texte secondaire et pastille de date ne concernent que le PDF.
- *Client* (`web/theme.js`) : état `F` (valeurs effectives) + instantanés JSON ; le diff avec l'état enregistré donne les
  surcharges (valeur = défaut → `null`). `ThemeColor` reprend `NormalizeHex`, `TextOn` (seuil de luminance 0,30) et le rapport
  de contraste WCAG ; aperçu en SVG construit par `sv()` avec les valeurs en cours.

### Aperçu PDF en direct (étape 4)

- *Modèle en mémoire* : `model.Draft{TopoYAML, Sectors, Intro}` + `model.LoadDraft` (Load remplace les fichiers donnés
  par leur contenu ; images toujours lues sur le disque, mêmes contrôles de confinement). `model.SectorYAML` (même
  `applySector` / `encodeDoc` que `SaveSector`, sans conflit ni écriture) et `model.TopoYAML` (idem pour `SaveTopo`, renvoie
  aussi le texte d'introduction) produisent les octets du brouillon ; `theme.Draft` charge le thème du topo puis applique
  les surcharges (`checkOverrides`, `ApplyThemeOverrides` sur le `theme.yaml` local, `FromYAML` pour valider et fusionner)
  sur un thème que l'appelant ferme ; un thème externe refuse les surcharges. La validation d'un secteur est partagée
  avec l'enregistrement (`Server.sectorEdit`, erreurs `*badRequest` → 400), celle de la page Topo aussi (`topoEditFrom`).
- `POST /api/preview` (`jsonOnly`, Origin/Host/jeton comme les écritures) : `{scope, ppi?, sector?, topo?, theme?}` →
  `{pages: [url], ms, truncated}`. Corps ≤ 2 Mio (413), `ppi` ∈ [40, 220], 40 demandes / 10 s (429), périmètre `sector:` exigé
  pour un brouillon de secteur, secteur inconnu 404, brouillon invalide ou rejeté par `previewIssues` 400, erreur Typst 422
  (texte brut, affiché échappé). Ni `loadMu` ni `pdfMu` ne sont tenus : l'édition n'est jamais bloquée.
- *Un seul rendu à la fois* : une requête annule la précédente (`context.CancelFunc` ; `exec.CommandContext` tue typst) puis
  attend son tour (`previewState.run`) ; l'ancienne reçoit `409 {cancelled: true}`. Le client abandonne aussi son `fetch`.
  `previewState.render` permet de substituer le moteur (tests : rendu lent, cancellation).
- *Sorties* : `<cache serveur>/preview/<id>` (id aléatoire, `safefs.Adopt` + `ResetDir` par `pdf.Renderer`), les 4 derniers
  dossiers conservés, tous supprimés à l'arrêt ; `GET /api/preview/{id}/{p-N.png}` : id et nom validés par expression
  régulière, ouverture par `os.Root` (un lien dans le dossier n'est pas suivi), `ServeContent`. Cache d'images partagé avec
  le site (redimensionnement fait une fois).
- *Client* (`web/preview.js`, `PV.attach({scope, draft})` + `PV.notify()`) : panneau fixe à droite (`#app` rétréci par
  `--pvw`), poignée de redimensionnement (pointeur et clavier), zoom, état dans `localStorage` (`topo.pv`), anti-rebond
  800 ms, requête dédoublonnée par clé JSON, images préchargées avant remplacement (pas de clignotement ; événement `load`,
  car `decode()` ne répond pas dans un onglet masqué), erreurs en `textContent`. Secteur : `payload()` d'`edit.js`,
  notifié par `updateStatus` ; Topo : même corps que l'enregistrement sans dates (`null` si le formulaire est invalide) ;
  Apparence : `overrides()` de `theme.js`.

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
