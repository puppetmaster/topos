# Import des anciens topos (shiroa)

Scripts de migration d'un secteur des anciens topos Typst/Inkscape (« shiroa ») vers un
secteur YAML de `croquis`. Python 3, bibliothèque standard seulement ; l'export de la photo
utilise `inkscape`, et les images (panorama, illustrations) `magick` (ImageMagick) ; `sector --nodes` lance `go run`.

Un secteur ancien se compose :

- d'un CSV de voies (`data/<site>/<secteur>.csv`, séparateur `;`, colonnes
  `id;name;cote;ouv;desc;haut`) ;
- d'un SVG Inkscape (`images/<site>/svg/…-view.svg`) contenant la photo propre (calque
  « Fond »), les tracés en vecteurs, les relais (cercles), les pastilles numérotées et les
  cotations en texte.

Seuls les secteurs dont le SVG existe peuvent être importés automatiquement ; ailleurs les
tracés sont incrustés dans la photo et sont à refaire dans l'éditeur.

## Utilisation

Lancer avec `python3 -I` (isolé) depuis la racine du dépôt. `SH` désigne le dossier de
l'ancien topo ; la cible est ici le site `$DATA/sites/bouilland`, `DATA` étant le dépôt des données (par ex. `../topos-beaunois`).

1. Photo propre (calque « Fond » seul, sur la zone d'export) :

   ```bash
   python3 -I tools/shiroa/svg2topo.py photo --svg "$SH/images/bouilland/svg/dernier-cri-sous-sol-view.svg" \
       --keep Fond --area-rect rect2 --width 3423 --out $DATA/sites/bouilland/images/dernier-cri.jpg
   ```

2. Secteur (tracés, relais, pastilles, cotations associés aux voies du CSV) :

   ```bash
   python3 -I tools/shiroa/svg2topo.py sector --svg "$SH/images/bouilland/svg/dernier-cri-sous-sol-view.svg" \
       --layers ' ?Dernier-cri-(gauche|Droite)' --area-rect rect2 \
       --csv "$SH/data/bouilland/dernier-cri.csv" --name 'Dernier cri' \
       --photo-file ../images/dernier-cri.jpg \
       --overrides tools/shiroa/overrides/bouilland-dernier-cri.json \
       --out $DATA/sites/bouilland/sectors/03-dernier-cri.yaml
   ```

   Le script affiche un tableau de contrôle : numéro → tracé → cotation du SVG et du CSV,
   avec les désaccords signalés. `--photo-file` est le chemin de la photo vu depuis le
   fichier YAML écrit. Attention : `sector` réécrit le fichier en entier, les retouches
   faites ensuite (description, éditeur) sont perdues si on le relance.

3. Vérifier avec `croquis check`, puis ouvrir le secteur dans l'éditeur pour les retouches
   (description, orientation, accès, crédit photo).

`--area-rect` désigne le rectangle du SVG qui délimite la zone exportée (celle de l'ancien
`…-view.jpg`) : un identifiant (`rect2`) ou `@Calque` (premier rectangle de ce calque) ; `--area x,y,w,h`
(unités du SVG) quand la vue est la page entière ou un recadrage sans rectangle. `--layers` est une expression
régulière sur les noms de calques à lire (exclure ceux d'un autre secteur présent dans le même fichier ; les
sous-calques doivent aussi correspondre : `Left|Right|Voies|Labels`).

### Photo sans aucun tracé : `--image-id`

Quand le SVG empile plusieurs images dans un même calque (photo brute, version retouchée, version avec tracés
peints), `photo --image-id <id>` n'affiche que cette image (celle de la vue de référence : la dernière visible) et masque
tout le reste, y compris les flèches, ellipses, cadres et titres vectoriels. `--also-ids a,b` garde d'autres éléments.
Les images embarquées se listent avec un script d'inspection (`<image id=… width=…>`).

### Tracés en nœuds à poignées : `sector --nodes`

Sans `--nodes`, les tracés sont aplatis puis simplifiés (Ramer-Douglas-Peucker). Avec `--nodes`, les Béziers du SVG
sont lus **exactement** (points + poignées), puis passés à `tools/shiroa/simplify` (le même code que « Simplifier… »
de l'éditeur, `internal/geom/simplify.go`) : le tracé écrit a un `points` + `nodes` et un écart maximal **mesuré** en
pixels d'une photo de `--photo-width` (3000 par défaut) pour la tolérance `--tol` (2 px par défaut). Le programme Go est
lancé par `go run ./tools/shiroa/simplify` depuis la racine du dépôt ; `TOPO_SIMPLIFY=/chemin/binaire` impose un binaire
déjà compilé. `--report fichier.json` écrit, par voie : chemin SVG, points avant/après, écart, distance au relais.
Le dernier point est déplacé au centre du relais le plus proche (< `relay_dist_max`) : plusieurs voies qui finissent
au même relais ont alors des points sommet identiques. Cet accrochage n'est **pas** compris dans l'écart mesuré.

### Grandes voies (plusieurs longueurs)

Une `cote` du CSV à plusieurs valeurs séparées par des virgules (`4a,6a,6a` ; les virgules entre parenthèses ne
comptent pas) donne une grande voie : une entrée `pitches` par valeur (grade de la longueur), et **pas** de `grade:`
sur la voie (il se déduit des longueurs). Avec `--nodes` :

- les tracés dessinés longueur par longueur (un chemin par longueur, reliés par un cercle de relais) sont mis bout à
  bout ; le nœud de raccord est recentré sur le relais et devient un point de `belays`. Sans réglage, la suite est
  cherchée automatiquement quand elle est unique (un seul tracé non associé qui part du relais où finit le tracé) ;
  sinon le tableau signale « suite ambiguë » et l'override `chain` fixe la liste des tracés, du pied au sommet
  (un même tracé peut servir à plusieurs voies : départ ou suite commune) ;
- un cercle de relais posé **sur** un tracé (à moins de 6 unités d'affichage, loin des extrémités) reçoit un nœud
  (découpe de Bézier) et un `belays` ;
- contrôle : longueurs au CSV = relais intermédiaires + 1. Le tableau ajoute une colonne `long.` (`CSV/tracé`) et signale
  `DÉSACCORD longueurs`, ainsi qu'une cotation par longueur lue dans le SVG (texte de même valeur près du morceau,
  de la couleur du trait si possible) : `DÉSACCORD L2 : SVG 6b+, CSV 6b/+`. Une voie à une seule cote mais traversée par
  un relais est signalée sans que ce relais soit écrit ;
- `6c(A0/6a)` s'écrit `6c` avec la description « Avec A0 : 6a » (longueur ou voie) ; `6b-` s'écrit `6a+/b`.

Exemple, « La Dalle à Dédé » (une photo partagée par deux secteurs, voir `overrides/bouilland-dalle-a-dede-*.json`) :

```bash
python3 -I tools/shiroa/svg2topo.py photo --svg "$SH/images/bouilland/svg/dalle-a-dede-view.svg" \
    --keep Fond --area-rect rect38 --width 3000 --out $DATA/sites/bouilland/images/dalle-a-dede.jpg
python3 -I tools/shiroa/svg2topo.py sector --nodes --svg "$SH/images/bouilland/svg/dalle-a-dede-view.svg" \
    --layers Gauche --area-rect rect38 --csv "$SH/data/bouilland/dalle-a-dede-1.csv" \
    --name 'La Dalle à Dédé — gauche' --photo-file ../images/dalle-a-dede.jpg \
    --overrides tools/shiroa/overrides/bouilland-dalle-a-dede-gauche.json --out …/sectors/04-la-dalle-a-dede-gauche.yaml
```

Overrides utiles : `chain`, `foot_dist_max` (une pastille doit être près du pied : les tracés de suite ne lui sont plus
associés), `csv_num` (`{"16#2": "16bis"}` : deuxième ligne du CSV portant le même numéro), `label_xy` (pastille d'une
variante sans pastille propre, unités page du SVG).

## Overrides

L'association tracé ↔ voie se fait par proximité entre le pied du tracé et les pastilles.
Les cas ambigus se corrigent dans un fichier JSON (tout est optionnel), voir
`overrides/` et l'en-tête de `svg2topo.py` :

- `skip_paths` : chemins décoratifs à ignorer ;
- `path_num` : association forcée chemin → numéro de voie ;
- `prepend` : départ commun repris du début d'un autre tracé ;
- `label_pref` : choix de la pastille quand un numéro en a plusieurs (`small`, `big`, `top`) ;
- `name_on_line` : voies dont le nom est écrit le long du tracé ;
- `missing` : voies tracées mais absentes du CSV ;
- `max_points` : nombre maximal de points par tracé après simplification (sans `--nodes`).

Ajouts (tous facultatifs ; sans effet sur l'import de Dernier cri) :

- `show_hidden_layers` : lit aussi les calques masqués (`display:none`) qui correspondent à `--layers` ;
- `pastille_fills` : fonds de pastille acceptés (défaut `["#ffffff"]`) ; `pastille_alias` : `{"b": "11b"}` lit un
  texte comme tel numéro de voie ; une pastille sans rectangle propre (ex. « 12bis ») prend la position de son texte ;
- `color_alias` : `{"#1a62d0": "#0055d4"}` rapproche deux couleurs de tracé presque identiques ;
- `project` : voies en projet (`status: project`, tracé en pointillés par le rendu) ;
- `grade` : cotation imposée ; `grade_match` / `grade_xy` / `no_grade_pos` : choix ou position de la cotation écrite ;
- `route_desc_prepend` / `route_desc_replace` : texte ajouté ou remplacé dans la description de voies (ex. interdictions
  de nidification en gras) ;
- `name_auto` : écrit le nom le long du tracé quand le SVG porte un texte sur chemin (`textPath`) de ce tracé (position
  estimée avec les espaces de tête du texte) ou un texte égal au nom de la voie ; `name_at` / `name_side` les imposent ;
- `join` : `{"19": ["path19"]}` prolonge un tracé par un autre chemin relié au relais le plus proche (relais intermédiaire) ;
- `relay_dist_max` : distance maximale tracé → relais pour l'accrochage (défaut 45, unités d'affichage).

Avec `--nodes`, une cotation du CSV illisible pour `topo` est écrite sous une forme lue par le système français
(`6c/+` → `6c/6c+`, `8?` → `8`, `6c ?` → `6c`, `??` → `?`) ; la valeur d'origine reste dans le tableau de contrôle. Les ids
du CSV avec espace (`12 bis`, `11 b`) deviennent `12bis`, `11b`.

## Un site entier : Arcenant

`import_arcenant.py` enchaîne `photo` et `sector --nodes` pour les 13 secteurs d'Arcenant (réglages dans `SECTORS`,
corrections dans `overrides/arcenant-NN-*.json`), écrit `sites/arcenant/site.yaml` (ordre des secteurs, panorama) :

```bash
SH=… python3 -I tools/shiroa/import_arcenant.py --topo <dossier du topo> [--only 02,05] [--tol 2] [--report-dir …]
```

Les textes (descriptions, interdiction de nidification) viennent de `arcenant.typ`, de `src/arcenant/*.typ` et du texte
peint dans le SVG ; rien n'est écrit qui ne soit pas dans les sources.

Les autres sites ont chacun leur script, sur le même modèle (`SH=… python3 -I tools/shiroa/import_<site>.py --topo <dossier du topo>`) :

- `import_bouilland.py` : les secteurs restants de Bouilland (photos propres et secteurs, avec des secteurs en plusieurs « parties » ; un secteur sans SVG est écrit à partir du seul CSV) ;
- `import_chatelet.py` : les 11 secteurs du Châtelet (photo propre et secteur YAML) ;
- `import_combe.py` : les 9 secteurs de la Combe à la Vieille, **sans photo ni tracé** (à ajouter dans l'éditeur).

## Sécurité

- `SH` (dossier de l'ancien topo) est **obligatoire** pour les `import_*.py` : aucun chemin par défaut, message d'erreur
  clair s'il manque. Les sources (CSV, SVG, JSON d'overrides) sont lues, jamais modifiées.
- Toute valeur écrite dans un YAML (nom, fichier, crédit, numéro, ouvreurs, avertissement, orientation…) passe par
  `svgextract.q()` : scalaire entre guillemets doubles (échappements JSON, valides en YAML). Un CSV ou un SVG piégé ne
  peut donc pas injecter de clés YAML. Seul effet visible : `name: "Dernier cri"` au lieu de `name: Dernier cri`
  (équivalent pour `topo`).
- Un SVG est un fichier de **source non sûre** : Inkscape suit les `<image href="/chemin/local">` à l'export (lecture de
  fichiers locaux). `photo` retire donc, avant l'export, tout `<image>`, `<feImage>` ou `<use>` dont le lien n'est pas
  `data:` (ni un renvoi interne `#id`), avec un avertissement sur stderr. Les images intégrées (cas des SVG Inkscape de
  ces topos) sont conservées.
- Ne lancer ces scripts que sur des sources de confiance reste la règle : ils exécutent `inkscape`, `magick` et `go run`.

## Limites

- Seuls les chemins `fill:none` colorés sont lus comme tracés ; une cotation dessinée en
  contours (et non en `<text>`) n'est pas contrôlée.
- La simplification (Ramer-Douglas-Peucker) donne un tracé fidèle mais pas identique.
- Unités du SVG : mm ou px seulement.
- Départs communs et pastilles multiples demandent des overrides.
- Les grandes voies demandent `--nodes`. Un seul tracé par voie : les variantes dessinées à part (branches, pointillés « combinaison ») ne sont pas importées.
- Les éléments vectoriels informatifs (flèches d'accès, « Nid », zone interdite, cadre de titre) ne sont pas dans la
  photo exportée par `--image-id` : ils sont à reporter dans les textes.
- Une image de fond qui porte déjà un filigrane ou un cadre est exportée telle quelle.
