# Le PDF et la page web

Un topo produit deux choses à partir des mêmes données : un **PDF** à imprimer (construit par
[Typst](https://typst.app)) et une **page web** statique, qui se lit aussi hors ligne sur un téléphone. Ce guide
explique ce que l'on peut régler, depuis l'éditeur ou dans les fichiers.

La référence complète des fichiers, clé par clé, est dans [docs/format.md](../format.md). Ici, on explique à quoi
servent les réglages.

## Sommaire

- [Comment un topo est rangé](#comment-un-topo-est-rangé)
- [Un ou plusieurs sites](#un-ou-plusieurs-sites)
- [Textes : introduction, descriptions, pages libres](#textes--introduction-descriptions-pages-libres)
- [Interdictions et avertissements](#interdictions-et-avertissements)
- [Les voies sur la photo](#les-voies-sur-la-photo)
- [Mise en page d'un secteur dans le PDF](#mise-en-page-dun-secteur-dans-le-pdf)
- [Voies choisies](#voies-choisies)
- [Accès, recherche et lecture hors ligne](#accès-recherche-et-lecture-hors-ligne)
- [Thèmes](#thèmes)

## Comment un topo est rangé

Un topo est un dossier :

```
mon-topo/
  topo.yaml                         le topo : titre, cotation, crédits, licence, PDF…
  intro.md                          son introduction
  images/                           couverture, panorama
  sites/bouilland/site.yaml         un site : nom, description, accès, position…
  sites/bouilland/pages/            ses pages libres (histoire…)
  sites/bouilland/sectors/          un fichier par secteur : photos, voies, tracés
  sites/bouilland/images/           les photos du site
  build/                            ce que croquis génère (pdf/, site/) : jamais à modifier
```

Tout ce qu'un topo utilise reste dans son dossier. Les chemins d'images d'un secteur sont relatifs au fichier du
secteur (`../images/mur.jpg`).

Plusieurs topos qui partagent des sites forment une **bibliothèque** : voir [Bibliothèques](bibliotheque.md).

## Un ou plusieurs sites

- Avec **un seul site**, le PDF et la page web ne montrent pas de niveau « site » : l'accueil présente directement les
  secteurs.
- Avec **plusieurs sites**, l'accueil de la page web montre une carte par site ; chaque site a sa page (description,
  accès, carte, panorama, secteurs) et le PDF une page d'ouverture par site. La table des matières et l'index des
  voies sont groupés par site.
- **Chaque site, un petit topo** : dans un topo à plusieurs sites, `croquis build --pdf` produit aussi le PDF de chaque
  site seul (`build/pdf-sites/<site>/<topo>-<site>.pdf`), avec sa propre couverture (`cover:` du site). Publié avec le PDF
  (`--site-pdf`, ou la case « Proposer aussi le PDF » de Publier), il se télécharge depuis la page du site.
- **Site en construction** : `draft: true` dans `site.yaml` (case « Site en construction » dans l'éditeur). Le PDF et
  la page web publiés le nomment, grisé, sans rien en montrer ; l'éditeur le montre en entier pour continuer à y
  travailler.

## Textes : introduction, descriptions, pages libres

L'introduction, les descriptions et les pages libres s'écrivent en Markdown : paragraphes, `## titres`, listes,
citations, gras, italique, liens. Dans l'éditeur, les pages s'écrivent directement mises en forme, comme dans un
traitement de texte.

**Pages libres d'un site.** Une histoire de la falaise, des anecdotes, des conseils : chaque page est un fichier
Markdown du site, citée dans `site.yaml` :

```yaml
pages:
  - { title: Histoire du site, file: pages/histoire.md }
```

Elle devient une page de la page web et un chapitre du PDF, juste avant les secteurs du site.

**Images dans une page.** Seule sur sa ligne : `![Le mur](images/mur.jpg)`. Un réglage facultatif suit :
`{moyenne droite}`. La taille vaut `petite`, `moyenne` ou `grande`, et la position `gauche`, `centre`, `milieu` ou
`droite`. Dans le PDF, une image petite ou moyenne à gauche ou à droite est habillée par le texte qui suit, comme dans
un journal : il coule le long de l'image, puis reprend toute la largeur dessous. **Au milieu**, le texte l'entoure :
trois lignes au-dessus sur toute la largeur, puis une colonne à gauche et une à droite de l'image, puis toute la
largeur dessous ; un texte trop court pour remplir les deux côtés l'habille seulement à droite. Si l'image ne tient
plus en bas de la page, elle passe en haut de la suivante. Sur le site web, une image au milieu est centrée.

**Passages alignés.** `::: center` (ou `right`, `justify`, `left`) seul sur une ligne, le passage, puis `:::`.

## Interdictions et avertissements

Une falaise fermée pour la nidification, une voie dangereuse : `warning:` sur un site, un secteur ou une voie (champ
« Interdiction / avertissement » dans l'éditeur).

```yaml
name: Ultime atome
warning: "Secteur interdit du 15/02 au 15/06 pour cause de nidification."   # tout le secteur
routes:
  - num: "11"
    name: Conduite à gauche
    warning: Escalade interdite du 15/02 au 15/06.                          # cette voie
```

C'est une phrase (200 caractères au plus), toujours affichée : croquis ne lit pas les dates, c'est à vous de la retirer.

- **Dans le PDF** : une ligne rouge sous la photo du secteur, avec un sens interdit (lisible même en noir et blanc) ; sans
  photo, sous le titre. Une page de liste qui suit la photo n'a qu'un petit sens interdit à côté du nom du secteur. Une
  voie qui porte sa propre interdiction en a un aussi près de son numéro, sur la photo et dans la liste. L'interdiction
  d'un secteur ou d'un site n'est pas répétée sur chaque voie.
- **Sur la page web** : un bandeau en haut de la page et les mêmes marques sur les voies qui portent leur propre
  interdiction. L'index des voies, loin du bandeau, marque toutes les voies concernées, y compris par l'interdiction
  du secteur ou du site ; les cartes de secteur aussi.

La couleur se règle dans le thème (`colors.warning`) ; croquis refuse une couleur trop peu lisible avec du texte blanc.

## Les voies sur la photo

### Le tracé

Chaque voie a un tracé : des points posés du pied au sommet, lissés en une courbe identique dans le PDF, la page web
et l'éditeur. Dans le fichier, ce sont des coordonnées entre 0 et 1 (origine en haut à gauche) ; on ne les écrit
presque jamais à la main.

### Les relais

Le dernier point est toujours un relais ; d'autres points peuvent l'être. Chaque relais a un type, dessiné par un
symbole :

| Type | Symbole |
|---|---|
| `relais` (par défaut) | cercle blanc |
| `moulinette` | cercle et flèche vers le bas |
| `rappel` | cercle et « R » |
| `chaine` | disque noir à anneau blanc |
| `non_relie` | deux points |
| `arbre` | sapin |
| `sommet` | triangle |
| `a_equiper` | cercle en pointillés |
| `aucun` | rien : « pas de relais », le tracé continue (le point sépare toujours deux longueurs) |

Les symboles sont expliqués dans une **légende unique** : une page « Légende » sur le site web (lien sous chaque
photo et en pied de page), un encadré sous la table des secteurs dans le PDF, et de même dans le PDF de chaque site
(ses seuls symboles). Elle liste, une fois chacun, ce que dessinent les photos : types de relais (ceux des voies et
des annotations), grande voie, projet, voie fermée, pictogrammes, chemins et zones.

### Grandes voies

Une voie de plusieurs longueurs décrit chaque longueur, du pied au sommet :

```yaml
- num: "1"
  name: Grande voie
  pitches:
    - { grade: 5c, length: 30, bolts: 9 }
    - { grade: 6b, length: 35, bolts: 11, description: Beau **pilier**. }
    - { grade: 6a+, length: 25 }
```

La longueur 1 va du pied au premier relais, la longueur 2 jusqu'au suivant, et ainsi de suite : il suffit que le
tracé ait autant de relais que de longueurs (`croquis check` prévient sinon). La cotation et la longueur de la voie se
calculent toutes seules. Sur la photo, chaque longueur prend la couleur de sa cotation, avec une étiquette « L2 » ; un
liseré sombre continu distingue la grande voie. Dans l'éditeur, la section **Grande voie** de la fiche montre les
longueurs en échelle, sommet en haut.

### Départ commun

Une voie qui reprend le début d'une autre (une variante, une voie qui part d'un relais) part d'un de ses relais ou
d'un point de son tracé : la partie commune n'est dessinée qu'une fois. Valable pour toute voie, simple ou grande voie.
Dans l'éditeur : carte « Départ » de la fiche, « Part d'une autre voie ». Pour une voie déjà tracée, croquis propose
l'endroit où son tracé quitte l'autre voie et retire la partie tracée en double ; elle devient ainsi une variante.

### Départ variant

À l'inverse, une variante peut partir à côté d'une voie et la rejoindre plus haut (un départ direct, par exemple) :
son tracé finit sur un point de l'autre voie, sans relais à cet endroit, et la voie continue par le tracé de l'autre
jusqu'à son sommet (`join` dans le YAML). Dans l'éditeur, il suffit de finir le tracé sur un point de l'autre voie, ou
d'y glisser son dernier point (aimant) ; le menu ⋯ du tracé, « Ne plus rejoindre la voie… », la détache.

### Plusieurs étiquettes sur une voie

Là où une voie croise ou longe d'autres voies, son numéro au pied ne suffit pas toujours. « + Étiquette sur le
tracé » (dans la fiche, « Sur la photo ») pose un **rappel** : la même pastille, sur le trait. On la fait glisser sur
la photo, elle reste sur le tracé ; × la retire. Les rappels figurent dans le PDF et sur la page web.

### Voies des secteurs voisins

Une voie à la frontière de deux secteurs est décrite dans l'un, pleine et entière ; l'autre peut la montrer à titre
indicatif. Dans l'éditeur, sous la liste des voies, « **+ Voie d'un secteur voisin…** » : choisir le secteur puis la
voie, « Ajouter et tracer ». Elle est tracée en tirets, sans cotation ni relais, et sa pastille porte son numéro précédé
de l'abréviation de son secteur (« M4 » : voie 4 du Mur d'échauffement). Son nom et sa cotation restent ceux de son
secteur ; sa fiche ne garde que son tracé, un lien vers son secteur et « Retirer de ce secteur ». La légende de la
photo dans le PDF et la page web la nomment (« Voies voisines : M4 La fissure, 5c — Mur d'échauffement »), avec un lien
sur la page web.

L'abréviation d'un secteur se règle dans « Infos du secteur », menu ⋯ (4 caractères au plus) ; sans elle, c'est l'initiale de son nom.

### Le nom le long du tracé

« Nom le long du tracé » (dans la fiche, « Sur la photo ») écrit le nom de la voie sur la photo, le long de son
tracé. On règle son côté, sa position et sa taille ; un nom trop long rétrécit tout seul.

### Une voie sur plusieurs photos

Une voie visible à la jonction de deux photos peut avoir un tracé sur chacune.

### Ce qui est dessiné sur une photo

Certaines photos portent déjà des tracés peints. Le réglage **Montrer dans le PDF et la page web** de la photo
choisit ce que croquis y dessine : automatique (par défaut : les tracés et numéros seuls sur une vue d'ensemble à
sous-secteurs, tout sinon), tout (tracés, cotations, pastilles), tracés et numéros seuls, pastilles seules, ou rien. Sur la page web, les tracés masqués
apparaissent au survol ou au toucher d'une voie de la liste.

### Taille du texte

Cotations, noms et pastilles ont une taille de base, réglable à trois niveaux qui se multiplient : le thème (tout le
topo), la photo, et la voie (pour son nom). Les facteurs vont de 0,3 à 3.

### Sur la page web

Sur la page web, les numéros sont en une rangée sous la falaise, reliés au pied de leur voie ; ceux des voies qui partent
ensemble sont écrits sur leur propre branche. Sous une vue d'ensemble trop chargée, seuls les sous-secteurs sont nommés. Les
pastilles du PDF reviennent dans la vue agrandie et à l'impression de la page.

Survoler ou toucher une voie (tracé, numéro, nom) affiche sa fiche en infobulle ; un appui long, ou « Voir dans la
liste », amène à la fiche dans la liste.

## Mise en page d'un secteur dans le PDF

Dans l'éditeur de secteur : menu ⋯ › **Mise en page du PDF**. Un aperçu cliquable montre les vraies pages du secteur.

### Disposition

- **Automatique** (par défaut) : photo et liste des voies sur la même page quand elles y tiennent sans trop réduire la
  photo ;
- **Photo au-dessus** : la photo au-dessus de la liste ;
- **Séparées** : une page pour la photo, une pour la liste ;
- **Compacte** : photo et liste sur la même page dès que possible.

Quand la photo est à côté de la liste, elle peut être à gauche ou à droite (réglage de la photo).

**Secteur à plusieurs photos** : la première avec la liste et les autres seules (par défaut), toutes côte à côte
au-dessus de la liste, ou une partie par photo avec les voies tracées dessus.

### Illustrations

Des images qui illustrent la liste des voies (un grimpeur, un topo, une carte). Trois réglages, dans la
section Illustrations du secteur et dans l'aperçu du PDF :

- **où** : avec les voies, sur une page d'illustrations après le secteur, ou hors du PDF (elle reste sur la page web) ;
- **taille** : un curseur, en pourcentage de la page (aussi les poignées de l'aperçu, ou les flèches ← →). Par défaut,
  la largeur d'une colonne (« colonne ») ; plus large qu'une colonne, les voies l'habillent ;
- **côté** : à droite (par défaut) ou à gauche des voies.

Une illustration « après la voie N » (ancien réglage, clé `route`) garde sa place, mais seulement si elle tient dans une
colonne ; le panneau le signale et permet de retirer ce réglage.

croquis essaie de placer une illustration dans les colonnes de la liste, puis **habillée par les voies**, comme dans un
journal (en haut de la page, les premières voies la longent, les suivantes reprennent toute la largeur dessous), puis à
côté de la liste, puis dessous. Une fiche de voie n'est jamais coupée : elle passe sous l'image si elle ne tient plus à
côté. Ce qui ne tient pas
part sur une page d'illustrations, sans jamais rien perdre. **Réduire une illustration la ramène vers la liste** et
peut économiser une page. Les photos, elles, ne sont jamais réduites pour faire de la place.

### Sauts de page

Pour forcer la liste à changer de page avant une voie : « Couper ici » au survol du début d'une voie dans l'aperçu.
Les sauts s'accrochent aux voies, pas aux numéros de page : ils survivent à l'ajout d'une voie.

## Voies choisies

Les voies que les auteurs veulent mettre en avant. Dans l'éditeur, carte « Voie choisie » d'une voie : cochez
« Mettre cette voie en avant », puis donnez sa note, d'une à trois dégaines (belle voie, très belle voie,
incontournable). Trois textes facultatifs la présentent : pourquoi on l'aime, le pas clé, conseils et descente
(Markdown, traduits comme les autres textes).

Chaque voie choisie a sa fiche dans le PDF : une page entière pour trois dégaines, une demi-page pour une ou deux.
La fiche montre un gros plan de la voie, à fond perdu, fondu dans la page du côté des textes. Elle donne aussi son
nom, sa cotation, ses ouvreurs, ses dégaines et ses textes. En pleine page s'ajoute le secteur, avec le gros plan
situé dans la photo entière. Le gros plan se cadre tout seul autour du tracé ; « Régler sur la photo » le tire à la
main, « Automatique » revient au cadre calculé.

Les fiches forment le chapitre « Voies choisies » de chaque site, après ses secteurs, dans le PDF complet et, pour un
topo à plusieurs sites, dans le PDF de chaque site seul : une table (numéro, voie, secteur, cotation, dégaines, page), puis les fiches, des plus notées aux
moins notées. Sur le site web, la voie porte ses dégaines et ses textes dans la liste du secteur.

Le fascicule des voies choisies est un PDF à part par site : sa couverture, puis le chapitre seul. Il se règle dans
l'onglet **Informations** du topo, carte « Format du PDF » (« Fascicule des voies choisies »). `croquis build` l'écrit
dans `build/pdf-choices/<site>/<topo>-<site>-voies-choisies.pdf` (pour une langue traduite :
`build/<langue>/pdf-choices/<site>/…`). Il apparaît dans les téléchargements du site seulement si le PDF est joint
au site (`--site-pdf`, ou la case « Proposer aussi le PDF » de Publier).

## Accès, recherche et lecture hors ligne

### Accès GPS

Trois points facultatifs par site, en degrés décimaux :

```yaml
location: { lat: 47.10000, lon: 4.78000 }   # position générale du site
parking:  { lat: 47.09871, lon: 4.77632 }   # où l'on se gare
foot:     { lat: 47.09934, lon: 4.77705 }   # pied de la falaise
```

- **Page web** : une section **Accès**, repliée sur téléphone, avec une ligne par point : ses coordonnées (un toucher
  les copie), un bouton **Itinéraire** (OpenStreetMap) et un menu ⋯ (application de cartes du téléphone, Google Maps,
  voir sur la carte). Ce ne sont que des liens : rien n'est chargé depuis ces services.
- **Départ d'un secteur** : le champ « Départ du secteur », dans « Infos du secteur », menu ⋯ (`foot: { lat, lon }`), ajoute cette
  ligne à la page du secteur.
- **Choisir un point** : « Choisir sur la carte… » garde le repère au centre. On glisse la carte dessous, ou on touche
  l'endroit voulu ; deux doigts, la molette ou les boutons + et − zooment.
- **Sentier** : dans les informations du site, « Tracer sur la carte… » le dessine du parking à la falaise, d'un trait au
  doigt, au stylet ou à la souris, ou point par point. « Corriger » déplace, ajoute ou retire un point. Au stylet, les
  doigts servent toujours à déplacer la carte. « Importer un fichier GPX… » reprend la trace d'une marche enregistrée
  avec une application de randonnée, allégée (écarts de 3 m). La longueur du sentier s'affiche sur la page.
- **Fichier GPX** : un bouton de la section Accès donne le parking, le pied, le départ de chaque secteur et le sentier, à
  ouvrir dans une application de randonnée. Il fait partie de la lecture hors ligne.
- **PDF** : sur la page d'ouverture du site, un **code QR** de l'itinéraire vers le parking, avec les coordonnées.

### Recherche

La page **Toutes les voies** du site web cherche dans tout le topo par nom, numéro, secteur, cotation, ouvreur, et par
mot-clé dans les descriptions, les avertissements et les longueurs (« dalle », « dévers », « réglette » ; accents et
majuscules ignorés). Il filtre par couleur de cotation, par fourchette de cotation (de 6a+ à 7a), par site, secteur et
longueur, et peut ne garder que les grandes voies, les voies sous avertissement, ou masquer projets et voies fermées
(une case qui ne changerait rien dans le topo n'est pas proposée). Depuis toutes les autres pages, le champ de
recherche de l'en-tête (la loupe, sur téléphone) y mène. Au clavier : `/` pour chercher. Les filtres sont dans
l'adresse (`voies.html?q=dalle&gmin=6a&gv=1`) : une recherche se partage par un lien.

### Affiche d'un site

Une page A3 à imprimer (elle passe aussi en A4) pour le parking, le gîte ou le club : la vue de la falaise avec ses secteurs
numérotés, la liste des secteurs avec leur nombre de voies et leurs cotations extrêmes, les interdictions en rouge, l'accès et
le code QR du topo.

Dans l'onglet **Informations** du site, carte « Affiche » : « Préparer une affiche », puis choisissez une vue d'ensemble sans
texte écrit dessus (sans choix, c'est l'image du panorama). « **Placer les secteurs…** » : touchez la falaise au milieu de chaque
secteur, l'un après l'autre. Le style **1955** (papier jauni, encre noire et rouge) convient à un dessin.

« Voir l'affiche » la construit tout de suite sur ordinateur. Elle est publiée avec les PDF du topo, en bouton sur la page du
site ; `croquis build` l'écrit dans `build/pdf-posters/`.

### Image à partager

Sur la page d'un secteur, le bouton de partage d'une voie fait une image à envoyer : la photo cadrée sur la voie et,
dessous, sa fiche comme dans la liste du topo (numéro, nom, cotation, description, ouvreur), reliée au pied de la voie par
un pointillé ; le bas de la photo se fond dans le papier. « **Image à partager** », sous la photo, montre toutes ses
voies, leurs numéros en rangée sous la falaise (et sur leur branche, quand plusieurs partent du même pied), et leur liste (jusqu'à 90 voies ; au-delà, la photo seule), sans couper aucun nom. Sous une vue
d'ensemble, le nom de chaque sous-secteur vient sous ses numéros et la liste est rangée par sous-secteur ; un panorama très
étiré est montré sur deux bandes. Couleurs et polices sont celles du thème, toujours sur fond clair. L'image porte l'adresse du topo, le crédit de la photo et les
interdictions du secteur. Sur téléphone, « Partager » ouvre les applications de l'appareil ; partout, « Enregistrer »
garde le fichier. L'image est fabriquée par le navigateur : rien n'est envoyé ni ajouté au site.

Dans l'éditeur, « Image à partager » fait la même image sans publier le site : menu ⋯ du secteur pour la photo affichée,
menu ⋯ d'une voie pour sa fiche. Elle s'ouvre dans le navigateur ; dans l'application Android, elle s'ouvre sur place,
« Partager » l'envoie à une autre application et garde une copie dans la galerie (album Croquis).

### Carnet personnel

Sur la page d'un secteur, chaque voie a une **case** : la cocher la note faite, à la date du jour. La date à côté (ou
« ⋯ » tant que la case est vide) ouvre le détail : une autre date, une note, ou « à faire ». Dans « Toutes les voies », **Mon carnet** donne le bilan et n'affiche, au choix, que les voies faites, à faire ou pas encore
notées. Il n'y a rien à régler dans le topo.

Le carnet appartient à la personne qui grimpe : il reste dans le navigateur de son appareil, sans compte ni envoi, et
marche hors ligne. Il ne passe donc pas d'un appareil à l'autre, et disparaît si on efface les données du navigateur :
**Garder une copie** l'enregistre dans un fichier, **Reprendre une copie** le remet, ici ou sur un autre appareil. Une
voie est suivie par un identifiant caché, écrit par l'éditeur : renommée, renumérotée ou changée de secteur, elle garde sa
place dans le carnet. Retirée du topo, elle y reste, listée à part. Si le site change d'adresse, le carnet se reprend aussi par une copie.

### Lecture hors ligne

La page web s'installe comme une application (sur l'écran d'accueil du téléphone). À la première visite, elle
télécharge discrètement toutes ses pages et ses images en taille moyenne : sans réseau, au pied de la falaise, tout
reste consultable, sauf le PDF, à télécharger avant. La mention « Disponible hors ligne » en bas de page dit quand c'est prêt. Chaque nouvelle
publication remplace l'ancienne version. Il faut que la page soit servie en HTTPS (c'est le cas sur GitHub Pages et
Codeberg Pages).

## Thèmes

Un thème décide de l'allure du PDF et de la page web : polices, couleurs, marges, coins des photos. Le plus simple est
de passer par l'onglet **Apparence** de l'éditeur (voir [l'éditeur](editeur.md#apparence)).

### Sept styles

| Style | Nom | Allure |
|---|---|---|
| Classique | `default` | titres manuscrits, couleurs vives, photos aux coins arrondis (par défaut) |
| Sobre | `sobre` | une seule police, gris foncé au lieu des couleurs, coins carrés ; pensé pour l'impression |
| Compact | `compact` | textes et marges resserrés, titres en bandeau : plus de voies par page |
| Balisage | `balisage` | pierre claire et rouge des marques de sentier, titres Overpass précédés de la marque blanc et rouge des GR ; chaque voie a sa marque peinte, sur la photo comme dans la liste |
| Relief | `relief` | papier de carte et courbes de niveau en fond, couleurs adoucies, titres Barlow et texte Source Serif ; voies en légende de carte et profil de la paroi sous la photo |
| Affiche | `affiche` | bleu nuit, crème et soleil d'une affiche de voyage des années 30, titres Jost ; titre en grand bandeau, photo en deux tons, cotations en grand dans la couleur du niveau |
| 1955 | `"1955"` (entre guillemets) | l'allure des vieux topos : la falaise dessinée au trait, voies en tirets, tout à l'encre noire, titres dans un cadre, liste des voies tapée à la machine |

Chaque style vaut pour le PDF et pour la page web (polices, couleurs ; Balisage, Relief et Affiche changent aussi le
fond et le texte du site, en clair comme en sombre, la forme des numéros sur la photo et la liste des voies).

**1955** montre vos dessins : on dessine chaque falaise une fois, avec l'outil [Schéma](editeur.md#dessiner-la-falaise) de
l'éditeur. Une photo pas encore dessinée reste une photo, et les dessins ne se voient dans aucun autre style : on peut
donc les préparer sans rien changer au topo publié.

**Garder son style et proposer 1955 en plus** : onglet Apparence, case **« Proposer aussi la version 1955 »**
(`version_1955: true` dans `topo.yaml`). Le topo garde son style, et s'y ajoutent :

- un second PDF, tout le topo dans le style 1955 : dans les téléchargements du site quand le PDF y est joint, dans
  Aperçu ▾ › « PDF version 1955 » de l'éditeur, et dans `build/pdf-1955/` avec `croquis build --pdf`. Les PDF d'un site
  seul, le fascicule et les fichiers de l'imprimerie restent dans le style du topo ;
- sur le site, un bouton **Photo / Dessin 1955** au-dessus de chaque photo dessinée. La photo se montre d'abord ; le
  choix du visiteur est gardé d'un secteur à l'autre, sur son appareil.

Une falaise pas encore dessinée garde sa photo dans les deux versions ; la case n'a d'effet qu'à partir du premier dessin.

Un niveau garde la même couleur dans tous les styles (1955, tout en noir, à part) : 5 vert, 6 bleu, 7 orange, 8 bordeaux, 9 violet ; seul le ton change
(vif, peinture, adouci, passé). Pour d'autres couleurs, voir l'onglet Apparence.

### Liste des voies

Chaque style range aussi la liste des voies d'un secteur à sa façon, dans le PDF et sur la page web. On en change
dans l'onglet Apparence, ou dans `theme/theme.yaml` :

```yaml
routes:
  layout: trail
```

| Disposition | Nom | Allure | Style qui la prend |
|---|---|---|---|
| Classique | `classic` | nom et cotation sur une ligne, description dessous, filet de la couleur du niveau | Classique, Sobre, Compact |
| Sentier balisé | `trail` | chaque voie a sa marque peinte de la couleur de son niveau, reliée à la suivante par un pointillé, comme un sentier | Balisage |
| Légende de carte | `legend` | pavé numéroté de la couleur du niveau, points de conduite jusqu'à la cotation ; sous la photo, le profil de la paroi (une barre au pied de chaque voie, plus haute quand la voie est plus dure) | Relief |
| Affiche | `poster` | un filet entre les voies, la cotation en grand dans la couleur du niveau | Affiche |
| Machine à écrire | `typed` | chaque voie en un paragraphe : numéro, nom souligné, cotation, description, ouvreurs entre parenthèses | 1955 |

Le format du papier (A4 ou A5) et l'orientation sont des réglages du topo : un topo de poche combine par exemple le
style Compact et le format A5.

### Couvertures

Le topo et chacun de ses sites ont une couverture, que l'on compose dans l'éditeur (pages Informations du topo et
du site, « Composer… ») :

- **une image** (« Image… ») est imprimée telle quelle : rien n'est jamais écrit dessus. On la cadre en la glissant ;
- **des textes** se posent où l'on veut : on les glisse, on les élargit par leur poignée, on règle la police, la
  taille, le gras ou l'italique, l'alignement, la couleur, un contour et une ombre pour rester lisible sur une photo ;
- **des formes et des dessins** : rectangle ou bandeau (sous un titre, pour qu'il reste lisible sur la photo),
  ellipse ou pastille, trait, flèche, et crayon pour dessiner à main levée au doigt, à la souris ou au stylet. Chaque
  forme a sa couleur, son contour, son épaisseur, son opacité, et se place derrière ou devant les textes ; Maj
  dessine un carré ou un cercle. Annuler (Ctrl+Z) reprend le dernier geste ;
- **des images posées** (logo, photo, dessin) : choisies parmi celles du topo ou envoyées depuis la fenêtre, elles
  se redimensionnent par leurs coins sans se déformer. L'image de fond se choisit aussi depuis la fenêtre ;
- **l'alignement** : un élément choisi se centre ou se cale sur un bord de la page ; plusieurs (Maj + clic, ou le
  bouton « Sélection multiple » sur tablette) s'alignent entre eux. En glissant, un élément s'aimante au centre de la page, repère à
  l'appui ;
- **les polices** sont celles du thème et toutes celles installées sur l'ordinateur ; l'aperçu utilise les mêmes
  fichiers que le PDF ;
- **sans image ni texte**, la couverture du topo est générée : titre, sous-titre, auteurs et date sur un cartouche,
  par-dessus une mosaïque de vos photos.

La couverture d'un site **ouvre ce site dans le PDF du topo complet** (une page pleine juste avant sa présentation) et
fait aussi la couverture du PDF du site seul. Un site sans couverture s'ouvre directement sur sa présentation.

Un PDF en portrait l'est sur toutes ses pages. Un PDF en paysage garde en paysage les pages des secteurs ; toutes les
autres (couverture, présentation et crédits, table des sites, ouverture de chaque site, histoire et autres pages
libres, index) sont de vraies pages **portrait** : l'imprimante tourne la feuille, le texte reste droit à l'écran.
Pour tout garder en paysage, décochez « Rotation automatique des pages » dans les réglages détaillés de l'Apparence.

### Un thème à vous

L'éditeur écrit vos réglages dans `theme/theme.yaml`, dans le dossier du topo, en partant d'un style :

```yaml
base: compact        # style de départ (default si absent)
pdf:
  scale: 0.9         # échelle des textes et des espacements (0,8 à 1,25)
  margin: 10         # marges, en mm (6 à 25)
  corners: 0         # coins des photos, en mm (0 : carrés ; 8 au plus)
  titles: band       # rule (filets) | plain (texte seul) | band (bandeau) | trail (marque GR) | map (filet de carte) | poster (bandeau et soleil) | frame (cadre noir)
  footer: number     # pages (« 6 / 37 ») | number (« 6 ») | none
look:
  badge: ring        # numéros sur la photo : square (carré) | blaze (marque peinte) | ring (anneau) | disc (disque plein)
  pattern: contours  # fond du PDF : courbes de niveau (absent : fond uni)
  duotone: ["#1b2f4a", "#f3efe4"]   # photos des secteurs en deux tons [foncé, clair] (absent : en couleur)
```

On peut aller plus loin en ajoutant au thème ses propres fichiers : gabarit Typst (`typst/topo.typ`), gabarits de la
page web (`web/*.html.tmpl`), feuille de style, script, polices (`fonts/`, en `.ttf` ou `.otf`, avec leur licence
`OFL*.txt` ou `LICENSE*.txt`, publiée avec elles). `web/assets/variant.css` s'ajoute à la feuille du thème par défaut
au lieu de la remplacer : de quoi changer la palette du site sans recopier `style.css`. Tout fichier absent
est repris du thème par défaut. Le plus simple : copier `themes/default` et ne garder que ce que l'on modifie. La
référence commentée de toutes les clés est [themes/default/theme.yaml](../../themes/default/theme.yaml).

La mention « Réalisé avec croquis » (lien vers le site de croquis) est sur chaque document : sous les crédits du PDF,
dans le fascicule des voies choisies et en pied de chaque page web. Un gabarit à vous qui l'omet la reçoit quand même :
croquis l'ajoute à la fin du PDF et avant `</body>` dans chaque page web.

> **Un thème est du code** (gabarits, JavaScript, Typst) : n'utilisez que des thèmes de confiance. Un thème situé
> hors du dossier du topo est refusé, sauf avec `--allow-external-theme`.

Le thème par défaut garantit un contraste d'au moins 4,5:1 entre chaque bande de cotation et son texte ; un test le
vérifie.
