# Import des anciens topos (shiroa)

Scripts de migration d'un secteur des anciens topos Typst/Inkscape (« shiroa ») vers un
secteur YAML de `topo`. Python 3, bibliothèque standard seulement ; l'export de la photo
utilise `inkscape`.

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
l'ancien topo ; la cible est ici le site `examples/bouilland/sites/bouilland`.

1. Photo propre (calque « Fond » seul, sur la zone d'export) :

   ```bash
   python3 -I tools/shiroa/svg2topo.py photo --svg "$SH/images/bouilland/svg/dernier-cri-sous-sol-view.svg" \
       --keep Fond --area-rect rect2 --width 3423 --out examples/bouilland/sites/bouilland/images/dernier-cri.jpg
   ```

2. Secteur (tracés, relais, pastilles, cotations associés aux voies du CSV) :

   ```bash
   python3 -I tools/shiroa/svg2topo.py sector --svg "$SH/images/bouilland/svg/dernier-cri-sous-sol-view.svg" \
       --layers ' ?Dernier-cri-(gauche|Droite)' --area-rect rect2 \
       --csv "$SH/data/bouilland/dernier-cri.csv" --name 'Dernier cri' \
       --photo-file ../images/dernier-cri.jpg \
       --overrides tools/shiroa/overrides/bouilland-dernier-cri.json \
       --out examples/bouilland/sites/bouilland/sectors/03-dernier-cri.yaml
   ```

   Le script affiche un tableau de contrôle : numéro → tracé → cotation du SVG et du CSV,
   avec les désaccords signalés. `--photo-file` est le chemin de la photo vu depuis le
   fichier YAML écrit. Attention : `sector` réécrit le fichier en entier, les retouches
   faites ensuite (description, éditeur) sont perdues si on le relance.

3. Vérifier avec `topo check`, puis ouvrir le secteur dans l'éditeur pour les retouches
   (description, orientation, accès, crédit photo).

`--area-rect` désigne le rectangle du SVG qui délimite la zone exportée (celle de l'ancien
`…-view.jpg`) ; `--layers` est une expression régulière sur les noms de calques à lire
(exclure ceux d'un autre secteur présent dans le même fichier).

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
- `max_points` : nombre maximal de points par tracé après simplification.

## Limites

- Seuls les chemins `fill:none` colorés sont lus comme tracés ; une cotation dessinée en
  contours (et non en `<text>`) n'est pas contrôlée.
- La simplification (Ramer-Douglas-Peucker) donne un tracé fidèle mais pas identique.
- Unités du SVG : mm ou px seulement.
- Départs communs et pastilles multiples demandent des overrides.
