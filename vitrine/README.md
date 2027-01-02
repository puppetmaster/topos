# Site vitrine de croquis

Page de présentation de croquis, en français et en anglais (un texte modifié dans l'une se reporte dans l'autre) : HTML et CSS seuls, sans outil de construction ni dépendance. Polices Kalam et Open
Sans (copiées du thème par défaut), images en WebP.

```
vitrine/
  index.html   la page, en français
  en/          la même en anglais (mêmes style, polices et images)
  connexion/   page de retour des connexions de l'application Android : elle rouvre Croquis (ne pas la déplacer : son
               adresse est enregistrée sur GitHub et dans l'application)
  style.css    le style « carnet de terrain »
  fonts/       Kalam, Open Sans et leurs licences
  img/         logo et captures
  video/       les sept vidéos (MP4 sans son, 1280 × 720) et leur image d'attente (WebP)
```

Voir en local : `python3 -m http.server -d vitrine 8000`, puis <http://127.0.0.1:8000>.

## Mise en ligne (GitHub Pages)

Le workflow `.github/workflows/vitrine.yml` publie le dossier à chaque changement de `vitrine/` sur `main`.

1. Une fois : **Settings › Pages › Build and deployment › Source : GitHub Actions**. La branche `gh-pages` actuelle
   n'est alors plus servie ; elle n'est pas supprimée.
2. Fusionner sur `main`, ou lancer le workflow à la main (**Actions › vitrine › Run workflow**).
3. Le site est à l'adresse <https://puppetmaster.github.io/topos/>.

Domaine à soi : ajouter `vitrine/CNAME` qui contient le nom (par exemple `croquis.example.org`), créer chez le
fournisseur DNS un enregistrement `CNAME` vers `puppetmaster.github.io`, puis renseigner ce domaine et cocher
« Enforce HTTPS » dans Settings › Pages.

## Nouvelle version de croquis

Les liens de téléchargement visent les fichiers d'une version précise (leurs noms la contiennent). À chaque version, une
fois les paquets joints à la release :

```sh
scripts/vitrine-version.py 0.41.1
```

La commande essaie chaque lien avant d'écrire les deux pages. Le paquet macOS arrive parfois bien après les autres (attente
d'un runner GitHub) : ses boutons gardent alors la version précédente, affichée sur la carte ; relancer la commande
quand il est en ligne.

## Refaire les captures

Les captures viennent des *Topos du PNCC — Le pays beaunois* (CC BY-NC-SA 4.0, crédits en bas de page), jamais d'un
topo modifié pour l'occasion. Travailler sur une **copie** du topo, avec une configuration vide pour qu'aucun compte
n'apparaisse dans l'éditeur :

```sh
T=$(mktemp -d); rsync -a --exclude .git --exclude build <topo>/ "$T/topo/"
export XDG_CONFIG_HOME="$T/config" XDG_DATA_HOME="$T/data" XDG_CACHE_HOME="$T/cache"
croquis build "$T/topo"
croquis serve "$T/topo" --addr 127.0.0.1:18471 &                       # l'éditeur
python3 -m http.server -d "$T/topo/build/site" -b 127.0.0.1 18473 &    # le site, sans le bouton « Éditer »
scripts/vitrine-captures.py scripts/vitrine-captures.json "$T/cap"
for f in "$T"/cap/*.png; do cwebp -q 80 -m 6 "$f" -o "vitrine/img/$(basename "${f%.png}").webp"; done
```

Pages du PDF : `pdftoppm -r 110 -png -f <page> -l <page> <topo>.pdf …` (secteur Mur Bowie p. 18, couverture de
Bouilland p. 26), puis `cwebp` comme ci-dessus vers `pdf-secteur.webp` et `pdf-couverture.webp`. Après tout
changement de taille, mettre à jour `width` et `height` des `<img>`.

## Refaire les vidéos

Filmer l'éditeur en 1920 × 1080, sur un topo inventé, puis alléger (les sept font 16 Mo ; chaque nouvelle version reste
dans l'historique du dépôt, donc ne remplacer une vidéo que si l'écran a vraiment changé) :

```sh
ffmpeg -i film.mp4 -an -vf "scale=1280:-2:flags=lanczos,fps=15" -c:v libx264 -preset slower -crf 31 -tune animation \
  -g 150 -pix_fmt yuv420p -movflags +faststart vitrine/video/<nom>.mp4
ffmpeg -ss <seconde> -i film.mp4 -frames:v 1 -vf scale=960:-1 -c:v libwebp -quality 78 vitrine/video/<nom>.webp
```
