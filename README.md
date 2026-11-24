# Vibe coded topo editor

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
topo serve mon-topo                       # éditeur http://127.0.0.1:8080/edit ; aperçu du site http://127.0.0.1:8081/
topo serve mon-topo --addr 127.0.0.1:9000 --pdf   # --pdf : reconstruit aussi le PDF (/topo.pdf sur le port de l'aperçu, typst requis)
```
- **Deux ports, deux origines** : l'éditeur et son API d'écriture sont sur le port de `--addr` (8080), l'aperçu
  du site sur le port suivant (8081, ou un port libre si celui-ci est pris ; les deux adresses sont affichées au
  démarrage). Le JavaScript d'un thème tourne sur l'origine de l'aperçu et ne peut donc pas appeler l'éditeur.
- **Aperçu** : le site est reconstruit à chaque modification d'un fichier du topo (surveillance toutes les
  500 ms, `build/` ignoré) et les pages ouvertes se rechargent seules.
- **En-tête commun** (toutes les pages, toujours dans le même ordre) : nom du topo, onglets « Secteurs », « Topo » et
  « Apparence », contrôles de la page (sur un secteur : choix du secteur, de la photo et « + Photo »), état
  (« Enregistré » / « Non enregistré »), Annuler / Rétablir, **Voir le site** (aperçu du site, nouvel onglet),
  « Télécharger le PDF » (avec `--pdf`), **Aperçu PDF** (bouton à bascule, enfoncé quand le panneau est ouvert),
  **Enregistrer** et « ? » (aide : raccourcis, `?` sur toutes les pages). Sur les fenêtres étroites, les libellés se
  replient progressivement en icônes (infobulle et nom accessible conservés) ; l'en-tête ne passe sur deux lignes que si
  la place manque vraiment (aperçu PDF ouvert sur une petite fenêtre).
- **Accueil** (`/edit`) : résumé du topo (titre, nombre de secteurs, de voies, de voies tracées, de photos ; liens
  « Modifier le topo », « Télécharger le PDF »), puis une carte par secteur : photo, nombre de voies
  et de photos, barre « 12/12 voies tracées » (rapport voies tracées / voies du secteur) et menu **⋯** (« Monter »,
  « Descendre », « Supprimer… » ; la suppression demande de taper le nom). Sans secteur : « Créer votre premier secteur ».
- **Éditeur de secteur** (`/edit/<secteur>`) : la photo en grand à gauche, avec sous elle une barre fine (zoom, saisie
  d'un numéro, avertissements, indication du mode : rien ne recouvre la photo), et à droite cinq **onglets** (une seule
  zone de défilement par onglet, comptes sur les onglets : voies, photos, illustrations, références de la photo). Les tracés sont lissés par le serveur avec le même code que le PDF et le site.
  Le formulaire de la voie couvre num, nom, cotation, description, ouvreurs, statut, longueur et **longueurs**
  (grande voie : liste de cotation + longueur en m, ajout / retrait / ordre ; chaque cotation est lue avec le système
  de cotation du topo et colorée comme celle de la voie ; une cotation illisible est refusée à l'enregistrement).
  Les onglets de la colonne de droite :
  - **Voies** (onglet par défaut) : liste filtrable (champ « Filtrer » : numéro, nom ou cotation, sans tenir compte de
    la casse ni des accents ; `/` y place le curseur ; `Entrée` ouvre la première voie trouvée), avec pastille de
    cotation et repère « ∅ » si la voie n'a pas de tracé. Choisir une voie remplace la liste par sa **fiche** (« ← Toutes
    les voies » ou `Échap` pour revenir, ‹ › pour passer à la voie voisine) ;
  - **Secteur** : nom (le fichier n'est pas renommé, l'adresse `/edit/<secteur>` non plus), approche, orientation
    (N, NE, E, SE, S, SO, O, NO suggérées, texte libre), description Markdown, superposition, taille du texte, et la
    **gestion des secteurs** (voir plus bas) ;
  - **Photos** : légende, crédit, case « Titre déjà dans la photo » (`no_title`), ordre (↑ ↓), **retrait** de la photo
    du secteur (confirmation ; si des voies y ont un tracé, l'éditeur propose de retirer ces tracés avec elle ; le
    fichier image n'est jamais supprimé), **remplacement de l'image** en gardant l'identifiant, les références et les tracés
    (le nouveau fichier est copié sous un nom neuf, l'ancien reste sur le disque ; un avertissement apparaît si les
    proportions changent, les tracés étant en coordonnées relatives), et `+ Photo` (JPEG/PNG/WebP/GIF copiée dans `images/`) ;
  - **Illustrations** : miniature, légende, crédit, ajout par envoi (copiée dans `images/`), ordre, retrait (YAML
    seulement : le fichier est gardé) ;
  - **Référence** : calques de calage (voir plus bas).
- **Enregistrer** (`Ctrl+S`) réécrit le YAML du secteur en conservant au mieux l'ordre des clés, les
  commentaires et les champs non édités ; points écrits sur une ligne, arrondis à 4 décimales. Écriture atomique,
  ancienne version gardée dans `<secteur>.yaml.bak`. Si le fichier a changé sur le disque depuis son chargement,
  l'enregistrement est refusé et l'éditeur propose de recharger. Un avertissement apparaît si l'on quitte avec des
  modifications non enregistrées. Tout ce qui précède, sauf la gestion des secteurs, est un brouillon : annulable
  (`Ctrl+Z`), signalé « non enregistré », écrit en une fois par `Ctrl+S` (approche, orientation, photos : légende, crédit,
  `no_title`, ordre, retrait ; illustrations ; longueurs), commentaires et champs inconnus conservés. Les envois d'images
  (`+ Photo`, remplacement) sont immédiats ; une illustration ou une référence envoyée n'entre dans le YAML qu'à l'enregistrement.
- **Gestion des secteurs** (page « Secteurs » : menu ⋯ de chaque carte, ou onglet « Secteur » de l'éditeur) : actions
  **immédiates**, hors annulation, chacune confirmée et refusée tant que le secteur ouvert a des modifications non
  enregistrées (l'éditeur propose d'enregistrer d'abord). *Nouveau secteur* : crée `sectors/NN-nom.yaml` (secteur vide,
  `NN` = plus grand numéro + 1, même code que `topo new-sector`). *Réordonner* : écrit la liste `sectors:` de `topo.yaml`
  (créée si absente ; commentaires et autres clés conservés, `topo.yaml.bak`, écriture atomique, refus si `topo.yaml`
  a changé sur le disque). *Supprimer* : il faut taper le nom du secteur ; le fichier (et son `.bak`) est **déplacé** dans
  `<topo>/.corbeille/` sous un nom daté, jamais effacé ; le dernier secteur ne peut pas être supprimé. Si `topo.yaml` a
  une liste `sectors:`, création et suppression la tiennent à jour.
- **Page « Topo »** (`/edit/_topo`) : formulaire de `topo.yaml` et de l'introduction, enregistré en une fois
  (« Enregistrer » ou `Ctrl+S`), avec annuler / rétablir, indicateur « non enregistré » et avertissement avant de quitter.
  Champs : titre, sous-titre, date (`AAAA-MM` ou `AAAA-MM-JJ`), langue (fr/en), **système de cotation** (changer
  réinterprète toutes les cotations sans les convertir : un essai à blanc compte celles qui deviendraient illisibles et
  une confirmation est demandée), papier (A4/A5) et orientation du PDF, licence (liste de licences Creative Commons ou
  texte libre, avec l'adresse résolue comme le font le site et le PDF), lieu (latitude / longitude, lien
  « Voir sur OpenStreetMap »), couverture (+ case « Superposer le titre et les auteurs ») et panorama (+ légende) :
  une image se choisit dans une grille des images de `images/` ou s'envoie (mêmes plafonds que les photos de secteur ;
  « Aucune » retire la clé), crédits (rôles avec leurs noms séparés par des virgules ; ajout, retrait, ordre) avec,
  pour information, les ouvreurs agrégés des voies, ordre des secteurs (glisser ou flèches ; **immédiat**, hors
  annulation) et introduction (Markdown à gauche, aperçu à droite, même analyseur et mêmes règles de liens que le site ;
  le fichier `intro.md` est créé et `intro:` ajouté s'il n'existe pas). `topo.yaml` est édité en conservant commentaires,
  ordre des clés et clés non touchées ; une clé vidée ou remise à sa valeur par défaut est retirée ; `.bak` et écriture
  atomique ; refus (409) si `topo.yaml` ou l'introduction ont changé sur le disque. Un lien symbolique n'est jamais suivi
  (un fichier d'introduction qui en est un n'est pas écrit). Une donnée refusée par la validation renvoie 400 avec son
  message français, sur toutes les écritures (secteur ou topo).
- **Sécurité** : écoute sur 127.0.0.1 par défaut ; sur une autre adresse (`--addr`), un jeton d'accès est exigé
  (voir « Sécurité » plus bas) ; seuls les YAML de secteurs, `topo.yaml` (liste `sectors:` seulement), `.corbeille/` et `images/` sont écrits, tout chemin sortant du
  dossier du topo est refusé.
- **Aperçu PDF fidèle** (bouton « Aperçu PDF » de l'en-tête, touche `P` hors d'un champ ; sur les pages Secteur, Topo et
  Apparence) : un panneau à droite, redimensionnable (glisser son bord, ou `←`/`→` sur la poignée), montre le **vrai rendu
  Typst** du **brouillon non enregistré**, page par page, ajusté à la largeur avec zoom (`−`/`+`), nombre de pages et
  durée du rendu. Sur un secteur : les pages de ce secteur seul (sans numérotation, pied de page « aperçu ») avec vos
  tracés, tailles de texte, voies, photos et illustrations en cours ; sur la page Topo : couverture, présentation et
  crédits avec le brouillon du formulaire ; sur la page Apparence : un secteur représentatif (celui qui couvre le plus de
  bandes) avec les valeurs en cours. Le rendu se rafraîchit ~800 ms après le dernier changement (et après annuler /
  rétablir), ou tout de suite avec « Rafraîchir » ; l'éditeur reste utilisable pendant le rendu, et une demande plus
  récente annule celle en cours. Rien n'est écrit dans le topo : le brouillon est appliqué en mémoire. L'ouverture et la
  largeur du panneau sont mémorisées (`localStorage`). Typst doit être installé ; ses erreurs s'affichent dans le panneau.
- **Page « Apparence »** (`/edit/_theme`) : couleurs, tailles de texte et polices du thème, avec un **aperçu en direct** (tracés
  fictifs, un par bande, avec pastille numérotée, cotation et nom écrits en couleur de bande avec halo, pastilles de
  la liste des voies, page d'exemple du PDF) qui suit chaque réglage avant l'enregistrement. On y règle, par bande de
  cotation (plus « ? », bandes affichées en grille de deux colonnes sur grand écran), le fond et le texte (couleur ou « auto » = blanc/noir le plus lisible) avec le **rapport de
  contraste WCAG** (avertissement sous 4,5:1, avec un bouton « Utiliser du texte noir / blanc » qui fixe le texte à la
  couleur la plus lisible sur le fond de la bande) ; le texte, le texte secondaire, le fond, l'accent et la pastille de date ;
  les tailles `text` (cotations, noms, pastilles, de 0,3 à 3 ; chaque photo (`text_scale`) et chaque voie (`name_size`)
  les multiplient) ; les polices des titres et du texte, limitées à celles que le site **et** le PDF peuvent utiliser
  (thème embarqué + `fonts/` du thème du topo). Chaque réglage a son « réinitialiser » (retire la surcharge : retour au
  thème par défaut). Un bandeau en une phrase dit si le thème est le thème par défaut, un thème local ou en lecture
  seule ; les chemins techniques (`theme/theme.yaml`, `theme: theme`) sont dans son lien « Détails ». L'enregistrement (`Ctrl+S`, annuler/rétablir, avertissement avant de quitter, bandeau de conflit)
  n'écrit que des **surcharges**, dans un thème local du topo : sans `theme:` (ou avec `default`), la première
  sauvegarde crée `<topo>/theme/theme.yaml` (seules les valeurs modifiées) et ajoute `theme: theme` à `topo.yaml` ;
  si le topo a déjà un dossier de thème, son `theme.yaml` est modifié sur place (commentaires conservés, `.bak`).
  Un thème externe (`--allow-external-theme`), embarqué autre que `default` ou passant par un lien symbolique est
  affiché en **lecture seule**. Le thème embarqué n'est jamais modifié. Le site et l'éditeur de secteur se mettent
  à jour tout seuls après l'enregistrement ; le texte, le fond et la pastille de date ne concernent que le PDF (le site
  garde sa palette claire/sombre).

| Raccourci | Action |
|---|---|
| clic sur la photo | ajouter un point (du pied au sommet) à la voie sélectionnée |
| `Maj`+clic | insérer un point : près de la courbe, **sans la déformer** (le nouveau nœud est lisse, ses voisins gardent la forme) ; loin, sur le segment le plus proche |
| glisser un point / la pastille | déplacer le point (ses poignées le suivent) / le numéro (`label`) |
| glisser une poignée | courbe du nœud sélectionné (voir « Nœuds à poignées ») ; `Alt` : poignée indépendante, le nœud devient un angle |
| `N`, `Maj`+`N` | type du nœud sélectionné suivant / précédent : auto, lisse, symétrique, angle (mêmes boutons sous la photo, plus « Retirer les poignées ») |
| glisser la cotation | déplacer la cotation écrite sur le tracé (`grade_pos`) ; position calculée comme dans le PDF et le site |
| glisser le nom | déplacer le nom écrit le long du tracé (`name_at`) ; case « Nom le long du tracé », côté et curseur dans le formulaire |
| `G` | cotation de la voie sélectionnée : retour à la position automatique (bouton « Cotation : position auto ») |
| clic droit, `Suppr`, `←` (retour arrière) | retirer le point survolé ou sélectionné |
| `B` | relais oui/non sur le point survolé ou sélectionné (le dernier point est toujours un relais) |
| `Maj`+`B` | type de relais suivant sur ce point (voir « Types de relais ») ; liste « Type de relais » dans le formulaire quand un relais est sélectionné |
| numéro puis `Entrée` | sélectionner une voie ; `↑`/`↓` : voie précédente/suivante ; `/` : filtrer la liste des voies |
| `Alt`+clic sur un tracé | sélectionner cette voie |
| `Échap` | désélectionner (point, puis voie) |
| molette ; glisser sur la photo, `Maj`+molette (aussi `Espace`+glisser, bouton du milieu) | zoom ; déplacement de la photo (un simple clic sans bouger ajoute un point) |
| `F`, `+`, `-` | ajuster, zoomer, dézoomer |
| `H` | masquer / afficher tous les tracés, pastilles et cotations (pour comparer avec la photo ; affichage seulement, non enregistré ; indicateur « Tracés masqués » dans la barre sous la photo, cliquable) |
| `V` | afficher / masquer l'image de référence |
| `C` (maintenu) | référence à 100 % d'opacité, pour comparer ; relâcher restaure |
| `[`, `]` | opacité de la référence −0,1 / +0,1 |
| `A` | mode Caler (voir ci-dessous) ; `Échap` pour en sortir |
| `Ctrl+Z`, `Ctrl+Maj+Z` | annuler, rétablir (historique de la session) |
| `Ctrl+S` | enregistrer |
| `P` | afficher / masquer l'**aperçu PDF** fidèle du brouillon (voir ci-dessous ; aussi sur les pages Topo et Apparence) |
| `?` | afficher / masquer l'aide des raccourcis (toutes les pages de l'éditeur) |

### Nœuds à poignées

Un point sélectionné montre ses poignées (traits fins, petits ronds de taille constante à l'écran ; en pointillé pour un
nœud **auto**, dont elles sont lues sur la courbe calculée). Le marqueur indique le type : rond = auto, carré arrondi =
lisse, carré arrondi pointé = symétrique, losange = angle. Tirer une poignée d'un nœud auto le rend lisse ; lisse :
l'autre poignée reste alignée ; symétrique : elle suit en miroir ; angle : seule la poignée tirée bouge (`Alt` fait de
n'importe quel nœud un angle). Changer le type (boutons sous la photo ou `N`) ne déforme jamais la courbe, sauf pour
symétrique (longueurs moyennées) ou lisse depuis un angle non aligné. « Retirer les poignées » donne un angle sans
poignées (segment droit). Insérer, supprimer ou annuler un point renumérote les nœuds ; rien n'est enregistré avant `Ctrl+S`.

### Images de référence

Pour retracer ses propres voies par-dessus le dessin d'un autre ouvreur, une photo peut porter des
**images de référence** : calques semi-transparents, **réservés à l'éditeur** (jamais dans le PDF ni dans le
site, et `topo build` ne les traite pas).

```yaml
photos:
  - id: main
    file: ../images/td-moins.jpg
    references:
      - file: ../images/refs/td-ouvreur.jpg
        label: Tracé de René Hopf        # facultatif, affiché dans le sélecteur
        opacity: 0.5                     # facultatif, 0..1 (défaut 0.5)
        transform: [0.0, 0.0, 1.0, 0.0]  # facultatif : [dx, dy, échelle, rotation°] (défaut : identité)
