# Format des fichiers de topo

Référence du modèle de données : chaque fichier, chaque clé, son type, sa valeur par défaut et ses contraintes. Les
guides expliquent l'usage : [l'éditeur](guide/editeur.md), et [le PDF et la page web](guide/contenu.md) pour ce que
font les réglages, avec des exemples commentés. Ce document dit ce qu'un fichier peut contenir.

**Format actuel : 9.** `croquis version` affiche la version de croquis et celle du format qu'il lit.

## Principes

- Tout est **texte** : YAML (UTF-8) pour les données, Markdown pour les textes longs, images à côté. Un topo se range
  dans git, se relit et se corrige avec n'importe quel éditeur de texte.
- Lecture **stricte** : une clé inconnue ou mal typée est une erreur, avec le fichier et la ligne. Une faute de frappe
  ne passe donc jamais inaperçue.
- **Chemins relatifs** au fichier qui les cite (sauf mention contraire), et **confinés** : un fichier ne peut rien lire
  hors de son topo, ou, dans une bibliothèque, hors de son site. Chemins absolus, `..` qui sortent et liens symboliques
  sortants sont refusés.
- **Coordonnées normalisées** sur les photos : `[x, y]`, x en fraction de la largeur, y en fraction de la hauteur,
  origine en haut à gauche. Une tolérance de 5 % hors du cadre est admise pour les annotations.
- **Coordonnées GPS** en degrés décimaux WGS 84 : `{ lat, lon }`, latitude dans [-90, 90], longitude dans [-180, 180].
- Clé absente = valeur par défaut. L'éditeur n'écrit pas les valeurs par défaut.

## Version du format

La clé `format:` se place à la racine de `topo.yaml` (topo autonome ou topo de bibliothèque) et de `library.yaml`.
Absente, elle vaut **1**. Les fichiers de sites, de secteurs et de pages suivent la version de leur fichier racine.

```yaml
format: 1
title: Bouilland
```

- Un fichier d'un **format plus récent** que celui de la version installée est refusé avec un message clair : « topo.yaml
  est au format 99, plus récent que celui que lit cette version de croquis (format 9) : mettez croquis à jour : … » (le message
  se termine par la cause : format plus récent que cette version de croquis). Sans ce
  contrôle, l'ancienne version buterait sur la première clé nouvelle avec une erreur obscure.
- Une valeur qui n'est pas un entier de 1 ou plus est une erreur.
- Les fichiers racine que croquis crée portent `format: 1`, et ne passent à un format plus récent que lorsqu'ils en
  utilisent une nouveauté : `croquis init`, `croquis new-topo`, `croquis init --library`, nouveau
  topo ou nouvelle bibliothèque dans l'éditeur, bibliothèque créée par `croquis migrate --library`.
