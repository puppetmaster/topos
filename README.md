# topo — générateur de topos d'escalade

Écrivez vos topos d'escalade comme des **données** (YAML + Markdown + photos) et générez
un **PDF** (via [Typst](https://typst.app)) et un **site web statique** à partir de la même source.
Spécification complète : [DESIGN.md](DESIGN.md).

## Installation

```sh
go install github.com/puppetmaster/topos/cmd/topo@latest   # ou : go build -o topo ./cmd/topo
```
Pour le PDF, `typst` (≥ 0.13) doit être à côté du programme `topo`, dans le `PATH`, ou désigné par `TOPO_TYPST`. Les polices (Kalam, Open Sans, licence OFL) sont embarquées.

### Application de bureau

L'éditeur existe aussi en application (fenêtre native, sans `topo serve` à lancer) : voir [desktop/README.md](desktop/README.md).
Et en application **Android** (téléphones et tablettes arm64, Typst fourni, sans Termux) : voir [android/README.md](android/README.md).
```sh
task desktop:run                  # ou : task desktop:run DIR=mon-topo
```

## Démarrage rapide

```sh
topo init mon-topo                 # squelette : un site, un secteur
topo new-sector mon-topo "Petit mur"            # --site <site> s'il y a plusieurs sites
topo migrate mon-topo              # topo hérité (sectors/ à la racine) -> format à sites (--dry-run : le plan seul)
topo check mon-topo                # valide numéros, images, cotations, points
topo build mon-topo                # -> mon-topo/build/pdf/<slug>.pdf et mon-topo/build/site/
topo build mon-topo --site -o /tmp/out
```
Plusieurs topos qui partagent des sites : une **bibliothèque** (voir « Bibliothèque de sites partagés ») :
```sh
topo init --library mes-topos                       # library.yaml + sites/ + topos/
topo new-site mes-topos "Bouilland"                 # un site (dossier + site.yaml + premier secteur)
topo new-topo mes-topos "Bouilland seul" --sites bouilland
topo new-sector mes-topos --site bouilland "Petit mur"
topo check mes-topos                                # tous les topos et tous les sites
topo build mes-topos                                # tous les topos : mes-topos/topos/<topo>/build ; --topo x pour un seul
topo migrate --library mes-topos mon-topo           # copie un topo autonome dans la bibliothèque (--dry-run : le plan)
```
Exemple complet : `go run ./cmd/topo build examples/demo` (ouvrez `build/site/index.html`, aucun serveur requis).
Pour tracer les voies à la souris : `topo serve` (voir « Éditeur » ci-dessous).

## Éditeur : `topo serve`

L'application s'appelle **Topo**. Son vocabulaire est le même partout :

- un **topo** est le document que l'on publie : titre, informations, apparence, et un ou plusieurs sites choisis ;
- un **site** (d'escalade) est la falaise : des secteurs, leurs photos et leurs voies. Un site est **partagé** : il peut
  figurer dans plusieurs topos et n'est corrigé qu'une fois ;
- un **secteur** est un ensemble de photos et de voies d'un site ;
- la **page web** d'un topo est le site Internet généré (on ne dit jamais « le site » pour cela) ; le **PDF** est le topo imprimable.

```sh
topo serve ma-biblio                      # éditeur http://127.0.0.1:8080/edit ; pages web http://127.0.0.1:8081/<topo>/
topo serve ma-biblio/topos/cote-d-or      # la bibliothèque s'ouvre directement sur ce topo (ma-biblio/sites/arcenant : sur ce site)
topo serve mon-topo                       # topo autonome : même interface, un seul topo
topo serve                                # hors d'un topo : l'accueil (dossiers récents, nouveau topo, ouvrir…)
topo serve ma-biblio --addr 127.0.0.1:9000 --pdf   # --pdf : reconstruit aussi les PDF (/<topo>/topo.pdf sur le port des pages web, typst requis)
```
- **Dossier des topos** (`~/Topos` par défaut ; « Changer… » sur l'accueil, « Mes topos › Dossier des topos… », ou
  `topo serve --root <dossier>`) : tout ce qu'il contient est listé dans l'accueil et « Mes topos » ; nouveaux topos,
  bibliothèques et copies y sont rangés, dans un dossier nommé d'après le titre ou le dépôt (aucun chemin à donner).
  Sur le réseau, seuls ses dossiers s'ouvrent et s'y créent.
- **Accueil** (`topo serve` sans dossier, hors d'un topo, et l'application de bureau) : « Nouveau topo », « Ouvrir
  depuis GitHub ou Codeberg », « Ouvrir un dossier », « Nouvelle bibliothèque » et les dossiers récents ; seulement
  sur cette machine (écoute `127.0.0.1`). On y revient par « Mes topos › Accueil ».
- **Premiers pas** : un topo neuf montre ce qui reste à faire pour le publier (photo, tracé, accès, informations,
  publication), coché tout seul ; la carte disparaît quand tout est fait (ou « Masquer »). Les erreurs de construction
  sont dites en clair, avec un lien vers ce qui est à corriger (« Ouvrir le secteur »).
- **Mes topos** (menu à gauche de l'en-tête, au nom du dossier ouvert) : passer à un autre topo ou à une autre
  bibliothèque sans quitter l'éditeur, dans tous les modes. Avec `topo serve` et l'application de bureau : les
  **dossiers récents** (partagés entre les deux, `~/.config/topo/recent.json`), « Ouvrir un dossier… », « Ouvrir
  depuis GitHub ou Codeberg… » (copie du dépôt, voir plus bas), « Nouveau topo… » (topo autonome dans un dossier à
  part : un site et un secteur vide, prêts à remplir) et « Nouvelle bibliothèque… » ; une bibliothèque ouverte propose
  aussi « Nouveau topo dans … » (le formulaire de l'onglet Topos, partout, service hébergé compris) ; `topo serve` change
  de dossier sans redémarrer (même adresse, même jeton : la page garde son accès). Ouvrir un chemin, créer ou copier
  n'est permis que si `topo serve` écoute sur cette machine (`127.0.0.1`, par défaut) : ouvert sur le réseau, il ne
  propose que les dossiers récents. Dans le service hébergé : les espaces du compte, et « Tous mes espaces ».
- **Deux ports, deux origines** : l'éditeur et son API d'écriture sont sur le port de `--addr` (8080), les pages web
  sur le port suivant (8081, ou un port libre si celui-ci est pris ; les deux adresses sont affichées au démarrage).
  Le JavaScript d'un thème tourne sur l'origine des pages web et ne peut donc pas appeler l'éditeur.
- **Pages web** : celle de chaque topo est servie sous `/<topo>/` (à la racine pour un topo autonome ; la racine d'une
  bibliothèque liste ses topos). Elle est **générée à la demande** (au premier affichage), puis reconstruite et rechargée
  toute seule quand un fichier qui la concerne change (surveillance toutes les 500 ms tant que l'éditeur sert des pages,
  toutes les 5 s au repos et réveillée à la première requête ; `build/` ignoré). Modifier un site
  partagé ne reconstruit que les topos qui l'utilisent et dont la page web a déjà été ouverte : jamais tous les topos à
  chaque frappe. Le lien « ✎ Éditer » de la page web ouvre ce qu'elle montre (topo, site ou secteur).
- **Navigation** : en tête, la marque **Topo** (retour à l'accueil) et deux entrées, **Topos** et **Sites** ; sous
  l'en-tête, un **fil d'Ariane** dont chaque niveau est un lien (`Topos › Côte-d'Or › Apparence`, `Sites › Arcenant › Ultime
  atome`). Chaque niveau a une icône, une couleur et un mot constants (**Topo**, **Site**, **Secteur** : jamais la couleur
  seule), de sorte que l'on voit d'un coup d'œil dans quel topo, quel site ou quel secteur on est.
- **En-tête commun** (toutes les pages, toujours dans le même ordre, en groupes séparés par un filet) : marque,
  navigation ; état d'enregistrement (« Enregistré » / « Enregistrement… » / « Non enregistré : raison »), Annuler /
  Rétablir (icônes, infobulle) ; **Historique** ; bouton à bascule **PDF** (aperçu PDF à côté de la page : pages
  Secteur, Site, Informations, Apparence ; `P` ; pas sur téléphone, où il reste dans le menu) accolé à **Aperçu ▾** ;
  **Publier** (pages d'un topo : données et site sur GitHub, voir « Publier sur GitHub depuis l'éditeur »). Le menu **Aperçu ▾** contient : aperçu PDF à côté de la page, page web, **PDF complet**, et « Avec le topo … » seulement quand
  plusieurs topos utilisent le site. Enfin « ? » (aide : 8 lignes essentielles, « Tous les raccourcis » replié). **Il n'y a
  plus de bouton Enregistrer** : voir « Enregistrement automatique ». Sur un secteur, le sélecteur de secteur est dans le fil
  d'Ariane (avec la page du site et les autres sites).
- **Topos** (`/edit`, l'accueil) : le nom de la bibliothèque, une **carte par topo** (couverture ou vignette de repli,
  titre, sous-titre, liste à puces des sites inclus, nombres de sites, de secteurs et de voies), « **+ Topo** » (titre, sites
  à cocher dans l'ordre voulu) et le menu ⋯ d'une carte : « Dupliquer… », « Renommer… » (seul le titre change), « Supprimer… »
  (taper le titre ; le dossier va dans `.corbeille/`, les sites ne sont pas touchés). Un topo qui ne se charge pas est
  présenté en erreur (message lisible et fichier à corriger) sans empêcher d'ouvrir les autres. Une bibliothèque vide
  explique les trois étapes : créer un site, créer un topo, générer la page web et le PDF.
- **Page d'un topo** (`/edit/topo/<topo>`), trois onglets : **Sites** (par défaut), **Informations** et **Apparence**.
  L'onglet *Sites* liste, dans l'ordre de publication, les sites du topo en cartes larges (panorama, nom, nombres de
  secteurs et de voies, interdictions, « Aussi utilisé dans : … », secteurs repliables en vignettes) avec « Ouvrir le
  site », « Monter » / « Descendre » et « **Retirer du topo** » (qui ne supprime jamais le site ; un topo garde au moins un
  site : l'entrée du menu est alors grisée et le dit). « **+ Ajouter un site** » choisit dans la bibliothèque ou en crée un nouveau (ajouté au topo).
- **Sites** (`/edit/sites`) : une carte par site (panorama, nom, secteurs, voies, interdiction, « Utilisé dans : A, B » ou
  « Dans aucun topo »), « **+ Site** », et la suppression (nom à taper), **refusée avec la liste des topos** tant qu'un topo
  utilise le site, ou si le `topo.yaml` d'un topo est illisible (on ne saurait pas s'il l'utilise).
- **Page d'un site** (`/edit/site/<site>`), deux onglets : **Secteurs** (une carte par secteur : photo, voies, barre
  « 12/12 voies tracées », bouton « **Tracer (k)** » quand des voies n'ont pas de tracé : il ouvre le secteur sur la première
  (`#voie-<numéro>`), menu ⋯ « Monter » / « Descendre » / « Supprimer… ») et **Informations** (nom, **description**
  en Markdown, **accès**, interdiction, position, **panorama**, suppression). Quand le site sert à plusieurs topos, un
  bandeau le rappelle : « Modifié ici, changé dans : A, B ». Même mécanique que les autres formulaires : `Ctrl+S`,
  annuler / rétablir, refus en cas de conflit (`site.yaml` modifié dehors), avertissement avant de quitter.
- **Aperçu avec** : un site partagé se dessine avec le thème, le système de cotation et la mise en page d'un topo (les
  couleurs des cotations, l'aperçu PDF, la page web). Sur la page d'un site et dans l'éditeur de secteur, « Aperçu avec : »
  choisit le topo (mémorisé par site ; `?topo=<topo>` dans l'adresse). Un site qu'aucun topo n'utilise s'affiche avec un **topo
  provisoire** créé en mémoire (thème par défaut) : l'éditeur le dit.
- **Topo autonome** : même interface, avec un seul topo et ses sites ; l'accueil (`/edit`) ouvre directement la page du
  topo, et le fil d'Ariane commence au topo. « + Topo » et le partage de sites sont désactivés
  avec une explication (« Masquer cette explication » la réduit à une ligne, mémorisé dans le navigateur ; « Pourquoi ? » la
  redéploie) et un bouton « **Convertir en bibliothèque…** » : le topo et ses sites sont **copiés** dans un dossier
  frère (que vous nommez ; le plan est montré avant la copie, les sources ne sont jamais modifiées), puis l'éditeur indique
  la commande à lancer (`topo serve <dossier>`). Un topo au format hérité (`sectors/` à la racine) n'a qu'un site implicite ;
  l'éditeur fonctionne avec les deux formats et ne convertit **jamais** de lui-même : « + Créer un site » (ou le bouton
  « Convertir au format à sites » de la page du site) montre d'abord le plan (fichiers déplacés, chemins réécrits, images
  laissées en place, comme `topo migrate --dry-run`) et ne convertit qu'après confirmation. Un enregistrement fait pendant
  la conversion n'est pas perdu.
- **Anciennes adresses** : `/edit/_topo`, `/edit/_theme`, `/edit/_site/<site>`, `/edit/<site>/<secteur>` et
  `/edit/<secteur>` redirigent vers les nouvelles (page de choix si plusieurs sites ont un secteur de ce nom).
- **Concurrence** : les opérations qui changent la composition (créer, supprimer, dupliquer, changer les sites d'un topo,
  convertir) sont exclusives ; les enregistrements de fichiers sont concurrents. Deux topos qui partagent un site peuvent
  l'enregistrer en même temps : aucune modification n'est perdue (le second enregistrement obsolète est refusé, 409, et
  l'éditeur propose de recharger).
- **Dates de modification** : toute date renvoyée à l'éditeur est celle du **contenu renvoyé** (relevée avant la lecture,
  vérifiée après ; mémorisée au chargement, cache compris), jamais un `stat` fait ensuite ; la réponse d'un
  enregistrement porte la date de **sa propre écriture** (posée sur le fichier temporaire avant le renommage : le nouveau
  contenu n'a jamais l'ancienne date), jamais celle d'une version plus récente. Un doute (fichier qui change pendant la lecture,
  modifié entre la lecture et le renommage, modifié à la main) donne **409**, jamais un écrasement. Le cache de chaque topo
  est invalidé dès qu'un fichier lu a changé de date. Les erreurs montrées à l'écran ne contiennent jamais de chemin absolu.
- **Éditeur de secteur** (`/edit/site/<site>/<secteur>` ; fil `Site › secteur`) : la photo en grand à gauche, avec au-dessus
  une **barre d'outils** (`Sélection`, `Tracer`, `Relais`, `Annoter` : un seul actif, `aria-pressed`, curseur adapté, une phrase
  d'aide courte qui suit l'état, le détail en infobulle) et dessous une barre fine (zoom, Ajuster, photo affichée s'il y en a plusieurs) ; à droite deux
  **onglets**, `Voies` et `Secteur`. Les tracés sont lissés par le serveur avec le même code que le PDF et le site.
  - **Outils** (touches `S`, `T`, `R`, `D` ; `G`, `N`, `B`, `M`, `V`, `C`, `A`, `H`, `F`, `P` restent prises). *Sélection*
    (défaut) : clic sur une voie (tracé, pastille, nom) = la choisir ; glisser un point, une pastille, une cotation, un nom ou
    une poignée = le déplacer ; glisser le fond = déplacer la vue ; clic dans le vide = désélectionner (les points d'abord) ;
    **jamais d'ajout de point par un clic** (raccourcis conservés : `Maj`+clic insère un point, clic droit / `Suppr` retire,
    `N`, `B`, `M`, `Alt`, `Ctrl`…). *Tracer* : **crée la voie** : sans voie choisie (ou si la voie choisie est déjà tracée,
    le bouton et `T` repartent d'une voie neuve), le premier clic crée une voie au numéro suivant (une seule étape d'annulation
    avec son pied) ; pour tracer une voie existante sans tracé, la choisir dans la liste (ou « Tracer cette voie » de sa fiche) ;
    clics du pied au sommet avec trait provisoire jusqu'au pointeur ; **Terminer** (bouton, `Entrée`, `Échap`, double-clic ou
    clic sur le dernier point ; un point seul est retiré, et la voie qu'il avait créée aussi). Une voie créée en traçant a
    son nom sélectionné, prêt à être saisi ; si les autres voies de la photo sont numérotées dans l'ordre de leur pied (de gauche
    à droite ou l'inverse), un message propose « Numéroter N (à sa place) » (les suivantes se décalent, `Ctrl+Z` le défait) ; sur un tracé existant, clic sur le trait = insérer un point sans
    déformer, clic au-delà d'un bout = **prolonger** le bout le plus proche du clic, le sommet ou le **pied** (le trait provisoire part du bout qui recevra le point ; l'aimant joue aux deux bouts), **Recommencer le tracé** (annulable). Voie avec départ commun : le pied est fixé au relais de la référence, il ne se prolonge pas (message ; « Aucun » dans Départ commun pour la détacher), le sommet oui. *Relais* : clic sur un point = relais oui/non
    (type choisi dans la barre, icône + nom), clic sur le trait = nouveau point relais. **Retirer un point** : clic droit ou
    `Suppr` ; au doigt, le sélectionner puis « Retirer » dans la barre de la voie (une voie garde au moins 2 points ; effacer
    tout le tracé est dans le ⋯ de la barre de la voie). Il n'y a plus d'outil Gomme.
  - **Voies** : liste filtrable (`/`, `Entrée`) ; « **À tracer (n)** » (absent quand tout est tracé) ne montre que les voies
    sans tracé complet. La voie choisie est dans l'adresse (`#voie-12`, comme les liens de la page web : un rechargement ou un
    lien la rouvre) et retenue par l'onglet pour chaque secteur (revenir au secteur la retrouve). Liste : bouton unique **+ Voie** (ou directement l'outil Tracer, voir plus haut ; numéro suivant, curseur sur le nom, puis « Tracer
    cette voie » en évidence). La **fiche** a deux parties : les **données** de la voie (numéro, nom, cotation, ouvreur(s),
    description, statut, longueur, interdiction ; « ← Toutes les voies » et ⋯ : monter, descendre, supprimer) et, pour une voie
    tracée, **Sur la photo** (replié, état mémorisé) : nom le long du tracé (côté, position, taille) et type de relais.
  - **Saisie rapide** (bouton « ✎ Saisie rapide » sous le filtre, état mémorisé) : la liste reste affichée et chaque ligne a
    son nom et sa cotation en champs de saisie (pastille mise à jour en direct, cotation illisible encadrée en rouge). La ligne
    où l'on écrit est la voie choisie (son tracé ressort sur la photo). `Tab` : champ suivant ; `Entrée` : même champ de la voie
    suivante (`Maj`+`Entrée` : précédente) ; `Entrée` sur la dernière voie (sans filtre) : nouvelle voie, curseur sur son nom.
    Chaque champ modifié est une étape d'annulation.
  - **Barre de la voie** : dans l'outil Sélection, une petite barre est posée **sur la photo, à côté du tracé** de la voie
    choisie (au-dessus du sommet, sinon à droite, à gauche ou sous le pied ; en bas à gauche quand la photo fait moins de 600 px de large). Elle
    rappelle le numéro de la voie et regroupe les actions sur le tracé : type du ou des nœuds sélectionnés (auto, lisse,
    symétrique, angle, retirer les poignées ; seulement avec des nœuds sélectionnés), « Retirer » (le ou les nœuds sélectionnés), « + Prolonger le pied / le sommet »
    (premier ou dernier nœud seul sélectionné), **Simplifier…**, **Départ commun…** et ⋯ (aimant — actif par défaut —,
    position automatique de la cotation / de la pastille, effacer le tracé). Elle suit la vue (zoom, déplacement) et
    disparaît pendant un panneau d'outil, le tracé et le calage de l'image de référence.
  - **Secteur** : nom, approche, orientation, description ; puis deux groupes. **Photos** : vignettes et `+ Ajouter`, puis, juste
    dessous, les réglages de la photo choisie (légende, crédit, ordre, retrait, remplacement) et **Affichage sur la photo**
    (superposition, taille du texte) de cette photo. **PDF** : mise en page du secteur dans le PDF et **Illustrations**.
    **Plus d'options** (replié) : **Image de référence** (calques de calage, voir plus bas), interdiction du secteur, gestion
    des secteurs.
  - **Secteur vide** : une grande zone « Déposez une photo ici ou choisissez un fichier » ; des étapes (photo, voie, tracé)
    guident le début puis disparaissent. Un fichier photo glissé sur l'écran est ajouté à tout moment.
- **Enregistrement automatique** (secteur, informations du site et du topo, apparence) : environ 1 s après la dernière
  modification, tout de suite au changement de page, de voie ou d'onglet, au passage en arrière-plan et à la fermeture
  (requête `keepalive`, jusqu'à ~55 Ko ; au-delà l'éditeur prévient s'il reste du non enregistré) ; `Ctrl+S` le force.
  Une seule requête à la fois par fichier, les modifications suivantes sont fusionnées. **Jamais d'état invalide** : un champ
  invalide (cotation illisible, latitude, date, couleur en cours de frappe, interdiction trop longue, tracé à un point) garde
  sa dernière valeur enregistrée, le reste s'écrit, et l'état dit « Non enregistré : raison » (aussi près du champ). Annuler /
  Rétablir marchent après un enregistrement (et enregistrent à leur tour) ; une frappe continue est une seule étape.
  Serveur injoignable : nouveaux essais espacés (2, 4, 8, 15 s), rien n'est perdu tant que la page est ouverte. **Fichier
  modifié ailleurs** (autre onglet, autre éditeur de texte) : bandeau « Ce secteur a changé ailleurs » avec *Recharger* ou
  *Garder ma version* (la liste de ce qui sera remplacé est montrée ; les voies sont comparées par identité, nom puis tracé,
  pas par numéro : une renumérotation se résume en « 21 voies renumérotées ») ; l'enregistrement automatique est suspendu, rien n'est
  écrasé. Le fichier `.bak` garde l'état d'**avant la première modification de la session** (par fichier et par processus
  `topo serve`) et n'est plus réécrit ensuite ; une écriture qui ne change rien n'écrit rien. Un changement de fichier ne
  relance la reconstruction de la page web qu'après ~5 s de calme (une construction en cours est abandonnée).
  Les envois d'images (photo, remplacement, illustration, référence) et la gestion des secteurs sont immédiats et vident
  d'abord la file d'enregistrement.
- **Gestion des secteurs** (page « Secteurs » : menu ⋯ de chaque carte, ou onglet « Secteur » de l'éditeur) : actions
  **immédiates**, hors annulation, chacune confirmée et refusée tant que le secteur ouvert a des modifications non
  enregistrées (l'éditeur propose d'enregistrer d'abord). *Nouveau secteur* : crée `sectors/NN-nom.yaml` (secteur vide,
  `NN` = plus grand numéro + 1, même code que `topo new-sector`). *Réordonner* : écrit la liste `sectors:` du site (`site.yaml`, `topo.yaml` pour un topo hérité)
  (créée si absente ; commentaires et autres clés conservés, `.bak`, écriture atomique, refus si ce fichier
  a changé sur le disque). *Supprimer* : il faut taper le nom du secteur ; le fichier (et son `.bak`) est **déplacé** dans
  `<topo>/.corbeille/` sous un nom daté, jamais effacé ; le dernier secteur ne peut pas être supprimé. Si le site a
  une liste `sectors:`, création et suppression la tiennent à jour. Ces actions concernent le site du secteur ouvert
  (l'onglet « Secteur » le rappelle). Déplacer un secteur d'un site à un autre n'est pas proposé.
- **Onglet « Informations » d'un topo** (`/edit/topo/<topo>/_infos`) : formulaire de `topo.yaml` et de l'introduction, enregistré en une fois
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
- **Ordonner** (sites d'un topo, secteurs d'un site, voies, ...) : glisser la poignée ⠿ (souris, doigt, stylet), ou flèches sur la
  poignée (Début / Fin aux extrémités), ou menu ⋯ « Monter » / « Descendre ». Pour un site ou un secteur (écrit tout de suite) : message
  « Annuler », et un refus du serveur (conflit) remet l'ordre précédent à l'écran. Pour les voies : Ctrl+Z, comme le reste du secteur.
- **Numéros des voies** : ⋯ › « + Voie après celle-ci » (fiche d'une voie) donne à la nouvelle voie le numéro qui suit celui de la voie choisie (N+1), comme « + Voie » quand une voie est sélectionnée ; sans sélection, « + Voie » prend le plus grand numéro + 1. Si N+1 est
  déjà pris, les voies de numéro ≥ N+1 avancent d'un cran (leurs variantes `11b`, `12bis`, `5'` aussi) et un message le
  dit, avec « Plutôt 10b » (aucun décalage). Supprimer la voie `11` (sans variante restante) fait remonter les suivantes
  (« Garder les numéros »). Saisir à la main un numéro déjà pris déplace la voie : celles qui sont entre l'ancienne et la
  nouvelle place se décalent (« Annuler »). Monter ou descendre une voie dans la liste (poignée, flèches, ↑↓ du menu) fait
  de même : remontée au-dessus de la `11`, la `15` devient `11` et les `11` à `14` deviennent `12` à `15` (« Garder les
  numéros » ne garde que le nouvel ordre) ; une variante (`11b`) déplacée, ou une liste qui n'est pas dans l'ordre des
  numéros à cet endroit, ne change aucun numéro. ⋯ › « Renuméroter dans l'ordre de la liste… » remet toute la liste en
  ordre, avec un aperçu avant d'appliquer. Le calcul se fait par valeur de numéro, jamais par position ; les numéros sans
  chiffre en tête (`A`, `L1`) ne bougent pas ; un texte qui cite des numéros n'est jamais réécrit (le message invite à le
  vérifier). Chaque opération est une seule étape pour Ctrl+Z. **Attention : les liens vers une voie de la page web
  (`#voie-<numéro>`) suivent le numéro : après une renumérotation, ceux déjà partagés ne visent plus la même voie.**
- **Petits écrans** (≤ 900 px) : la photo en haut et le panneau en bas ; une glissière (glisser, flèches, ou bouton « Replier la liste »)
  règle sa hauteur. Outils avec leur mot (sur deux lignes s'il le faut), cibles d'au moins 40 px ; sous 600 px, Historique et
  Aperçu de l'en-tête n'ont plus que leur icône (nom accessible et infobulle gardés) : la page ne déborde jamais. **Au doigt** : toucher = sélectionner ou poser un point, glisser un
  point ou le fond, **pincer** pour zoomer, **deux doigts** pour déplacer la vue (ce geste n'écrit jamais rien) ; Tracer, Relais et « Retirer »
  marchent au toucher, au stylet aussi. Téléphone (390 px) : consultation et petites corrections, sans débordement.
- **Aperçu PDF fidèle** (bouton « Aperçu PDF » de l'en-tête, touche `P` hors d'un champ ; sur les pages Secteur, Site, Informations et
  Apparence) : un panneau à droite, redimensionnable (glisser son bord, ou `←`/`→` sur la poignée), montre le **vrai rendu
  Typst** du **brouillon non enregistré**, page par page, ajusté à la largeur avec zoom (`−`/`+`), nombre de pages et
  durée du rendu. Sur un secteur : les pages de ce secteur seul (sans numérotation, pied de page « aperçu ») avec vos
  tracés, tailles de texte, voies, photos et illustrations en cours ; sur les onglets Informations et Sites d'un topo et sur la page d'un site : couverture, présentation et
  crédits avec le brouillon du formulaire ; sur la page Apparence : un secteur représentatif (celui qui couvre le plus de
  bandes) avec les valeurs en cours. Le rendu se rafraîchit ~800 ms après le dernier changement (et après annuler /
  rétablir), ou tout de suite avec « Rafraîchir » ; l'éditeur reste utilisable pendant le rendu, et une demande plus
  récente annule celle en cours. Rien n'est écrit dans le topo : le brouillon est appliqué en mémoire. L'ouverture et la
  largeur du panneau sont mémorisées (`localStorage`) ; l'ouverture ne l'est que le temps de l'onglet, et jamais pour un secteur encore vide. Sous
  1180 px, le panneau se pose **par-dessus** la page (Échap ou « Fermer » le referme). Un site qu'aucun topo n'utilise s'affiche avec un
  topo provisoire en mémoire, aperçu PDF compris. Typst doit être installé ; ses erreurs s'affichent dans le panneau.
- **Apparence, version simple** (`/edit/topo/<topo>/_apparence`) : cinq **palettes** prêtes à l'emploi (*Classique* = le thème par
  défaut, *Contrasté*, *Daltonisme*, *Doux*, *Dégradé* ; chaque couleur de niveau est vérifiée avec ses chiffres : 4,5:1 au moins
  (WCAG AA), 7:1 pour *Contrasté*), la **taille du texte** (Petit / Normal / Grand), l'**écriture** (Manuscrite ou Sobre), le type de
  relais par défaut, les **étiquettes L1, L2… des grandes voies** (interrupteur : affichées par défaut, rien n'est écrit ; masquées, le
  thème du topo reçoit `pitches: {labels: false}`) et un **grand aperçu réel** (une page du PDF rendue avec ces réglages). Choisir une palette est **une** annulation
  et n'écrit que ce qui diffère du thème par défaut ; des couleurs personnelles sont reconnues (« Personnalisée ») et ne sont jamais
  remplacées sans confirmation. Tout le détail ci-dessous est sous « Réglages détaillés » (replié).
- **Onglet « Apparence » d'un topo, réglages détaillés** : couleurs, tailles de texte et polices du thème, avec un **aperçu en direct** (tracés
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
| clic sur la photo (outil Tracer) | ajouter un point (du pied au sommet) à la voie sélectionnée ; sur une voie déjà tracée, un clic hors de la courbe prolonge le bout le plus proche : sommet ou pied |
| bouton « + Prolonger le pied / le sommet » | dans la barre de la voie, quand le premier ou le dernier nœud est le seul sélectionné : passe en Tracer et prolonge ce bout (`Échap` pour quitter) ; refusé au pied d'une voie à départ commun |
| `Maj`+clic | insérer un point : près de la courbe, **sans la déformer** (le nouveau nœud est lisse, ses voisins gardent la forme) ; loin, sur le segment le plus proche ; marche aussi près du premier et du dernier segment (pour prolonger un bout, voir Tracer) |
| glisser un point / la pastille | déplacer le point (ses poignées le suivent) / le numéro (`label`) ; un nœud sélectionné avec d'autres les entraîne tous (voir « Plusieurs nœuds ») |
| glisser une poignée | courbe du nœud sélectionné (voir « Nœuds à poignées ») ; `Alt` : poignée indépendante, le nœud devient un angle |
| `N`, `Maj`+`N` | type du ou des nœuds sélectionnés suivant / précédent : auto, lisse, symétrique, angle (mêmes boutons dans la barre de la voie, plus « Retirer les poignées ») |
| glisser la cotation | déplacer la cotation écrite sur le tracé (`grade_pos`) ; position calculée comme dans le PDF et le site |
| glisser le nom | déplacer le nom écrit le long du tracé (`name_at`) ; case « Nom le long du tracé », côté et curseur dans le formulaire |
| `G` | cotation de la voie sélectionnée : retour à la position automatique (bouton « Cotation : position auto ») |
| clic droit, `Suppr`, `←` (retour arrière) | retirer le point survolé ou sélectionné ; plusieurs nœuds sélectionnés : `Suppr` les retire tous |
| `B` | relais oui/non sur le point survolé ou sélectionné (le dernier point est toujours un relais) ; plusieurs nœuds sélectionnés : si tous sont déjà des relais on les retire, sinon ils le deviennent tous |
| `Maj`+`B` | type de relais suivant sur ce point (voir « Types de relais ») ; liste « Type de relais » dans le formulaire quand un relais est sélectionné |
| numéro puis `Entrée` | sélectionner une voie ; `↑`/`↓` : voie précédente/suivante ; `/` : filtrer la liste des voies |
| `Alt`+clic sur un tracé | sélectionner cette voie |
| `Ctrl`/`Cmd`+clic sur un nœud, `Ctrl`+glisser sur le fond, `Ctrl+A` | sélection multiple de nœuds (voir « Plusieurs nœuds ») |
| `M` (maintenu) | sans aimant, le temps du geste (voir « Voies qui partagent des points ») |
| `Alt`+glisser un nœud | déplacer ce nœud dans cette voie seulement (voir « Voies qui partagent des points ») |
| `Échap` | désélectionner (nœuds, puis voie) |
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

### Confort de lecture et d'ordre (éditeur)

Photos et illustrations d'un secteur se réordonnent comme les voies : glisser la poignée (souris ou doigt), ou flèches
`←` `→` / `↑` `↓` sur la poignée ; `Ctrl+Z` annule. Les boutons ↑ ↓ restent disponibles.

**Rendu identique au PDF.** Sur la photo, l'éditeur dessine tracés, cotations, noms, relais et pastilles comme le PDF :
même pastille (carré blanc, bord de la couleur de la voie, numéro noir), même police, mêmes épaisseurs et mêmes tailles
par rapport à la photo, étiquettes « L1 5b »… des grandes voies. La largeur de la photo dans le PDF (à côté de la liste,
au-dessus, seule sur sa page) est mesurée par Typst sur le brouillon, à l'ouverture puis quelques secondes après chaque
modification ; sans Typst, l'éditeur suppose la photo seule sur sa page. Placer une pastille ou une cotation à la main
donne donc le résultat du papier. Le zoom agrandit tout comme une loupe ; seuls les points et poignées d'édition gardent
une taille d'écran constante.

**Pastilles numérotées.** Au pied des voies serrées, les pastilles ne se recouvrent jamais : chacune reste sur le pied de sa
voie, ou s'en écarte au minimum (en colonne vers le bas si les pieds sont confondus, sur le côté s'ils sont proches), avec un
petit trait vers le pied quand elle s'en éloigne ; les numéros longs (« 16bis ») ont une pastille plus large. Le calcul est le
même dans le PDF, la page web et l'éditeur. Une position posée à la main (glisser la pastille : `label`) est prioritaire et
ne bouge jamais ; les autres pastilles s'écartent d'elle.

### Nœuds à poignées

Un point sélectionné montre ses poignées (traits fins, petits ronds de taille constante à l'écran ; en pointillé pour un
nœud **auto**, dont elles sont lues sur la courbe calculée). Le marqueur indique le type : rond = auto, carré arrondi =
lisse, carré arrondi pointé = symétrique, losange = angle. Tirer une poignée d'un nœud auto le rend lisse ; lisse :
l'autre poignée reste alignée ; symétrique : elle suit en miroir ; angle : seule la poignée tirée bouge (`Alt` fait de
n'importe quel nœud un angle). Changer le type (boutons de la barre de la voie ou `N`) ne déforme jamais la courbe, sauf pour
symétrique (longueurs moyennées) ou lisse depuis un angle non aligné. « Retirer les poignées » donne un angle sans
poignées (segment droit). Insérer, supprimer ou annuler un point renumérote les nœuds ; rien n'est enregistré avant `Ctrl+S`.

### Plusieurs nœuds

Sur la voie sélectionnée : `Ctrl`/`Cmd`+clic sur un nœud l'ajoute à la sélection ou l'en retire ; `Ctrl`+glisser sur le fond
trace un rectangle qui **remplace** la sélection (avec `Maj`, il s'y ajoute) ; `Ctrl+A` sélectionne tous les nœuds de la voie ;
un clic simple sur un nœud non sélectionné le sélectionne seul ; `Échap` vide la sélection. Un simple clic sur le fond avec
`Ctrl` vide aussi la sélection (sans ajouter de point). Le pan (glisser sur le fond), `Maj`+clic (insérer) et `Alt`+clic
(changer de voie) gardent leur rôle. Les sélections ne sont pas dans l'historique.

- **Glisser** un nœud sélectionné déplace tous les nœuds sélectionnés du même décalage, bornés ensemble dans la photo (le
  groupe n'est pas déformé) ; une entrée d'annulation par geste.
- `Suppr` les retire tous (relais et nœuds renumérotés ; une voie sans point n'a plus de tracé, comme avant).
- Les boutons de type, `N`/`Maj`+`N` et « Retirer les poignées » s'appliquent à tous. Types différents : les boutons des
  types présents sont « mixtes » (`aria-pressed="mixed"`) ; `N` part du type du premier nœud sélectionné.
- `B` : si tous les nœuds sélectionnés (sauf le dernier point, toujours relais) sont déjà des relais, on les retire ; sinon
  ils deviennent tous des relais. `Maj`+`B` : tous les relais sélectionnés prennent le type qui suit celui du premier.
- Les poignées ne s'affichent que pour un seul nœud sélectionné.

Sur écran tactile, sans clavier : le bouton **Multi** de la barre de la photo (outil Sélection, voie tracée) fait office de
`Ctrl` tant qu'il est enfoncé : toucher un nœud l'ajoute ou le retire, glisser sur la photo encadre des nœuds qui
s'ajoutent à la sélection, et un toucher à côté ne la vide pas. Relâcher Multi pour glisser le groupe.

### Plein écran, écran tactile et stylet

- **Plein écran** (`E` ou le bouton de la barre de la photo) : la photo occupe tout l'écran, avec une barre pour changer
  de voie (liste, ◀ ▶ ; flèches ← → au clavier), annuler / rétablir et **Infos**, qui ouvre la fiche de la voie
  par-dessus la photo (à droite, ou en bas sur un écran étroit). `Échap` ou le bouton le quitte.
- **Stylet** : le premier contact du stylet le fait reconnaître ; dès lors la paume est ignorée et **le doigt déplace
  et zoome** la photo sans rien modifier (le bouton à main, dans la barre, rend au doigt l'édition). La gomme retire un
  point, le bouton latéral fait un clic droit.
- **Tracé à main levée** : outil Tracer, glisser le stylet dessine la voie d'un trait ; au lever, le trait est simplifié
  en points ordinaires (tolérance de quelques pixels à l'écran), lissés et modifiables comme ceux posés au clic. Sans voie
  choisie, le trait crée la voie ; sinon il prolonge son sommet. Le premier point s'accroche à l'aimant. Un simple
  toucher du stylet pose un point.
- En traçant, toucher le numéro, le nom ou la cotation d'**une autre voie** ne change pas de voie : le toucher compte
  comme sur la photo (changer de voie : `Alt` / `Ctrl` + clic, la liste ou ◀ ▶).
- **Pavé de cotation** (écran tactile) : sous le champ Cotation, des pastilles composent la cotation dans l'échelle du
  topo (chiffre, puis lettre et signe ; française, Font, UIAA ou YDS) et rappellent les cotations déjà utilisées dans le
  secteur. Le champ reste modifiable au clavier, avec la même vérification.
- Application Android : **Retour** défait d'abord ce qui est ouvert, une étape à la fois (menu ou boîte de dialogue,
  panneau d'outil, Infos, tracé en cours, nœuds, voie, plein écran), puis revient à la page précédente.

### Voies qui partagent des points

Pour un départ commun, une traversée ou un relais commun au sommet, les voies d'une même photo peuvent avoir des nœuds de
même position (à 4 décimales).

- **Aimant** (⋯ de la barre de la voie, actif par défaut, réglage mémorisé dans le navigateur) : un nœud ajouté ou
  déplacé **seul** s'accroche à un nœud d'une **autre** voie de la photo situé à moins de 10 px d'écran ; un anneau et le
  numéro de la voie montrent la cible. Maintenir `M` désactive l'aimant le temps du geste (`Ctrl`, `Alt` et `Maj` ont déjà un
  autre rôle). Il joue aussi pour un point ajouté **au pied** (rejoindre exactement le tracé de la voie voisine). Pas d'aimant pour un groupe de nœuds ni pour l'insertion (`Maj`+clic).
- **Points partagés** : un nœud confondu avec des nœuds d'autres voies est marqué d'un anneau pointillé ; sélectionné, la
  barre sous la photo indique « Partagé avec 10, 11 » et propose « Déplacer ensemble » (actif par défaut) : glisser le nœud
  déplace aussi les nœuds confondus des autres voies, relais communs au sommet compris (leurs poignées, relatives, suivent) ;
  une seule entrée d'annulation. `Alt`+glisser un nœud (ou la bascule désactivée) ne déplace que cette voie ; `Alt`+clic sur
  un tracé change toujours de voie (un clic n'est pas un glisser).
- **Départ commun avec…** (fiche de la voie) : reprend le début du tracé d'une autre voie de la photo, du pied jusqu'au point
  de sa courbe le plus proche du pied de la voie courante, puis enchaîne avec le tracé courant. La découpe de la courbe est
  exacte (de Casteljau, aux 4 décimales du fichier près) ; le pied de la voie courante est remplacé par ce point de jonction
  (sa pastille reste où elle était) ; les relais de la partie reprise ne sont pas copiés. L'aperçu s'affiche avant de valider ;
  refus clair si le point le plus proche est au pied de l'autre voie (rien à reprendre) ou si elle n'a pas de tracé.

### Simplifier un tracé

« **Simplifier…** » (fiche de la voie, au moins 3 points) remplace le tracé par une courbe équivalente à **moins de points**
(ajustement de courbes de Bézier, type Schneider, sur la courbe telle qu'elle est dessinée). Le curseur règle la tolérance
en pixels de la photo ; l'aperçu montre le nouveau tracé et ses points par-dessus l'ancien atténué, avec « 33 → 9 points,
écart max 1,2 px photo ». Les extrémités, les relais et les nœuds « angle » sont conservés exactement ; l'écart maximal ne
dépasse jamais la tolérance (mesuré, arrondi à 4 décimales compris) ; la pastille, la cotation imposée et le nom ne
changent pas. Appliquer / Annuler (`Échap`) ; `Entrée` applique ; une seule entrée d'annulation.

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

### Historique des versions

Si le dossier ouvert est un dépôt Git (ou après « Activer l'historique » dans le bouton **Historique** de l'en-tête),
l'éditeur conserve chaque modification :

- une **version automatique** est créée après 3 minutes sans modification (et à l'arrêt de `topo serve`), avec un
  message qui nomme les secteurs touchés ; « **Enregistrer une version** » en crée une tout de suite, avec son message ;
- le panneau Historique liste les versions du secteur ouvert (ou de tout le topo) : date, auteur, résumé (« 2 voies
  ajoutées, 1 voie modifiée ») et **Détails** (voies ajoutées, supprimées, renumérotées, ce qui a changé : cotation,
  tracé, étiquettes…) ;
- **Revenir à cette version** rétablit le secteur ; rien n'est perdu (l'état actuel est versionné d'abord, et le retour
  devient lui-même une version).

L'auteur des versions est l'identité Git de la machine (`git config user.name`). Sans Git installé, l'historique est
simplement indisponible. Les versions restent locales : les envoyer (`git push`) reste un geste explicite.

## Format

Référence complète, clé par clé, et version du format (`format:`) : [docs/format.md](docs/format.md).

Un topo contient **un ou plusieurs sites** d'escalade (au moins un). Un site (ex. Bouilland) contient plusieurs
**secteurs** (ex. Dernier cri, Les enfants rois) ; un secteur contient des **voies**.

```
mon-topo/
  topo.yaml                       titre, cotation, thème, couverture, crédits, licence, intro, pdf, panorama ; sites: (ordre, facultatif)
  intro.md
  sites/<slug>/site.yaml          name (obligatoire), description, approach, location, parking, foot, panorama, thumb, cover, pages ; sectors: (ordre, facultatif)
  sites/<slug>/pages/histoire.md  pages libres du site (facultatif)
  sites/<slug>/sectors/01-xxx.yaml
  sites/<slug>/images/            (une image peut aussi rester dans images/ du topo : tout reste dans le dossier du topo)
```
- `topo.yaml` : titre, cotation (`french|uiaa|yds|font`), thème, couverture, panorama (vue générale du topo), crédits,
  licence, `cover_title: false` si l'image de couverture contient déjà son titre ; sans `cover:`, le PDF a une couverture générée
  (titre, sous-titre, auteurs, date sur une mosaïque de photos du topo, sinon son panorama, sinon un aplat de la couleur d'accent) ;
  `banner:` choisit l'image de l'en-tête de l'accueil du site web (sans elle : l'image de couverture, sinon le panorama,
  sinon une mosaïque des vignettes des sites) ; `sites: [bouilland, autre]`
  (facultatif) donne l'ordre des sites, sinon ordre alphabétique des dossiers de `sites/` qui contiennent un `site.yaml`.
  `location:`, `parking:`, `foot:` et `sectors:` n'y sont **pas** permis (ils sont dans `site.yaml`).
- `sites/<slug>/site.yaml` : `name`, `description` (Markdown), `approach` (accès), `location: {lat, lon}` (lien carte),
  `parking: {lat, lon}` et `foot: {lat, lon}` (voir « Accès GPS »),
  `panorama: {image, caption}` (chemin relatif au dossier du site), `thumb:` (vignette du site sur l'accueil ;
  sans elle, la première photo de ses secteurs), `cover:` (couverture du PDF du site seul, voir ci-dessous ; sans
  elle, la vignette, sinon une mosaïque de photos), `pages:` (pages libres, voir ci-dessous), `sectors:` (ordre des
  secteurs). Le slug du site est
  le nom du dossier (`a-z`, `0-9`, `-` ; `assets`, `images` et `secteurs` sont réservés). Les slugs de secteur sont
  uniques dans un site ; deux sites peuvent avoir un secteur de même slug.
- **Chaque site, un petit topo** (topo à plusieurs sites) : `topo build` (avec le PDF) produit aussi le PDF de chaque
  site seul, dans `build/pdf-sites/<site>/<topo>-<site>.pdf`. Il a sa couverture (`cover:`), le nom du site en titre et
  celui du topo en sous-titre, la description du site en introduction, ses pages, ses secteurs, leurs illustrations et ses
  crédits. Avec `--site-pdf` (et « Publier » dans l'éditeur), il est joint au site web : bouton « Télécharger le PDF du
  site » sur la page du site.
- **Pages libres d'un site** (histoire, anecdotes, conseils) : `pages:` dans `site.yaml`, puis un fichier Markdown par page :
  ```yaml
  pages:
    - { title: Histoire du site, file: pages/histoire.md }
  ```
  Chaque page est publiée sur le site web (`<site>/page-<nom>.html`, liens « À lire » de la page du site ; topo à un seul
  site : `pages/<nom>.html`, liens sur l'accueil). Dans les PDF, elle devient un chapitre, juste après la présentation du
  site et avant ses secteurs, sur deux colonnes. Le texte est le Markdown habituel (paragraphes, `## titres`, listes
  à puces ou numérotées, citations `> …`, séparateurs `---`, gras, italique, liens), plus des **passages alignés** :
  `::: center` (ou `right`, `justify`, `left`) sur une ligne, le passage, puis `:::` seul sur une ligne (syntaxe des
  blocs de Pandoc et markdown-it ; pas d'imbrication ; un bloc jamais fermé reste du texte). Sans passage aligné, le
  site aligne à gauche et le PDF justifie. Ces règles valent aussi pour l'introduction et les descriptions. Une **image** se place seule sur sa ligne, avec un chemin relatif au dossier du site :
  `![légende](images/photo.jpg)` ; une légende différente du texte alternatif peut aller en titre :
  `![Le mur](images/mur.jpg "Le mur en 1985")`. Un réglage facultatif suit l'image : `{moyenne droite}`, taille
  (`petite` : un tiers de la largeur, `moyenne` : la moitié, `grande` : toute la largeur) et position (`gauche`,
  `centre`, `droite` ; mots anglais acceptés). Une image petite ou moyenne à gauche ou à droite a le texte qui suit à
  côté d'elle : sur le site web il l'entoure, dans le PDF les paragraphes qui suivent se posent à côté, autant que la
  hauteur de l'image en porte, puis le texte reprend toute la largeur. Sans réglage : rendu habituel. Dans l'éditeur : onglet « Pages » du site (`/edit/site/<site>/_pages`) :
  liste des pages à gauche (créer, ordonner par glisser-déposer, supprimer : le fichier va dans la corbeille du site),
  page choisie en pleine largeur, écrite directement mise en forme (comme un traitement de texte ; « Mode avancé » :
  le Markdown et son aperçu), titres, listes, liens, image, plein écran ; enregistrement automatique
  (et Ctrl+S), conflit signalé sans perte de texte ; aperçu PDF de la page seule (P). L'introduction du topo est une page comme
  les autres : onglet « Pages » du topo (`/edit/topo/<topo>/_pages`), en tête, puis les pages de ses sites.
- **Interdictions et avertissements** : `warning: "texte"` (facultatif) sur un site (`site.yaml`), un secteur ou une voie.
  Une phrase de 200 caractères au plus, sur une ligne, sans caractère de contrôle, Markdown en ligne permis comme dans
  les légendes (pas de bloc) ; à guillemeter dès qu'elle contient « : ». Pas de date structurée et **aucune logique de
  date** : un avertissement écrit est toujours affiché, c'est à l'auteur de le retirer. Absent ou vide : rien, rendu
  inchangé. Un topo hérité (site implicite) n'a pas de `warning` de site (`topo.yaml` le refuse) : mettez-le sur les
  secteurs.
  ```yaml
  name: Ultime atome
  warning: "Secteur interdit du 15/02 au 15/06 pour cause de nidification."   # tout le secteur
  routes:
    - num: "11"
      name: Conduite à gauche
      warning: Escalade interdite du 15/02 au 15/06.                          # cette voie
  ```
  **Cumul** (une seule implémentation, `internal/render`, pour le PDF et le site) : la page d'un secteur affiche
  l'avertissement du site, celui du secteur, puis ceux des voies regroupés par texte identique (« Voies 11, 12 : … »,
  « Voie 11 : … »), sans répéter un texte déjà affiché à un niveau supérieur. **PDF** : bandeau rouge plein, texte blanc
  gras de 11 pt (A4) avec un sens interdit dessiné et le mot « Attention » (lisible en noir et blanc), en haut de chaque
  page de photo et de la page de liste, la photo se réduisant pour lui laisser la place ; les voies concernées (toutes
  si le secteur ou le site l'est) ont un petit sens interdit accolé à leur pastille, celles qui ont leur propre
  avertissement un liseré rouge autour du tracé et leur texte en rouge dans la liste ; symbole aussi sur la page
  d'ouverture du site, dans les tables de secteurs et dans l'index. **Site** : bandeau `role="note"` en haut de la
  page (visible sans JavaScript, contraste AA en clair et en sombre, imprimé), mêmes marques sur les pastilles, les
  tracés, la liste (donc l'infobulle), l'index des voies et les cartes de secteur et de site. **Éditeur** : champ
  « Interdiction / avertissement » dans la fiche de la voie, l'onglet Secteur et la page Site, sens interdit sur la
  liste des voies, les pastilles de la photo et les cartes de l'accueil. La couleur est `colors.warning` du thème
  (défaut `#b3001b` ; refusée si son contraste avec le texte blanc est inférieur à 4,5 ; absente d'un thème ancien :
  couleur par défaut).
- **Site en construction** : `draft: true` dans `site.yaml` (facultatif ; éditeur : case « Site en construction » de
  la fiche du site). `topo build` et la publication ne produisent aucune page de ce site (ni page web, ni secteurs
  dans le PDF, ni PDF du site seul, ni voies dans l'index) : l'accueil et le menu du site web le nomment, grisé et
  sans lien, avec la mention « En construction », et la table des sites du PDF aussi. L'aperçu de `topo serve` le
  montre en entier (mention sur sa carte) pour continuer à y travailler. Un topo dont tous les sites sont en
  construction n'a rien à publier : erreur.
- **Format hérité** (`sectors/` à la racine, pas de `sites/`) : toujours lu, comme un site implicite (nom = titre du
  topo, `location`, `panorama` et `sectors` de `topo.yaml`). `topo migrate <dir>` le convertit ; mélanger les deux
  formats (`sites/` avec des sites et `sectors/` avec des secteurs) est refusé.
- Avec **un seul site**, le site web et le PDF sont ceux d'un topo sans niveau « site » (mêmes URL, mêmes pages). Avec
  **plusieurs**, l'accueil montre les cartes des sites, chaque site a sa page (`<site>/index.html` : description, accès,
  carte, panorama, secteurs), ses secteurs sont sous `<site>/<secteur>.html`, avec fil d'Ariane ; le PDF a une page
  d'ouverture par site, et la table des matières comme l'index des voies sont groupés par site.
- **Mise en page d'un secteur dans le PDF** : dans l'éditeur, onglet Secteur, groupe PDF, « Disposition de la page »
  (vignettes). Dans le fichier : `pdf_layout:` vaut `auto` (par défaut : photo et liste sur la même page quand elles
  y tiennent sans trop réduire la photo), `above` (photo au-dessus de la liste), `split` (une page pour la photo,
  une page pour la liste et ses illustrations) ou `compact` (ancienne valeur : même page dès que possible) ; photo
  à gauche ou à droite de la liste : `pdf_side` sur la photo (voir plus bas).
- **Illustrations d'un secteur dans le PDF** : elles illustrent la liste des voies ; les photos ne sont jamais réduites
  ni déplacées pour elles. Chacune n'a que deux réglages, faits à la souris dans l'aperçu de l'éditeur : **où** et
  **quelle largeur**.
  ```yaml
  illustrations:
    - { file: ../images/grimpeur.jpg, route: "12", width: 30 }   # avec la liste, après la voie 12, 30 % de large
    - { file: ../images/falaise.jpg }                             # avec la liste, largeur d'une colonne (défaut)
    - { file: ../images/carte.jpg, place: page }                  # page d'illustrations après le secteur
  ```
  - `place` : `auto` (par défaut : avec la liste), `page` (page d'illustrations après le secteur, jusqu'à 3 par page,
    aussi grandes que la page le permet), `none` (absente du PDF, gardée sur le site web).
  - `route: "12"` (avec `auto`) : l'illustration suit la voie 12.
  - `width` : largeur voulue, en % de la largeur utile de la page, de 10 à 100 ; absent : la largeur d'une colonne
    de la liste (bouton « Colonne » de l'aperçu). Une largeur proche d'une colonne (de 42 à 54 % environ) est
    aimantée à la colonne : l'illustration la remplit sans la déborder.

  Le gabarit applique une seule règle à une illustration `auto` : il essaie, dans l'ordre, (1) dans les colonnes de la
  liste, après sa voie ou en tête de la deuxième colonne, (2) à côté de la liste, dans une colonne à droite (la liste
  se resserre), (3) sous la liste ; la première disposition qui tient sur la page gagne. L'illustration n'y est réduite
  qu'à 80 % de sa largeur (à côté de la liste, elle rapetisse au besoin pour tenir dans la hauteur), le texte qu'à
  80 %. Ce qui ne tient pas rejoint les pages d'illustrations : rien n'est perdu. **Réduire une illustration la ramène
  donc vers la liste** et peut supprimer une page.

  Anciennes clés, encore lues et converties par l'éditeur à l'enregistrement (`topo check` le signale) : `size`
  (`l` 40 %, `m` 32 %, `s` 24 %) × `scale` donne `width` ; `place: list`, `after` et `photo` deviennent `auto`,
  `place: full` devient `page` ; `offset` est ignoré.
- **Sauts de page de la liste** : `page_breaks: ["5", "12"]` dans le secteur : la liste change de page avant les
  voies 5 et 12. Ils s'accrochent aux voies, jamais à un numéro de page (ils survivent à l'ajout ou au retrait d'une
  voie). Chaque tranche de voies est mise en page à part (la première avec les photos et la description, les
  suivantes en « (suite) ») ; une illustration ancrée par `route` suit sa voie, les autres restent avec la première
  tranche. Un saut avant la première voie est sans effet.
  `topo check` signale en erreur une `width` hors bornes, en avertissement une `route` ou un `page_breaks` qui désigne
  une voie disparue, un numéro en double dans `page_breaks` et les anciennes clés. Dans l'éditeur, le panneau
  Illustrations ne garde que l'image, la légende et le crédit, et dit où chacune est dans le PDF (« Ne tient pas avec
  la liste » si elle a été déplacée) ; « Placer dans l'aperçu » ouvre l'aperçu avec elle choisie. Les sauts de page
  sont des étiquettes dans le groupe PDF de l'onglet Secteur.
  **À la souris** : l'aperçu en tête du groupe PDF de l'onglet Secteur (à ne pas confondre avec « Aperçu PDF à côté de
  la page » du menu Aperçu, qui montre le brouillon) ouvre les pages du secteur enregistré. Seules les illustrations et les
  sauts de page se règlent ; photos, titre et liste ne se déplacent pas (survol informatif).
  - *Cliquer* une illustration la choisit (poignées aux coins) ; `Tab` passe de l'une à l'autre.
  - *Glisser* : sur le bas d'une voie (« après la voie N »), sur la liste (avec la liste, sans voie), ou sur « Page à
    part » / « Hors du PDF » dans le bandeau du haut (hors du PDF, elle reste dans la rangée « Hors des pages » pour la
    reprendre). Échap annule le glisser ; près du bord, la fenêtre défile.
  - *Poignée de coin*, curseur « Largeur » de la barre, ou flèches ← → (5 %) : `width`.
  - *Couper ici* (au survol du début d'une voie) : ajoute ou retire cette voie dans `page_breaks`.
  - La barre du haut fait les mêmes réglages sans souris (liste « Avec la liste / Après la voie N / Page à part / Hors
    du PDF », curseur de largeur, « Saut de page avant la voie… ») ; `Ctrl+Z` annule. Chaque geste est enregistré avec
    le même chemin que le formulaire (historique, contrôle de conflit), puis l'aperçu est recalculé.
- `sites/<slug>/sectors/*.yaml` : photos, illustrations, voies (chemins d'images relatifs au fichier du secteur). Une voie porte un tracé `line` : points normalisés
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
  **Grandes voies** : `pitches` liste les longueurs, du pied au sommet ; la longueur *i* est le morceau du tracé entre le
  relais *i−1* (ou le pied) et le relais *i*, le dernier étant le sommet (lien implicite, par l'ordre : aucun indice à
  écrire). Chaque longueur a une `grade` et, facultatifs, `length` (m), `bolts` (dégaines), `name` et `description`
  (Markdown inline court) :
  ```yaml
  - num: "1"
    name: Grande voie
    pitches:
      - { grade: 5c, length: 30, bolts: 9 }
      - { grade: 6b, length: 35, bolts: 11, description: Beau **pilier**. }
      - { grade: 6a+, length: 25 }
    line:
      photo: main
      points: [[0.1, 0.9], [0.1, 0.7], [0.1, 0.5], [0.1, 0.3], [0.1, 0.1]]
      belays: [1, 3]      # deux relais + le sommet : trois longueurs
  ```
  `grade` et `length` de la voie, s'ils sont absents, sont **calculés** pour l'affichage (cotation maximale des
  longueurs, somme des mètres), sans être écrits. `topo check` avertit quand le nombre de longueurs diffère du nombre de
  relais du tracé (sommet compris). Le PDF et le site écrivent les cotations des longueurs sur la ligne du nom (« L1 4a → L2 6a »), un petit tableau
  sous la voie pour les longueurs qui ont des mètres, des dégaines, un nom ou une description, et
  une étiquette par longueur sur la photo (« L2 » au-dessus de la cotation de la longueur, dans sa couleur, posée sur le morceau ; elle remplace la cotation de la voie ; le site surligne le morceau d'une longueur quand on la survole) ; le thème peut
  les masquer avec `pitches: {labels: false}` (la voie garde alors une seule cotation, la plus haute de ses longueurs, et un tracé d'une seule couleur). Sur la photo, chaque longueur du tracé est dessinée dans la couleur de sa cotation, sur un **halo** continu du pied au sommet (liseré sombre fin autour du contour blanc) qui distingue la grande voie et unit ses longueurs ; il se règle avec `pitches: {halo: {color: "#1c1c1c", width: 2.3, opacity: 0.9}}` dans le thème (`width: 0` le supprime), et la légende des photos ajoute une entrée « Grande voie ». Dans l'éditeur, la section **Grande voie** de la fiche montre une échelle
  de cartes (cotation, mètres, dégaines, nom facultatif et description), sommet en haut, et propose de compléter ou de retirer les longueurs quand elles ne correspondent plus aux
  relais.
  **Départ commun** : une voie qui reprend le début d'une autre s'écrit `line: {from: {route: "20", belay: 1}, points: …}` : son tracé
  propre part du 1er relais intermédiaire de la voie 20 (son premier point y est recollé), la partie commune n'est dessinée qu'une fois
  (étiquette « L1 » unique) ; `pitches` décrit toutes les longueurs, la commune comprise. Dans l'éditeur : « Départ commun » dans la
  section Grande voie. Détails dans `DESIGN.md`.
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
  **Plusieurs photos** : une voie visible sur deux photos (à la jonction) a son tracé principal `line` et un tracé
  par autre photo dans `lines` (un au plus par photo, jamais celle de `line`) ; chaque tracé a les mêmes clés que
  `line`, `photo` obligatoire. Un départ commun s'appuie sur le tracé de la référence sur la même photo.
  ```yaml
  line:  { photo: gauche, points: [[0.9, 0.9], [0.9, 0.1]] }
  lines:
    - { photo: droite, points: [[0.1, 0.9], [0.1, 0.1]] }
  ```
  `topo check` refuse une photo inconnue ou deux tracés sur la même photo.
  **Mise en page des photos dans le PDF** (secteur à plusieurs photos) : `pdf_photos` au niveau du secteur, et
  `pdf_side` sur une photo pour la poser à gauche ou à droite de sa liste de voies.
  ```yaml
  pdf_photos: each      # auto (défaut) | together | each
  photos:
    - { id: gauche, file: ../images/g.jpg, pdf_side: left }    # left | right ; absent : au choix
    - { id: droite, file: ../images/d.jpg, pdf_side: right }
  ```
  `auto` : la première photo avec toute la liste, les autres seules sur leur page ; `together` : les photos côte à
  côte, à la même hauteur, au-dessus de toute la liste ; `each` : une partie par photo avec les voies tracées dessus
  (une voie tracée sur deux photos est dans les deux listes, une voie sans tracé suit celle qui la précède).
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

## Accès GPS, recherche et lecture hors ligne

**Accès GPS.** Trois points facultatifs par site, en degrés décimaux WGS 84 (`topo check` refuse une latitude hors de
[-90, 90] ou une longitude hors de [-180, 180], ou une valeur non numérique) :

```yaml
# sites/bouilland/site.yaml (topo hérité : mêmes clés dans topo.yaml)
location: { lat: 47.10000, lon: 4.78000 }   # position générale du site
parking:  { lat: 47.09871, lon: 4.77632 }   # parking où l'on se gare
foot:     { lat: 47.09934, lon: 4.77705 }   # point d'accès au pied de la falaise
```

- Page web : avec `parking` ou `foot`, une section « Accès » repliable (page du site ; accueil pour un topo à un seul
  site), fermée sur téléphone et ouverte sur ordinateur. Une ligne par point : son nom, ses coordonnées (un toucher les
  copie), un bouton « Itinéraire » (OpenStreetMap) et un menu ⋯ avec « Application de cartes » (lien `geo:` : le
  téléphone propose son appli de cartes), Google Maps et « Voir sur la carte ». Ce ne sont que des liens : aucune API
  ni clé, rien n'est chargé depuis ces services.
- PDF : sur la page d'ouverture de chaque site (page des secteurs pour un topo à un seul site), un code QR de l'itinéraire
  OpenStreetMap vers le parking (à défaut le pied, à défaut `location`), avec les coordonnées du parking et du pied. Rien
  sans coordonnées. Le QR est dessiné en vectoriel par `internal/qr` (petit encodeur sans dépendance).

**Recherche et filtres.** L'« Index des voies » (`voies.html`, lien de tous les menus) cherche dans tout le topo par nom,
numéro, secteur, cotation ou ouvreur (accents et casse ignorés), et filtre par bande de cotation (puces), site, secteur
et longueur en mètres (masqué si aucune voie n'a de longueur). Un résultat mène à la voie de sa page de secteur. Au
clavier : `/` va à la recherche, `↓`/`↑` parcourent les résultats, `Entrée` met le premier résultat au focus, `Échap` vide la recherche.
L'état des filtres est dans l'adresse (`?q=…&b=5,6&site=…&sec=…&min=…&max=…`), donc partageable.

**Lecture hors ligne.** `build/site/` est une application web installable (`manifest.webmanifest`, icônes
`assets/icon-*.png` dessinées avec la couleur d'accent du thème) et un service worker (`sw.js`) précharge, à la première
visite (après le chargement, quand le navigateur est inactif ; pas avec l'économiseur de données), toutes les pages,
feuilles de style, scripts, polices et, pour chaque image, la variante 800 px ; les 1600 et 2400 px sont mises en cache à
la volée quand une page les affiche en ligne. Hors réseau, la taille la plus proche en cache remplace celle qui manque. Le cache est versionné par une empreinte du
contenu : chaque nouveau build en crée un neuf et supprime l'ancien ; la mention « Disponible hors ligne » du pied de
page apparaît quand tout est en cache. Tous les chemins sont relatifs : le site se publie à la racine ou dans un
sous-dossier (GitHub Pages, rsync). Il faut HTTPS ou `localhost` (règle des navigateurs) ; sur les vraies données (47 secteurs),
environ 9 Mo de cache. L'aperçu de `topo serve` n'enregistre pas de service worker (il montrerait des pages périmées).

## Bibliothèque de sites partagés

Une **bibliothèque** réunit des sites et des topos qui en choisissent : un site est écrit et corrigé une seule fois,
puis figure dans autant de topos que l'on veut (un topo « Bouilland », un topo « Arcenant », un topo « les deux »).

```
mes-topos/
  library.yaml                    name (obligatoire) ; c'est ce fichier qui fait de ce dossier une bibliothèque
  sites/<site>/site.yaml          inchangé : name, draft, description, approach, location, panorama, warning ; sectors: (ordre)
  sites/<site>/sectors/01-xxx.yaml
  sites/<site>/images/            les images d'un site vivent dans SON dossier
  topos/<topo>/topo.yaml          comme un topo autonome, plus « sites: » (obligatoire)
  topos/<topo>/{intro.md,images/,theme/}   couverture, introduction, thème : propres au topo
  topos/<topo>/build/             sorties du topo (pdf/, site/)
  .corbeille/                     sites et topos supprimés depuis l'éditeur (jamais détruits)
```
- `sites: [arcenant, bouilland]` de `topo.yaml` est **obligatoire** : au moins un site, noms de dossiers de `sites/`, sans
  doublon, dans l'ordre voulu. Le topo n'a ni `sites/`, ni `sectors/`, ni `location:` à lui (erreur claire).
- L'identifiant d'un topo est le nom de son dossier (`a-z`, `0-9`, `-`) : le PDF s'appelle `<topo>.pdf`. Le titre
  (`title:`) est libre et peut changer sans renommer le dossier. `grading:` (système de cotation) reste **au topo** : si un site
  contient une cotation illisible dans le système d'un topo, `topo check` le dit avec le nom du topo.
- **Confinement** : un fichier d'un site (photo, référence, illustration, panorama, secteur) reste dans le dossier de CE
  site : un site ne lit ni un autre site, ni un topo ; un topo ne lit que son propre dossier (couverture, introduction,
  panorama, thème). Chemins absolus, `..` qui sortent et liens symboliques sortants sont refusés comme avant.
- `topo check <biblio>` vérifie tous les topos (champs, liste de sites, cotations) et tous les sites, **une seule fois**
  même s'ils servent à plusieurs topos. Un topo cassé n'empêche pas d'ouvrir la bibliothèque : il est signalé, les autres
  sont vérifiés. Un site qu'aucun topo n'utilise est une simple **information**. `topo check <biblio>/topos/<topo>` ne
  vérifie que ce topo et ses sites.
- `topo serve <biblio>` ouvre l'éditeur sur toute la bibliothèque (voir « Éditeur ») ; `topo serve <biblio>/topos/x` ou
  `<biblio>/sites/y` l'ouvre sur ce topo ou ce site. Un site ne se supprime pas tant qu'un topo l'utilise.
- `topo build <biblio>` vérifie tout, puis génère **tous** les topos dans `<biblio>/topos/<topo>/build` (`-o dossier` :
  `<dossier>/<topo>`) ; `--topo x` ou `topo build <biblio>/topos/x` n'en génère qu'un. Rien n'est généré si un topo est invalide.
  Le PDF et le site d'un topo de bibliothèque sont ceux d'un topo autonome de mêmes sites (un site : mêmes pages qu'un topo
  sans niveau « site » ; plusieurs : page d'ouverture par site).
- Mauvais dossier : donner un site, ou la bibliothèque là où un topo est attendu (et inversement), donne un message qui dit
  quel dossier fournir.

### Convertir des topos autonomes : `topo migrate --library`

```sh
topo migrate --library mes-topos --dry-run bouilland arcenant     # le plan seul
topo migrate --library mes-topos bouilland arcenant               # copie
topo migrate --library mes-topos --rename-site bouilland=bouilland-2024 --rename-topo bouilland=bouilland-2024 vieux/bouilland
```
- Par **copie** vers une bibliothèque neuve ou existante (qui est complétée) : les topos sources ne sont **jamais modifiés ni
  supprimés**, et la cible doit être hors des sources. Chaque site d'un topo source devient un site de la bibliothèque,
  chaque topo un topo qui liste ses sites (même ordre). Couverture, introduction, `images/` et thème du topo sont copiés ; ni
  `build/`, ni `.corbeille/`, ni `.bak`. Un topo au format hérité (`sectors/` à la racine) est d'abord migré **sur une copie
  temporaire**.
- Une image qu'un site partageait hors de son dossier (`../../../images/x.jpg`, ou l'image d'un autre site) est **copiée** dans
  l'`images/` du site et son chemin réécrit.
- Conflit d'identifiant (site ou topo déjà présent dans la bibliothèque ou donné par deux sources) : refus, rien n'est écrasé ;
  `--rename-site a=b` (ou `topo/a=b` pour un seul topo source) et `--rename-topo a=b` règlent le conflit ; `--name` nomme une
  bibliothèque neuve.
- Tout est construit dans un dossier de préparation, **vérifié** (les topos se chargent, `check` sans erreur, mêmes nombres de
  voies que les sources), puis mis en place ; au moindre échec tout ce qui a été créé est retiré. Le site et le PDF d'un topo
  converti sont identiques à ceux de l'original.

## Hébergement

Publiez le contenu de `build/site/` tel quel. Recommandé : `Cache-Control: no-cache` pour `sw.js`, `manifest.webmanifest` et
les `.html` ; un cache court (10 min à 1 jour) pour `assets/` et les images (leurs noms ne changent pas avec leur
contenu) ; compression gzip/brotli pour HTML, CSS, JS, JSON ; HTTPS. GitHub Pages impose `max-age=600` et gzip seul
(aucun réglage possible) : acceptable, le service worker recharge ce qu'il précharge sans passer par ce cache. Détails
et limites : `DESIGN.md`, section « Hébergement ».

## Publier sur GitHub depuis l'éditeur

Bouton **Publier** de l'en-tête (éditeur et application de bureau) : un assistant qui mène toujours à une seule
action, sans nom à choisir ni réglage à comprendre.

- **git absent** : la fenêtre dit comment l'installer (lien de téléchargement sous Windows, commande sous macOS et
  Linux), puis « C'est installé, continuer ».
- **Étape 1, compte GitHub** (une fois par machine). « Se connecter à GitHub » affiche un code de 8 caractères ;
  « Copier le code et ouvrir GitHub » ouvre `github.com/login/device` : coller le code, cliquer sur *Authorize*. La
  fenêtre continue toute seule. Une connexion devenue invalide (accès retiré sur GitHub) est vue à l'ouverture de la
  fenêtre : « Se reconnecter ».
- **Étape 2, publication.** La fenêtre donne l'adresse du site (`https://<compte>.github.io/<titre>/`) ; un seul
  bouton, **Publier** (case « Proposer aussi le PDF »). En un geste :
  1. le dossier ouvert (bibliothèque ou topo autonome, avec ses photos) est relié au besoin à un dépôt **privé**
     `<nom>-donnees`, et le topo à un dépôt **public** `<titre>` (GitHub Pages l'exige pour un compte gratuit ; il ne
     contient que le site, jamais les fichiers de travail). Les dépôts sont créés par topo ; si un nom est pris, un
     nom libre est choisi (`-2`, `-3`…), jamais un dépôt existant ;
  2. les données sont sauvegardées : une version des modifications en cours, les modifications faites ailleurs
     (autre machine, autre membre de l'équipe) récupérées et fusionnées, puis l'envoi ;
  3. le site est construit à neuf (comme `topo build --site-pdf`), poussé sur la branche `gh-pages` du dépôt du
     site, GitHub Pages activé ;
  4. la fenêtre attend que GitHub Pages ait mis la nouvelle version en ligne, puis « C'est en ligne ! » avec le lien.

  On peut fermer la fenêtre pendant la publication. Ensuite, la fenêtre dit si tout est publié ou combien de
  modifications attendent, et le bouton **Publier** de l'en-tête porte une pastille avec ce nombre.
- **Un échec dit quoi faire** : se reconnecter (accès refusé), installer git, publier sans le PDF (typst absent),
  corriger les erreurs du topo (listées avant même de publier), vérifier la connexion à Internet, ou, si quelqu'un
  a modifié les mêmes lignes ailleurs, **choisir les versions à garder** : pour chaque fichier modifié des deux côtés,
  les deux versions côte à côte (lignes différentes surlignées), « Garder ma version » ou « Garder l'autre version »
  (ou tout d'un côté), puis topo fusionne, envoie et publie. Tant que rien n'est choisi, rien n'est perdu ni publié.
- **Options** (repliées) : le compte et « Se déconnecter », les liens des deux dépôts, la **publication automatique
  à plusieurs** (plus bas), et **« Utiliser un dépôt existant… »** pour les données comme pour le site, au lieu des
  dépôts que topo crée : une liste des dépôts du compte où il peut écrire (filtrable).
  - *Site* : un dépôt **public** ; sa branche du site (`gh-pages`, `pages` sur Codeberg) est **remplacée** à chaque
    publication, les autres branches ne sont pas touchées.
  - *Données* : un dépôt privé de préférence (un dépôt public est signalé). S'il contient déjà des données de topo,
    elles sont réunies avec celles du dossier à la publication suivante ; si elles se contredisent (mêmes fichiers,
    contenus différents) ou si le dépôt a d'autres données sur une autre branche, rien ne change et l'assistant
    propose d'en choisir un autre.

**Ouvrir un topo depuis GitHub ou Codeberg** (une autre machine, un topo d'un ami) : dans l'application de bureau,
« Ouvrir depuis GitHub ou Codeberg… » (accueil et menu Fichier) ; en ligne de commande :
```sh
topo clone moi/bouilland-donnees          # dépôt du compte connecté : copie dans ./bouilland
topo clone https://codeberg.org/moi/t-donnees.git mon-topo
topo serve bouilland
```
La copie passe par le compte connecté dans « Publier » (dépôts privés compris, sans réglage de git), ou par l'accès
de git sur la machine pour un autre hébergeur. Le dépôt doit contenir un topo ou une bibliothèque (sinon la copie est
retirée) et le dossier être absent ou vide. « Publier » y reprend les mêmes dépôts (données : `origin` ; site :
`publish:` du topo) ; aucun jeton n'est écrit dans la copie.

**Autres hébergeurs : Codeberg, Forgejo, Gitea.** À l'étape 1, « Codeberg, Forgejo ou Gitea » : l'adresse de
l'hébergeur (`codeberg.org` par défaut, ou celle d'une instance). Sur Codeberg, quand l'application « topo » y est
enregistrée (`forge.CodebergClientID`, ou `TOPO_CODEBERG_CLIENT_ID`) et que l'éditeur tourne sur cette machine :
**« Se connecter à Codeberg »** ouvre la page « Autoriser » de Codeberg, puis revient tout seul ; aucun jeton à créer
(connexion OAuth avec PKCE ; le jeton obtenu a les droits du compte, Forgejo n'en limite pas, et se renouvelle seul).
Sinon, ou en choisissant « utiliser un jeton d'accès » : un **jeton d'accès** créé sur sa page des
jetons (« Ouvrir la page des jetons » ; cocher `repository : Lecture et écriture` et `user : Lecture et écriture`, nécessaire pour créer les dépôts), collé dans la
fenêtre. Ensuite, le même bouton **Publier** :
- **Codeberg** : données dans un dépôt privé, site sur **Codeberg Pages** (adresse
  `https://<compte>.codeberg.page/<titre>/`). topo pousse le site sur la branche `pages` de son dépôt, puis l'envoie
  directement à git-pages, le serveur de Codeberg Pages (archive du site, avec le jeton du compte) : aucun webhook ni
  réglage à faire sur Codeberg (l'ancien serveur, qui lisait la branche `pages`, est fermé aux comptes récents). Mise
  en ligne vérifiée par un fichier témoin publié avec le site
  (`topo-publication.txt`) ;
- **autre instance Forgejo ou Gitea** : elles n'hébergent pas de sites ; le bouton **Sauvegarder** y range les
  données (dépôt privé).

La publication automatique à plusieurs n'existe que sur GitHub. Le code de chaque hébergeur est dans
`internal/forge` (interface `Forge` : comptes, dépôts, accès de git, site) ; en ajouter un, c'est une
implémentation de plus.

Le compte est rangé sur la machine, lisible par l'utilisateur seul (`~/.config/topo/github.json` sous Linux,
dossier de configuration du système ailleurs), et n'est jamais envoyé au navigateur ; git reçoit l'accès le temps
d'une commande, par l'environnement (rien dans sa configuration ni dans l'adresse d'un dépôt). « Se déconnecter »
oublie le compte ; on peut aussi retirer l'accès sur GitHub (*Settings › Applications › Authorized OAuth Apps*).
Droits demandés : `repo` (dépôts) et `workflow` (publication automatique). Indisponible en mode hébergé. L'application OAuth de topo est fixée dans le code
(`internal/editor.GitHubClientID`) ; `TOPO_GITHUB_CLIENT_ID` la remplace (essais, autre application). Un dossier
déjà relié à un autre dépôt (adresse SSH, autre hébergeur) est sauvegardé avec l'accès de git sur la machine.

La publication ajoute un commit à `gh-pages`, d'une identité neutre : la branche ne contient ensuite que le site,
son historique est conservé (jamais de `push -f`) et ses fichiers que le site ne produit pas sont repris (`CNAME` :
domaine personnalisé). Garde-fous : le dépôt est d'abord lu (une branche existante mais injoignable refuse la
publication), aucun fichier caché ni lien symbolique, fichiers de moins de 100 Mo, `.nojekyll` ajouté. L'adresse
d'un dépôt n'apparaît jamais dans les messages d'erreur.

**Publication automatique à plusieurs** (case des Options, une fois le site publié et les données reliées, toutes
deux sur GitHub) : à chaque sauvegarde des données, GitHub Actions reconstruit le site et le
publie, sans passer par la machine (utile à plusieurs : le site suit les données envoyées par chacun). topo crée une
paire de clés SSH : la publique devient une clé de déploiement (écriture) du seul dépôt du site, la privée un secret
d'Actions du dépôt des données (`TOPO_SITE_KEY_<TOPO>`, chiffré pour ce dépôt ; elle ne reste pas sur la machine). Il
écrit `.github/workflows/topo-site-<topo>.yml` dans le dépôt des données, le versionne et envoie les données. Le
workflow extrait les données et topo (dépôt public, version de l'éditeur), installe Typst (somme vérifiée), construit
le site et le publie par `scripts/publish-pages.sh`, en vérifiant la clé d'hôte de GitHub. Décocher retire le fichier,
la clé et le secret. Droit GitHub nécessaire : `workflow` (une connexion antérieure à cette option doit être refaite).
Le fichier généré est vérifié par `task ci:publication:check` (actionlint).

**Autres hébergeurs, clé SSH** : plus dans la fenêtre. La clé `publish:` de `topo.yaml` reste lue (le bouton
« Publier le site » utilise alors l'accès de git sur la machine) :
```yaml
publish: {git: git@github.com:moi/mon-topo.git, branch: gh-pages, pdf: true}
```
et les tâches `task publish:pages` (branche d'un dépôt git) et `task publish:rsync` (serveur) restent disponibles.

## Publication automatique

À chaque push sur `main` du dépôt de **données**, GitHub reconstruit le site et le PDF et les publie sur la branche `gh-pages` d'un dépôt **public** (GitHub Pages). Trois dépôts, par exemple :

| Dépôt | Visibilité | Contenu |
|---|---|---|
| `puppetmaster/topos` | privé | le code (ce dépôt) |
| `puppetmaster/topos-beaunois` | privé | les données (`topo.yaml`, `sites/`…) ; **le workflow y est installé** |
| `puppetmaster/topos-pncc` | public | seulement le site généré, branche `gh-pages` (son historique, commits signés `topo <topo@users.noreply.github.com>`) |

Le modèle est [`docs/ci/publication.yml`](docs/ci/publication.yml). Il : extrait les données puis le code (référence configurable, `main` par défaut) ; installe Go (version de `go.mod`) et **Typst 0.15.1** depuis la release officielle (version et somme SHA-256 dans [`scripts/typst-release.env`](scripts/typst-release.env), vérifiée avant extraction ; les polices sont embarquées, rien d'autre à installer) ; met en cache les images redimensionnées (`TOPO_CACHE_DIR`, clé sur le hash des images) ; lance `topo check` puis `topo build -site-pdf` ; publie par [`scripts/publish-pages.sh`](scripts/publish-pages.sh), **le même script que `task publish:pages`** (identité neutre, `.nojekyll`, historique conservé et `CNAME` repris du dépôt, refus des fichiers cachés et des fichiers de plus de 100 Mo, URL et jeton jamais affichés). Les actions sont épinglées par SHA de commit, les permissions du `GITHUB_TOKEN` sont en lecture seule, un seul déploiement à la fois (un nouveau push annule le précédent), délai maximal 45 min.

### Choix du jeton

| | Fine-grained PAT (recommandé) | Deux clés de déploiement SSH |
|---|---|---|
| Secrets à créer | 1 (`TOPO_PUBLISH_TOKEN`) | 2 clés privées (et 2 clés publiques à déclarer) |
| Portée | limité aux deux dépôts choisis | une clé par dépôt |
| Lecture seule sur `topos` | **non** : les droits d'un PAT valent pour tous ses dépôts (lecture **et écriture** de `Contents` sur `topos` et `topos-pncc`) | oui (clé de déploiement sans écriture sur `topos`) |
| Expiration | oui (≤ 1 an : à renouveler) | aucune |
| Mise en œuvre | immédiate (`token:` de `actions/checkout`, en-tête HTTP) | `ssh-agent`, `known_hosts`, adaptation du workflow et du script |

Recommandation : le **PAT**, plus simple et sûr tant qu'il est limité à ces deux dépôts et expire (le dépôt de données reste privé, seul son administrateur lit le secret). Les clés de déploiement ne se justifient que si vous voulez imposer la lecture seule sur le code. Ne créez jamais de jeton « classic » (accès à tous vos dépôts).

### Pas à pas

1. **Créer le jeton** : GitHub, Settings, Developer settings, Personal access tokens, *Fine-grained tokens*, *Generate new token*. Nom `topo-publication` ; *Expiration* 1 an (notez la date) ; *Resource owner* `puppetmaster` ; *Repository access* : *Only select repositories* puis `topos` et `topos-pncc` (pas les données). *Permissions* > *Repository permissions* : **Contents : Read and write** (Metadata : Read-only s'ajoute seul), rien d'autre. *Generate token* et copier la valeur (elle ne se réaffiche pas).
2. **Ajouter le secret** dans le dépôt de données : `puppetmaster/topos-beaunois`, Settings, Secrets and variables, Actions, *New repository secret*, nom `TOPO_PUBLISH_TOKEN`, valeur = le jeton. (Ou : `gh secret set TOPO_PUBLISH_TOKEN --repo puppetmaster/topos-beaunois` et coller le jeton à l'invite.)
3. **Copier le workflow** dans le dépôt de données, puis le pousser sur `main` :
   ```sh
   mkdir -p ../topos-beaunois/.github/workflows
   cp docs/ci/publication.yml ../topos-beaunois/.github/workflows/publication.yml
   cd ../topos-beaunois && git add .github && git commit -m "Publication automatique" && git push
   ```
   Si les dépôts ont d'autres noms, adaptez `TOPOS_REPO`, `PAGES_REPO` et `PAGES_BRANCH` en tête du fichier. Ce push déclenche déjà une première publication.
4. **Activer GitHub Pages** (une fois) sur `topos-pncc` : Settings, Pages, *Source* : *Deploy from a branch*, branche `gh-pages`, dossier `/ (root)`. (Si la branche n'existe pas encore, lancez d'abord le workflow.)
5. **Premier lancement manuel** (ou à tout moment) : dépôt de données, onglet *Actions*, workflow *publication*, *Run workflow* (champ `topos_ref` : branche, tag ou commit du code à utiliser ; `main` par défaut). En ligne de commande : `gh workflow run publication.yml --repo puppetmaster/topos-beaunois -f topos_ref=main`.
6. **Vérifier** : l'exécution est verte ; `topos-pncc` montre un seul commit sur `gh-pages`, signé `topo` (aucune adresse personnelle) ; le site est en ligne sur `https://puppetmaster.github.io/topos-pncc/` (compter une à deux minutes de déploiement Pages ; vider le cache du navigateur) ; le bouton « Télécharger le PDF » de l'accueil fonctionne.

**Quand le code change.** Le workflow ne se relance pas tout seul quand `topos` évolue : lancez-le à la main (étape 5), ou, en option, déclenchez-le depuis le code par `repository_dispatch` (type `topos-updated`, charge `{"ref":"main"}`) avec un jeton autorisé à écrire sur le dépôt de données (`gh api repos/puppetmaster/topos-beaunois/dispatches -f event_type=topos-updated`). Ce déclencheur lit le workflow de la branche par défaut du dépôt de données.

**Renouveler le jeton** avant son expiration : régénérer (même nom, mêmes droits) et remplacer le secret (étape 2). Le jeton ne sert qu'à deux étapes (extraction du code, publication) et n'est jamais affiché ; en cas de fuite, le révoquer dans GitHub.

### Limites de GitHub Pages

- Un fichier de plus de **50 Mo** déclenche un avertissement de GitHub, au-delà de **100 Mo** le push est refusé : `publish-pages.sh` signale le premier et refuse le second (un PDF trop lourd : réduire la taille des photos ou la qualité des images du topo).
- Un site publié ne doit pas dépasser **1 Go** (limite recommandée) ; 100 Go de bande passante par mois, 10 déploiements par heure.
- Le dépôt de publication est public : tout ce qui est sur `gh-pages` l'est, y compris le PDF.

### Si la publication échoue

Ouvrir l'exécution dans l'onglet *Actions* du dépôt de données et repérer l'étape en rouge :
- *Vérifier la présence du secret* ou *Extraire le code* (« repository not found », 403/404) : secret absent, jeton expiré ou sans accès à `topos` (étape 1 : dépôts et *Contents : Read and write*).
- *Installer Typst* : somme incorrecte ou réseau ; la version attendue est celle de `scripts/typst-release.env`.
- *Vérifier les données* : `topo check` signale l'erreur (même message qu'en local : `topo check <données>`).
- *Générer le site et le PDF* : lancer le même `topo build <données> -site-pdf` en local.
- *Publier* : « refusé » (403, protection de branche : `gh-pages` ne doit pas être protégée contre le push forcé), fichier trop gros (voir les limites), jeton sans écriture sur `topos-pncc`.
- Rien de neuf en ligne alors que l'exécution est verte : l'onglet *Actions* de `topos-pncc` montre le déploiement Pages ; attendre, puis vider le cache du navigateur.
Une exécution annulée (« Canceled ») est normale : un push plus récent l'a remplacée. Relancer avec *Re-run all jobs* ne coûte rien (publication idempotente).

La validité du modèle se vérifie avec `task ci:publication:check` (actionlint épinglé, actions épinglées par SHA, version de Typst, permissions, secrets hors des scripts).

## Thèmes

`theme: ./mon-theme` : tout fichier absent est repris du thème embarqué (`themes/default`).

**Styles du PDF.** Trois styles sont embarqués, à choisir dans l'onglet « Apparence » de l'éditeur (carte « Style du PDF »)
ou par `theme: <nom>` dans `topo.yaml` :

| Style | Nom | Allure |
|---|---|---|
| Classique | `default` | titres manuscrits, couleurs vives, photos aux coins arrondis (par défaut) |
| Sobre | `sobre` | une seule police, gris foncé au lieu des couleurs, coins carrés ; pensé pour l'impression |
| Compact | `compact` | textes et marges resserrés, titres en bandeau : plus de voies par page |

Un style n'est qu'un `theme.yaml` posé sur le thème par défaut. Un thème local part d'un style par la clé `base`
(c'est ce qu'écrit l'éditeur) et peut tout surcharger par-dessus :
```yaml
base: compact        # style de départ (default si absent)
pdf:
  scale: 0.9         # échelle des textes et des espacements (0,8 à 1,25)
  margin: 10         # marges, en mm (6 à 25)
  corners: 0         # rayon des coins des photos, en mm (0 à 8)
  illustration_corners: 3   # rayon des coins des illustrations, en mm (0, le défaut : carrés ; 8 au plus), PDF et site
  titles: band       # rule (filets) | plain (texte seul) | band (bandeau de la couleur d'accent)
  footer: number     # pages (« 6 / 37 ») | number (« 6 ») | none
```
Le format du papier et l'orientation restent des réglages du topo (`pdf: {paper, orientation}` dans `topo.yaml`,
page Topo de l'éditeur) : un topo de poche combine par exemple le style Compact et le format A5.
Le thème par défaut garantit un contraste d'au moins 4,5:1 entre chaque bande de cotation et son texte (texte noir sur les bandes 3 et 7 ;
le blanc y donnait 1,6:1 et 2,9:1) : un test le vérifie.

Fichiers surchargeables (à la main, ou onglet « Apparence » de `topo serve` pour `theme.yaml`) : `theme.yaml` (couleurs par bande, polices, taille du texte `text`, allure du PDF `pdf`, style de départ `base`), `typst/topo.typ` (PDF),
`web/*.html.tmpl`, `web/assets/style.css`, `web/assets/topo.js`, `fonts/*`.
Une police ajoutée dans `fonts/` (`.ttf` ou `.otf`) est utilisable par `fonts.title` / `fonts.body` : le PDF lit tout le dossier
(Typst) et le site en reçoit une déclaration `@font-face` dans `assets/theme.css` (le fichier est publié tel quel ; les polices du
thème embarqué, elles, sont publiées en WOFF2 sous-ensemble latin : `tools/fonts/subset.sh`).
Le plus simple : copier `themes/default` et ne garder que ce que l'on modifie.

## Sécurité

Modèle : outil mono-utilisateur local ; les topos et thèmes reçus (git, zip) ne sont pas de confiance.

- **Un thème est du code** (gabarits HTML, JS, Typst) : n'utilisez que des thèmes de source sûre. Un thème situé hors du dossier du topo est refusé, sauf avec `--allow-external-theme` (`build` et `serve`). Les liens symboliques sortants d'un thème sont refusés et seules les extensions css, js, woff2, woff, ttf, otf, svg, png, jpg, jpeg, webp, ico sont publiées dans `assets/` (plus les licences des polices : `web/assets/fonts/OFL*.txt` et `LICENSE*.txt`).
- Les chemins du topo (`intro`, `cover`, `panorama`, `sectors:`, photos, références, illustrations) doivent rester dans son dossier (dans une bibliothèque : ceux d'un site dans le dossier de ce site, ceux d'un topo dans celui du topo) ; les identifiants de photo suivent `^[a-z0-9][a-z0-9_-]{0,63}$`. Sinon `topo check` / `build` / `serve` s'arrêtent avec un message.
- Aucune écriture ne suit un lien symbolique ; `build/` (ou `-o`) en lien symbolique est refusé. Images limitées à 80 Mpx, 20 000 px par côté et 512 Mo de mémoire décodée (un PNG 16 bits compte 8 octets par pixel : à enregistrer en 8 bits).
- `topo build -o <dossier>` ne supprime que ce que topo a créé : `<dossier>/site` et `<dossier>/pdf` sont recréés à chaque génération et sont marqués par un fichier voisin `<dossier>/.site.topo-output` (resp. `.pdf.topo-output`), jamais à l'intérieur : le site publié n'a aucun fichier caché ; s'ils existent, ne sont pas vides et n'ont pas ce marqueur, la génération est refusée (choisissez un dossier neuf). Le dossier par défaut `<topo>/build` est géré par topo.
- Noms de fichiers : les noms réservés de Windows (`CON`, `NUL`, `COM1`…, avec ou sans extension) et les noms se terminant par un point ou une espace sont refusés dans les chemins du topo, sur toutes les plateformes.
- Liens Markdown : sur le site, les liens relatifs, les ancres (`#id`) et les adresses `http`, `https`, `mailto` sont conservés ; tout autre schéma (`javascript:`, `data:`, `file:`…) et les liens `//hôte` sont remplacés par leur texte. Dans le PDF, seuls les liens absolus `http`, `https`, `mailto` sont actifs (un lien relatif n'a pas de cible sur papier : il reste du texte).
- **Éditeur en loopback** : sur `127.0.0.1` le jeton n'est volontairement **pas** exigé (l'adresse `http://localhost:8080` saisie à la main, un favori ou un script doivent continuer à marcher) ; protégés par `Host`, `Origin` et le port distinct de l'aperçu, mais **tout utilisateur de la même machine** peut joindre l'éditeur et écrire dans vos topos. Sur une machine partagée, n'utilisez pas `topo serve` tel quel (conteneur, VM, ou tunnel SSH vers une machine à vous). `--addr 0.0.0.0` (ou toute adresse non-loopback) ne convient qu'à un **réseau de confiance** ou derrière un **tunnel SSH** (`ssh -L 8080:127.0.0.1:8080 hôte`) : le jeton protège l'accès mais le trafic est en clair HTTP.
- **Application de bureau** : l'éditeur écoute sur `127.0.0.1` (port libre) et **exige toujours le jeton**, connu de la seule fenêtre : les autres programmes et utilisateurs de la machine ne peuvent pas écrire par lui. Les liens « nouvel onglet » passent par `POST /api/desktop/open` (mêmes contrôles que les écritures ; `http` et `https` seulement) et s'ouvrent dans le navigateur du système ; une adresse de l'éditeur ou de l'aperçu y reçoit le jeton.
- `topo serve` écoute sur `127.0.0.1` par défaut. Avec `--addr` non-loopback, un **jeton d'accès** aléatoire est généré et affiché dans l'URL de démarrage (`?token=…`, mis en cookie à la première visite) ; l'en-tête `Host` doit correspondre (`--allow-host` pour d'autres noms) ; le cookie (`topo_token_<port>`, HttpOnly, SameSite=Strict) est propre à chaque port. Les écritures exigent une `Origin` identique à celle de l'éditeur, et les pages web (autre port, donc autre origine, en lecture seule) n'exposent pas l'API.
- **PDF complet à la demande** (`POST /api/pdf`, entrée « PDF complet » du menu Aperçu ; sans `--pdf`) : construit le PDF de ce topo avec le moteur de `--pdf` (une construction à la fois par topo, les demandes simultanées l'attendent), puis le PDF est servi en lecture seule sur le port des pages web. Mêmes contrôles que les écritures ; un PDF devenu obsolète (fichiers modifiés depuis) est reconstruit, jamais servi comme à jour ; erreurs typst sans chemin absolu. L'« Aperçu PDF » d'un topo ne montre que les premières pages.
- **Aperçu PDF** (`POST /api/preview`, `GET /api/preview/<id>/p-N.png`) : mêmes contrôles que les écritures (`Host`, jeton, `Origin`, `application/json`) ; brouillon limité à 2 Mio, au plus 40 demandes par 10 s, un seul rendu à la fois ; aucune écriture dans le topo (le brouillon est calculé et chargé en mémoire) ; les images vont dans un dossier par requête du cache du serveur (4 conservés, tous supprimés à l'arrêt), lues par `os.Root` avec un nom contrôlé par expression régulière.
- Typst est lancé avec un délai maximal (5 min, `--typst-timeout` ou `TOPO_TYPST_TIMEOUT`) et sans dossier de paquets ; il n'a pas d'option hors ligne, le réseau lui est coupé par un proxy factice.
- Le site généré porte une CSP (`script-src 'self'`, `worker-src 'self'`, `manifest-src 'self'`) : aucun script en ligne ni ressource externe ; les cartes et itinéraires sont de simples liens de navigation.

## Développement

Pour contribuer (prérequis, conventions, tests, PR, versions) : [CONTRIBUTING.md](CONTRIBUTING.md) ; structure du
code : [docs/architecture.md](docs/architecture.md).

Les tâches courantes passent par [Task](https://taskfile.dev) (`task` pour la liste complète) :

| Tâche | Rôle |
|---|---|
| `task dev` | format, vet, tests, build — boucle rapide |
| `task ci` | toutes les vérifications + génération de l'exemple |
| `task build` / `task install` | binaire dans `bin/` / dans `$GOBIN` |
| `task topo:serve [TOPO=…]` | éditeur + aperçu (défaut : `examples/demo`) ; un topo autonome |
| `task topo:check` / `topo:build` / `topo:pdf` / `topo:site` | vérification, génération ; `TOPO` peut être une bibliothèque (tous ses topos) ou `<biblio>/topos/x` ; `OUT` vide = `<topo>/build` |
| `task topo:sector NAME=… [SITE=…]` | nouveau secteur (`SITE` pour une bibliothèque ou plusieurs sites) |
| `task publish:pages PAGES_REMOTE=origin` | publie le site du topo sur la branche `gh-pages` ; `PAGES_REMOTE` (nom d'un remote du dépôt du projet, jamais celui du topo) est obligatoire, l'URL (sans identifiants) est affichée avant confirmation |
| `task publish:rsync DEST=user@hote:/chemin` | publie le site sur un serveur (refuse `/`, les dossiers système et personnels, `.` et `..`) |
| `task release VERSION=v0.1.0` | tag, binaires multi-plateformes, release GitHub |
| `task docker:build` | images `topo:dev` et `topo-host:dev` (`Dockerfile`, Typst inclus) |
| `task host:dev` / `task docker:dev` | service hébergé de développement, hors conteneur / tout en conteneurs (voir CONTRIBUTING.md) |

Cache d'images : les redimensionnements sont mis en cache hors du dossier de sortie, dans le dossier de cache de
l'utilisateur (`~/.cache/topo/img` sous Linux), partagé entre `build` et `serve` : un `-o` neuf ou un `rm -rf build` ne
repart donc pas de zéro. `TOPO_CACHE_DIR=/chemin` choisit un autre dossier. Les images sont calculées en parallèle
(jusqu'à 8 tâches, mémoire bornée). La mémoire suit celle de la machine : le budget des redimensionnements est le
quart de la mémoire disponible (entre 128 Mo et 1,25 Go), pour que le système ne tue ni `topo` ni le navigateur sur un
téléphone (Termux), et elle est rendue au système dès que les calculs sont finis ; l'éditeur n'affiche jamais une photo
en pleine résolution (réductions `?w=` du cache, montées au zoom) ; pour forcer : `TOPO_IMG_WORKERS=n` (tâches parallèles), `TOPO_IMG_BUDGET_MB=n` (budget en Mo). Purge automatique, au plus une fois par jour : variantes inutilisées depuis 60 jours,
puis les plus anciennes au-delà de 4 Gio ; supprimer le dossier à la main est toujours sans danger.

**Publier le site seul dans un dépôt public séparé.** `task publish:pages` ne pousse que le contenu de `build/site` (plus un `.nojekyll`) : il remplace celui de la branche `PAGES_BRANCH` (défaut `gh-pages`, jamais `main`/`master`) du remote `PAGES_REMOTE` du dépôt du projet, en ajoutant un commit à son historique — le `CNAME` déjà sur la branche est conservé. Pour ne rien exposer des sources (YAML, photos d'origine, `.corbeille/`, `.bak`), ajoutez le dépôt public vide comme remote : `git remote add site git@github.com:moi/mon-topo-site.git`, puis `task publish:pages TOPO=mon-topo PAGES_REMOTE=site`, et activez GitHub Pages sur la branche `gh-pages`. Le commit est signé d'une identité neutre (`topo <topo@users.noreply.github.com>`), jamais de votre `user.name`/`user.email` ; pour une autre : `PAGES_AUTHOR_NAME=… PAGES_AUTHOR_EMAIL=… task publish:pages …`. Avec `PAGES_PDF=1`, le PDF est joint au site publié (`topo build -site-pdf` : `<topo>.pdf` à la racine, bouton « Télécharger le PDF » avec sa taille sur l'accueil, jamais préchargé hors ligne).

**`.gitignore` d'un topo.** `topo init` / `new-topo` n'en créent pas. Si vous versionnez un topo (ou une bibliothèque), ajoutez-en un contenant au moins :
```
build/
.corbeille/
*.bak
```
(`.corbeille/` : sites, topos et secteurs mis à la corbeille depuis l'éditeur ; `*.bak` : état d'avant la première modification de la session.)

Migration des anciens topos Typst/Inkscape (« shiroa ») : scripts Python dans [`tools/shiroa/`](tools/shiroa/README.md) (photo propre, tracés vectoriels et voies du CSV vers un secteur YAML).

## Images Docker

Chaque version publie deux images multi-architectures (linux/amd64, linux/arm64) sur ghcr.io, avec Typst inclus :

- `ghcr.io/puppetmaster/topo` : `topo` seul, pour construire ou éditer un topo monté sur `/topo` ;
- `ghcr.io/puppetmaster/topo-host` : le service hébergé (voir [docs/hebergement.md](docs/hebergement.md) et
  [deploy/production/](deploy/production/README.md)).

```bash
docker run --rm -v "$PWD/mon-topo:/topo" ghcr.io/puppetmaster/topo build /topo
docker run --rm -p 8080:8080 -v "$PWD/mon-topo:/topo" ghcr.io/puppetmaster/topo   # éditeur ; jeton affiché au démarrage
```

## Licence

Copyright © 2026 Philippe Caseiro et les contributeurs de topo.

- **Code** (Go, éditeur, outils) : [GNU AGPL v3 ou ultérieure](LICENSE) (`AGPL-3.0-or-later`). Vous pouvez utiliser,
  modifier et redistribuer topo ; toute version modifiée distribuée **ou mise à disposition par le réseau** (éditeur
  hébergé pour d'autres) doit l'être sous la même licence, avec son code source.
- **Thème par défaut** (`themes/default` : gabarits, CSS, JavaScript du site, gabarit Typst) : [MIT](themes/default/LICENSE).
  Ces fichiers sont recopiés dans chaque site et chaque PDF produits : la licence MIT laisse les auteurs de topos
  publier leurs topos comme ils l'entendent, sans obligation liée à l'AGPL.
- **Polices** : Kalam sous [SIL OFL 1.1](themes/default/fonts/OFL-Kalam.txt), Open Sans sous
  [Apache 2.0](themes/default/fonts/LICENSE-OpenSans.txt) ; leurs licences sont publiées avec le site.
- **Vos topos** (textes, photos, tracés) restent les vôtres : leur licence se choisit dans `topo.yaml` (`license:`).