```
`dx` et `dy` sont des fractions de la largeur et de la hauteur de la photo ; l'échelle est relative à
« la référence ajustée à la largeur de la photo » ; la rotation (degrés, sens horaire) se fait autour du
centre de la référence. `topo check` signale un fichier manquant, une opacité hors de [0,1] ou une échelle ≤ 0.

Dans l'éditeur, l'onglet « Référence » de la colonne de droite permet de choisir la référence de la photo
courante (ou « Aucune »), régler l'opacité, la masquer, **importer** une image (JPEG/PNG/WebP/GIF, copiée dans
`images/refs/`), la **retirer** (du YAML seulement, le fichier est conservé) ou réinitialiser son calage.
La référence est dessinée entre la photo et les tracés, qui restent au premier plan et modifiables.
Choix de la référence, opacité, calage, ajout et retrait sont annulables (`Ctrl+Z`) et écrits par `Ctrl+S`.
- **Mode Caler** (`A` ou bouton) : le clic n'ajoute plus de point ; glisser déplace la référence, `Maj`+molette
  la met à l'échelle autour du curseur, `Alt`+molette (ou `,` `.`) la fait tourner par pas de 0,25° ; les champs
  dx, dy, échelle, rotation sont éditables. `Échap` quitte le mode.
- **Calage 2 points** : cliquer le point A sur la référence, puis le même point A sur la photo, puis B sur la
  référence et B sur la photo (les consignes s'affichent en bas à droite) ; l'éditeur calcule la similitude
  (translation, échelle uniforme, rotation) qui superpose les deux.

## Format

```
mon-topo/ topo.yaml  intro.md  sectors/01-xxx.yaml  images/
```
- `topo.yaml` : titre, cotation (`french|uiaa|yds|font`), thème, couverture, panorama, crédits, licence,
  `cover_title: false` si l'image de couverture contient déjà son titre.
- `sectors/*.yaml` : photos, illustrations, voies. Une voie porte un tracé `line` : points normalisés
  (0..1, origine en haut à gauche, du pied au sommet), `belays` (relais), `top` (type du relais final), `label` (position du numéro).
  **Relais typés** : un relais est un entier (type par défaut du thème) ou `{at, type}` ; `top` donne le type du
  dernier point (toujours un relais) :
  ```yaml
  belays: [3, {at: 6, type: rappel}]
  top: moulinette
  ```
  Types : `relais` (cercle blanc, défaut), `moulinette` (cercle et flèche ↓), `rappel` (cercle et « R »), `chaine`
  (disque noir à anneau blanc), `non_relie` (deux points), `arbre` (sapin), `sommet` (triangle), `a_equiper` (cercle en
  pointillés). Le défaut se règle dans le thème (`belay: {default: relais}`, page Apparence). Les symboles sont
  vectoriels et identiques dans le PDF, le site, l'éditeur et l'aperçu PDF ; leur taille suit celle des pastilles
  (`text.badge`). Une **légende** liste sous la photo les seuls types utilisés (rien si seul le relais simple l'est ;
  absente si l'`overlay` n'est pas `full`). `topo check` refuse un type inconnu, un indice hors des points ou en double.
  **Nœuds à poignées** : par défaut le tracé est lissé automatiquement ; `nodes` règle les poignées de certains points
  (`at` : indice du point ; `in`/`out` : décalages relatifs, en coordonnées normalisées, côté point précédent / suivant) :
  ```yaml
  nodes:
    - {at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10]}
  ```
  Types : `smooth` (poignées alignées), `symmetric` (alignées et de même longueur), `corner` (indépendantes ; sans
  poignée, angle vif). Un point sans entrée est auto. `topo check` refuse un indice hors des points, un doublon, un
  type inconnu ou une poignée manquante, et avertit si des poignées `smooth`/`symmetric` ne sont pas alignées.
  `grade_pos` (position de la cotation) et le **nom le long du tracé** :
  ```yaml
  line:
    points: [...]
    name: true          # écrire le nom de la voie le long du tracé (défaut false)
    name_at: 0.6        # optionnel : centre du texte, fraction de la longueur (0..1 exclus ; défaut 0.62)
    name_side: left     # optionnel : left (défaut) | right | on — à gauche / à droite du trait, ou dessus
  ```
  Le texte (Kalam gras, couleur de la voie, halo blanc) suit la courbe, se lit du pied vers le haut et rétrécit s'il
  est trop long pour le tracé ; les cotations s'écartent pour ne pas le chevaucher. PDF et site : `overlay: full` seulement
  (révélé au survol sur le site en `badges`/`none`).
  Une photo avec `no_title: true` n'a pas de titre incrusté (PDF).
- `overlay` (par photo) : ce que le PDF et le site dessinent sur une photo qui porte déjà des tracés peints.
  `full` (défaut) : tout ; `badges` : seulement les pastilles numérotées ; `none` : rien.
  ```yaml
  photos:
    - id: main
      file: ../images/td-moins.jpg
      overlay: none        # full (défaut) | badges | none
  ```
  Sur le **site**, avec `badges` ou `none` les tracés (relais, cotations) restent dans la page mais masqués ; ils
  n'apparaissent, pour la seule voie concernée, qu'au survol, au toucher ou au focus d'une voie de la liste (et
  au survol d'une pastille en mode `badges`). Sans JavaScript, rien n'est affiché ; les filtres de cotation ne
  révèlent rien. Dans l'**éditeur**, les tracés sont toujours dessinés (ils doivent rester modifiables) ; le
  onglet « Secteur » a un sélecteur « Superposition » (annulable, enregistré par `Ctrl+S`) et un avertissement
  « Tracés masqués dans le PDF et le site » (dans la barre sous la photo) quand l'overlay n'est pas `full`. `topo check` refuse toute autre valeur.
  **Infobulle de voie sur le site** (JavaScript, amélioration progressive) : souris, survol d'un tracé, d'une pastille ou
  d'un nom/cotation ; clavier, focus d'une pastille (Échap ferme) ; tactile, **appui court** (l'infobulle reste ouverte, un
  tap ailleurs la ferme) ; **appui long** (~450 ms) ou lien « Voir dans la liste » : épingle la voie et défile jusqu'à sa
  fiche. Son contenu est le clone de la fiche de la liste (aucune donnée en double).
- **Taille du texte sur les tracés** (cotations, noms, pastilles numérotées) : des **facteurs multiplicatifs** (1 = taille
  de base, bornes 0,3 à 3), à trois niveaux ; le plus précis l'emporte et les facteurs se multiplient
  (thème × photo × voie, la voie ne portant que le nom).
  ```yaml
  # theme.yaml : défaut du topo (fusionné clé par clé avec le thème embarqué)
  text: { grade: 1.0, name: 1.0, badge: 1.0 }
  ```
  ```yaml
  # sectors/*.yaml : par photo, un nombre (les trois) ou une table (clé absente = 1)
  photos:
    - { id: main, file: ../images/a.jpg, text_scale: 0.8 }
    - { id: aval, file: ../images/b.jpg, text_scale: { grade: 1.5, name: 1.2, badge: 0.8 } }
  routes:
    - num: "13"
      line: { name: true, name_size: 1.3 }   # taille du seul nom de cette voie
  ```
  Les boîtes d'encombrement (cotations, pastilles, noms) et l'écart du nom au trait suivent la taille réelle : les
  cotations s'écartent comme avant, un nom trop long pour son tracé rétrécit toujours. `topo check` refuse un facteur hors de
  [0,3 ; 3] ; le thème est refusé au chargement. Dans l'**éditeur**, l'onglet « Secteur » a un groupe « Taille du texte » (trois
  curseurs, 0,3 à 3 par pas de 0,05, bouton ⟲ pour revenir à 1) et le formulaire de voie un curseur « Taille du nom »
  (actif si le nom est écrit sur le tracé) ; annulable, enregistré par `Ctrl+S`, aperçu immédiat. Les clés valant 1
  ne sont pas écrites (`text_scale` en forme scalaire quand les trois facteurs sont égaux).
- Les tracés sont lissés (Catmull-Rom centripète) et identiques dans le PDF et le site.

## Thèmes

`theme: ./mon-theme` : tout fichier absent est repris du thème embarqué (`themes/default`).
Fichiers surchargeables (à la main, ou page « Apparence » de `topo serve` pour `theme.yaml`) : `theme.yaml` (couleurs par bande, polices, taille du texte `text`), `typst/topo.typ` (PDF),
`web/*.html.tmpl`, `web/assets/style.css`, `web/assets/topo.js`, `fonts/*`.
Une police ajoutée dans `fonts/` (`.ttf` ou `.otf`) est utilisable par `fonts.title` / `fonts.body` : le PDF lit tout le dossier
(Typst) et le site en reçoit une déclaration `@font-face` dans `assets/theme.css`.
Le plus simple : copier `themes/default` et ne garder que ce que l'on modifie.

## Sécurité

Modèle : outil mono-utilisateur local ; les topos et thèmes reçus (git, zip) ne sont pas de confiance.

- **Un thème est du code** (gabarits HTML, JS, Typst) : n'utilisez que des thèmes de source sûre. Un thème situé hors du dossier du topo est refusé, sauf avec `--allow-external-theme` (`build` et `serve`). Les liens symboliques sortants d'un thème sont refusés et seules les extensions css, js, woff2, woff, ttf, otf, svg, png, jpg, jpeg, webp, ico sont publiées dans `assets/`.
- Les chemins du topo (`intro`, `cover`, `panorama`, `sectors:`, photos, références, illustrations) doivent rester dans son dossier ; les identifiants de photo suivent `^[a-z0-9][a-z0-9_-]{0,63}$`. Sinon `topo check` / `build` / `serve` s'arrêtent avec un message.
- Aucune écriture ne suit un lien symbolique ; `build/` (ou `-o`) en lien symbolique est refusé. Images limitées à 80 Mpx, 20 000 px par côté et 512 Mo de mémoire décodée (un PNG 16 bits compte 8 octets par pixel : à enregistrer en 8 bits).
- `topo build -o <dossier>` ne supprime que ce que topo a créé : `<dossier>/site` et `<dossier>/pdf` sont recréés à chaque génération et portent un marqueur `.topo-output` ; s'ils existent, ne sont pas vides et n'ont pas ce marqueur, la génération est refusée (choisissez un dossier neuf). Le dossier par défaut `<topo>/build` est géré par topo.
- Noms de fichiers : les noms réservés de Windows (`CON`, `NUL`, `COM1`…, avec ou sans extension) et les noms se terminant par un point ou une espace sont refusés dans les chemins du topo, sur toutes les plateformes.
- Liens Markdown : sur le site, les liens relatifs, les ancres (`#id`) et les adresses `http`, `https`, `mailto` sont conservés ; tout autre schéma (`javascript:`, `data:`, `file:`…) et les liens `//hôte` sont remplacés par leur texte. Dans le PDF, seuls les liens absolus `http`, `https`, `mailto` sont actifs (un lien relatif n'a pas de cible sur papier : il reste du texte).
- `topo serve` écoute sur `127.0.0.1` par défaut. Avec `--addr` non-loopback, un **jeton d'accès** aléatoire est généré et affiché dans l'URL de démarrage (`?token=…`, mis en cookie à la première visite) ; l'en-tête `Host` doit correspondre (`--allow-host` pour d'autres noms) ; le cookie (`topo_token_<port>`, HttpOnly, SameSite=Strict) est propre à chaque port. Les écritures exigent une `Origin` identique à celle de l'éditeur, et l'aperçu du site (autre port, donc autre origine, en lecture seule) n'expose pas l'API.
- **Aperçu PDF** (`POST /api/preview`, `GET /api/preview/<id>/p-N.png`) : mêmes contrôles que les écritures (`Host`, jeton, `Origin`, `application/json`) ; brouillon limité à 2 Mio, au plus 40 demandes par 10 s, un seul rendu à la fois ; aucune écriture dans le topo (le brouillon est calculé et chargé en mémoire) ; les images vont dans un dossier par requête du cache du serveur (4 conservés, tous supprimés à l'arrêt), lues par `os.Root` avec un nom contrôlé par expression régulière.
- Typst est lancé avec un délai maximal (5 min, `--typst-timeout` ou `TOPO_TYPST_TIMEOUT`) et sans dossier de paquets ; il n'a pas d'option hors ligne, le réseau lui est coupé par un proxy factice.
- Le site généré porte une CSP (`script-src 'self'`).

## Développement

Les tâches courantes passent par [Task](https://taskfile.dev) (`task` pour la liste complète) :

| Tâche | Rôle |
|---|---|
| `task dev` | format, vet, tests, build — boucle rapide |
| `task ci` | toutes les vérifications + génération de l'exemple |
| `task build` / `task install` | binaire dans `bin/` / dans `$GOBIN` |
| `task topo:serve [TOPO=…]` | éditeur + aperçu (défaut : `examples/bouilland`) |
| `task topo:build` / `topo:pdf` / `topo:site` | génération |
| `task publish:pages PAGES_REMOTE=origin` | publie le site du topo sur la branche `gh-pages` ; `PAGES_REMOTE` (nom d'un remote du dépôt du projet, jamais celui du topo) est obligatoire, l'URL (sans identifiants) est affichée avant confirmation |
| `task publish:rsync DEST=user@hote:/chemin` | publie le site sur un serveur (refuse `/`, les dossiers système et personnels, `.` et `..`) |
| `task release VERSION=v0.1.0` | tag, binaires multi-plateformes, release GitHub |

Images redimensionnées mises en cache dans `build/.cache`.

Migration des anciens topos Typst/Inkscape (« shiroa ») : scripts Python dans [`tools/shiroa/`](tools/shiroa/README.md) (photo propre, tracés vectoriels et voies du CSV vers un secteur YAML).