- Les **anciens formats restent lus**. Les anciennes écritures encore acceptées sont listées dans
  [Écritures anciennes](#écritures-anciennes), et `croquis check` les signale.

### Quand le format change

Le numéro augmente à toute modification qu'une version antérieure de croquis ne saurait pas lire : clé nouvelle, valeur
nouvelle, sens changé. Une telle modification doit, dans le même changement :

1. augmenter `model.FormatVersion` (`internal/model/format.go`) ;
2. faire écrire la nouvelle valeur de `format:` dans le fichier racine dès qu'un fichier du topo utilise la nouveauté
   (`model.FormatLine`) ;
3. ajouter une entrée à l'[historique](#historique-du-format) ci-dessous, et une ligne au CHANGELOG ;
4. garder la lecture des fichiers des versions précédentes (sans `format:` compris).

Corriger un défaut de lecture, ou ajouter un contrôle à `croquis check`, ne change pas le format.

### Historique du format

| Format | Version de topo | Changements |
|---|---|---|
| 1 | décembre 2026 (0.x) | Première version numérotée : le format décrit dans ce document. Les topos écrits avant, sans `format:`, sont au format 1. |
| 2 | 0.11 | Couvertures composées : clé `cover_design:` de `topo.yaml` et de `site.yaml`. L'éditeur écrit `format: 2` dans `topo.yaml` (ou dans `library.yaml` pour un site de bibliothèque) dès qu'une couverture composée est enregistrée ; un topo qui n'en a pas reste au format 1, lisible par les versions précédentes. |
| 3 | 0.18 | Secteurs : étiquettes de rappel (`labels:` d'un [tracé](#tracé)), [voies voisines](#voie-voisine) (`borders:`), abréviation (`abbr:`) et [sous-secteurs](#sous-secteurs) (`part:` d'une photo). L'éditeur écrit `format: 3` dans le fichier racine dès qu'un secteur enregistré en utilise une. |
| 4 | 0.18 | Place d'une vue zoomée dans sa vue d'ensemble (`zoom:` d'une photo, voir [Sous-secteurs](#sous-secteurs)). L'éditeur écrit `format: 4` dès qu'un secteur enregistré en a une. |
| 5 | 0.22 | Langues publiées en plus de la langue principale (`langs:` de `topo.yaml`, voir [Traductions](#traductions)). Les fichiers de traduction eux-mêmes ne demandent aucun format : une version plus ancienne les ignore. |
| 6 | 0.23 | Adresse du site publié (`url:` de `topo.yaml`) : aperçus de partage complets et `sitemap.xml`. [Voies choisies](#voie-choisie) (`choice:` d'une voie) et fascicule (`booklet:` de `pdf`). L'éditeur écrit `format: 6` dès qu'il enregistre l'un d'eux. |
| 7 | 0.25 | Arrivée commune d'un [tracé](#tracé) (`join:`) : un départ variant qui rejoint une autre voie. L'éditeur écrit `format: 7` dès qu'un secteur enregistré en a une. |
| 8 | 0.27 | Annotations : traits `linkup` et `trait` (`style`), panneaux `passage_interdit`, `secours`, `bivouac`, `soleil` et dessins du terrain, de `sapin` à `grimpeur` (`picto`), voir [Annotation](#annotation). L'éditeur écrit `format: 8` dès qu'un secteur ou un panorama enregistré en emploie un. |
| 9 | 0.27 | Où signaler une erreur depuis le site (`report:` de `topo.yaml`) ; sentier d'approche (`trail:` de `site.yaml`) et départ d'un secteur (`foot:`) ; identifiant caché des voies (`id:`). L'éditeur écrit `format: 9` dès qu'il en enregistre un, donc au premier enregistrement d'un secteur qui a des voies. |
| 10 | 0.28 | Forme de la pointe d'un tracé fléché (`head:` d'une [annotation](#annotation) et d'un style d'annotation enregistré). L'éditeur écrit `format: 10` dès qu'une pointe autre que `effilee` (la pointe par défaut) est enregistrée. |
| 11 | 0.32 | Météo du jour et conditions de grimpe sur le site (`weather:` de `topo.yaml`). L'éditeur écrit `format: 11` quand on l'active. |
| 12 | 0.34 | [Schéma](#schéma) d'une photo (`schema:`), le dessin au trait que montre le style `1955`. L'éditeur écrit `format: 12` dès qu'un secteur enregistré en a un. |
| 13 | 0.34.1 | Version 1955 proposée en plus du style du topo (`version_1955:` de `topo.yaml`). L'éditeur écrit `format: 13` quand on l'active. |
| 14 | 0.35 | [Affiche](#affiche) d'un site (`poster:` de `site.yaml`). L'éditeur écrit `format: 14` quand on en prépare une. |

## Organisation des dossiers

### Topo autonome

```
mon-topo/
  topo.yaml                         le topo (obligatoire)
  intro.md                          introduction (nom libre, cité par intro:)
  intro.<langue>.md                 introduction traduite (facultatif, voir Traductions)
  i18n/<langue>.yaml                traductions des textes de topo.yaml (facultatif)
  images/                           couverture, bannière, panorama du topo
  theme/theme.yaml                  thème propre au topo (facultatif)
  sites/<site>/site.yaml            un site (obligatoire pour chaque dossier de sites/)
  sites/<site>/sectors/<nn-xxx>.yaml  un secteur par fichier
  sites/<site>/pages/<nom>.md       pages libres du site
  sites/<site>/pages/<nom>.<langue>.md  page traduite (facultatif)
  sites/<site>/i18n/<langue>.yaml   traductions des textes du site, de ses secteurs et de ses voies (facultatif)
  sites/<site>/images/              photos du site
  build/                            sorties de croquis build (pdf/, pdf-1955/, site/, pdf-sites/, pdf-choices/, print/, <langue>/) : jamais lues
  .corbeille/                       fichiers supprimés depuis l'éditeur : jamais lus
```

- Identifiant de site : le nom de son dossier. Il est fait de `a-z`, `0-9` et `-` ; `assets`, `images` et `secteurs`
  sont réservés. Un dossier de `sites/` sans `site.yaml` est ignoré.
- Identifiant de secteur : le nom de son fichier sans `.yaml`. Il est unique dans un site ; deux sites peuvent avoir un
  secteur de même identifiant.
- Identifiant du topo : celui de son titre, qui donne aussi le nom du PDF.

### Bibliothèque

```
mes-topos/
  library.yaml                      marque le dossier comme bibliothèque (obligatoire)
  sites/<site>/…                    sites partagés : mêmes fichiers que dans un topo autonome
  topos/<topo>/topo.yaml            un topo ; sites: (obligatoire) choisit ses sites
  topos/<topo>/{intro.md,images/,theme/,build/}
  .corbeille/                       sites et topos supprimés (jamais détruits)
```

- L'identifiant d'un topo de bibliothèque est le nom de son dossier : `a-z`, `0-9` et `-`.
- Confinement : un site ne lit que son propre dossier, et un topo que le sien.

### Format hérité (sans sites)

Les premiers topos n'avaient pas de niveau « site » : `sectors/` à la racine, et `location`, `parking`, `foot` et
`sectors` dans `topo.yaml`. Ce format est toujours lu, comme un topo à un seul site implicite : son nom est le titre du
topo et ses métadonnées viennent de `topo.yaml`. Un site implicite n'a ni `warning`, ni `draft`, ni `pages`.

- `croquis migrate <dir>` le convertit au format à sites.
- Mélanger les deux formats (`sites/` et `sectors/` à la racine, chacun non vide) est refusé.

## `library.yaml`

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `format` | entier | 1 | Version du format. |
| `name` | texte | **obligatoire** | Nom de la bibliothèque : une ligne, 120 caractères au plus. |

## `topo.yaml`

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `format` | entier | 1 | Version du format. |
| `title` | texte | **obligatoire** | Titre du topo. |
| `subtitle` | texte | | Sous-titre (couverture, en-tête du site). |
| `date` | texte | | Date d'édition, libre (`2026-01`). |
| `lang` | `fr` \| `en` | `fr` (clé absente) | Langue principale : celle dans laquelle le topo est écrit, et celle des textes générés (libellés du PDF et du site). Une des langues traduites (`internal/i18n/locales/`) ; toute autre valeur est refusée. Un topo créé (`croquis init`, `new-topo`, éditeur) reçoit la langue de l'**interface** : `lang: en` si elle est en anglais. |
| `langs` | liste de langues | | Langues dans lesquelles le topo est publié en plus de `lang` (format 5), voir [Traductions](#traductions). `croquis check` signale une langue sans catalogue, en double ou égale à `lang`. |
| `grading` | `french` \| `uiaa` \| `yds` \| `font` | `french` | Système de cotation de toutes les voies du topo, un seul par topo : française (2 à 9c+), UIAA (I à XII+, en chiffres romains ou non), YDS (5.0 à 5.15d ; 5.10, 5.10- et 5.10+ aussi), Fontainebleau (1 à 9C+). Une cotation double s'écrit avec une barre (`6b+/c`, `V/V+`, `5.10a/b`, `6C/6C+`). À cheval sur deux niveaux (`6c/7a`, `8c+/9a`), la voie est tracée en dégradé d'une couleur à l'autre. |
| `theme` | texte | `default` | Thème : `default` \| `sobre` \| `compact` \| `balisage` \| `relief` \| `affiche` (thèmes embarqués), ou chemin d'un dossier de thème (dans le topo ; hors du topo : `--allow-external-theme`). |
| `cover` | chemin | | Image de couverture du PDF, imprimée telle quelle (rien n'y est écrit). Sans elle ni `cover_design`, couverture générée (titre, auteurs et date sur une mosaïque de photos, sinon le panorama, sinon un aplat). |
| `cover_design` | [Couverture composée](#couverture-composée) | | Cadrage de l'image, fond sans image et textes de la couverture. |
| `cover_title` | booléen | | Ancienne clé, sans effet : rien n'est écrit sur une image de couverture. L'éditeur la retire. |
| `banner` | chemin | | Image de l'en-tête de l'accueil du site web. Défaut : couverture, sinon panorama, sinon mosaïque des sites. |
| `panorama` | [Panorama](#panorama) | | Vue générale du topo. |
| `authors` | liste de [Crédit](#crédit) | | Auteurs, photographes, etc. |
| `license` | texte | | Licence (`CC BY-NC-SA 4.0`). |
| `intro` | chemin | | Fichier Markdown de l'introduction ([Markdown](#textes-markdown)). |
| `pdf` | `{ paper, orientation, booklet }` | `a4`, `landscape` | Papier : `a4` \| `a5` ; orientation : `landscape` \| `portrait` ; `booklet: true` (format 6) : un fascicule des [voies choisies](#voie-choisie) par site, PDF à part. |
| `url` | adresse | adresse GitHub Pages devinée de `publish` | Adresse du site publié (`https://topo.exemple.org/`), format 6. Sert aux aperçus quand on partage un lien (image et adresse complètes) et à `sitemap.xml`. Sans elle, ni l'un ni l'autre. |
| `report` | texte | | Où arrivent les erreurs signalées par les visiteurs du site (format 9) : adresse e-mail (`topo@exemple.org`, visible de tous sur le site), dépôt GitHub ou Codeberg (`https://github.com/compte/dépôt` : un nouveau ticket) ou autre adresse `https://…` (formulaire en ligne, ouvert tel quel). Chaque voie reçoit un lien « Signaler ». Sans cette clé, aucun lien. |
| `weather` | booléen | `false` | Météo du jour, note des conditions sur 10 et heures de soleil sur la page de chaque site et de chaque secteur (format 11). Demande la position du site (`location`, à défaut `foot` ou `parking`) et, pour le soleil, l'`orientation` du secteur. Le navigateur du visiteur interroge [Open-Meteo](https://open-meteo.com/) (gratuit pour un usage non commercial), qui voit son adresse IP ; hors ligne, rien ne s'affiche. Pas dans le PDF. |
| `version_1955` | booléen | `false` | Proposer aussi le topo dans le style `1955` (format 13), sans changer le sien : un second PDF, et sur le site un bouton « Photo / Dessin 1955 » au-dessus de chaque photo dessinée. Demande au moins une photo dessinée ([`schema`](#schéma)) ; sans effet si le topo est déjà dans ce style. |
| `publish` | [Publication](#publication) | | Où l'éditeur publie le site (bouton « Publier »). |
| `annot_styles` | liste de [styles d'annotation](#styles-dannotation-enregistrés) | | Styles d'annotation enregistrés, partagés par tout le topo (50 au plus). |
| `sites` | liste d'identifiants | ordre alphabétique | Ordre des sites. **Obligatoire** dans une bibliothèque (au moins un, sans doublon). |

Format hérité seulement (refusées dès que le topo a des sites) : `location`, `parking`, `foot` (voir
[Site](#sitessitesiteyaml)) et `sectors` (ordre des secteurs).

### Crédit

```yaml
authors:
  - { role: Auteur, names: [Jeanne Martin, Paul Durand] }
```

| Clé | Type | Description |
|---|---|---|
| `role` | texte | Rôle (Auteur, Photos, Relecture…). |
| `names` | liste de textes | Personnes. |

### Publication

```yaml
publish: { git: https://github.com/moi/mon-topo.git, branch: gh-pages, pdf: true }
```

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `git` | adresse | **obligatoire** | Dépôt du site : `https://…` ou `git@hôte:compte/dépôt.git`. Une adresse qui contient un mot de passe ou un jeton est refusée. |
| `branch` | texte | `gh-pages` | Branche du site. Jamais `main`, `master` ni `HEAD`. Codeberg : `pages`. |
| `pdf` | booléen | `false` | Joindre le PDF au site. |

L'accès au dépôt n'est jamais dans `topo.yaml`. C'est celui du compte connecté dans l'éditeur ou celui de git sur la
machine.

## `sites/<site>/site.yaml`

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `name` | texte | **obligatoire** | Nom du site. |
| `draft` | booléen | `false` | Site en construction : nommé, grisé et sans lien dans le PDF et le site publiés ; montré en entier dans l'aperçu. |
| `warning` | [Avertissement](#avertissement) | | Interdiction ou avertissement valable pour tout le site. |
| `description` | Markdown | | Présentation du site. |
| `approach` | Markdown | | Accès (marche d'approche). |
| `location` | `{ lat, lon }` | | Position générale du site (lien « Voir sur la carte »). |
| `parking` | `{ lat, lon }` | | Parking de départ de l'approche. |
| `foot` | `{ lat, lon }` | | Point d'accès au pied de la falaise. |
| `trail` | liste de points `[lat, lon]` | | Sentier d'approche, du parking à la falaise (format 9) : 2 à 500 points. L'éditeur le trace sur une carte ou l'importe d'un fichier GPX. |
| `panorama` | [Panorama](#panorama) | | Vue d'ensemble du site. |
| `thumb` | chemin | première photo des secteurs | Vignette du site (accueil, en-tête). |
| `cover` | chemin | | Couverture du site : ouvre le site dans le PDF du topo complet (une page pleine avant sa présentation) et fait la couverture du PDF du site seul. Sans elle ni `cover_design` : pas de page de couverture, et le PDF du site seul a une couverture générée. |
| `cover_design` | [Couverture composée](#couverture-composée) | | Comme celle du topo. |
| `poster` | [Affiche](#affiche) | | Affiche du site à imprimer (format 14). Sa présence la demande, même vide (`poster: {}`). |
| `pages` | liste de [Page](#page-libre) | | Pages libres du site. |
| `sectors` | liste de noms de fichiers | ordre alphabétique | Ordre des secteurs (`01-mur.yaml`). |

Avec `parking` ou `foot`, le site web a une section « Accès » et le PDF un code QR d'itinéraire. Avec l'un d'eux, `trail` ou
le `foot` d'un secteur, le site web publie aussi un fichier GPX (`acces.gpx`).

### Page libre

```yaml
pages:
  - { title: Histoire du site, file: pages/histoire.md }
```

| Clé | Type | Description |
|---|---|---|
| `title` | texte | Titre de la page. |
| `file` | chemin | Fichier Markdown, relatif au dossier du site. Son nom donne l'adresse de la page web. 256 Kio au plus. |

## `sites/<site>/sectors/<secteur>.yaml`

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `name` | texte | **obligatoire** | Nom du secteur. |
| `warning` | [Avertissement](#avertissement) | | Interdiction ou avertissement pour tout le secteur. |
| `abbr` | texte, 4 caractères au plus | initiale du nom | Abréviation écrite devant le numéro des voies de ce secteur tracées dans un secteur voisin (`P` : « P12 »). Sans elle : l'initiale du premier mot du nom qui n'est pas un article. |
| `description` | Markdown | | Présentation. |
| `approach` | Markdown | | Accès au secteur. |
| `orientation` | texte | | Orientation de la paroi (`Sud-Est`). |
| `foot` | `{ lat, lon }` | | Départ du secteur, au pied de ses voies (format 9). |
| `pdf_layout` | `auto` \| `compact` \| `split` \| `above` | `auto` | Disposition photo et liste dans le PDF. |
| `pdf_photos` | `auto` \| `together` \| `each` | `auto` | Mise en page d'un secteur à plusieurs photos. |
| `page_breaks` | liste de numéros de voie | | La liste du PDF change de page avant ces voies. |
| `photos` | liste de [Photo](#photo) | | Photos sur lesquelles les voies sont tracées. |
| `illustrations` | liste d'[Illustration](#illustration) | | Images décoratives. |
| `routes` | liste de [Voie](#voie) | **obligatoire** (peut être vide) | Voies, dans l'ordre de la liste. |
| `borders` | liste de [Voie voisine](#voie-voisine) | | Voies d'autres secteurs du site tracées ici à titre indicatif. |

Les chemins d'images d'un secteur sont relatifs au fichier du secteur : `../images/mur.jpg`.

### Voie voisine

Une voie à la frontière de deux secteurs est décrite dans l'un ; l'autre peut la tracer sur sa photo, à titre
indicatif : trait en tirets, sans cotation ni relais, pastille au numéro préfixé de l'abréviation de son secteur
(« M4 »). La légende de la photo du PDF et la page web la nomment, avec un lien vers sa fiche.

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `sector` | identifiant de secteur | **obligatoire** | Secteur du même site qui décrit la voie (nom du fichier sans numéro d'ordre : `mur-echauffement`). |
| `route` | numéro de voie | **obligatoire** | Son numéro dans ce secteur. |
| `line` | [Tracé](#tracé) | **obligatoire** | Son tracé sur une photo de ce secteur : `photo`, `points`, `labels` ; les relais, le départ commun et le nom sont ignorés. |

```yaml
borders:
  - sector: mur-echauffement
    route: "4"
    line: {photo: main, points: [[0.08, 0.92], [0.07, 0.1]], labels: [0.6]}
```

`croquis check` refuse un secteur inconnu ou le secteur lui-même, une voie inconnue et un tracé incomplet.

### Photo

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `id` | texte | **obligatoire** | Identifiant, unique dans le secteur, cité par `line.photo`. |
| `file` | chemin | **obligatoire** | Image. |
| `caption` | Markdown en ligne | | Légende. |
| `credit` | texte | | Crédit photo. |
| `no_title` | booléen | `false` | La photo contient déjà son titre (aucun titre incrusté dans le PDF). |
| `overlay` | `full` \| `lines` \| `badges` \| `none` | automatique | Ce que le PDF et le site dessinent : tout, les tracés seuls (numéros écrits seuls, sans pastille, cotation ni relais), les pastilles seules, rien (photo aux tracés peints). Absent : `lines` pour une vue d'ensemble qui porte des cadres de sous-secteurs, `full` sinon. |
| `pdf_side` | `left` \| `right` | au choix de la mise en page | Côté de la photo posée à côté de sa liste. |
| `part` | texte (60 caractères, une ligne) | vide (vue d'ensemble) | Nom du [sous-secteur](#sous-secteurs) dont la photo est la vue zoomée (format 3). |
| `text_scale` | nombre ou `{ grade, name, badge }` | 1 | Taille du texte sur les tracés de cette photo, de 0,3 à 3. Un nombre vaut pour les trois. |
| `line_style` | `{ width, dash, halo }` | celui du thème | Style des tracés de cette photo : `width` épaisseur (facteur de 0,3 à 3, multiplié par celui du thème), `dash` trait `solid` (plein) \| `dotted` (pointillés) \| `dashed` (tirets), `halo` liseré `auto` \| `none` \| `"#rrggbb"`. Chaque clé absente est héritée du thème, sauf le trait d'une vue d'ensemble (photo dont une autre est un zoom) : en tirets tant que ni la photo ni la voie ne choisissent le sien. |
| `references` | liste de [Référence](#référence) | | Calques de l'éditeur, jamais publiés. |
| `annotations` | liste d'[Annotation](#annotation) | | Sentiers, textes, pictogrammes et zones dessinés sur la photo. |
| `schema` | liste d'éléments de [Schéma](#schéma) | | Dessin au trait de la falaise, montré par le style `1955` seulement ; les autres styles montrent la photo (format 12), avec un bouton vers le dessin si `version_1955` est vrai. |

### Schéma

Le dessin au trait de la falaise, un élément par ligne. L'outil Schéma de l'éditeur l'écrit ; on peut aussi le faire à la
main. Une photo sans `schema` reprend celui du premier secteur du topo qui montre la même image.

```yaml
photos:
  - id: main
    file: ../images/dalle.jpg
    schema:
      - {kind: forest, points: [[0, 0.8], [0.4, 0.78], [1, 0.8], [1, 1], [0, 1]]}
      - {kind: corner, flip: true, points: [[0.75, 0.2], [0.76, 0.5]]}
      - {kind: word, at: [0.5, 0.4], text: grande arche}
```

| Clé | Valeur | Rôle |
|---|---|---|
| `kind` | voir ci-dessous | **obligatoire** |
| `points` | liste de points | La forme, lissée au rendu (400 points au plus). Tous les types sauf `word`. |
| `flip` | booléen | Symbole de l'autre côté du trait : `ledge`, `corner`, `overhang`, `cave`, `block`. |
| `at`, `text`, `size`, `rotate` | position, texte (60 caractères), facteur de 0,25 à 4, degrés | Un mot (`word`) seulement ; `at` et `text` obligatoires. |

Types : `crest` crête ou silhouette ; `forest` végétation (zone fermée, semée d'étoiles) ; `clearing` rocher entouré de
végétation (zone laissée blanche) ; `line` trait libre ; `ledge` vire ; `corner` dièdre ; `overhang` surplomb ; `cave`
grotte ou arche ; `crack` fissure ; `block` bloc (zone fermée) ; `word` mot. Les sentiers sans libellé des `annotations`
font partie du dessin. Une voie dont le pied est dans la végétation est dessinée à partir de sa lisière.

### Sous-secteurs

Un secteur très large se découpe en zones nommées sans devenir plusieurs secteurs : nom, description, approche,
interdiction et liste des voies restent communs. Chaque photo qui porte un `part` est la vue zoomée d'une zone ; les
photos sans `part` forment la vue d'ensemble. Deux photos du même nom font une seule zone.

```yaml
photos:
  - { id: tout, file: ../images/fond-de-combe.jpg }        # vue d'ensemble
  - { id: chauffe, file: ../images/fond-de-combe-1.jpg, part: Chauffe Marcel }
  - { id: tension, file: ../images/fond-de-combe-2.jpg, part: Haute tension }
```

Les voies d'une zone sont celles tracées (`line` ou `lines`) sur ses photos : aucune plage de numéros à tenir à jour,
une renumérotation ne change rien. Une voie tracée dans deux zones est dans les deux listes ; une voie sans tracé
(ou tracée seulement sur la vue d'ensemble) suit la voie qui la précède.

Le PDF montre la vue d'ensemble seule sur sa page (interdictions du site et du secteur, liste des zones), puis une
partie par zone, titrée « Secteur – Zone », avec ses photos et ses voies (et les avertissements de ses voies) ;
`pdf_photos` est alors sans effet. La page web suit le même plan, une ancre par zone.

Une vue zoomée découpée dans la vue d'ensemble peut donner sa place dans celle-ci (`zoom`, format 4) : chaque voie
tracée sur le zoom est alors aussi dessinée sur la vue d'ensemble, son tracé recalé dans le cadre. On ne trace la
voie qu'une fois, sur le zoom. Un tracé fait à la main sur la vue d'ensemble l'emporte sur le tracé déduit. Le
tracé déduit n'est jamais écrit dans le fichier : points, courbes et positions imposées (pastille, cotation) sont
reportés du zoom au moment du rendu.
La vue d'ensemble montre aussi chaque zone à sa place, dans le PDF comme sur le site : un cadre en tirets et le nom
de la zone en haut du cadre (sur le site, un lien vers sa section). Deux cadres voisins qui se recouvrent un peu sont
séparés par un seul trait, au milieu de la bande commune.

```yaml
photos:
  - { id: tout, file: ../images/fond-de-combe.jpg }
  - id: chauffe
    file: ../images/fond-de-combe-chauffe-marcel.jpg
    part: Chauffe Marcel
    zoom: {of: tout, rect: [0, 0, 0.36, 1]}   # x, y, largeur, hauteur dans la photo « tout », de 0 à 1
```

| Clé | Type | Description |
|---|---|---|
| `of` | identifiant | La vue d'ensemble, une photo du même secteur qui n'est pas elle-même un zoom. |
| `rect` | 4 nombres de 0 à 1 | Le cadre du zoom dans `of` : coin haut gauche, largeur, hauteur. |

Les proportions du zoom doivent être celles de son cadre (à 3 % près, sinon `croquis check` prévient : les tracés
déduits seraient déformés). L'éditeur crée ces vues lui-même (« Créer un sous-secteur… »), en découpant l'image
d'origine, et y recale les [références](#référence) de la vue d'ensemble.

Un secteur à sous-secteurs sans photo d'ensemble peut en recevoir une assemblée par l'éditeur : les photos des
zones posées côte à côte à la même hauteur, séparées et bordées d'une petite marge. C'est une photo ordinaire
(identifiant `<secteur>-ensemble`, image `images/<secteur>-ensemble.jpg`), placée en tête, et chaque photo de zone
en devient un `zoom` ; le format n'a rien de nouveau. L'éditeur la refait quand une photo de zone n'est encore placée
nulle part, tant que le secteur n'a pas d'autre photo sans `part` ni `zoom`.

### Référence

Image de calque (tracés d'un autre ouvreur…) superposée à la photo dans l'éditeur seulement.

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `file` | chemin | **obligatoire** | Image. |
| `label` | texte | | Nom affiché dans l'éditeur. |
| `opacity` | nombre de 0 à 1 | 0,5 | Opacité. |
| `transform` | `[dx, dy, échelle, rotation]` | `[0, 0, 1, 0]` | Calage : décalage en fraction de la photo, échelle relative à la largeur de la photo, rotation en degrés (sens horaire). |

### Illustration

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `file` | chemin | **obligatoire** | Image. |
| `caption` | Markdown en ligne | | Légende. |
| `credit` | texte | | Crédit. |
| `place` | `auto` \| `page` \| `none` | `auto` | Avec la liste, en page d'illustrations après le secteur, ou absente du PDF (gardée sur le site). |
| `route` | numéro de voie | | Avec `auto` : l'illustration suit cette voie, si elle tient dans une colonne (ancien réglage, plus proposé par l'éditeur). |
| `width` | nombre de 10 à 100 | largeur d'une colonne | Largeur voulue, en % de la largeur utile de la page. |
| `side` | `left` \| `right` | `right` | Avec `auto` : côté de l'illustration quand les voies l'habillent ou la longent. |

### Voie

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `id` | texte | calculé | Identifiant caché, écrit par l'éditeur (format 9) : une lettre, puis des lettres minuscules et des chiffres, unique dans le topo. Le carnet de la page web s'en sert pour suivre la voie ; ne le changez pas, et retirez-le d'une voie que vous copiez. |
| `num` | texte | **obligatoire** | Numéro, unique dans le secteur. À guillemeter (`"12"`, `"12b"`). |
| `name` | texte | **obligatoire** | Nom. |
| `grade` | cotation | cotation la plus haute des longueurs | Cotation, dans le système du topo (`6a+`, `V+`, `5.10a`, `7A`). |
| `warning` | [Avertissement](#avertissement) | | Interdiction ou avertissement propre à la voie. |
| `description` | Markdown | | Description. |
| `openers` | liste de textes | | Ouvreurs. |
| `status` | `project` \| `closed` | | Voie en projet (tracé en pointillés), ou fermée : tracé gris en tirets, pastille barrée d'une croix rouge, mention « Fermée » en rouge dans les listes (PDF, page web, éditeur). |
| `length` | entier (m) | somme des longueurs | Longueur de la voie. |
| `pitches` | liste de [Longueur](#longueur) | | Longueurs d'une grande voie, du pied au sommet. |
| `line` | [Tracé](#tracé) | | Tracé principal. |
| `lines` | liste de [Tracé](#tracé) | | Tracés sur d'autres photos du secteur : un au plus par photo, jamais celle de `line`, `photo` obligatoire. |
| `choice` | [Voie choisie](#voie-choisie) | | Voie mise en avant (format 6). |

`grade` et `length` absents sont calculés à partir des longueurs pour l'affichage, et jamais écrits.

### Voie choisie

Une voie mise en avant : une fiche détaillée dans le chapitre « Voies choisies » du site (PDF complet et, pour un topo à plusieurs sites, PDF de chaque site seul),
et dans le fascicule quand `pdf.booklet` est vrai.

```yaml
choice:
  draws: 3
  why: Une fissure franche du pied au relais.
  crux: Le pas clé est au **deuxième point**.
  tips: Descente en rappel depuis le relais (25 m).
  frame: [0.30, 0.10, 0.22, 0.60]
```

| Clé | Type | Description |
|---|---|---|
| `draws` | entier | **Obligatoire.** Note, de 1 à 3 dégaines : belle voie, très belle voie, incontournable. 3 : fiche sur une page entière ; 1 ou 2 : sur une demi-page. |
| `why` | Markdown | Pourquoi on l'aime (2000 caractères au plus, comme `crux` et `tips`). |
| `crux` | Markdown | Le pas clé. |
| `tips` | Markdown | Conseils, descente. |
| `frame` | `[x, y, largeur, hauteur]` | Cadre du gros plan sur la photo du tracé principal (`line`), en fractions de la photo, côtés de 0,05 au moins. Absent : cadre calculé autour du tracé. Ignoré (avec un avertissement de `croquis check`) sans `line`. |

### Longueur

| Clé | Type | Description |
|---|---|---|
| `grade` | cotation | **Obligatoire.** |
| `length` | entier (m) | Mètres. |
| `bolts` | entier | Nombre de dégaines. |
| `name` | texte | Nom propre de la longueur. |
| `description` | Markdown en ligne | Court commentaire. |

La longueur *i* va du relais *i−1* (ou du pied) au relais *i* du tracé ; le dernier relais est le sommet. Le lien est
implicite, par l'ordre. `croquis check` avertit quand le nombre de longueurs diffère du nombre de relais.

### Tracé

```yaml
line:
  photo: main
  points: [[0.42, 0.95], [0.40, 0.60], [0.45, 0.12]]
  starts:                       # second pied, qui rejoint le point 1
    - at: 1
      points: [[0.50, 0.96], [0.47, 0.78]]
  belays: [1, { at: 2, type: rappel }]
  top: moulinette
```

| Clé | Type | Défaut | Description |
|---|---|---|---|
| `photo` | identifiant de photo | la photo du secteur s'il n'en a qu'une | Photo du tracé. |
| `points` | liste de `[x, y]` | **obligatoire** | Points normalisés, du pied au sommet. Le tracé est lissé (Catmull-Rom centripète). |
| `starts` | liste de `{ at, points }` (3 au plus) | | Autres départs de la même voie (même numéro, même cotation) : chacun va de son pied (`points`, vers le haut) jusqu'au point `at` du tracé (indice dans `points`, 1 au moins), qu'il rejoint. Dessinés comme le tracé, sans pastille ni relais. |
| `from` | `{ route, belay }` ou `{ route, point }` | | Départ commun (une variante, par exemple) : le tracé propre part du `belay`-ième relais intermédiaire (1 = le premier) de la voie `route` du même secteur, ou de son point `point` (indice dans son tracé propre, 0 = son premier point : `point` ≥ 1), relais ou non. |
| `join` | `{ route, belay }` ou `{ route, point }` | | Arrivée commune (un départ variant) : le tracé commence à côté de la voie `route` et la rejoint en ce relais ou ce point (même convention que `from`). Son dernier point coïncide avec cet endroit ; la voie continue ensuite par le tracé de `route`, qui la dessine : pas de relais à la jonction, et le sommet est celui de `route`. Compatible avec `from` (une voie qui quitte une autre puis la rejoint). |
| `belays` | liste d'entiers ou de `{ at, type }` | | Relais intermédiaires : indices de points. Un entier prend le type par défaut du thème. |
| `top` | [type de relais](#types-de-relais) | défaut du thème | Type du relais final (le dernier point est toujours un relais). |
| `nodes` | liste de [Nœud](#nœud) | | Poignées imposées de certains points ; les autres sont lissés automatiquement. |
| `label` | `[x, y]` | placement automatique | Position de la pastille numérotée. |
| `labels` | liste de nombres dans ]0, 1[ (6 au plus) | | Étiquettes de rappel : la même pastille posée sur le tracé, en fraction de sa longueur (`[0.75]` : aux trois quarts), là où la voie croise ou longe d'autres voies. |
| `grade_pos` | `[x, y]` | milieu du tracé | Position de la cotation écrite sur le tracé. |
| `pitch_pos` | `{n: [x, y]}` | automatique | Grande voie : position de l'étiquette de la longueur n (`{2: [0.4, 0.3]}` pour L2) ; les longueurs absentes restent placées automatiquement. |
| `name` | booléen | `false` | Écrire le nom de la voie le long du tracé. |
| `name_at` | nombre dans ]0, 1[ | 0,62 | Centre du nom, en fraction de la longueur du tracé. |
| `name_side` | `left` \| `right` \| `on` | `left` | Nom à gauche du trait, à droite, ou dessus. |
| `name_size` | nombre de 0,3 à 3 | 1 | Taille du nom de cette voie. |
| `style` | `{ width, dash, halo }` | celui de la photo | Style de ce tracé, mêmes clés que `line_style` de la photo : l'épaisseur se multiplie, le trait et le liseré remplacent. Une voie en projet reste en pointillés sauf `dash` choisi ici. |

`croquis check` refuse un indice hors des points ou en double, et un type inconnu.

#### Types de relais

`relais` (défaut), `moulinette`, `rappel`, `chaine`, `non_relie`, `arbre`, `sommet`, `a_equiper`, `aucun` (pas de
relais : rien n'est dessiné, le tracé continue ; le point reste une fin de longueur). Le défaut se règle
dans le thème (`belay: { default: … }`).

#### Nœud

```yaml
nodes:
  - { at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10] }
```

| Clé | Type | Description |
|---|---|---|
| `at` | entier | **Obligatoire.** Indice du point. |
| `type` | `smooth` \| `symmetric` \| `corner` | Poignées alignées ; alignées et de même longueur ; indépendantes. |
| `in`, `out` | `[dx, dy]` | Poignées, décalages relatifs au point (côté précédent, côté suivant). Obligatoires pour `smooth` et `symmetric` sur un point intérieur. |

Toute autre clé est refusée.

## Panorama

```yaml
panorama:
  image: images/panorama.jpg
  caption: Vue depuis le parking
```

| Clé | Type | Description |
|---|---|---|
| `image` | chemin | **Obligatoire.** Relatif au dossier du topo (`topo.yaml`) ou du site (`site.yaml`). |
| `caption` | Markdown en ligne | Légende. |
| `annotations` | liste d'[Annotation](#annotation) | Éléments dessinés sur le panorama. |

## Affiche

Une page A3 en portrait par site : la falaise et ses secteurs numérotés, leurs voies et leurs cotations extrêmes, les
interdictions, l'accès, les voies par niveau et le code QR du topo en ligne (si son adresse est connue).

```yaml
poster:
  image: images/falaise.jpg
  credit: Marie Dupont
  sectors:
    angelus: [0.24, 0.4]
    metropolis: [0.37, 0.41]
```

| Clé | Type | Description |
|---|---|---|
| `image` | chemin | Vue de la falaise, relative au dossier du site. Sans elle, l'image du panorama. |
| `credit` | texte | Auteur de l'image, écrit au bas de l'affiche. |
| `style` | `"1955"` | Papier jauni, encre noire et rouge, pour un dessin. Absent : la photo, aux couleurs et avec les polices du topo. |
| `sectors` | identifiant de secteur : `[x, y]` | Place de chaque secteur sur l'image, de 0 à 1 depuis le coin haut gauche. Un secteur sans place reste dans la liste. |

## Couverture composée

Clé `cover_design:` de `topo.yaml` et de `site.yaml`, écrite par l'éditeur (« Composer… »). Positions et tailles sont
relatives à la page : la même composition vaut en A4 ou A5, en portrait ou en paysage.

| Clé | Type | Défaut | Rôle |
|---|---|---|---|
| `focus` | `[x, y]` | `[0.5, 0.5]` | Point de l'image (`cover`) gardé visible quand elle est rognée au format de la page (0 à 1). |
| `color` | `#rrggbb` | couleur d'accent | Fond de la couverture sans image. |
| `texts` | liste | | Textes posés sur la couverture (20 au plus). |
| `shapes` | liste | | Formes et dessins (100 au plus), dans l'ordre du dessin : derrière les textes, sauf `front`. |

Chaque texte : `text` (300 caractères au plus, retours à la ligne permis), `x` et `y` (0 à 1 : `y` est le haut du
bloc, `x` son bord gauche, son milieu ou son bord droit selon `align`), `w` (largeur du bloc, 0,05 à 1, défaut 0,9),
`size` (taille en pour cent de la hauteur de la page, 0,5 à 40), `font` (famille ; défaut : la police des titres),
`bold`, `italic`, `align` (`left` | `center` | `right`, défaut `center`), `color` (défaut blanc), `outline` (couleur du
contour, aucun par défaut), `shadow` (ombre portée).

Chaque forme : `kind` (`rect`, `ellipse`, `image` : boîte `x`, `y`, `w`, `h` ; une `image` a son fichier dans `file`,
relatif au dossier du topo ou du site comme `cover`, et ni remplissage ni trait ; `line` : deux `points` ; `path` : tracé à main
levée, courbe lisse passant par ses `points`), `fill` (remplissage d'un rectangle ou d'une ellipse), `stroke` et `width`
(couleur et épaisseur du trait, en pour cent de la hauteur de la page, 5 au plus), `opacity` (0,05 à 1, opaque par
défaut), `radius` (coins d'un rectangle), `arrow` (pointe au bout d'un trait), `front` (devant les textes). Les
coordonnées peuvent déborder un peu de la page (−0,5 à 1,5), dans le fond perdu ; 20 000 points de tracé au plus.

```yaml
cover: images/couverture.jpg
cover_design:
  focus: [0.5, 0.3]
  texts:
    - {text: Les topos du pays beaunois, x: 0.5, "y": 0.08, size: 9, font: Abril Fatface, shadow: true}
    - {text: "Escalade\nen Côte-d'Or", x: 0.94, "y": 0.85, w: 0.5, size: 4, align: right, italic: true}
  shapes:
    - {kind: rect, x: 0, "y": 0.05, w: 1, h: 0.14, fill: '#000000', opacity: 0.4}
    - {kind: line, points: [[0.1, 0.9], [0.5, 0.82]], stroke: '#f1d750', width: 0.6, arrow: true}
```

La police est cherchée dans le thème du topo, puis parmi les polices installées sur l'ordinateur (pas sur le service
hébergé) ; ses fichiers sont copiés à côté du gabarit du PDF à chaque génération. Introuvable, elle est remplacée par
la police des titres, avec un avertissement.

## Annotation

Élément libre dessiné sur une photo de secteur ou un panorama, hors des voies. Au plus 500 par image.

| Clé | Type | Pour | Description |
|---|---|---|---|
| `kind` | `path` \| `text` \| `picto` \| `zone` \| `belay` | tous | **Obligatoire.** `belay` : relais posé hors des voies. |
| `points` | liste de `[x, y]` | `path` (2 au moins), `zone` (3 au moins) | Tracé lissé, ou polygone fermé. 500 points au plus. |
| `style` | `sentier` \| `fleche` \| `double` \| `rappel` \| `linkup` \| `limite` \| `trait` | `path` | Pointillés (défaut), trait terminé par une pointe, trait avec une pointe à chaque bout, descente en rappel (trait mixte, pointe au bout), linkup possible entre deux voies (points ronds, pointe au bout), tirets rouges, ou trait plein sans pointe. |
| `head` | `effilee` \| `triangle` \| `chevron` \| `arrondie` \| `harpon` \| `incurvee` \| `point` | `path` fléché (`fleche`, `double`, `rappel`, `linkup`) | Forme de la pointe : triangle à base creusée (défaut), triangle plein compact, chevron ouvert, triangle aux coins arrondis, une seule barbe, côtés incurvés, ou chevron avec un rond plein au départ (pas sur une double flèche). Sa taille suit l'épaisseur du trait (`size`), et le trait s'arrête sous la pointe. |
| `at` | `[x, y]` | `text`, `picto`, `belay` | Position. |
| `text` | texte (200 caractères au plus ; 8 lignes au plus pour un `text`) | tous | Texte, précision du pictogramme ou du relais, libellé du tracé, ou motif de la zone. |
| `picto` | `interdit` \| `faune` \| `chute_pierres` \| `danger` \| `info` \| `eau` \| `parking` \| `acces` \| `descente` \| `instable` \| `abri` \| `vue` \| `passage_interdit` \| `secours` \| `bivouac` \| `soleil` \| `sapin` \| `feuillu` \| `arbre_mort` \| `buisson` \| `herbe` \| `bloc` \| `eboulis` \| `grotte` \| `cairn` \| `echelle` \| `corde_fixe` \| `grimpeur` | `picto` | Panneau, ou dessin du terrain (à partir de `sapin`). |
| `belay` | `relais` \| `moulinette` \| `rappel` \| `chaine` \| `non_relie` \| `arbre` \| `sommet` \| `a_equiper` \| `aucun` | `belay` | Type de relais. |
| `period` | texte | `zone` | Période (« du 15/02 au 15/06 »). |
| `size` | nombre de 0,25 à 4 | `text`, `picto`, `belay` | Taille (défaut 1). |
| `color` | `#rrggbb` | `path`, `zone`, `text` | Couleur (défaut : celle du style). |
| `fill` | `hachures` \| `teinte` \| `contour` | `zone` | Remplissage : hachures (défaut), aplat transparent, contour seul. |
| `font` | texte (80 caractères au plus) | `text` | Famille de police (défaut : celle des titres du thème). |
| `weight` | `bold` \| `regular` | `text` | Graisse (défaut : gras). |
| `italic` | booléen | `text` | Italique. |
| `bg` | `etiquette` \| `contour` \| `aucun` | `text` | Fond : étiquette blanche arrondie (défaut), lettres cernées de blanc, ou lettres seules. |
| `align` | `left` \| `center` \| `right` | `text` | Alignement (défaut : centré). |
| `rotate` | nombre de -180 à 180 | `text` | Rotation, en degrés. |
| `leader` | `[x, y]` | `text` | Bout d'un trait de rappel, de l'étiquette à ce point. |
| `locked` | booléen | tous | Verrouillée dans l'éditeur (ne se sélectionne plus sur la photo) ; sans effet sur le rendu. |

### Styles d'annotation enregistrés

`annot_styles:` de `topo.yaml` : des réglages nommés, partagés par toutes les photos et tous les panoramas du topo
(« Sentier d'accès », « Avertissement »…). Un style porte le type et ses réglages, jamais de position ni de texte.

| Clé | Type | Description |
|---|---|---|
| `name` | texte (40 caractères au plus) | **Obligatoire.** Nom, unique sans égard à la casse. |
| `kind` | `path` \| `text` \| `picto` \| `belay` \| `zone` | **Obligatoire.** |
| `style`, `head`, `picto`, `belay`, `size`, `color`, `fill`, `font`, `weight`, `italic`, `bg`, `align` | | Comme une [annotation](#annotation) du même type. |

## Avertissement

`warning:` d'un site, d'un secteur ou d'une voie : une phrase de 200 caractères au plus, sur une ligne, sans caractère
de contrôle, Markdown en ligne permis. À guillemeter dès qu'elle contient « : ». Le texte est toujours affiché, sans
aucune logique de date : c'est à l'auteur de le retirer.

## Traductions

Un topo s'écrit dans sa langue principale (`lang`) et peut être publié dans d'autres langues (`langs`). Les traductions
sont rangées à côté des données, jamais mêlées à elles : un topo sans traduction reste exactement le même. L'usage
(éditeur, page web, PDF) est expliqué dans le guide [Traduire un topo](guide/traduire.md).

- **Textes courts** (titre, noms, descriptions, approches, avertissements, légendes des photos et des illustrations,
  textes des annotations et de la couverture, rôles des crédits, titres des pages) : un fichier `i18n/<langue>.yaml`
  dans le dossier du topo (textes de `topo.yaml`) et dans celui de chaque site (`site.yaml`, ses secteurs et leurs
  voies). Dans une bibliothèque, les traductions d'un site vivent avec le site : tous les topos qui le reprennent en
  profitent.
- **Textes longs** (introduction, pages libres) : un fichier frère traduit en entier, `intro.<langue>.md` à côté de
  `intro.md`, `pages/<nom>.<langue>.md` à côté de `pages/<nom>.md`. Sa première ligne garde l'empreinte de l'original
  traduit, `<!-- source: sha256:… -->` : quand l'original change, la traduction est à revoir.

```yaml
# sites/<site>/i18n/en.yaml
lang: en                      # facultatif ; s'il est là, égal au nom du fichier
texts:
  "Dalle facile aux bonnes prises.": "Easy slab with good holds."
  "Suit une fissure nette.": {text: "Follows an obvious crack.", review: true, from: "Suit une fissure évidente."}
```

| Clé | Type | Description |
|---|---|---|
| `lang` | code de langue | Langue du fichier (`en`, `de`…) : celle de son nom. |
| `texts` | table | Texte d'origine -> traduction. La traduction s'écrit seule, ou `{text, review, from}` ; `review: true` : le texte d'origine a changé depuis, traduction à revoir ; `from` : le texte d'origine qui a été traduit (revenir à ce texte, par exemple en annulant, efface la marque). |

- La clé d'une traduction est le **texte d'origine**, tel qu'il est écrit dans les données (sans les espaces et les
  sauts de ligne de début et de fin) : elle survit aux renumérotations et aux déplacements, et un texte répété se
  traduit une seule fois. Quand le texte d'origine change dans l'éditeur, la traduction suit le nouveau texte, marquée
  `review: true`.
- **Dans l'éditeur** : les langues publiées se cochent dans Informations (« Publier aussi en ») ; l'onglet
  Traductions du topo réunit tous les textes (groupés par site et par secteur, avec les filtres « à traduire » et
  « à revoir ») et les textes longs côte à côte ; le panneau Infos d'un secteur indique ce qui reste à traduire. Le
  menu Aperçu ouvre la page web et le PDF complet dans chaque langue, et la fenêtre « Pour l'imprimerie » demande la
  langue.
- Un texte sans traduction est publié dans la langue principale.
- Les **noms** (topo, sites, secteurs, voies, longueurs) sont des noms propres : ils restent tels quels, sauf s'ils
  ont une entrée dans `texts`.
- `croquis check` signale, sans bloquer, les traductions à revoir, les entrées dont le texte d'origine n'existe plus,
  et donne pour chaque langue de `langs` le nombre de textes traduits.
- **Site web** : la langue principale est à la racine du site, chaque langue de `langs` dans son dossier, avec la
  même arborescence (`en/index.html`, `en/secteurs/<secteur>.html`, `en/<site>/…`). Les images, les feuilles et les
  polices sont celles de la racine. Un sélecteur de langue, dans l'en-tête, mène à la même page dans chaque langue.
  Le navigateur n'est jamais redirigé d'office.
- **PDF** : chaque langue publiée a ses PDF, mis en page à part : `build/pdf/<topo>.pdf` pour la langue principale
  (inchangé), `build/en/pdf/<topo>.en.pdf` pour l'anglais ; de même pour le PDF de chaque site seul
  (`build/en/pdf-sites/<site>/<topo>-<site>.en.pdf`) et les fichiers de l'imprimerie (`build/en/print/`). Joints au
  site, ils gardent ces noms (`<topo>.en.pdf`, `<site>/<topo>-<site>.en.pdf`) et chaque page propose ceux de sa
  langue.
- Une langue de `langs` est publiée seulement si croquis sait écrire ses libellés (`internal/i18n/locales/`) ; sinon,
  `croquis check` le signale.

## Textes Markdown

`intro.md`, les pages libres et les champs `description` et `approach` sont en Markdown : paragraphes, `## titres`,
listes, citations, `---`, gras, italique, liens. S'y ajoutent :

- **Passages alignés** : `::: center` (ou `right`, `justify`, `left`) seul sur une ligne, le passage, puis `:::`. Ils
  ne s'imbriquent pas, et un bloc jamais fermé reste du texte.
- **Images**, dans les pages libres seulement, seules sur leur ligne et relatives au dossier du site :
  `![légende](images/photo.jpg "titre facultatif"){moyenne droite}`. La taille vaut `petite`, `moyenne` ou `grande`, et
  la position `gauche`, `centre`, `milieu` (PDF : entourée par le texte) ou `droite` ; les mots anglais sont acceptés
  (`middle` pour `milieu`).

Les légendes et les avertissements acceptent le Markdown **en ligne** seulement (gras, italique, liens).

## Thème (`theme/theme.yaml`)

Un topo peut avoir son propre thème dans `theme/` (fichier `theme.yaml`, et éventuellement des gabarits). Ce fichier
est fusionné clé par clé avec le thème embarqué qu'il nomme par `base:`. La référence commentée de toutes les clés est
[`themes/default/theme.yaml`](../themes/default/theme.yaml) :
- `fonts` : polices ;
- `text` : tailles sur les tracés ;
- `lines` : style des tracés (`width`, `dash`, `halo`, voir `line_style` des photos), ajustable par photo et par voie ;
- `belay` : relais par défaut ;
- `pitches` : étiquettes et halo des grandes voies ;
- `pdf` : échelle, marges, coins, titres, pied de page, pages portrait (`portrait` : par défaut toutes sauf les
  secteurs ; `[]` : tout en paysage) ;
- `colors` : couleurs du texte, d'accent, d'avertissement, et des bandes de cotation.

Une valeur hors bornes est refusée au chargement du thème.

## Écritures anciennes

Encore lues, signalées par `croquis check` et réécrites par l'éditeur au premier enregistrement :

| Écriture | Où | Équivalent actuel |
|---|---|---|
| `sectors/` à la racine, `location`, `parking`, `foot` et `sectors` dans `topo.yaml` | topo | format à sites (`croquis migrate`) |
| `size: l\|m\|s` (40, 32, 24 %) et `scale` | illustration | `width` (`size` × `scale`) |
| `place: list`, `after` ou `photo` | illustration | `place: auto` |
| `place: full` | illustration | `place: page`, `width: 100` |
| `offset` | illustration | ignoré |

## Fichiers qui ne sont pas des données du topo

- `build/` : sorties de `croquis build`, régénérables, jamais lues.
- `.corbeille/` : fichiers supprimés depuis l'éditeur, gardés pour être récupérés, jamais lus.
- `*.bak` : copies de sécurité de l'éditeur.
- Le compte d'hébergement connecté (GitHub, Codeberg…) est rangé dans le dossier de configuration de l'utilisateur
  (sous Linux, `~/.config/topo/`), jamais dans le topo.
