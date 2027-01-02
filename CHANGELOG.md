# Journal des modifications

Toutes les évolutions notables de topo. Format inspiré de [Keep a Changelog](https://keepachangelog.com/fr/1.1.0/),
versions selon le [versionnage sémantique](https://semver.org/lang/fr/) : tant que la version est en 0.x, le format des
fichiers YAML peut encore évoluer d'une version mineure à l'autre (`topo migrate` convertit alors les topos existants).

Chaque PR qui change le comportement visible (format, PDF, site, éditeur, commandes) ajoute une ligne sous
« Non publié » ; à la publication d'une version, ces lignes passent sous son numéro.

## [Non publié]

### Modifié
- Mises à jour techniques : bibliothèques Go, habillage des images du PDF (meander 0.4.6), construction de l'application Android
  (Gradle 9.9.4, greffon Android 9.5.3), images Docker sur Alpine 3.25, SeaweedFS 4.60, outils de développement. Rien ne change à
  l'usage.

## [0.41.1] - 2027-01-02

### Modifié
- Éditeur : quand la mise à jour du topo est coupée ou refusée, croquis réessaie tout seul (au bout de 5, 15 puis 45 secondes, et
  dès que le réseau revient). Il ne demande de se reconnecter que si l'hébergeur ne reconnaît vraiment plus le compte ; un refus
  qui dure avec un compte valable est dit comme un problème de droits sur le dépôt.

### Corrigé
- Éditeur : le mot « null » ne s'affiche plus dans les réglages d'un sentier.
- Style 1955 : les messages disent où dessiner la falaise (« + Ajouter › Dessin de la falaise »), au lieu d'un outil « Schéma »
  qui ne porte plus ce nom.

## [0.41.0] - 2027-01-02

### Modifié
- Page web, photos d'un secteur : les numéros des voies sont en une rangée sous la falaise, reliés au pied de leur voie, au lieu
  des pastilles empilées ; ceux des voies qui partent ensemble sont sur leur propre branche. Sous une vue d'ensemble, le nom des
  sous-secteurs ; trop serrés, les numéros leur laissent la place. Toucher un numéro ouvre la voie, comme avant. La vue agrandie et
  l'impression gardent les pastilles et la forme choisie dans l'apparence.
- Fichiers pour l'imprimerie : l'éditeur et `croquis build --print` signalent les photos trop petites pour le papier (moins de
  150 points par pouce à leur taille imprimée), avec la largeur qu'il faudrait.
- PDF, vue d'ensemble d'un secteur : trop serrés, les numéros ne sont plus écrits les uns sur les autres ; restent le nom des
  sous-secteurs et leurs premier et dernier numéros.
- Page web, carnet : un crayon, au lieu de trois points, ouvre la date et la note d'une voie.
- Éditeur, vue générale d'un secteur à zones : une seule rangée de numéros, ou les zones seules.

### Corrigé
- Page web, fiche ouverte en touchant une voie : le numéro ou la cotation ne cache plus le nom (dispositions « sentier »,
  « légende » et « affiche » de la liste).
- Image à partager : elle indique la zone de la voie ; les longs numéros (« 32bis ») sont lisibles.
- Image à partager : les numéros sont au milieu de leur vignette, et les cases de cotation d'une liste ont toutes la même
  largeur. Les noms de voies sont toujours entiers, d'une même taille, une ligne par voie.
- Image à partager : les numéros des voies qui partent ensemble sont écrits à la même hauteur ; d'une hauteur à l'autre, deux
  voies de même couleur qui se croisent se confondaient.

## [0.40.3] - 2027-01-01

### Modifié
- Page web, image à partager : le bouton prend l'icône de partage d'Android (trois points reliés), plus connue que la flèche
  sortant d'une boîte.

## [0.40.2] - 2027-01-01

### Corrigé
- Éditeur, image à partager : la fenêtre garde le thème de l'interface (clair, sombre ou Topo 1955) au lieu de laisser voir la
  page web du topo derrière l'image.

## [0.40.1] - 2027-01-01

### Sécurité
- Version hébergée : pgx, qui parle à la base de données, passe à la 5.14.1 et corrige quatre failles de sécurité.
  L'éditeur, les applications et les sites publiés ne s'en servent pas.

### Modifié
- Application de bureau : Wails 3.2.0, qui affiche la fenêtre.

## [0.40.0] - 2027-01-01

### Ajouté
- **Affiche d'un site** : une page A3 à imprimer pour le parking, le gîte ou le club, avec la falaise et ses secteurs
  numérotés, leurs voies et cotations, les interdictions, l'accès et le code QR du topo. Informations du site, carte
  « Affiche » : on choisit l'image, puis on pose chaque numéro en touchant la falaise. Deux styles, la photo aux couleurs du
  topo ou 1955 pour un dessin à l'encre. Publiée avec les PDF, sur la page du site (`poster:`, format 14 : un topo qui a une
  affiche ne s'ouvre plus avec les versions précédentes de croquis, à mettre à jour sur tous vos appareils).
- Page web : **image à partager**. Sur la page d'un secteur, un bouton sur chaque voie et un autre sous chaque photo font une
  image prête à envoyer : la photo avec le tracé et, dessous, la fiche de la voie comme dans la liste du topo (numéro, nom,
  cotation, description, ouvreur), reliée au pied de la voie par un pointillé ; ou tous les tracés, leurs numéros
  en rangée sous la falaise et la liste des voies. Sur une vue d'ensemble, le nom de chaque sous-secteur vient sous ses
  numéros et la liste suit les sous-secteurs. Elle porte l'adresse du topo, le crédit de la photo, et l'interdiction en
  cours s'il y en a une. Elle est dessinée sur l'appareil, rien n'est envoyé.
- Éditeur et applications : **Image à partager** aussi, sans publier le site, dans le menu ⋯ du secteur (la photo affichée)
  et dans celui d'une voie. Sur Android, elle part vers l'application choisie et reste dans la galerie.

### Modifié
- Éditeur de secteur, vue générale d'un secteur à zones : les numéros des voies sont en rangée sous la falaise, reliés au pied
  de leur voie, avec le nom des zones dessous ; trop serrés, ils laissent la place aux zones seules et reviennent en zoomant. Toucher un numéro ouvre la voie, toucher un nom ouvre la zone.
- Éditeur de secteur, simplifié : deux boutons au-dessus de la photo, **Nouvelle voie** et **+ Ajouter** (sentier, flèche,
  texte, zone interdite, symboles, photo, voie sans tracé, voie voisine), au lieu des cinq outils. Les réglages d'une voie ou
  d'un point n'apparaissent que lorsqu'ils sont choisis ; Aimant, Simplifier et les départs sont dans le menu ⋯ de la voie.
  Sur téléphone, ces boutons sont sous le pouce, en tête de la liste.
- Éditeur de secteur, téléphone : l'en-tête tient sur une ligne (retour aux secteurs, secteur affiché, annuler, ⋯) ; rétablir,
  aperçu et publier sont dans ⋯. Une voie se trace **d'un trait du doigt**, du pied au sommet, ou point par point ; un second
  trait la continue, deux doigts zooment. « Terminer » demande ensuite sa **cotation sur de grosses touches**, et son nom si
  on le connaît. Le bouton **Fiche** ouvre l'essentiel (nom, cotation, longueur, description) ; le reste est replié dessous.
- Éditeur de secteur : plus d'onglets à droite, la liste des voies seule. Infos, photos, mise en page du PDF, saisie rapide,
  renumérotation et zones sont dans le menu ⋯ de l'en-tête. Le champ de recherche n'apparaît qu'à partir de neuf voies.
- Éditeur de secteur : une annotation ajoutée, on revient aux voies ; la toucher n'ouvre que son réglage principal et
  « Supprimer », le reste à la demande. Les raccourcis clavier ne changent pas.

### Corrigé
- Éditeur, dessin de la falaise au doigt : la fenêtre « Écrire un mot » pouvait perdre le curseur ou se refermer aussitôt.
- Éditeur de secteur : prolonger une voie au-delà de son arrivée commune ramenait son tracé en arrière, sur ce point.

## [0.34.4] - 2026-12-31

### Corrigé
- Éditeur, téléphone et tablette : dans un secteur, les boutons de la barre du haut occupent toute la largeur au lieu de
  laisser un vide à droite ; le menu « ⋯ » reste sur la même ligne à partir de 360 points de large, et la pastille du bouton
  Publier n'est plus coupée par le haut de l'écran.
- Imprimerie, PDF/X-4 : les pages intérieures étaient annoncées PDF/X-4 sans l'être, à cause de leurs liens cliquables. Les
  liens sont retirés à l'impression, et une conversion non conforme est maintenant signalée.
- Imprimerie : une page blanche en trop donnait un nombre impair de pages (et un dos faux) quand le topo en avait un nombre pair.
- Imprimerie : textes noirs et gris à la seule encre noire en CMJN, au lieu d'un mélange de quatre encres.

## [0.34.3] - 2026-12-30

### Modifié
- Éditeur, thème Topo 1955 : la falaise dessinée monte derrière les boutons de l'en-tête au lieu d'occuper le haut de la page,
  et « + Secteur » ou « + Site » se place tout à droite.
- Éditeur, thème Topo 1955 : filets fins à la place des cadres épais, comme dans un imprimé des années 1950. Les photos
  deviennent des planches légendées, les champs une ligne pointillée à remplir.

### Corrigé
- Éditeur : « Mise à jour impossible : reconnectez votre compte » restait affiché après la reconnexion, quand une vérification
  partie avant elle n'était pas finie. La mise à jour attend maintenant son tour et repart avec le nouveau compte.
- Éditeur, voie choisie : « Régler sur la photo » ne déborde plus de son bouton.

## [0.34.2] - 2026-12-30

### Ajouté
- Éditeur : **thème de l'interface** au choix, Système, Clair, Sombre ou **Topo 1955** (papier jauni, encre noire et rouge,
  falaise à la plume, comme dans DryBeta). Menu ⋯, aide ou bas de l'accueil ; gardé pour l'appareil. Le PDF et le site du
  topo ne changent pas.

## [0.34.1] - 2026-12-30

### Ajouté
- Apparence : case **« Proposer aussi la version 1955 »**. Le topo garde son style et propose en plus la falaise dessinée :
  un second PDF à télécharger et, sur le site, un bouton « Photo / Dessin 1955 » au-dessus de chaque photo dessinée. Une
  falaise pas encore dessinée garde sa photo. Clé `version_1955:` de `topo.yaml`, format 13 : un topo qui l'active ne
  s'ouvre plus avec une version plus ancienne de croquis.

## [0.34.0] - 2026-12-30

### Ajouté
- Style **1955** (Apparence), en plus des autres : la falaise dessinée au trait, comme dans les vieux topos, dans le PDF et
  sur le site. Voies en tirets, relais R1, R2…, numéros à la lisière des arbres, titres dans un cadre noir, liste des voies
  tapée à la machine. Une photo pas encore dessinée se montre telle quelle. Les autres styles ne changent pas et ne montrent
  que les photos.
- Éditeur : outil **Schéma** (`K`) pour dessiner la falaise sur la photo, au doigt, au stylet ou à la souris : crête, forêt,
  clairière, trait, vire, dièdre, surplomb, grotte, fissure, bloc et mots. « Proposer la forêt et la crête » pose une ébauche
  d'après la photo ; repasser sur un trait le corrige. Deux secteurs qui montrent la même photo partagent son dessin. Clé
  `schema:` d'une photo, format 12 : un topo dessiné ne s'ouvre plus avec une version plus ancienne de croquis, à mettre à
  jour sur tous vos appareils avant de dessiner.
- Liste des voies « Machine à écrire » et titres en « Cadre noir et son ombre », au choix dans Apparence avec tous les styles.

## [0.33.1] - 2026-12-30

### Modifié
- PDF : sur une page de photo seule, le nom du secteur est au-dessus de la photo. Il était écrit dessus et y couvrait des
  relais. La photo est un peu réduite quand elle remplissait la page.
- PDF : une interdiction tient sur une ligne rouge sous la photo, avec le sens interdit, au lieu d'un grand bandeau en haut
  de page. La page de la liste ne garde qu'un petit sens interdit à côté du nom du secteur.
- PDF : les titres du thème par défaut perdent leurs traits. Ils se remettent dans Apparence (titres « Filets »).
- PDF : chaque ouvreur a sa petite fiche sur la page de présentation, avec son nombre de voies et de secteurs, ses cotations
  extrêmes et la répartition par niveau. Les projets ne comptent pas.

### Corrigé
- Éditeur, grande voie : la cotation de chaque longueur se lit de nouveau en entier sur tablette et petit écran (la case
  était écrasée). Une voie sans cotation à elle montre en gris celle de sa longueur la plus dure.
- PDF : un topo nommé « Les topos de… » ne s'intitule plus « Topo de Les topos de… ».

## [0.33.0] - 2026-12-29

### Ajouté
- Éditeur : le sentier d'approche se trace sur la carte (informations du site, « Tracer sur la carte… »), d'un trait au
  doigt, au stylet ou à la souris, ou point par point, puis se corrige. Comme un sentier importé, il est dans le fichier
  GPX proposé sur la page de la falaise.

### Modifié
- Site : sur tablette en paysage et sur ordinateur, la répartition des cotations d'une falaise passe dans l'en-tête, à
  droite ; l'orientation des secteurs l'y rejoint quand l'écran est assez large. Rien ne change sur téléphone.
- Éditeur : la carte qui sert à choisir un point GPS est refaite pour le doigt et le stylet. Elle prend tout l'écran sur
  téléphone et tablette, le repère reste au centre et la carte glisse dessous, deux doigts zooment.

### Corrigé
- Éditeur : prolonger un tracé par le pied ne fait plus glisser le nom écrit le long de la voie, ni ses étiquettes de
  rappel. La position du nom est aussi enregistrée plus finement (`name_at` à 4 décimales au lieu de 2).

## [0.32.0] - 2026-12-29

### Ajouté
- Site : météo du jour et conditions de grimpe, sur la page de chaque falaise et de chaque secteur. Une note sur 10 d'après
  le séchage du rocher, l'adhérence, le confort et le temps, le meilleur moment de la journée, les jours suivants, et les
  heures de soleil sur la paroi d'un secteur orienté. À activer dans les informations du topo (« Météo ») ; le navigateur du
  visiteur interroge alors Open-Meteo. Format 11 : un topo où la météo est activée ne s'ouvre plus avec une version plus
  ancienne de croquis.

## [0.31.1] - 2026-12-29

### Modifié
- Éditeur sur téléphone et tablette, plus fluide : déplacer un point du tracé et choisir une voie bloquent beaucoup moins la
  page. Une page déjà visitée ne revérifie plus chaque fichier de l'interface, et la police des cotations n'est téléchargée
  qu'une fois, dans la seule graisse utile.

### Corrigé
- Éditeur : un dépôt dont l'adresse contient « 403 » n'affiche plus « reconnectez votre compte » à la moindre panne
  de réseau ; de même, la publication d'un site n'annonce plus un accès refusé.
- PDF, listes de voies en style Balisage : la cotation d'une voie au nom long reste à droite, au bout de son pointillé, au lieu
  de passer seule à la ligne.

## [0.31.0] - 2026-12-28

### Ajouté
- Éditeur sur téléphone : la photo s'affiche en grand. À l'ouverture d'un secteur, la photo entière et la liste des voies
  dessous ; une voie choisie, la photo prend toute la hauteur, centrée sur elle, et une vignette montre où l'on est (la
  toucher déplace la vue). « Ajuster » montre toujours la photo entière.

### Modifié
- Éditeur sur téléphone : la barre d'outils d'une voie tient sur l'écran sans défiler (le reste est dans ⋯), les autres voies
  restent bien visibles, les messages s'affichent en haut de la photo et non plus sur les champs, et la fiche d'une voie
  n'écrit son nom et son numéro qu'une fois. L'onglet « Voies » ramène à la liste.
- Accueil d'un topo et page d'un site sur téléphone : une carte par ligne, photo à gauche, et des onglets sur une seule
  ligne. Un appui long sur une carte la déplace.
- Listes de voies, PDF et page web : la cotation et l'ouvreur se lisent mieux, dans tous les styles. L'ouvreur est en gras, à
  droite. Classique, Sobre et Compact : le trait de couleur souligne le titre de la voie et se fond dans l'étiquette de la
  cotation. Balisage : la cotation est dans une étiquette de couleur, reliée au nom par un pointillé. Relief : elle est dans un
  pavé de la couleur du niveau. Affiche : les disques laissent la place à une grande cotation en couleur, avec un filet entre
  les voies.
- PDF, table des sites et des secteurs : un tableau, une ligne par secteur et une colonne par niveau, avec le nombre de voies
  dans une case de la couleur du niveau. Un gros topo tient sur moins de pages, légende comprise. La page d'ouverture d'un site
  a le même tableau ; en A4 portrait, les noms des secteurs y étaient écrasés.

### Corrigé
- PDF, style Relief : dans le profil de la paroi, les barres de voies très proches ne se recouvrent plus.
- PDF, style Affiche : une liste calculée au plus juste laissait parfois sa dernière voie seule sur une page de plus.
- Éditeur : une fois le compte reconnecté, « Mise à jour impossible : reconnectez votre compte » s'en va aussitôt, la
  vérification repart. « Se reconnecter » ouvre directement la connexion, et un réseau coupé n'est plus pris pour un compte
  déconnecté.

## [0.30.1] - 2026-12-28

### Corrigé
- Éditeur, photo zoomée : le relais n'est un petit point que pendant le tracé ; la voie tracée, il reprend sa forme.
- Éditeur : quand le compte est déconnecté ou que sa connexion n'est plus valable, la mise à jour du topo le dit et propose
  de se reconnecter ; avant, elle échouait sans rien dire de clair.

## [0.30.0] - 2026-12-28

### Ajouté
- Voie à cheval sur deux niveaux (6c/7a, 8c+/9a) : son tracé passe en dégradé de la couleur du premier, au pied, à celle du
  second, au sommet, et le liseré de sa pastille aussi ; sur la photo, chaque moitié de la cotation est écrite dans sa
  couleur. Dans l'éditeur, sur le site et dans le PDF, pour les quatre systèmes de cotation et pour chaque longueur d'une
  grande voie. Une 6a/b garde une seule couleur.
- Dans les listes de voies aussi : étiquette de la cotation, pastilles de numéro, filets et profil de la paroi en dégradé, sur
  le site, dans le PDF et dans l'éditeur.

### Modifié
- Styles Balisage, Relief et Affiche : chaque niveau a la même couleur que dans les autres styles (5 vert, 6 bleu, 7 orange,
  8 bordeaux, 9 violet), dans des tons propres au style. Un topo qui a choisi ses couleurs les garde.

### Corrigé
- Éditeur, liste des voies : une grande voie affichait parfois la cotation d'une longueur plus facile, quand une autre voie
  du secteur avait la même cotation que sa longueur la plus dure.
- Site, style Affiche : le disque d'une grande voie porte la cotation de la voie, et ses longueurs montrent chacune la leur ;
  elles s'empilaient toutes dans le disque.

## [0.29.0] - 2026-12-28

### Ajouté
- Éditeur : à l'ouverture d'un topo relié à un dépôt, on voit sous l'en-tête la recherche d'une version plus récente, son
  téléchargement, puis la date de la version affichée. Un topo pas à jour garde un bandeau avec les deux dates et un bouton
  « Mettre à jour », qui n'envoie rien.

### Modifié
- Pavé de cotation : un vrai petit clavier, avec « / » pour les cotations doubles (6a/b, 6c/7a) et une touche pour effacer
  le dernier signe, dans les quatre systèmes de cotation.
- Éditeur sur téléphone : un seul bouton, le plein écran, sur la photo. Il ouvre le mode terrain ; « Tous les outils » passe
  à la barre complète sans quitter le plein écran, « Terrain » en revient, et le bouton rouvre celui qui a servi en dernier.

### Corrigé
- Éditeur en plein écran : l'icône de sortie, presque invisible, se voit.
- Éditeur : l'arrivée de modifications faites ailleurs s'affiche aussitôt, et non jusqu'à une minute plus tard.

## [0.28.1] - 2026-12-28

### Modifié
- Éditeur, photo zoomée : le trait d'une voie ne s'élargit plus au-delà de quelques pixels, pour laisser voir le rocher
  qu'on suit. La vue ajustée, le PDF et la page web ne changent pas.

## [0.28.0] - 2026-12-28

### Ajouté
- Annotations : sept formes de pointe pour les flèches (effilée, triangle, chevron, arrondie, harpon, incurvée, chevron
  avec un point de départ), au choix dans l'éditeur (rangée de boutons dessinés sous le style du chemin, aussi dans la
  barre de la boîte à outils et dans les styles enregistrés). Clé `head:` d'une annotation ; format 10 dès qu'une pointe
  autre que l'effilée est enregistrée.

### Modifié
- Éditeur, photo zoomée : un relais devient un petit point noir au lieu de son symbole agrandi, qui cachait le bout du
  tracé. Le symbole revient en dézoomant ; le PDF et la page web ne changent pas.
- Tronçon commun de deux voies de couleurs différentes (une voie qui en rejoint une autre, ou une variante qui part
  d'une voie) : il est maintenant dessiné en tirets alternés des deux couleurs, sur le site, dans le PDF et dans
  l'éditeur. On voit ainsi que la voie la plus dure continue jusqu'au relais, au lieu de disparaître sous l'autre.
  Rien ne change quand les deux voies ont la même couleur.
- Éditeur en plein écran, infos de la voie : la photo ne rétrécit plus. Infos montre une fiche courte (nom, cotation,
  longueur, statut) dans la barre du bas, à la place de Photos et du zoom ; Tout ouvre le panneau complet posé
  par-dessus la photo (flottant à droite sur grand écran, en volet sous la photo sur téléphone et tablette, réglable à
  la poignée). La photo garde sa taille et son zoom ; elle glisse seulement pour que la voie choisie reste découverte.

### Corrigé
- Éditeur, zoom sur téléphone ou gros secteur : pendant le geste, le tracé grossissait en se pixellisant et les poignées
  devenaient énormes. Il est maintenant redessiné en cours de route.
- Éditeur en plein écran sur téléphone : le panneau Infos s'ouvrait vide quand la feuille du mode normal était
  repliée.
- Éditeur en plein écran : la photo ne change plus de taille ni de cadrage quand on change d'outil, qu'on choisit une
  voie ou qu'un bouton apparaît (Multi, stylet, Terminer, Aimant…). Les barres du haut et du bas gardent leur hauteur :
  une ligne chacune (deux rangées fixes en bas sur téléphone), ce qui ne tient pas défile ; les outils restent en
  icônes.
- Éditeur en plein écran : les outils Simplifier et Départ commun ouvraient leur panneau dans le panneau latéral, masqué
  en plein écran, si bien qu'on ne pouvait ni régler ni appliquer. Le panneau flotte maintenant sur la photo, sans
  changer la mise en page ; il revient dans le panneau latéral quand on ouvre Infos ou qu'on quitte le plein écran.
- Flèches des annotations : la pointe ne grossit plus avec la photo (sa taille suit l'épaisseur du trait), le trait
  s'arrête sous elle au lieu de dépasser, et elle suit la vraie direction de la courbe. Site, PDF et éditeur.

## [0.27.3] - 2026-12-27

### Modifié
- Photos d'un secteur plus rapides à la première ouverture, surtout sur téléphone : dès qu'une photo est affichée, les
  autres photos du site sont réduites à la même taille en arrière-plan (sur ordinateur, ~0,2 s par photo gagnées ; un
  téléphone y gagne une à deux secondes par secteur ouvert pour la première fois). Pas en mode hébergé.

### Corrigé
- Publication sur GitHub d'un gros topo coupée en cours de construction (« The runner has received a shutdown signal »,
  code 143) : la mise en page du PDF essayait chaque largeur de colonne et chaque taille de texte en mesurant toutes les
  voies, et Typst gardait chaque mesure en mémoire. Elle s'arrête maintenant à la première voie qui déborde et écarte les
  essais perdus d'avance ; mise en page inchangée. Topo de 46 secteurs : 11 Go → 5,9 Go, construction 193 s → 85 s.

## [0.27.2] - 2026-12-27

### Modifié
- Ouverture d'un topo plus rapide, surtout sur téléphone : les secteurs se lisent en parallèle, et les nœuds et relais
  des tracés sans relecture du YAML (topo de 46 secteurs : 1,1 s → 0,12 s sur ordinateur). Les scripts de l'éditeur
  ne sont plus renvoyés en entier à chaque page (1,3 Mo → 70 Ko) : le navigateur garde aussi leur code compilé.

## [0.27.1] - 2026-12-27

### Sécurité
- Intégration continue : la clé de signature des versions Android publiées n'est plus déchiffrée pour une PR. Le code
  d'une PR (Gradle compris) ne peut plus l'emporter ni faire signer un APK non relu ; les essais de PR sont signés avec
  une clé de débogage.
- Intégration continue : les actions GitHub officielles sont épinglées par empreinte, comme les autres.
- Outils de développement (ESLint) : dépendances mises à jour (`cross-spawn`, `minimatch`).

### Modifié
- Styles fournis (Sobre, Compact, Balisage, Relief, Affiche) : sous licence MIT, comme le thème par défaut. Un topo qui les
  utilise se publie sous la licence de votre choix.

### Corrigé
- Cotations UIAA et YDS : toute l'échelle est lue (I, III+, IV+, XI à XII+ ; 5.0 à 5.5, 5.9+, 5.10 sans lettre, 5.15a…). Une
  de ces cotations empêchait de construire le topo, et le pavé de cotation en proposait. Fontainebleau : 1, 2 et les
  cotations doubles (6C/6C+).
- `croquis check` en anglais : l'emplacement d'un avertissement sur une voie disait encore « voie "12" ».
- Éditeur, écran tactile : les fenêtres de suppression indiquent le bouton ↶ pour annuler, au lieu de Ctrl+Z.
- Page web, carnet : le fichier enregistré porte le nom du topo, et non le titre de la page d'où il est parti.
- Publication automatique activée depuis un ordinateur : GitHub gardait la version de croquis du jour où la case avait été
  cochée, et refusait ensuite un topo passé à un format plus récent (0.27 : format 9). Chaque envoi des données la remet
  maintenant à jour. D'ici là, décocher puis recocher la case suffit.

## [0.27.0] - 2026-12-27

### Ajouté
- Éditeur, outil Annoter : une boîte à outils flottante montre tout ce qui se pose sur la photo (chemins, texte, zones,
  pictogrammes, relais, styles enregistrés), chaque chose avec son dessin. Elle se déplace et se ferme.
- Annotations : dessins du terrain (sapin, arbre, arbre mort, buisson, herbe, bloc, éboulis, grotte, cairn, échelle, corde
  fixe, grimpeur) et quatre panneaux (passage interdit, point de secours, bivouac, plein soleil).
- Annotations : deux traits, « Linkup possible » (d'une voie à l'autre, avec son entrée de légende) et « Trait simple »
  (vire, fissure, ruisseau…).
- Format 8 : ces nouveaux traits, panneaux et dessins du terrain. L'éditeur écrit `format: 8` dans le fichier racine dès
  qu'un secteur ou un panorama en emploie un ; une version plus ancienne de croquis dit alors clairement que le topo est
  d'un format plus récent.
- Page web, carnet personnel : une case à cocher sur chaque voie la note faite, à la date du jour ; on peut y ajouter une
  note ou la marquer à faire.
  « Toutes les voies » donne le bilan et un filtre, et garde une copie du carnet dans un fichier. Le carnet reste sur
  l'appareil : ni compte, ni envoi.
- Format 9 : chaque voie reçoit un identifiant caché (`id`), écrit par l'éditeur au premier enregistrement de son
  secteur. Le carnet suit ainsi une voie renommée, renumérotée ou changée de secteur.
- Éditeur, téléphone : **mode terrain** (bouton « Terrain »). La photo sur tout l'écran : on la prend, on glisse le doigt
  le long de chaque voie, on choisit la cotation, et on passe à la suivante. Un secteur créé depuis un téléphone s'y ouvre.
- Site : lien « Signaler » sur chaque voie et en pied de page. Il prépare un message avec la voie, le secteur et l'édition
  du topo, vers une adresse e-mail, un dépôt GitHub ou Codeberg, ou un formulaire (`report:` de `topo.yaml`, format 9 ;
  carte « Signaler une erreur » des informations du topo). Sans réglage, aucun lien.
- Accès : le **sentier d'approche** s'importe d'un fichier GPX (informations du site) et chaque secteur a son **point de
  départ** (onglet Infos), avec son itinéraire sur la page du secteur. Le site publié propose un **fichier GPX** par site
  (parking, pied, départs des secteurs, sentier), disponible aussi hors ligne (`trail:` et `foot:`, format 9).
- Application Android : « Prendre une photo » ouvre l'appareil photo ; l'original reste dans la galerie.
- Panorama : l'éditeur d'annotations a la même boîte à outils que les photos (chemins, zones, panneaux, arbres, blocs,
  relais, styles enregistrés), repliée derrière un bouton sur téléphone.

### Modifié
- Application Android, connexion à GitHub : plus de code à recopier. « Authorize » dans le navigateur rouvre Croquis,
  connecté. Le code reste proposé en secours.
- Application Android : plus rien ne se construit sur le téléphone ou la tablette. « Publier » envoie les données, et
  GitHub construit le site et le PDF ; on peut fermer Croquis pendant ce temps. L'aperçu PDF, le PDF complet, les
  fichiers pour l'imprimerie et le site à télécharger restent sur ordinateur. Avec Codeberg, l'application sauvegarde
  les données ; le site se publie depuis un ordinateur.
- Annotations : tous les pictogrammes sont redessinés, avec une couleur par famille (interdit, danger, service, nature et
  accès) et un liseré blanc qui les détache du rocher. Les topos existants les reçoivent à leur prochaine création.

### Corrigé
- Éditeur : après six pages ouvertes d'affilée, l'enregistrement pouvait rester bloqué sur « Enregistrement… ».
- Éditeur, tablette en portrait et fenêtres de 760 à 850 px : « Compte » et le menu ⋯ sortaient de l'en-tête.
- Éditeur, téléphone : la barre de l'outil Annoter débordait de l'écran. Un seul bouton la remplace : il montre le dessin
  choisi et ouvre la boîte à outils. La fenêtre « Annoter le panorama » tient aussi dans l'écran.
- Zones : supprimer une zone pouvait déplacer le départ commun d'une voie, quand la voie de référence avait un autre
  tracé sur la vue d'ensemble. La voie garde sa forme.
- Zones : annuler un renommage laisse choisi l'onglet de la photo affichée.
- Application Android : l'éditeur reconstruisait le site et calculait des pages de PDF en arrière-plan, à l'ouverture d'un
  topo et après chaque modification, au risque de manquer de mémoire. Il ne le fait plus.
- Application Android : si Android ferme l'application pendant qu'on donne son accord dans le navigateur, la connexion
  reprend à la réouverture, au lieu d'être à refaire.
- Connexion à GitHub ou Codeberg : une coupure du réseau pendant l'accord donné dans le navigateur l'abandonnait
  (« injoignable […] operation not permitted » sur Android, qui coupe le réseau de l'application passée en arrière-plan).
  Croquis réessaie, et la connexion se termine au retour du réseau.
- Fenêtre « Compte », connexion à Codeberg : l'attente s'arrêtait après quelques secondes, et le compte connecté n'y
  apparaissait qu'en la rouvrant.
- Photos de téléphone : une photo prise appareil debout arrivait couchée dans l'éditeur, le PDF et le site. Elle est
  redressée à l'envoi. Les photos déjà ajoutées ne changent pas.

## [0.26.2] - 2026-12-25

### Corrigé
- Éditeur : après avoir changé un numéro de voie, puis annulé une autre modification (Ctrl+Z), le bouton « Annuler » du
  message pouvait donner le même numéro à deux voies.
- Éditeur : le bouton « Annuler » du message « Voie retirée des voies choisies » ne défait plus que ce retrait, même si
  la voie a été modifiée depuis ; « Garder les numéros » et « Ajouter le relais » agissent aussi après un Ctrl+Z.
- Informations du topo : annuler un changement de langue rend en une fois la langue et les langues publiées en plus, au
  lieu de laisser la page « Non enregistré ».
- Éditeur, barre de la voie : sur un écran courant (jusqu'à 1600 px de large), des boutons étaient rognés ou hors de vue,
  dont le menu ⋯ qui contient « Effacer le tracé ». Ils sont tous visibles.
- Éditeur, outil Annoter, « Texte » : le curseur est dans le champ dès que la fenêtre s'ouvre ; ce qu'on tapait aussitôt
  était perdu.
- Historique : on peut revenir à la dernière version enregistrée quand le secteur a changé depuis ; le bouton manquait sur
  la première ligne de la liste.
- Guide de l'éditeur : ajouter un point à une voie déjà tracée, ou la prolonger, se fait avec l'outil Sélection.

## [0.26.1] - 2026-12-25

### Modifié
- Éditeur, sous-secteurs : les zones d'un secteur sont des onglets au-dessus de la photo (« Tout le secteur », puis
  chaque zone et son nombre de voies, « + Zone ») au lieu d'un menu dans la liste des voies. Le menu ⋯ d'un onglet
  renomme la zone (toutes ses photos d'un coup ; double-clic sur l'onglet), la déplace ou la supprime (ses tracés
  reviennent sur la vue d'ensemble). Sans zone, « Découper en zones… » est dans le menu ⋯ de la liste.
- Éditeur, onglet Apparence : réglages rangés en quatre étapes (allure d'ensemble, couleurs et écriture, sur les
  photos, pages du PDF) ; chaque style et chaque liste des voies a sa vignette dessinée (titre, photo et ses numéros,
  liste), aux couleurs en cours ; noms et descriptions des styles traduits. L'aperçu montre toutes les pages du
  secteur, la liste des voies comprise, et on y choisit le secteur à montrer. Choisir un style reprend aussi sa liste
  des voies.

### Corrigé
- Éditeur, saisie rapide : après une annulation (Ctrl+Z), un nom ou une cotation tapés dans la liste étaient perdus,
  alors que l'éditeur affichait « Enregistré ».

## [0.26.0] - 2026-12-25

### Ajouté
- Trois nouveaux styles, pour le PDF et la page web, à côté de Classique, Sobre et Compact (inchangés) :
  **Balisage** (marques de sentier peintes : chaque voie a la sienne sur la photo et dans la liste, reliée à la
  suivante par un pointillé ; titres précédés de la marque blanc et rouge des GR), **Relief** (carte en relief :
  courbes de niveau en fond, couleurs du vert au brun, voies en légende de carte et profil de la paroi sous la photo)
  et **Affiche** (affiche de voyage des années 30 : titre en grand bandeau avec son soleil, photo en deux tons bleu
  nuit et crème, cotations dans de grands disques). Ils se choisissent dans l'onglet Apparence ou par `theme:` dans
  topo.yaml.
- Liste des voies : quatre dispositions au choix (onglet Apparence, ou `routes.layout` dans le thème) : Classique,
  Sentier balisé, Légende de carte et Affiche ; chaque style a la sienne. Thème : `look` règle la forme des numéros
  sur la photo (`badge` : `square`, `blaze`, `ring`, `disc`), le fond `contours` et la photo en deux tons
  (`duotone`).
- Thèmes : `web/assets/variant.css` s'ajoute à la feuille de style du site au lieu de la remplacer ; les licences des
  polices ajoutées (`fonts/OFL*.txt`, `LICENSE*.txt`) sont publiées avec elles.

### Modifié
- Mention « Réalisé avec croquis » : sur tous les documents, le fascicule des voies choisies compris, avec un lien vers
  le site de croquis (au lieu du dépôt GitHub). Un thème à vous dont le gabarit l'omet la reçoit quand même, en fin de
  PDF et en bas de chaque page web.

### Corrigé
- Nouveau topo, nouveau site : plus de texte factice (« Présentation du topo : accès, conseils. », « Présentation du
  site (Markdown). », « Accès depuis le parking »), qui était publié tel quel si on ne l'effaçait pas.
- Crédits (PDF et page web) : « Votre nom », l'auteur à remplir d'un nouveau topo, n'est plus publié.
- « 1 secteur », « 1 voie » au singulier, sur la page web (accueil, menu, cartes, index, téléchargements) et dans le PDF
  (table des secteurs, fiches des voies choisies, quatrième de couverture, traduite aussi en anglais).

## [0.25.1] - 2026-12-24

### Ajouté
- Éditeur, fil d'Ariane : le site se choisit dans une liste, comme le secteur, quand la bibliothèque en a plusieurs.
  Depuis un onglet du site (Informations, Pages…), on passe au même onglet de l'autre site ; depuis un secteur, à la
  page de l'autre site, et l'icône du site remonte toujours à sa page.

### Corrigé
- Éditeur, menu « Mes topos » (à côté du logo) : les topos récents s'affichaient en chemins gris qu'on ne pouvait pas
  ouvrir. Le menu liste maintenant les topos disponibles, chacun par son titre avec son dossier abrégé dessous ; un
  clic (ou Entrée) l'ouvre, le topo ouvert est coché. Les dossiers introuvables sont repliés à part et se retirent
  d'un clic ; les actions (nouveau topo, ouvrir un dossier, depuis un compte en ligne, tous mes topos) viennent
  dessous. Flèches, Début, Fin et Échap au clavier ; même menu sur téléphone.

## [0.25.0] - 2026-12-24

### Modifié
- Interdictions : celle d'un secteur ou d'un site n'est plus répétée par un sens interdit à côté de chaque voie, sur la
  photo et dans la liste ; son bandeau suffit. Le sens interdit reste sur les voies qui portent leur propre
  interdiction, et l'index des voies marque toujours toutes les voies concernées.

### Corrigé
- Départ variant : une variante qui part à côté d'une voie et la rejoint plus haut finissait sur un relais, au lieu de
  se fondre dans la voie comme une variante qui la quitte. Elle a maintenant une arrivée commune (`join: { route, point }`
  ou `{ route, belay }`) : pas de relais à la jonction, la voie continue par le tracé de l'autre jusqu'à son sommet,
  dans le PDF, sur la page web et dans l'éditeur. L'éditeur la pose seul quand le tracé finit sur un point d'une autre
  voie (dernier clic, fin d'un trait ou dernier point glissé avec l'aimant) ; le menu ⋯ du tracé la retire. Format 7 :
  l'éditeur écrit `format: 7` dès qu'un secteur enregistré en a une ; un topo sans arrivée commune reste lisible par
  les versions précédentes.

## [0.24.0] - 2026-12-24

### Ajouté
- Voies choisies : la fiche d'une grande voie liste ses longueurs (numéro, cotation, hauteur, nom et commentaire),
  dans le style des voies du secteur.
- Éditeur : filtre « ◆ Voies choisies » dans la liste du secteur, et entrée « Voie choisie… » / « Retirer des voies
  choisies » dans le menu « ⋯ » de la voie (annulable).
- Éditeur : vignette « Zone imprimée » dans la carte « Voie choisie » : la partie de la photo que la fiche imprime,
  le cadre du zoom et le tracé ; elle suit le cadre, la note et le passage automatique en pleine page.
- Fascicule des voies choisies dans chaque langue publiée (`langs`), depuis le menu Aperçu et « Sans compte » de la
  fenêtre Publier.
- Service hébergé : plafond global de rendus Typst simultanés, tous espaces confondus (`--typst-max` de `serve` et
  `worker`, ou `TOPO_TYPST_MAX` ; par défaut le nombre de processeurs).
- `task fuzz` : fuzzing des fichiers .po, du YAML des secteurs, des cotations et du Markdown, aussi lancé par la CI.
- Paquet de l'application de bureau pour Mac Intel, construit sur la machine Apple Silicon de la CI.

### Modifié
- Fascicule vide : deux messages clairs, fascicule pas activé ou aucune voie choisie, sans lancer le rendu.
- Aperçu d'une introduction : topo.yaml est vérifié (message clair au lieu d'une erreur de Typst) ; les erreurs des
  secteurs n'empêchent toujours pas l'aperçu du texte.
- PDF : titres balisés (signets) et texte alternatif des photos et illustrations.
- Éditeur sur téléphone : après un tracé au doigt, la feuille s'ouvre sur le champ Nom, qui reste visible au-dessus
  du clavier.

### Corrigé
- Un secteur qui contient une voie vide (`-` seul sous `routes:`) faisait planter le chargement ; c'est maintenant une
  erreur claire.
- Site : libellés des voies choisies peu lisibles en mode sombre.

### Sécurité
- Configuration git d'un dossier reçu : liste des seuls réglages permis au lieu d'une liste de réglages interdits.
  `include.path`, `includeIf.*`, `remote.*.vcs` et toute clé inconnue sont refusés ; les réglages inoffensifs écrits
  par d'autres outils (VS Code, entretien automatique de git) restent acceptés.

## [0.23.0] - 2026-12-24

### Ajouté
- Site : aperçu quand on partage le lien d'une page (balises Open Graph : titre, description, photo du secteur ou du
  site, langue) et `sitemap.xml` avec les pages de chaque langue (plus `robots.txt` à la racine d'un domaine). L'image
  et le lien demandent l'adresse du site : devinée pour GitHub Pages, sinon nouvelle clé `url:` de topo.yaml
  (format 6), réglable dans Informations › Adresse du site publié. `croquis check` vérifie l'adresse.
- Voies choisies : une voie mise en avant, notée d'une à trois dégaines, avec trois textes (pourquoi on l'aime, le pas
  clé, conseils). Chacune a sa fiche dans le PDF (page entière à trois dégaines, demi-page sinon), avec un gros plan
  de son tracé à fond perdu. Les fiches forment le chapitre « Voies choisies » de chaque site, dans le PDF du site et
  dans le PDF complet. Un fascicule à part par site se règle dans Topo › Format du PDF ; il est publié avec le site.
  Sur le site, dégaines et textes s'affichent dans la liste du secteur. Clés `choice:` d'une voie et `pdf.booklet`
  (format 6).
- README en anglais (`README.en.md`) : présentation, installation, premier topo, commandes ; il renvoie aux guides,
  encore en français.
- Fascicule des voies choisies sans publier : « Fascicule (site X) » dans le menu Aperçu et dans « Sans compte » de
  la fenêtre Publier ; il est aussi dans le site exporté.
- Éditeur : suppression d'un secteur annulable (« Annuler la suppression » le remet depuis la corbeille, à sa place) ;
  les voies choisies sont marquées « ◆ » dans la liste ; « Garder ma version » montre les valeurs en conflit.
- `croquis serve --preview-addr` : choisit l'adresse de l'aperçu des pages web (par défaut, le port qui suit celui de
  l'éditeur).
- `croquis check` signale deux secteurs du même nom dans un site, une voie qui porte le nom par défaut d'une autre
  langue que celle du topo, et le cadre d'une voie choisie qui prend toute la hauteur de la photo.
- Service hébergé : élagage de l'historique (30 révisions par document, rien au-delà de 30 jours), libération des
  espaces inactifs, au plus 16 flux d'aperçu par compte, purge horaire des liens et sessions expirés.

### Modifié
- Fiches des voies choisies : le gros plan montre tout le tracé, départ compris ; une demi-page dont la photo serait
  trop réduite (photo en hauteur) passe d'elle-même en page entière. Dans l'éditeur, le cadre du zoom prend les
  proportions de la fiche : ce qu'on tire est ce qui s'imprime. « Longueur » devient « Hauteur ».
- PDF : des ouvreurs longs passent sous la description au lieu de l'écraser ; plus de « Inconnu » ; un seul pied de
  page sur les pages de fiches (« Fiches 3-4 sur 5 · 5 / 6 »).
- Site : photo en hauteur limitée à la hauteur de l'écran sur ordinateur ; pastilles et textes plus lisibles sur
  téléphone ; libellé des filtres de cotation ; dates et plages de cotations écrites en toutes lettres
  (« Janvier 2026 », « cotations 4 à 7 ») ; histogramme du PDF avec ses cotations.
- Éditeur : la barre d'outils ne recouvre plus les onglets sur un écran de portable ; les messages passent en bas à
  droite ; le nom par défaut d'une voie suit la langue du topo ; un serveur injoignable affiche un seul bandeau au
  lieu d'une rafale de messages, et les cotations saisies pendant la coupure sont vérifiées à son retour.
- Taux de traduction : une seule règle de compte pour `croquis check`, l'onglet Traductions et l'export .po.
- `croquis translations export` n'écrase plus un fichier existant sans `--force`.
- `croquis init` et `new-sector` écrivent une photo d'attente pour le secteur d'exemple : le topo créé passe
  `croquis check` tel quel.

### Corrigé
- croquis en anglais : le journal de l'application Android (« Journal » du menu) suit la langue du téléphone ;
  « Licence » s'écrit comme dans le reste de l'interface anglaise, dans le PDF et sur le site.
- Fascicule traduit nommé `….en.en.pdf` ; ancien fascicule laissé dans `build/pdf-choices/` ; dossier de rendu en
  collision entre un site `choix-x` et le fascicule du site `x`.
- Traductions : l'import .po n'écrit plus rien à moitié ; un contexte disparu (page ou site supprimé depuis l'export)
  est classé obsolète au lieu de bloquer l'import. Corriger le pourquoi, le pas clé ou les conseils d'une voie choisie
  ne perd plus leur traduction.
- Enregistrement : un texte qui commence par une tabulation ne bloque plus l'enregistrement du secteur ; la migration
  en bibliothèque ne s'annule plus sur une image partagée (bannière, couverture, intro traduite).
- Historique : le résumé des changements relève aussi abréviation, mise en page, légendes et ordre des photos.
- Cache des images : les PNG détourés sont purgés et comptés dans le plafond.
- croquis en anglais : textes restés en français (éditeur, bureau, Android, types de relais, aide), typographie
  anglaise, nom accessible du bouton Undo ; erreurs d'options de la ligne de commande traduites.
- `croquis <commande> -h` ne sort plus en erreur.
- Service hébergé : la page Apparence enregistre le thème dans l'espace (la synchronisation l'effaçait) et la
  publication accepte les variantes `sobre` et `compact` ; l'ouverture d'un gros espace ne bloque plus les autres ;
  une panique dans une tâche de fond est rattrapée (aperçu ou publication en erreur au lieu de rester « en cours »).
- Éditeur : la surveillance des fichiers et les versions et récupérations automatiques reprennent après une panique.
- Android : plus de second éditeur lancé pendant l'arrêt du premier ; téléchargement écrit en `.part` puis renommé.

### Sécurité
- Un dossier reçu (synchronisation, clone) ne peut plus faire lancer de programme par git via sa configuration
  (`gpg.program`, `merge.verifySignatures`, clés `*.program`, `*.cmd`, `*.helper`…).
- Service hébergé : la réinitialisation du mot de passe vérifie le lien avant tout calcul coûteux ; limites de débit
  sur la réinitialisation, « mot de passe oublié » et les invitations ; une réinitialisation révoque les autres liens.
- Service hébergé : un site partagé entre plusieurs topos ne se modifie qu'avec un droit sur ce site (ou sur
  l'espace), comme le dit la documentation.
- Android : trafic en clair limité à l'éditeur local (127.0.0.1). CI : actions tierces épinglées par empreinte.

## [0.22.0] - 2026-12-23

### Ajouté
- croquis en anglais : éditeur, commandes, application de bureau, application Android et service hébergé
  (`croquis-host` : pages, messages, e-mails). La langue suit celle du système (`LANG`, ou `CROQUIS_LANG=en`) ;
  dans l'éditeur, le choix de la langue est dans l'aide (« ? ») et en pied de l'accueil. Le français reste la langue
  par défaut. Le PDF et le site suivent toujours la langue du topo (`lang` dans topo.yaml). Une langue de plus :
  un dossier `internal/i18n/locales/<langue>/` (mode d'emploi dans CONTRIBUTING.md).
- Topos multilingues, première étape (format 5) : `langs:` dans topo.yaml liste les langues publiées en plus de la
  langue principale ; les traductions sont rangées à côté des données (`i18n/<langue>.yaml` du topo et de chaque site,
  `intro.<langue>.md`, `pages/<nom>.<langue>.md`), la clé d'une traduction étant le texte d'origine. `croquis check`
  signale les traductions à revoir et celles devenues inutiles, et donne le taux de traduction de chaque langue. Le
  voir docs/format.md, « Traductions ».
- Topos multilingues, le site : chaque langue de `langs` a son site, sous `<langue>/` (`en/index.html`,
  `en/secteurs/…`), la langue principale restant à la racine (aucune adresse ne change). Textes traduits, libellés
  dans la langue de la page, et ce qui n'est pas traduit dans la langue principale. Un sélecteur de langue dans
  l'en-tête mène à la même page dans l'autre langue (liens `hreflang` pour les moteurs de recherche) ; les images et
  les feuilles ne sont publiées qu'une fois, et la lecture hors ligne garde toutes les langues. Un topo monolingue
  donne le même site qu'avant.
- Topos multilingues, le PDF : chaque langue de `langs` a ses PDF, mis en page à part (`build/en/pdf/<topo>.en.pdf`,
  le PDF de chaque site seul et les fichiers de l'imprimerie sous `build/en/`) ; le site propose dans chaque langue
  ses propres PDF, et la publication depuis l'éditeur les construit aussi. Ceux de la langue principale ne changent
  ni de nom ni de place. Le titre du PDF ne reçoit plus « Topo de » quand il finit déjà par « topo »
  (« Burgundy topo »).
- Topos multilingues, l'éditeur : les langues publiées se cochent dans Informations (« Publier aussi en »). Un onglet
  Traductions réunit tous les textes du topo, groupés par site et par secteur : le texte d'origine, la traduction
  (enregistrée pendant la frappe), des filtres « à traduire » et « à revoir », le taux de traduction, et
  l'introduction et les pages côte à côte. Quand un texte d'origine change, sa traduction le suit, marquée « à
  revoir » ; annuler la rend à jour. Le panneau d'un secteur indique ce qui reste à traduire, avec un lien vers ses
  lignes ; le menu Aperçu ouvre la page web et le PDF complet dans chaque langue, et la fenêtre « Pour l'imprimerie »
  demande la langue.
- Topos multilingues, finitions : un guide, [Traduire un topo](docs/guide/traduire.md), et le topo de démonstration
  (`examples/demo`, « Explorer l'exemple ») publié en français et en anglais.
- Topos multilingues, catalogue gettext : `croquis translations export` écrit les textes d'un topo à traduire dans un
  fichier `.po` (pour Poedit, Weblate, Lokalize…), avec les traductions actuelles, l'introduction et les pages ; les
  traductions à revoir y sont « fuzzy ». `croquis translations import` en écrit les traductions changées (une
  traduction « fuzzy » reste à revoir) ; dans l'éditeur, boutons « Exporter (.po) » et « Importer un .po… » de
  l'onglet Traductions. Voir [Traduire un topo](docs/guide/traduire.md).

## [0.21.0] - 2026-12-23

### Ajouté
- Éditeur, sous-secteurs sans photo d'ensemble : l'éditeur assemble la vue d'ensemble avec les photos des zones,
  côte à côte à la même hauteur, avec une petite marge. Chaque photo de zone en devient un zoom : cadres des zones et
  tracés déduits comme avec une vraie photo large. Une photo ajoutée à une zone refait la vue ; « Recomposer la vue
  d'ensemble » la refait à la demande.
- Type de relais « Pas de relais » (`aucun`) : rien n'est dessiné sur la photo ni dans la légende, le tracé continue ;
  le point sépare toujours deux longueurs. Dans l'éditeur, un repère discret le signale sur la voie choisie.
- Éditeur, image de référence : un zoom (sous-secteur) qui n'en a pas peut reprendre celle de la vue d'ensemble,
  recalée sur son cadre (« Reprendre celle de la vue d'ensemble »). Jusqu'ici, seul un zoom créé dans l'éditeur la
  recevait.
- Style des tracés : épaisseur, trait (plein, pointillés, tirets) et couleur du liseré (automatique, aucun, ou une
  couleur au choix). Réglé pour tout le topo dans le thème (page Apparence, carte « Tracés » ; `lines`), puis par
  photo (« Affichage sur la photo » ; `line_style`) et par voie (fiche de la voie, « Sur la photo » ; `line.style`).
  L'épaisseur se multiplie d'un niveau à l'autre, le trait et le liseré du niveau le plus précis l'emportent. Même
  rendu dans le PDF, la page web et l'éditeur.
- Éditeur, secteur : interrupteur « À la chaîne » dans la barre de l'outil Tracer. Une voie terminée (Entrée,
  double-clic ou « Terminer »), l'outil reste actif et passe à la voie suivante de la liste qui n'est pas encore
  tracée ; s'il n'en reste pas, le clic suivant crée une voie. Le bandeau rappelle la voie tracée et celle à suivre ;
  Ctrl+Z défait le dernier tracé, Échap arrête. Réglage retenu d'une visite à l'autre.
- Voie à deux départs : une voie peut avoir jusqu'à 3 autres pieds (`line.starts`), qui la rejoignent chacun en un
  point de son tracé. Même numéro, même cotation ; dessinés comme le tracé dans le PDF, le site et l'éditeur, sans
  pastille ni relais. Dans l'éditeur, menu ⋯ de la voie, « + Autre départ » : un clic pose son pied, les suivants
  montent, un clic sur un point de la voie la rejoint (Entrée : le point le plus proche ; Échap : annuler). Ses points
  se déplacent au glisser, un clic droit en retire un ; « Retirer l'autre départ » dans le même menu.
- Sous-secteurs : la vue d'ensemble montre chaque zone zoomée à sa place, un cadre en tirets et son nom (sur le site,
  un lien vers la zone, avec ses numéros de voies), dans le PDF comme sur le site.

### Modifié
- Légende unique au lieu d'une légende sous chaque photo : une page « Légende » sur le site web (lien sous les
  photos et en pied de page), un encadré sous la table des secteurs dans le PDF global et dans le PDF de chaque
  site. Chaque symbole n'y figure qu'une fois : un relais posé en annotation et celui d'une voie ont le même
  symbole et la même entrée. Elle explique aussi les projets et les voies fermées.
- Éditeur, secteur : les boutons « Relais » ne se confondent plus. Le menu des relais de la voie, dans la barre du
  tracé, porte le texte « Relais de la voie » à côté de son icône et se masque quand l'outil Relais (`R`) est actif
  (son menu « Type » fait alors le même travail) ; dans l'outil Annoter, le type d'annotation s'appelle « Relais hors
  voie ».
- Vue d'ensemble (photo qui a des zooms) : tracés en tirets par défaut, dans le PDF et sur le site comme dans
  l'éditeur, qui les dessine désormais au style effectif (épaisseur, trait, liseré). Le trait se rechoisit dans les
  réglages de la photo (Tracés) ou par voie.
- Voies fermées (`status: closed`) : bien visibles. Sur la photo, tracé gris en tirets et pastille grise barrée
  d'une croix rouge ; dans les listes, mention « Fermée » en rouge et nom barré (PDF, page web, éditeur).
- Éditeur, tracé des voies : chaque commande a une seule place, près de la photo. Dans la barre au-dessus de la photo,
  pour la voie choisie : un menu **Relais** qui liste tous ses relais (type de chaque relais, sans avoir à cliquer sur
  la photo), Simplifier, Départ commun et Autre départ en icônes, puis un menu ⋯ (positions automatiques, autres
  départs, Effacer le tracé). La fiche de la voie ne garde que ses données et ses cartes. Le menu ⋯ de la voie ne garde que la liste
  (voie après, variante, monter, descendre, renuméroter) et Supprimer. La consigne de l'outil passe au bout de la
  barre d'outils : une ligne de moins au-dessus de la photo.

### Corrigé
- Éditeur, outil Annoter : le choix du type dans la barre (type de relais, pictogramme, style de chemin) ne réglait
  que la prochaine annotation ; l'annotation choisie, celle qu'on vient de poser par exemple, gardait l'ancien type.
  Il s'applique maintenant aussi aux annotations choisies de ce type (Ctrl+Z pour revenir).
- Éditeur, outil Relais : le type « Pas de relais » avait une icône vide dans le menu « Type ».
- Accueil, premier lancement : les trois choix simples remplacent bien les quatre cartes habituelles, au lieu de s'y
  ajouter. Entrée valide « Nouveau topo », « Nouvelle bibliothèque », « Ouvrir un dossier » et « Dossier des topos ».
- Nouveau secteur : plus de description factice (« Description du secteur (Markdown). »), qui était publiée telle quelle
  si on ne l'effaçait pas.
- Éditeur, secteur : « Saisie rapide » et « Multi » lisibles une fois activés ; « Rétablir » visible en plein écran sur
  téléphone ; nombre de tracés à jour dans le panneau Photos ; pas de zoom affiché sans photo ; l'infobulle de l'Aimant
  cite la bonne touche (M).
- Sous-secteurs : en petit, sur la vue d'ensemble, cotations, pastilles, relais et tracés se chevauchaient. Elle ne
  dessine plus que les tracés, chacun avec son numéro écrit seul (couleur de la voie, liseré blanc), posé juste sous
  son pied ; des pieds serrés ont leurs numéros alignés dans l'ordre, sur deux rangs en quinconce s'il le faut, sans chevaucher un autre numéro ni déborder de la photo ; cotations et relais sont sur les vues zoomées.
  Nouveau réglage « tracés seuls » (`overlay: lines`) pour toute photo ; « tout » (`overlay: full`) rend l'ancien
  affichage.
- PDF : un texte d'annotation en « contour » avait son liseré blanc décalé vers la droite et le bas, qui rongeait les
  lettres ; il est de nouveau centré sur elles.

## [0.20.0] - 2026-12-22

### Ajouté
- Accueil, premier lancement : sans rien à rouvrir, trois choix simples, « Créer mon premier topo », « Explorer
  l'exemple » (une copie du topo de démonstration dans le dossier des topos, à modifier sans rien casser) et « J'ai
  déjà un topo en ligne », sans demander de compte.
- Accueil : une fois connecté à un compte (GitHub, Codeberg, Forgejo), « Vos topos en ligne » liste ses topos ; un
  clic copie et ouvre un topo (ou rouvre la copie déjà sur la machine), sans passer par l'assistant.
- Choix de l'hébergeur (Publier, Compte, ouvrir un topo en ligne) : une ligne présente le service hébergé
  croquis-host pour les clubs et fédérations (comptes sur invitation) et renvoie vers son guide.
- Éditeur : « Télécharger le site… » (menu Aperçu, et Publier sans compte) construit le site web du topo dans une
  archive zip, PDF joint au choix, sans compte ni publication ; Publier sans compte propose aussi le PDF complet.

### Modifié
- Éditeur, secteur : un seul menu ⋯ par voie, en tête de sa fiche, partout : la voie dans la liste (ajouter après,
  variante, monter, descendre, renuméroter), son tracé sur la photo (simplifier, départ commun, positions, effacer) et
  Supprimer. Le menu « Tracé ▾ » de la barre d'outils disparaît.
- Éditeur, secteur sur téléphone : la photo prend l'écran ; le panneau devient une feuille posée dessus, à trois crans
  (fermé : la voie choisie entre ‹ et › ; aperçu : la moitié de l'écran ; complet). On la tire, on touche sa poignée
  ou le nom de la voie ; Retour la referme d'abord. Plus de rangée « ‹ Voie… › » sous la photo.
- Éditeur, secteur : l'orientation ne se saisit plus qu'une fois, sur la rose des vents ; le résultat s'écrit à côté
  (« S, SE · Sud / Sud-Est »). Le champ texte en double disparaît ; un ancien texte libre reste affiché, avec
  « Effacer ».

### Corrigé
- Éditeur, gros secteur : glisser une étiquette, une pastille ou un nœud ne redessine plus que la voie touchée, au lieu
  de toutes les voies et de toutes les annotations à chaque mouvement. Sur tablette (mesure avec le processeur ralenti
  quatre fois, 150 voies et 200 annotations), le glisser passe de 18 à plus de 40 images par seconde.
- Appli de bureau : au changement de dossier (ou retour à l'accueil), l'écran de chargement s'affiche tout de suite
  au lieu de l'ancien éditeur figé pendant son arrêt ; la page enregistre d'abord ce qui attendait, si bien que la
  modification faite juste avant n'est pas perdue.
- Tablette et téléphone : l'éditeur prend beaucoup moins de mémoire avec les grosses photos. Sur un appareil d'au
  plus 4 Go, une photo zoomée se charge au plus en 2048 px (environ 12 Mo au lieu de 45) ; la mémoire de la page
  après cinq secteurs zoomés passe de 460 à 300 Mo. Les images de couverture, les vignettes des secteurs et les
  calques de référence ne chargent plus jamais l'original. Sous la limite de mémoire de l'appli Android, les
  réductions de photos simultanées la respectent : quatre réductions d'une photo de 6500×4349 montaient à 504 Mo
  sous une limite de 256 Mo, 207 Mo maintenant. Rien ne change sur ordinateur.
- Éditeur : un fichier modifié sur le disque juste après l'ouverture de l'éditeur (autre logiciel, synchronisation)
  pouvait passer inaperçu jusqu'au changement suivant ; il est désormais toujours vu.

## [0.19.1] - 2026-12-22

### Corrigé
- Android : quand Android coupe le moteur de la page faute de mémoire (grosses photos, tablette chargée), la page
  est recréée et rouverte où l'on était, au lieu d'arrêter toute l'application. Si elle retombe sans cesse, un message
  le dit au lieu de recharger en boucle. L'éditeur reçoit une limite de mémoire (un quart de celle de l'appareil,
  entre 256 Mo et 1 Go).

### Ajouté
- Android : Retour › « Journal (pour signaler un problème)… » montre l'appareil, la version d'Android et les
  dernières lignes de l'éditeur, à copier.

## [0.19.0] - 2026-12-22

### Ajouté
- Écran de chargement : le logo de Croquis, sa voie qui se trace et « Ouverture de « dossier »… ». L'application de
  bureau l'affiche au lancement (plus d'accueil entrevu avant le dernier dossier ouvert) et à chaque ouverture d'un
  dossier ; l'éditeur, tant qu'une page se charge. Il n'apparaît qu'après un court délai : un chargement rapide ne
  clignote pas.

### Modifié
- Éditeur, secteur : quitter l'onglet Annotations rend l'outil Sélection (un clic sur la photo traçait un chemin
  depuis Infos ou PDF). La consigne de l'outil passe en bandeau sous la barre d'outils, au lieu d'en petit gris en
  bas à droite. Le choix ‹ voie › sous la photo ne reste qu'en plein écran et sur téléphone (la liste et ‹ › de la
  fiche suffisent ailleurs). L'aimant devient un interrupteur de la barre, à côté des actions du tracé. Sur écran
  tactile, outils et boutons font 44 px au moins. « Secteurs voisins » aligné sur la liste.
- Service hébergé : le logo de l'éditeur ramène à « Vos espaces » ; un bouton Compte dit qui est connecté et mène à
  « Se déconnecter » (page qui le demande). Page des membres : la portée d'une invitation se choisit dans la liste des
  topos et des sites, au lieu d'un identifiant à taper ; « Retirer… » demande confirmation et n'apparaît plus sur le
  seul propriétaire. Pages du service aux couleurs de l'éditeur, avec son logo ; un seul titre « Vos espaces » ;
  tableaux des membres et de l'administration lisibles sur téléphone (une carte par ligne).
- Éditeur : les descriptions d'un secteur et d'une voie s'écrivent mises en forme, avec le même éditeur que les pages
  en version compacte (gras, italique, liste, lien ; « Markdown » montre les symboles). Avant : du Markdown brut, avec
  une autre barre pour le secteur et aucune pour la voie. Sur téléphone, la barre des pages passe à la ligne au lieu
  de cacher ses derniers boutons.
- Éditeur : icônes dessinées à la place des caractères ⌂ ▭ ⇣ ＋ ↶ ↷ ⊕ ↖ ✎ 🖼…, qui manquaient dans certaines polices ou
  changeaient d'allure d'un système à l'autre (menu des topos, éditeur de couverture, pages, crédits). Toutes les
  sections repliables ont le même chevron ; titres des panneaux en casse normale ; textes d'aide en 13 px au moins.
- Éditeur, barre du haut : annuler et rétablir sont à la même place sur toutes les pages (grisés là où rien ne
  s'annule) ; quand la barre est étroite (aperçu PDF ouvert, tablette), les boutons restent sur une ligne et le fil
  d'Ariane passe sur la seconde, au lieu de trois lignes mélangées. Plus de doublons : « Compte… » et « Aperçu PDF à
  côté » ne sont dans les menus que si leur bouton est caché (téléphone). « Pour l'imprimerie… » est séparé des
  aperçus. L'historique désactivé dit « désactivé », sans parler de dépôt Git.

### Corrigé
- Éditeur, thème clair : le bouton PDF de l'aperçu ouvert était blanc sur blanc. Son icône est dessinée (le caractère
  ▤ manque dans certaines polices).
- Accueil et menu « Mes topos » : mêmes actions dans le même ordre (Nouveau topo, Ouvrir un dossier, Ouvrir depuis un
  compte en ligne, Nouvelle bibliothèque). « Ouvrir depuis GitHub ou Codeberg » devient « Ouvrir depuis un compte en
  ligne » (Forgejo compris). Le bouton du compte dit « Compte » partout, plus « Se connecter » d'un côté seulement.
  Sur téléphone, le formulaire ouvert depuis l'accueil vient à l'écran au lieu de rester sous les cartes.
- Éditeur : une seule place pour chaque action. Un site se supprime par le menu ⋯ de sa carte (page du topo ou liste
  des sites), comme un secteur depuis la page du site : la carte « Supprimer le site » quitte ses Informations, qui ne
  répètent plus non plus l'onglet Pages. Le sélecteur de secteur du fil d'Ariane rétrécit avec la barre au lieu d'être
  coupé avec sa flèche.
- Éditeur, topo : le format du PDF (papier, orientation) a sa carte visible sous « Identité » dans Informations, au
  lieu d'être replié avec la couverture et les crédits. Apparence renvoie à cette carte par un lien (elle parlait d'une
  « page Topo » qui n'existe pas). Le bouton de création d'un site s'appelle « + Site », comme « + Secteur » et
  « + Voie ».
- Page web : une voie sans ouvreur n'affiche plus « Inconnu » (le PDF le garde). L'index des voies s'appelle
  « Toutes les voies » partout ; sur téléphone, ses filtres (secteur, longueur, cotation, cases) sont repliés derrière
  « Filtres (n) », qui compte ceux qui sont actifs.

## [0.18.0] - 2026-12-21

### Ajouté
- Plusieurs étiquettes sur une voie : en plus de la pastille du pied, des rappels posés sur le tracé (`labels`, en
  fraction de sa longueur), là où la voie croise ou longe d'autres voies. Dans l'éditeur : « + Étiquette sur le
  tracé » dans la carte « Sur la photo », puis glisser la pastille le long du trait. Dessinés dans le PDF et sur la
  page web ; les autres pastilles, cotations et noms s'en écartent.
- Voies des secteurs voisins : une voie à la frontière, décrite dans un autre secteur du site, peut être tracée ici à
  titre indicatif (`borders`) : tirets, sans cotation ni relais, pastille au numéro préfixé de l'abréviation de son
  secteur (« M4 » ; `abbr`, sinon l'initiale du nom). La légende de la photo (PDF) et la page web la nomment, avec un
  lien vers sa fiche. Dans l'éditeur : « + Voie d'un secteur voisin… » sous la liste des voies ; abréviation dans
  l'onglet Infos.
- Sous-secteurs : un secteur très large se découpe en zones nommées (`part` d'une photo, la vue zoomée de la zone) sans
  devenir plusieurs secteurs. Le PDF montre la vue d'ensemble, l'interdiction et la liste des zones, puis une partie par
  zone (« Secteur – Zone », sa photo, ses voies) ; la page web suit le même plan, une ancre par zone. Les voies d'une zone
  sont celles tracées sur sa photo : une renumérotation ne change rien. Dans l'éditeur : champ « Sous-secteur » dans les
  réglages de la photo, et menu des zones au-dessus de la liste des voies.
- Format 3 : `labels`, `borders`, `abbr` et `part` ; l'éditeur l'écrit dans le fichier racine dès qu'un secteur en utilise
  un. Les versions précédentes de croquis refusent alors le topo avec un message clair.
- Éditeur : « + Nouvelle zone… » dans le menu des zones, au-dessus de la liste des voies, pour découper un
  sous-secteur sans passer par le panneau Photos. Les images de référence de la vue d'ensemble sont ajoutées au zoom,
  recalées au même endroit.
- Éditeur : le bouton « Publier » porte une coche quand rien n'est en attente (infobulle : « À jour », avec l'heure
  de la dernière vérification de la sauvegarde en ligne). Si les modifications en attente partent sans passer par la
  fenêtre Publier (envoi git à la main, autre outil), un message le dit.
- Sous-secteurs découpés : une vue zoomée peut donner sa place dans la vue d'ensemble (`zoom: {of, rect}` d'une
  photo). Les voies tracées sur le zoom sont alors dessinées aussi sur la vue d'ensemble (PDF, page web, éditeur) :
  on ne les trace qu'une fois. Un tracé fait à la main sur la vue d'ensemble l'emporte.
- Éditeur : « Créer un sous-secteur… » dans les réglages d'une photo. Tirer un cadre et le nommer découpe la zone dans
  l'image d'origine (pleine résolution), l'ajoute comme vue zoomée, et y déplace les tracés qui tiennent dans le
  cadre. Sur la vue d'ensemble, les tracés déduits sont pâles et non modifiables ; un clic ouvre le zoom.
- Format 4 : `zoom` ; l'éditeur l'écrit dans le fichier racine dès qu'un secteur en utilise un.

### Modifié
- Éditeur : le départ commun sort de « Grande voie » pour une carte « Départ » de la fiche, valable pour toute voie.
  « Part d'une autre voie » choisit la voie puis l'endroit (un relais ou un point de son tracé) ; une voie déjà tracée
  devient ainsi une variante : croquis propose le point où elle se sépare de l'autre et retire la partie tracée en
  double.
- PDF : sur un petit secteur dont la photo, haute, est à côté de la liste des voies, le bloc photo + liste est
  centré sur la page ; la colonne de la liste s'élargit dans la place libre et se centre en hauteur face à la photo.
- Éditeur : le menu « Mes topos » est plus court et sans chemins : le dossier ouvert en tête (nom, « Topo » ou « Bibliothèque »), cinq récents au plus sur une ligne chacun (chemin en infobulle), « Tous mes topos… » vers l'accueil, dossiers introuvables repliés, « Nouvelle bibliothèque… » et « Dossier des topos… » sous « Plus » ; flèches ↑ ↓, → et ← pour les groupes.

### Sécurité
- Historique git : un dépôt dont la configuration locale (`.git/config`) lance des commandes (`filter.*`,
  `credential.*`, `core.sshCommand`, `diff.external`…) est refusé avec la liste des clés à retirer ; `core.fsmonitor`
  est toujours coupé. La configuration globale de l'utilisateur reste respectée.
- Forgejo / Codeberg : adresse en `http://` refusée (sauf localhost), jeton jamais envoyé en clair ni à un autre hôte
  après une redirection.
- Clone en mode serveur : l'adresse IP vérifiée est imposée à git (plus de DNS rebinding vers le réseau local).
- Mode hébergé : nombre de tentatives de connexion limité par adresse IP et par email, calculs argon2id bornés ;
  flux temps réel et aperçus limités par compte ; site servi sur l'adresse principale dans un bac à sable (CSP
  `sandbox`) ; aperçu avec le thème intégré seul ; erreurs de la base de données plus jamais affichées telles quelles.
- Éditeur local : une page d'un autre site ne peut plus lancer constructions ni réductions d'images par des requêtes
  `GET` ; page d'accueil sans script ni style en ligne (CSP stricte).
- Site : les images Markdown d'un autre site ne sont plus chargées (traçage des visiteurs).
- Génération : un thème local qui contient du code (gabarits, JavaScript, Typst) est signalé.

### Corrigé
- Éditeur : un pictogramme ou un relais posé avec l'outil Annoter se prend aussi sur ses vides et avant le
  chargement de son symbole ; un clic pouvait passer au travers et poser un nouveau picto.
- Ajouter une deuxième photo à un secteur ne rend plus invalides ses tracés sans `photo` (implicite tant qu'il n'y en
  a qu'une) : la photo y est écrite.
- `croquis check` refuse les coordonnées NaN (points, étiquettes, positions des cotations) qui faisaient échouer la
  construction ; une clé inconnue dans un relais `{at, type}` est signalée ; cotations sous 2 (française) ou 3 (Font)
  refusées ; « part d'elle-même » pour une voie dont le départ commun la désigne ; fichiers YAML de plus de 16 Mio
  refusés ; `croquis init .` prend le nom du dossier.
- Markdown : textes piégés (blocs `:::` non fermés, citations ou styles très imbriqués) traités en temps linéaire au
  lieu de bloquer la construction ; un `\r` seul ne crée plus de titre ni de liste dans le PDF.
- Images : une image très large ne donne plus de variante de 0 px ; un fichier image corrompu qui fait paniquer son
  décodeur devient une erreur au lieu d'arrêter l'éditeur.
- Éditeur : ajouter une photo est une étape d'annulation (Ctrl+Z ne la faisait plus disparaître en silence) ;
  l'enregistrement automatique d'un gros secteur ne boucle plus (keepalive seulement au départ de la page, taille en
  octets) ; pages libres et intro enregistrées quand on quitte la page ; adresse mal encodée sans page blanche ;
  numérotation sûre à l'insertion d'une voie.
- Stockage : fichiers écrits puis dossier synchronisé sur disque ; `recent.json` et `github.json` écrits sans risque
  de corruption ; caractères interdits sous Windows refusés dans les noms ; conflits git sur des noms de fichiers
  inhabituels résolus ; miroir PostgreSQL remis d'aplomb après une transaction annulée, renommage d'un dossier dans
  lui-même refusé, binaire encore référencé par une révision gardé.

## [0.17.0] - 2026-12-21

### Ajouté
- Pastille d'une grande voie dont les longueurs sont de couleurs de difficulté différentes : son liseré passe en
  dégradé de la longueur la plus facile (en bas) à la plus dure (en haut), dans le PDF, le site et l'éditeur ; le fond
  reste blanc.
- Éditeur : sur une grande voie, l'étiquette de chaque longueur (« L2 » et sa cotation) se glisse comme la cotation
  d'une voie ; sa position est enregistrée (`pitch_pos`) et suivie par le PDF et le site. « Cotation : position
  automatique » (touche G) remet aussi les étiquettes des longueurs en place (#79).
- Éditeur : « + Variante de cette voie » (menu ⋯ de la voie) ajoute une variante de la voie choisie (23 → 23b, puis
  23c…), placée après elle ; aucun autre numéro ne bouge. Le suffixe se renomme librement (« 23bis », « 23' »).
- Départ commun depuis n'importe quel point d'une voie (`from: {route: "23", point: 4}`), plus seulement depuis un
  relais : dans l'éditeur, commencer le tracé d'une variante sur un point de la voie d'origine (aimant), ou y glisser
  le premier point d'une voie déjà tracée, ou amener un point de la voie d'origine sur son pied, la fait partir de là ; la partie commune n'est dessinée qu'une fois (PDF, site) et suit les points ajoutés ou retirés avant elle.

### Modifié
- Éditeur : fiche d'une voie plus lisible. Le nom se lit comme un titre ; cotation, longueur et statut tiennent sur une
  ligne (le repli « Plus » disparaît) ; l'interdiction est un lien tant qu'elle est vide. « Grande voie » et « Sur la
  photo » deviennent des cartes dont l'en-tête résume le contenu ; « Nom le long du tracé » est un interrupteur qui
  n'affiche côté (trois boutons), position et taille qu'une fois allumé ; les textes d'aide sont raccourcis.
- Éditeur de secteur : l'onglet « Secteur » est scindé. « Infos » garde nom, approche, orientation, description et
  interdiction ; « PDF » devient un onglet (aperçu, mise en page, illustrations) ; les photos, leur affichage et l'image
  de référence s'ouvrent par le bouton « Photos » sous la photo, dans un panneau par-dessus elle (Échap le ferme).
  Réordonner, ajouter ou supprimer un secteur se fait sur la page du site (un lien y mène).
- Éditeur : « Image de référence » simplifiée. Sans référence, une phrase et « Importer une image » ; avec, le choix
  de la référence et un œil pour la masquer, l'opacité, puis « Caler » en deux boutons (à la main, sur 2 points) et ⟲.
  Libellé, décalages (en % de la photo), taille et rotation passent dans « Réglages précis », replié. Le panneau Photos
  se ferme pendant le calage pour libérer la photo ; la barre d'outils, en bleu, dit quel calage est en cours et
  porte « ✓ Terminer » (ou « Annuler » pour le calage sur 2 points) : on n'est plus coincé dans le mode Caler.

### Corrigé
- Éditeur : masquer les voies (H, ou depuis le panneau Annotations) ne masque plus les annotations de la photo (#80).
- Éditeur : numéroter une voie en variante (« 23bis », « 12' ») ne décale plus les voies suivantes ; si elle quitte
  son propre numéro, les suivantes se resserrent (22, 23, 24, 25 : la 24 devenue 23bis donne 22, 23, 23bis, 24) ; de
  même pour une variante sans sa voie de base (23, 24bis, 25 sans 24 : la 24bis devenue 23bis donne 23, 23bis, 24) (#81).

## [0.16.0] - 2026-12-17

### Ajouté
- Mention discrète « Réalisé avec croquis vX.Y.Z » (version du programme, lien vers le projet) sous les crédits du PDF
  et en pied de page du site.

### Modifié
- Release : les paquets de l'application de bureau construits sont joints même si un système manque (un runner macOS
  jamais attribué privait la release de tous les paquets de bureau en 0.14.0 et 0.15.0).

## [0.15.0] - 2026-12-17

### Ajouté
- **Annoter un secteur chargé** : un onglet **Annotations** liste les marques de la photo (la plus haute en tête) et
  règle celle qui est choisie ; chacune peut être masquée le temps de la séance ou verrouillée (elle ne se choisit plus
  sur la photo). Plusieurs annotations se choisissent d'un coup (`Maj`+clic, `Maj`+glisser un cadre, `Ctrl+A`) et se
  déplacent ensemble ; `Ctrl+D` duplique, `Ctrl+C` / `Ctrl+V` copient d'une photo à l'autre, Avancer / Reculer changent
  l'ordre, les flèches décalent d'un pixel. Un bouton masque les voies, et l'aimant accroche les points aux nœuds des
  voies et aux sommets des autres annotations. Jusqu'à 500 annotations par image (200 avant).
- **Nouvelles marques** : relais posés hors des voies (relais de rappel, arbre, sortie au sommet…, avec les symboles
  des voies et une précision dans la légende) ; chemins en double flèche et en descente en rappel ; couleur et
  épaisseur des chemins, couleur des textes ; zones teintées ou en contour seul, de la couleur voulue (seule la zone
  rouge hachurée reste une zone interdite, signalée dans les avertissements) ; cinq pictogrammes de plus : accès,
  descente, rocher instable, abri, point de vue.
- **Textes des annotations** : choix de la **police**, parmi celles du thème et celles installées sur l'ordinateur
  (copiées dans le site et le PDF à leur création ; le service en ligne s'en tient à celles du thème), gras,
  italique, plusieurs lignes, alignement, fond (étiquette, contour blanc ou aucun, désormais pareil dans l'éditeur,
  le site et le PDF), rotation, et **trait de rappel** de l'étiquette jusqu'à un point de la photo.
- **Styles enregistrés** : les réglages d'une annotation se gardent sous un nom (« Sentier d'accès »,
  « Avertissement »), pour tout le topo ; choisis dans la barre, ils habillent les prochaines annotations, ou
  s'appliquent à une annotation posée.
- **Légende** : un chemin qui porte un libellé, et toute descente en rappel, y figure avec son trait.

## [0.14.0] - 2026-12-17

### Ajouté
- **Bouton Compte** en haut de l'éditeur et de l'accueil (menu ⋯ sur un petit écran) : le compte GitHub ou Codeberg
  de l'appareil d'un coup d'œil (pastille verte et identifiant, ou « Se connecter »), et une fenêtre pour le connecter,
  retrouver ses topos en ligne ou se déconnecter.
- **Recherche du site enrichie** : l'index des voies trouve aussi les mots des descriptions, des avertissements et des
  longueurs (« dalle », « dévers »…), filtre par fourchette de cotation (de 6a+ à 7a), peut ne garder que les grandes
  voies ou les voies sous avertissement, et masquer projets et voies fermées. Un champ de recherche dans l'en-tête de
  chaque page (la loupe sur téléphone) y mène directement.

### Modifié
- **Choix de l'hébergeur plus clair** : trois cartes qui disent ce que chacun permet (GitHub, Codeberg, Mon propre
  serveur), dans Publier comme dans « Ouvrir depuis GitHub ou Codeberg ». Les fenêtres parlent de « sauvegarde » et de
  « page web » plutôt que de dépôts, disent toutes « Se déconnecter », et nomment l'application « croquis » (il restait
  des « topo »).
- **Site web sur téléphone** : le bouton du menu de navigation, ses liens et la loupe de recherche offrent une cible
  tactile d'au moins 44 px.
- **Éditeur de tracé plus cohérent entre le mode normal et le plein écran** : la même barre du bas dans les deux modes
  (‹ voie › aussi en mode normal ; Annuler et Rétablir avec les icônes de l'en-tête en plein écran) ; le zoom est gardé
  au passage d'un mode à l'autre et la vue se recadre en douceur ; le panneau Infos s'ouvre à côté de la photo au lieu
  de la recouvrir, la voie choisie reste visible ; l'outil actif garde son nom quand la place manque.
- **Barre de la voie** : la petite barre qui flottait sur la photo rejoint la barre des outils (une seule barre
  au-dessus de la photo : outils, pastille, nom et cotation de la voie, puis ses actions) ; elle ne cache plus le tracé
  et ne bouge plus avec la vue. La consigne de l'outil passe dans la barre du bas. Barre plus sobre : un seul style de
  bouton (outils en groupe, seul l'outil actif en couleur), type du nœud en un menu, Simplifier… et Départ commun…
  dans le menu **Tracé**.
- **Tracé** : `Retour arrière` retire le dernier point posé ; un seul `Ctrl+Z` après la fin du tracé retire tout le
  tracé (et la voie qu'il a créée) au lieu d'un point à la fois.

### Corrigé
- **Mises à jour faites ailleurs enfin visibles** : le message « Topo mis à jour » dit qui a modifié le topo et mène à
  l'Historique. Il n'était jamais montré pour une récupération faite à l'ouverture de croquis (le cas le plus courant),
  et arrivait jusqu'à une minute en retard. Des versions qui attendent la fin de vos modifications sont signalées par
  une flèche ↓ sur **Publier**, et la fenêtre Publier dit quand croquis a vérifié pour la dernière fois.
- **Ctrl+Z juste après un tracé** : le curseur posé dans le nom de la nouvelle voie n'empêche plus d'annuler le tracé.
- **Échap en plein écran** : il referme d'abord le panneau Infos (comme le bouton Retour d'Android) au lieu de
  désélectionner la voie.

## [0.13.0] - 2026-12-17

### Corrigé
- Hébergement : les fichiers publiés sont diffusés sans être entièrement chargés en mémoire, les membres sont vérifiés avant d'initialiser un espace, les écritures concurrentes respectent le quota et les binaires rejetés ne laissent plus de stockage orphelin.
- Images : le cache reprend toujours l'empreinte réelle du fichier source, même si une image remplacée conserve sa taille et ses dates.

### Ajouté
- **Travail à plusieurs** : quand un dépôt des données est relié (« Publier »), l'éditeur récupère tout seul, toutes
  les deux minutes tant qu'il est ouvert, les versions envoyées par les autres, les fusionne et met les pages ouvertes à
  jour, avec un message. Rien n'est envoyé ; la fusion attend qu'aucune modification ne soit en cours, et un conflit ne
  change rien : le bouton « Publier » porte un « ! » et propose de choisir quoi garder.

### Modifié
- Publier le site : si quelqu'un d'autre publie au même moment, la publication repart de la version en ligne
  (jusqu'à 3 essais, sans jamais l'écraser) au lieu de demander de la relancer.
- Service hébergé : l’accueil présente les espaces en cartes avec les rôles, les portées d’accès et des raccourcis; l’état sans espace indique comment recevoir une invitation.
- Éditeur mobile : le panneau des voies et réglages se replie sans laisser son contenu déborder sur la photo; le bouton indique clairement l’action et l’état.
- Éditeur : sur tablette ou dans une fenêtre étroite, « À enregistrer » et « Envoi… » restent écrits dans l'en-tête ; les mises à jour reçues d'ailleurs restent signalées plus longtemps.
- Éditeur : sur les téléphones étroits, la barre d'actions reste sur une ligne sans sacrifier le menu principal.
- **Nouveau logo** : une falaise, une voie et son relais, pour l'application de bureau, Android, l'en-tête de l'éditeur
  et l'icône de l'onglet. L'en-tête et le titre des onglets disent désormais « Croquis ». `Croquis.exe` (Windows) porte
  enfin une icône, et la notification Android reprend le nouveau dessin.

## [0.12.0] - 2026-12-16

### Modifié
- **topo s'appelle désormais croquis.** La commande devient `croquis` (`croquis build`, `croquis serve`…),
  l'application de bureau `croquis-desktop` (fenêtre « Croquis », `Croquis.app`, `Croquis.exe`), le service hébergé
  `croquis-host`, l'application Android « Croquis » ; archives `croquis_<version>_…`, paquets et APK `croquis-…`,
  images `ghcr.io/puppetmaster/croquis` et `croquis-host`. Rien ne change pour les topos eux-mêmes : un **topo** reste le
  document, avec son `topo.yaml`. L'ancien nom marche encore : `topo` dans le paquet Arch et l'image Docker, `./cmd/topo`
  pour les workflows de publication déjà installés, et l'application Android se met à jour par-dessus l'ancienne.
- Arch Linux : le paquet `croquis` remplace `topos` dans le dépôt pacman `[topos]` (inchangé) ; `pacman -Syu` propose
  le remplacement.

### Corrigé
- Application de bureau et accueil de `croquis serve` : la **connexion à GitHub** depuis « Ouvrir depuis GitHub ou
  Codeberg » arrêtait l'application au moment où le compte était connecté (il fallait la relancer, connectée).

## [0.11.0] - 2026-12-16

### Ajouté
- PDF **pour une imprimerie** : `topo build --print` produit, dans `build/print/`, les pages intérieures (fond perdu
  de 3 mm, marge de reliure côté dos, numéros côté extérieur, un seul format, nombre de pages pair, images en haute
  définition) et la couverture à plat pour une reliure dos carré collé (4e de couverture, dos avec le titre, 1re),
  avec un récapitulatif à transmettre à l'imprimeur. Le dos est estimé d'après le nombre de feuilles (`--paper`) ou
  donné (`--spine`). `--pdfx` ajoute une version PDF/X-4 en CMJN (FOGRA39) avec Ghostscript. Voir
  [Faire imprimer le topo](docs/guide/impression.md).
- **Couvertures composées** dans l'éditeur (« Composer… », pages Informations du topo et de chaque site) : image
  cadrée en la glissant, textes posés librement (glissés, élargis par leur poignée), police, taille, gras, italique,
  alignement, couleur, contour et ombre ; formes et dessins (rectangle, ellipse, trait, flèche, crayon à main levée),
  derrière ou devant les textes, avec annuler et rétablir ; images posées (logo, photo) et choix de l'image de fond
  depuis la fenêtre ; alignement sur la page ou entre plusieurs éléments choisis, aimant au centre de la page. Les polices sont celles du thème et celles installées sur l'ordinateur (pas
  sur le service hébergé) ; l'aperçu utilise les mêmes fichiers que le PDF, qui les copie à côté de son gabarit. Clé
  `cover_design:` de `topo.yaml` et `site.yaml` (voir le format).
- PDF : la **couverture d'un site ouvre ce site** dans le topo complet (une page pleine avant sa présentation) ; elle
  servait seulement au PDF du site seul.
- Éditeur : menu Aperçu ▾, « **Pour l'imprimerie…** » prépare ces fichiers (papier des pages intérieures choisi dans une liste, dos calculé ou donné par l'imprimeur, PDF/X-4 au choix), affiche le récapitulatif et
  les télécharge dans une archive zip, sans rien écrire dans le topo ni le publier avec la page web.
- **Dépôt pacman** `topos` pour Arch Linux, signé avec GPG et mis à jour à chaque version : `pacman -Syu` installe
  et met à jour l'application et la commande (voir `desktop/README.md`).

### Modifié
- **Format des fichiers 2** : un topo qui a une couverture composée (`cover_design:`) passe au format 2 (écrit par
  l'éditeur dans `topo.yaml`, ou `library.yaml` pour un site de bibliothèque) ; les versions précédentes de topo le
  refusent avec un message clair. Les autres topos restent au format 1.
- PDF : **rien n'est plus écrit sur une image de couverture** (titre, auteurs, date) : elle est imprimée telle quelle,
  les textes se composent dans l'éditeur. `cover_title` n'a plus d'effet. Le PDF d'un site sans couverture a une
  couverture générée (ses photos et son nom) au lieu de sa vignette sans titre.
- Paquet Arch Linux : Ghostscript en dépendance facultative (`ghostscript`), pour le PDF/X-4 de l'imprimerie.

## [0.10.0] - 2026-12-15

### Ajouté
- PDF : une image de page **au milieu** (`{petite milieu}`, bouton ◎ de l'éditeur) est **entourée par le texte** :
  trois lignes au-dessus, une colonne de chaque côté, puis toute la largeur dessous. Un texte trop court pour remplir
  les deux côtés l'habille à droite ; sur le site web, elle est centrée.
- PDF : une image petite ou moyenne, à gauche ou à droite dans une page libre, est **habillée par le texte** comme dans
  un journal : le texte coule le long de l'image puis reprend toute la largeur dessous. Le gabarit embarque le paquet
  Typst meander (et hy-dro-gen pour la césure), sous licence MIT, dans `themes/default/typst/vendor/` ; les fichiers
  Typst d'un thème gardent désormais leurs sous-dossiers.
- PDF : les **illustrations des secteurs sont habillées par la liste des voies**. Une illustration plus large qu'une
  colonne, quand la liste est plus haute qu'elle, se pose en haut de la page : les premières voies la longent (sur une
  ou deux colonnes), les suivantes reprennent toute la largeur dessous ; une fiche de voie ne se coupe jamais. Nouveau
  réglage **côté** (`side: left`, à droite par défaut) : il vaut aussi pour une illustration posée dans une colonne ou à
  côté de la liste.
- **Ouvrir depuis GitHub ou Codeberg** devient un assistant : il connecte le compte (GitHub, Codeberg, autre Forgejo ou
  Gitea) sans quitter la fenêtre, puis liste les **topos** du compte, et non plus tous ses dépôts : chaque dépôt des
  données avec son site (dépôt et adresse en ligne), les sites des topos d'une bibliothèque ; un topo déjà copié sur
  l'appareil s'ouvre directement. Le même assistant sur l'accueil et dans « Mes topos ».
- Application **Android** : le dossier choisi devient le dossier des topos ; le menu « Mes topos » passe d'un topo à
  l'autre et crée un nouveau topo ou une bibliothèque, sans relancer l'application. Un dossier vide reçoit un premier
  topo ; un topo ou une bibliothèque choisi avec une version précédente s'ouvre comme avant.
- Application **Android** : git est embarqué. « Ouvrir depuis GitHub ou Codeberg », l'historique, la publication
  des données et le travail à plusieurs y marchent comme sur l'ordinateur.
- **Dossier des topos** (`~/Topos` par défaut, `topo serve --root`) : son contenu est listé dans l'accueil et « Mes
  topos », les nouveaux topos et les copies s'y rangent d'après leur titre ; sur le réseau, création et ouverture
  limitées à ce dossier.
- **Accueil commun** à l'application de bureau et à `topo serve` sans dossier : nouveau topo, ouvrir depuis GitHub ou
  Codeberg, ouvrir un dossier, nouvelle bibliothèque, dossiers récents ; « Mes topos › Accueil » y revient.
- Topo neuf : carte **Premiers pas** (photo, tracé, accès, informations, publication), cochée toute seule ; erreurs de
  construction dites en clair, avec un lien vers le secteur à corriger.
- **Se connecter à Codeberg** sans jeton à créer (OAuth avec PKCE, retour sur l'éditeur, renouvellement automatique),
  quand l'application « topo » est enregistrée sur Codeberg ; le jeton collé reste possible.
- Publier : en cas de conflit, **choisir les versions à garder** (deux versions côte à côte, fichier par fichier), puis
  fusion, envoi et publication ; le lien du site est proposé dès son envoi.
- Éditeur : menu **Mes topos** dans l'en-tête, dans tous les modes, pour passer d'un dossier ou d'un espace à
  l'autre : dossiers récents (partagés entre l'application et `topo serve`), ouvrir un dossier, ouvrir depuis GitHub ou
  Codeberg, nouveau topo (dossier à part, ou dans la bibliothèque ouverte), nouvelle bibliothèque ; `topo serve` change de dossier sans redémarrer (sur la machine seulement pour un
  chemin tapé) ; service hébergé : les espaces du compte.
- Service hébergé : **créer un espace depuis un dépôt** (page Administration) : copie https d'un hôte public, jeton
  facultatif jamais gardé, contenu vérifié puis chargé dans l'espace.
- Publier sur **Codeberg** : le site est envoyé directement à git-pages (le nouveau serveur de Codeberg Pages, seul
  ouvert aux comptes récents), en plus de la branche `pages` ; aucun webhook ni réglage à faire sur Codeberg.
- **Ouvrir un topo depuis GitHub ou Codeberg** : `topo clone <compte/dépôt | adresse> [dossier]`, et « Ouvrir
  depuis GitHub ou Codeberg… » dans l'application de bureau (accueil, menu Fichier) : copie du dépôt des données avec
  le compte connecté (dépôts privés compris), vérifiée (topo ou bibliothèque), puis ouverte ; « Publier » y continue
  sur les mêmes dépôts.
- Assistant « Publier », Options : **« Utiliser un dépôt existant… »** pour les données et pour le site (liste des
  dépôts du compte, GitHub ou Forgejo). Des données déjà présentes dans le dépôt sont réunies avec celles du dossier
  si elles ne se contredisent pas ; sinon rien ne change et l'assistant propose un autre dépôt.
- **Version du format des fichiers** : clé `format:` à la racine de `topo.yaml` et de `library.yaml` (absente : 1).
  Un topo d'un format plus récent est refusé avec un message clair (« mettez topo à jour ») au lieu d'une erreur sur
  une clé inconnue ; les fichiers créés par topo portent `format: 1` ; `topo version` affiche le format lu.
  Référence complète du modèle de données, clé par clé : `docs/format.md`.
- Application **Android** (`android/`, téléphones et tablettes arm64, Android 11 ou plus) : l'éditeur et Typst
  embarqués dans un APK, sans Termux. Le dossier des topos est choisi dans la mémoire du téléphone (un dossier vide
  devient une bibliothèque) ; photos par le sélecteur d'Android, PDF enregistrés dans Téléchargements. APK construit
  sur la tablette sous Termux (`task android:install`, sans Gradle) ou par le workflow `android-release`.
- `topo serve --app` (utilisé par l'application) : jeton exigé même sur 127.0.0.1, ligne `TOPO_READY <adresse>`.
  `topo serve` s'arrête aussi proprement sur SIGTERM (dernière version de l'historique comprise).
- Éditeur de secteur, **plein écran** (`E` ou bouton) : la photo seule, une barre pour changer de voie (◀ ▶),
  annuler / rétablir, et un panneau **Infos** par-dessus la photo pour remplir la fiche de la voie.
- **Stylet** : la paume est ignorée ; dès qu'un stylet est vu, le doigt déplace et zoome la photo ; gomme = retirer
  un point, bouton latéral = clic droit. Outil Tracer : **glisser le stylet trace la voie à main levée**, simplifiée
  en points ordinaires au lever.
- Écran tactile : bouton **Multi** (sélection de plusieurs nœuds sans `Ctrl` : toucher ajoute ou retire, glisser
  encadre) et **pavé de cotation** sous le champ (chiffre, lettre, signe dans l'échelle du topo, cotations déjà
  utilisées dans le secteur).
- Application Android : **Retour** ferme d'abord ce qui est ouvert (menu, boîte, panneau, outil, sélection, plein
  écran) avant de quitter la page.
- Éditeur : bouton **Publier** sur GitHub, un assistant guidé de bout en bout. Connexion au compte une fois, par code
  (sans clé SSH ni jeton à copier) ; ensuite un seul bouton sauvegarde les données dans un dépôt privé (modifications
  faites ailleurs récupérées et fusionnées) et met le site en ligne sur GitHub Pages, dépôts créés et nommés par topo,
  jusqu'à « C'est en ligne ! ». Chaque échec propose son remède (se reconnecter, installer git, publier sans le PDF,
  erreurs du topo listées avant de publier, connexion à Internet, conflit). Pastille sur le bouton : modifications
  pas encore publiées. Option « Publication automatique à plusieurs » : workflow GitHub Actions écrit dans le dépôt
  des données, clé de déploiement limitée au dépôt du site, sans jeton personnel.
- Éditeur : **Publier** aussi sur **Codeberg** (données dans un dépôt privé, site sur Codeberg Pages) et sur toute
  instance **Forgejo** ou **Gitea** (sauvegarde des données), connectée par un jeton créé sur l'hébergeur.

### Modifié
- Éditeur de pages : une image choisie a **sa propre barre**, à la place de celle du texte (sur téléphone, un panneau
  en bas de l'écran) : Taille et Position nommées, positions en petits schémas, légende modifiable sur place, Monter,
  Descendre, Retirer en toutes lettres. Barre de texte d'une seule rangée (« Markdown », icône de plein écran) ; sur
  téléphone, un menu des pages en haut et la feuille sur toute la largeur.
- Éditeur sur téléphone : en-tête sur une seule ligne, sites en une carte par ligne, curseurs d'Apparence lisibles.
- PDF : les **pages libres** (histoire…) sont sur **une seule colonne**, comme dans l'éditeur, et non plus deux ; lignes
  de 170 mm au plus, centrées.
- PDF en paysage : **rotation automatique des pages**. Seules les pages des secteurs restent en paysage ; couverture,
  présentation et crédits, table des sites, ouverture de chaque site, pages libres et index passent en portrait
  (`pdf.portrait` du thème, désormais complet par défaut ; nouveaux types `intro` et `site`). Dans l'Apparence, une
  seule case « Rotation automatique des pages » remplace les cases par type de page ; décochée, tout reste en paysage
  (`portrait: []`, enfin enregistré : une liste vide retirait la clé).
- Éditeur : les illustrations d'un secteur ont **trois réglages**, les mêmes dans la section Illustrations et dans
  l'aperçu du PDF : **où** (avec les voies, page à part, hors du PDF), **taille** (un curseur au pour cent près,
  « colonne » par défaut) et **côté**. Le choix « après la voie N » disparaît ; un
  ancien « après la voie N » est signalé, avec un bouton pour le retirer.
- Éditeur : fiche d'une voie plus claire. Une ligne d'en-tête (‹ Voies, voie précédente et suivante, ⋯) ; le
  numéro et le nom, modifiables, servent de titre ; statut, longueur et interdiction dans un repli « Plus », ouvert
  d'office si l'un est rempli. Sur écran tactile, le pavé de cotation ne s'ouvre qu'en touchant le champ, en cases
  régulières, le choix en cours en contour.
- Éditeur : le plein écran d'un secteur devient une icône dans le coin de la photo (elle y reste pour en sortir) ; la
  barre sous la photo ne garde que le zoom.
- Éditeur : barre du texte (pages, descriptions) réduite aux mises en forme courantes, le reste (sous-titre, citation,
  alignement…) dans un menu ⋯ ; grand titre seulement sur l'onglet principal d'un topo ou d'un site ; aides de champs
  secondaires en infobulle ; le ⋯ d'une carte seule passe dans le coin de la photo ; panneau des voies un peu plus bas
  sur tablette en hauteur et téléphone, pour une photo plus grande.
- Éditeur : sur téléphone, les outils de la photo tiennent sur une ligne (seul l'outil actif garde son nom) ;
  l'assistant Publier propose l'hébergeur en un bouton (GitHub, Codeberg, autre) ; Apparence ne montre
  « réinitialiser » qu'à côté d'un réglage modifié ; écarts réguliers entre les blocs des pages.
- Éditeur : **finitions visuelles**. La police manuscrite ne sert plus qu'au grand titre de la page (et au tracé des
  voies) ; les boutons d'ajout (« + Secteur », « + Voie »…) passent en contour, Publier restant le seul bouton plein ;
  les sites de la page Topo prennent le format des cartes de secteur ; la barre d'avancement ne reste que tant qu'il
  y a des voies à tracer.
- Éditeur : **pages Topo et Site allégées**. « Premiers pas » tient sur une ligne (avancement et prochaine étape,
  la liste se déplie) ; « Convertir en bibliothèque… » passe dans le menu ⋯ du topo ; les chiffres tiennent sur une
  ligne sous le titre ; plus de « Site 1 sur 1 », « Secteur 1 sur 2 », d'étiquettes en capitales sur les cartes ni de
  phrases d'aide permanentes ; une erreur de construction tient sur une ligne, détail à déplier.
- Éditeur : **en-tête allégé**, sur une seule barre. Le fil d'Ariane y entre, sans répéter le dossier ouvert ni
  l'onglet actif ; Topos | Sites n'apparaît que dans une bibliothèque ; **Publier** est un bouton plein, avec son
  texte, même sur téléphone ; Historique et Aide passent dans un menu ⋯ ; « Mes topos » prend une icône de dossier.
- « Ouvrir depuis GitHub ou Codeberg » n'est proposé que si `git` est installé.
- Documentation réorganisée et réécrite : un README court (installer, premier topo, vocabulaire, commandes) et des
  guides dans `docs/guide/` (éditeur, PDF et page web, bibliothèques, publication, publication manuelle, sécurité,
  service hébergé) ; README des applications de bureau et Android et CONTRIBUTING réécrits ;
  passages périmés corrigés (enregistrement automatique, Publier sur plusieurs hébergeurs, onglets Pages, licence
  d'Open Sans) ; `topo help` cite `--site-pdf`.
- Éditeur ouvert par un lien avec jeton depuis une autre application (téléphone) : le cookie d'accès suit (page qui
  repart vers l'éditeur au lieu d'une redirection HTTP).
- Site web, section **Accès** (parking, pied de la falaise, position du site) : une ligne compacte par point
  (coordonnées copiées d'un toucher, bouton « Itinéraire », menu ⋯ pour les autres cartes), section repliable,
  fermée sur téléphone.
- Mémoire des images adaptée à la machine : budget au quart de la mémoire disponible, redimensionnement en flux
  (identique au bit près, 2 à 3 fois moins de mémoire), mémoire rendue au système après les calculs. Un téléphone
  ouvre les plus gros secteurs sans que Termux soit tué. `TOPO_IMG_WORKERS` et `TOPO_IMG_BUDGET_MB` forcent les valeurs.
- Éditeur : photos jamais servies en pleine résolution (paliers de 320 à 4096 px, la photo du secteur monte de
  palier au zoom) ; zoom fluide sur appareil lent (tracés redessinés une fois le geste posé).
- Éditeur : la surveillance des fichiers ralentit au repos (toutes les 5 s au lieu de 500 ms quand aucune page ne
  sert l'éditeur, réveillée à la première requête) ; une page de secteur ouverte ne relit plus le secteur entier
  toutes les 4 s (réponse vide s'il n'a pas changé) et la vérification du topo n'est plus refaite à chaque lecture
  (lecture d'un secteur : de 20 à 45 ms à 3 ms sur un topo de 180 voies). Tracé au stylet et survol de l'outil
  Tracer sans redessiner toutes les voies.
- Éditeur : en-tête rangé. Groupes séparés par un filet (édition, historique, aperçu, publication, aide), boutons de
  même aspect (désactivés estompés, sans tirets), bouton « PDF » accolé au menu « Aperçu », bouton **Publier** dédié,
  niveaux du fil d'Ariane plus discrets.
- Application de bureau (Linux, Windows) : barre de menu masquable (Affichage › Masquer la barre de menu, ou
  Ctrl+Maj+M, qui la rétablit aussi ; bouton dans l'aide) ; le choix est retenu d'un lancement à l'autre.

### Retiré
- Éditeur : réglages manuels de publication (adresse git, branche). La clé `publish:` de `topo.yaml` et les tâches
  `publish:pages` / `publish:rsync` restent.

### Corrigé
- Éditeur : un tracé réduit à un seul point (points supprimés un à un) partait à l'enregistrement automatique au
  lieu du dernier tracé valide ; `topo check` le signalait ensuite (« doit contenir au moins 2 points »).
- PDF : avec la couverture en portrait, l'aperçu d'une page libre ou d'un secteur s'ouvrait sur une page blanche.
- Application Android : l'application se fermait quand elle passait en arrière-plan (navigateur ouvert pour se
  connecter à GitHub ou Codeberg) et la connexion n'aboutissait jamais. Un service au premier plan (notification
  « Topo est ouvert ») la garde en vie ; l'éditeur survit à la fenêtre ; un plantage s'affiche au lancement suivant.
- Accueil : le lien « Changer… » du dossier des topos s'affichait en « [object HTMLButtonElement] ».
- Application Android : les noms de domaine n'étaient pas résolus (ni `/etc/resolv.conf` ni résolveur pour un
  programme Go sans cgo) : publier ou se connecter à GitHub et Codeberg échouait. L'application transmet les serveurs
  DNS du réseau actif.
- Sécurité : Go 1.27.5 et golang.org/x/net 0.64.0 (failles GO-2026-7049, GO-2026-7051 et GO-2026-7052 de `net/http`
  et HTTP/2, plus `encoding/json` et `mime/multipart`), qui touchent `topo serve` et l'application de bureau.
- Outil Tracer : toucher le numéro, le nom ou la cotation d'une autre voie en traçant ne change plus de voie par
  accident (`Alt` / `Ctrl` + clic, la liste ou ◀ ▶ pour changer).
- Android (Termux) : l'écriture d'un fichier tuait `topo` (appel système `fchmodat2` interdit) ; plein écran du
  secteur : la photo ne s'affichait pas (page noire).


## [0.9.1] - 2026-12-03

### Ajouté
- Pages des sites : placement libre des images. Taille (petite, moyenne, grande) et position (gauche, centre, droite)
  par image, écrites `![légende](images/x.jpg){moyenne droite}` ; une image petite ou moyenne à gauche ou à droite a le
  texte qui suit à côté d'elle (site web : il l'entoure ; PDF : les paragraphes suivants se posent à côté, autant que la
  hauteur de l'image en porte). Éditeur visuel : barre de l'image (taille, position, monter, descendre, légende,
  retirer) et glisser-déposer entre deux blocs. Sans réglage, rendu inchangé.

### Modifié
- Éditeur, fiche du site : la description s'écrit avec le même éditeur que les pages (mode visuel sur une feuille,
  « Mode avancé » pour le Markdown, alignements, plein écran) ; elle reste enregistrée avec la fiche (annuler compris).
  Lecture seule pour un topo à l'ancien format.

## [0.9.0] - 2026-12-03

### Corrigé
- PDF : les listes numérotées, les citations (`> …`), les séparateurs (`---`) et les blocs de code des textes sortaient
  comme du texte brut ; un paragraphe commençant par « 1\\. » (pas une liste) devenait une liste numérotée.
- Éditeur visuel : une liste créée dans un paragraphe vide (Chromium la plaçait DANS le paragraphe) en sort ;
  aligner ou réécrire le texte d'après ne touche plus la liste.
- Éditeur de pages : « Insérer une image… » › « Envoyer une image… » refusait tout fichier (« type d'envoi
  inconnu »), quel que soit son format. L'image est maintenant rangée dans le dossier images/ du site et insérée
  dans la page (JPEG, PNG, WebP ou GIF).
- Aperçu Markdown de l'éditeur : un caractère échappé (« \\* ») s'affichait avec sa barre oblique.
- Application de bureau (Linux, Windows) : Retour arrière n'effaçait rien dans les champs, et Ctrl+Z, Ctrl+X,
  Ctrl+C, Ctrl+V et Ctrl+A étaient pris par le menu Édition de Wails (actions vides ou détournées) avant la page.
  Ce menu n'est plus ajouté que sur macOS, où il fait marcher Cmd+C et Cmd+V.
- Éditeur, pages des sites : si la page était modifiée ailleurs pendant l'écriture, « Fermer » perdait le texte sans
  rien dire. Un bandeau propose maintenant « Garder ma version » ou « Reprendre la version du disque », et la fenêtre
  ne se ferme plus sur un texte non enregistré sans le demander. Ctrl+S enregistre la page (au lieu d'ouvrir
  « Enregistrer la page » du navigateur).
- PDF : la dernière ligne des ouvreurs pouvait partir seule sur une page (légende du panorama de présentation
  oubliée dans le calcul de sa taille).
- PDF d'un topo à un seul site : le bloc « Itinéraire vers le site » (code QR) partait seul sur une page quand la
  table des secteurs remplissait la sienne ; il prend maintenant la place libre de la dernière colonne de la table.
- PDF : une disposition choisie (« Photo dessus », « Photo à gauche », « Photo à droite ») était ignorée en silence
  quand la liste des voies était trop longue pour tenir sur la page de la photo (le secteur passait en « Deux
  pages »). Elle est maintenant respectée : la liste commence à côté de la photo (ou dessous) et continue sur une page
  « (suite) ». Si la photo devait y être trop petite, l'aperçu de l'éditeur dit que la disposition ne tient pas.

### Modifié
- Éditeur de textes, mode visuel : on écrit sur une feuille claire (la page, comme dans le PDF) posée sur un fond, dont
  les bords se voient quel que soit le thème de l'éditeur ; en plein écran, la feuille occupe toute la hauteur.
- PDF : une liste de voies courte à côté d'une illustration ne reste plus tassée en haut de sa colonne : le texte
  grossit (jusqu'à +30 %) tant que tout tient sur la page, et une colonne de voies plus courte que sa voisine écarte
  ses entrées pour finir à la même hauteur.
- Site : l'orientation d'un site s'affiche en rose des vents (directions de ses secteurs colorées, plus foncées
  quand plusieurs secteurs y font face), avec la liste des directions en clair (« SE » et « Sud-Est » regroupés) et
  « Indiquée pour 5 secteur(s) sur 14 » quand elle manque à certains ; une petite rose précède l'orientation d'un
  secteur. Les orientations non reconnues (« variable ») restent en texte.
- Site : le secteur précédent et le suivant sont aussi en haut de la page d'un secteur, sur la ligne du titre (sous le
  titre sur un téléphone) : plus besoin de descendre tout en bas pour passer au secteur suivant.
- PDF : une illustration sans `width` prend la largeur d'une colonne de la liste (au lieu de 40 % de la page), et une
  largeur proche d'une colonne (42 à 54 %) y est aimantée : l'illustration remplit sa colonne. Bouton « Colonne »
  dans la barre de l'aperçu (« Mise en page PDF »). Une illustration qui termine une colonne de la liste est centrée
  en hauteur dans la place qui reste en bas de la colonne ; à côté de la liste, la colonne d'illustrations est centrée
  en hauteur.
- Éditeur, groupe PDF de l'onglet Secteur : la mise en page se choisit en vignettes qui montrent la page (« Auto »,
  « Photo dessus », « Photo à gauche », « Photo à droite », « Deux pages », et pour plusieurs photos « Photo 1 et la
  liste », « Côte à côte », « Une page par photo », avec le côté de chaque photo) ; les sauts de page sont des
  étiquettes (× pour en retirer un, « + Saut de page avant… » pour en poser un). Les mêmes vignettes sont dans la
  fenêtre « Mise en page PDF ». Nouvelle valeur `pdf_layout: above` (photo au-dessus de la liste) ; `compact` reste
  lu mais n'est plus proposé. Avec `together`, la rangée de photos prend le côté de la première photo.
- Éditeur, groupe PDF : en tête, l'aperçu des pages du PDF du secteur (recalculé après chaque enregistrement, grisé en
  attendant) ; un clic ouvre « Mise en page PDF ». Les illustrations déplacées faute de place y sont signalées.
- Éditeur, panneau Illustrations : seulement l'image, la légende et le crédit, avec l'emplacement dans le PDF en clair
  (« après la voie 3 · largeur 40 % », « Ne tient pas avec la liste » si elle a été déplacée) et « Placer dans
  l'aperçu », qui ouvre l'aperçu avec l'illustration choisie. Les menus d'emplacement et le curseur de largeur ne sont
  plus dans le formulaire : tout se règle à la souris dans l'aperçu.
- Éditeur : un secteur ou un site modifié ailleurs (autre onglet, fichier changé à la main) se met à jour tout
  seul quand rien n'est en attente d'enregistrement ; la bannière de conflit ne s'affiche plus que si vos propres
  modifications sont en jeu. Les changements arrivent aussitôt (flux d'événements), sans attendre le sondage.

### Ajouté
- Textes (pages des sites, introduction, descriptions) : passages alignés, `::: center` (ou `right`, `justify`,
  `left`) … `:::`, sur le site web et dans le PDF. Éditeur visuel : boutons « Aligner à gauche », « Centrer »,
  « Aligner à droite », « Justifier » (sur le bloc du curseur ou les blocs sélectionnés ; un nouveau paragraphe garde
  l'alignement) ; en mode avancé, la syntaxe se voit et l'aperçu l'applique.
- Éditeur de textes (pages des sites, introduction) : on écrit directement dans le texte mis en forme, comme dans un
  traitement de texte (gras, italique, titre, sous-titre, listes, citation, lien, séparateur, image avec sa légende,
  annuler / rétablir ; Ctrl+B, Ctrl+I, Ctrl+K). « Mode avancé » montre les symboles Markdown avec l'aperçu à côté ; le
  choix se garde. Le fichier reste du Markdown, réécrit dans le sous-ensemble que le site et le PDF affichent
  (aller-retour vérifié par les tests) ; un collage n'apporte que le texte.
- Éditeur : onglet « Pages » d'un site. Liste des pages à gauche (créer, ordonner par glisser-déposer, supprimer),
  page choisie en pleine largeur avec texte et aperçu côte à côte (défilement lié), boutons Titre / Sous-titre,
  image, nombre de mots et plein écran ; enregistrement automatique, Ctrl+S, conflit sans perte de texte ; aperçu PDF
  de la page seule (périmètre `page:<site>/<page>`, texte en cours compris). Elle remplace la fenêtre « Écrire… » de
  la fiche du site. Onglet « Pages » du topo : son introduction, traitée comme une page (même éditeur,
  enregistrement automatique, conflit, aperçu PDF des premières pages), toujours en tête, puis les pages de ses
  sites ; la fiche du topo n'en montre plus que le début, avec le lien.
- Site en construction : `draft: true` dans `site.yaml` (case « Site en construction » de la fiche du site). Le site
  web et les PDF publiés le nomment, grisé et sans lien, avec la mention « En construction », sans aucune de ses
  pages ; l'aperçu de l'éditeur le montre en entier.
- Éditeur, onglet Secteur : le champ « Interdiction / avertissement du secteur » est en vue sous la description (il
  était replié dans « Plus d'options »).
- PDF en paysage : `pdf.portrait` (thème) met la couverture, les pages des sites, la table des secteurs et/ou l'index
  des voies en vraies pages portrait au milieu du document (texte droit à l'écran, l'imprimante tourne la feuille) ;
  leur contenu continue sur autant de pages portrait qu'il faut. Réglable dans l'onglet Apparence (« Pages en
  portrait »). La table des secteurs y passe sur deux colonnes.
- Éditeur : bouton « Choisir sur la carte… » pour la position du site, le parking et le pied de la falaise. Une carte
  OpenStreetMap s'ouvre (glisser, molette ou + / −, clavier) ; un clic pose le repère, les autres points connus du site
  s'affichent en gris. Les tuiles ne sont chargées qu'à l'ouverture de la carte (seule origine externe autorisée par
  la politique de sécurité de l'éditeur) ; hors ligne, la carte le dit et la saisie manuelle reste possible.
- Éditeur, onglet Secteur : l'orientation se choisit sur une rose des vents (clic ou clavier, plusieurs directions
  possibles : « SE, S »). Le champ texte reste libre ; la rose suit ce qu'il contient (même lecture que le site) et
  signale une orientation non reconnue (« variable »), affichée telle quelle sur le site.
- Thème : `pdf.illustration_corners`, rayon des coins des illustrations en mm (0 à 8 ; 0, le défaut : coins carrés),
  appliqué au PDF et au site ; réglable dans l'onglet Apparence (« Coins des illustrations », bouton « Comme les
  photos »).
- Format : une voie peut être tracée sur plusieurs photos de son secteur (`lines:`, un tracé par autre photo, en plus
  de `line`) ; `topo check` les vérifie, l'API de l'éditeur les lit et les écrit. Le PDF et le site dessinent sur
  chaque photo le tracé que chaque voie y a (départs communs compris). Éditeur : la voie choisie le reste quand on
  change de photo ; « Tracer aussi sur cette photo » (ou l'outil Tracer) lui ajoute un tracé sur la photo affichée,
  la liste indique les photos où chaque voie est tracée.
- PDF, secteur à plusieurs photos : `pdf_photos: together` (photos côte à côte au-dessus de toute la liste) ou `each`
  (une partie par photo avec ses voies) ; `pdf_side: left | right` sur une photo la pose de ce côté de sa liste.
  `topo check` les vérifie. Éditeur : menu « Plusieurs photos » et côté de chaque photo dans le groupe PDF de l'onglet
  Secteur, et dans la fenêtre « Mise en page PDF » (aperçu recalculé, annulable).
- Thèmes, styles du PDF : trois styles embarqués, Classique (`default`), Sobre (`sobre`, pensé pour l'impression) et Compact (`compact`, plus de voies par page), à choisir dans l'onglet Apparence ou par `theme:` ; un thème local en part par la clé `base`. Nouvelle section `pdf:` de `theme.yaml` : échelle des textes et des espacements (`scale`), marges (`margin`), coins des photos (`corners`), style des titres (`titles` : `rule`, `plain`, `band`) et pied de page (`footer` : `pages`, `number`, `none`), réglables dans l'onglet Apparence (carte « Mise en page du PDF », avec aperçu).
- Expérimental : `topo-host`, binaire séparé pour héberger des topos (PostgreSQL, photos en S3, plusieurs
  instances synchronisées) ; voir `docs/hebergement.md`. `topo` reste entièrement autonome et n'embarque rien de
  ce mode. Comptes sur invitation, rôles (propriétaire, administrateur, éditeur, lecteur ; par espace, topo ou
  site), un sous-domaine par espace, modifications et présence des autres personnes poussées en direct, publication des sites
  (file de tâches, domaines propres), recherche dans les espaces, quotas, page d'administration, santé, métriques
  et sauvegarde.
- Images Docker `ghcr.io/puppetmaster/topo` et `ghcr.io/puppetmaster/topo-host` (multi-architectures, Typst
  inclus), publiées à chaque version ; exemple de déploiement avec Caddy (`deploy/production/`).
- Développement : `task host:dev` et `task docker:dev` (`compose.yaml`) lancent un service hébergé complet avec des
  comptes d'essai.

### Ajouté
- PDF : sauts de page de la liste accrochés aux voies, `page_breaks: ["N", …]` dans le secteur (la liste change de page avant ces voies) ; `topo check` les vérifie ; champ dans l'éditeur (groupe PDF de l'onglet Secteur) et dans le JSON de l'API.
- Éditeur : bouton « Mise en page PDF… » dans l'onglet Secteur : pages du secteur rendues seules, avec le cadre de chaque bloc (titre, description, photos, liste des voies, illustrations) ; le gabarit PDF pose des repères de position `<topo-el>` (rendu inchangé), dont un par voie de la liste.
- Éditeur, mise en page PDF à la souris : on glisse une illustration sur le bas d'une voie, sur la liste, ou sur « Page à part » / « Hors du PDF » ; poignées de coin, curseur ou flèches pour sa largeur ; « couper ici » entre deux voies pour un saut de page. Chaque geste a son équivalent dans la barre, s'enregistre (annulable) et recalcule l'aperçu ; les photos ne bougent jamais.

### Modifié
- PDF, illustrations : deux réglages seulement, `place` (`auto` avec la liste, `page`, `none`, avec `route` pour suivre une voie) et `width` (largeur voulue, 10 à 100 % de la page, 40 par défaut). Une seule règle de placement : dans les colonnes de la liste, sinon à côté (la liste se resserre), sinon dessous, sinon page d'illustrations. Une illustration ancrée à une voie peut maintenant passer à côté de la liste : réduire sa largeur la ramène vers la liste et supprime la page en trop. Les anciennes clés `size`, `scale`, `offset` et `place: list | after | photo | full` sont lues, signalées par `topo check` et converties par l'éditeur à l'enregistrement.
- Éditeur : panneau Illustrations et « Mise en page PDF… » simplifiés : emplacement (avec la liste, après une voie, page à part, hors du PDF) et curseur de largeur ; le décalage fin, l'échelle, la taille s/m/l et « pleine page » disparaissent.
- Éditeur : les tracés sur la photo sont dessinés comme dans le PDF. Même pastille (carré blanc, bord de la couleur de la
  voie, numéro noir), même police et mêmes tailles pour les cotations et les noms, même épaisseur de trait, pointillé
  d'une voie en projet, liseré rouge d'une voie interdite, étiquettes « L1 5b »… d'une grande voie. Les tailles suivent
  la largeur réelle de la photo dans le PDF, mesurée par Typst : on place pastilles et cotations sur ce que donnera
  le papier.

## [0.8.0] - 2026-11-30

### Corrigé
- Publication : la branche du site (`gh-pages`) garde son historique et son fichier `CNAME` ; chaque publication
  la remplaçait entièrement, et la perte du `CNAME` désactivait le domaine personnalisé.
- Photos : une pastille de numéro placée automatiquement ne recouvre plus une cotation à position imposée
  (`grade_pos`) ; elle s'en écarte. Des cotations héritées de l'import étaient cachées sous les numéros.

### Ajouté
- PDF, illustrations : elles illustrent la liste des voies sans jamais réduire ni déplacer les photos. Emplacement
  par illustration (`route: "12"` : dans la liste juste après une voie ; `place: auto | list | after | page | full |
  none`) et taille (`size: s | m | l`) ; mise en page par secteur (`pdf_layout: auto | compact | split` : photo et
  liste sur la même page, ou une page chacune ; réglage de l'onglet Secteur de l'éditeur, les emplacements dans le
  panneau Illustrations). Le contenu d'une page de secteur qui ne la remplit pas est centré en hauteur.
- Chaque site est un petit topo : PDF du site seul (`build/pdf-sites/`), avec sa couverture (`cover:` dans
  `site.yaml`, sinon la vignette), son nom en titre, sa description, ses pages, ses secteurs et ses illustrations ;
  bouton « Télécharger le PDF du site » sur sa page web (`--site-pdf`, « Publier »). Couverture réglable dans
  l'éditeur (fiche du site).
- Pages libres d'un site (`pages:` dans `site.yaml`, fichiers Markdown) : histoire, anecdotes, conseils, avec des
  images légendées. Publiées sur le site web (liens « À lire ») et dans les PDF (chapitre avant les secteurs du site).
  Écriture dans l'éditeur : carte « Pages » de la fiche du site, aperçu, insertion d'image, ordre, suppression vers
  la corbeille du site.
- Site web, photos des secteurs sur téléphone : épaisseur des tracés, des relais et des pastilles proportionnelle à la
  largeur de la photo (inchangée sur grand écran) ; sur une photo étroite, cotations, noms et longueurs sont masqués
  (ils sont dans la liste) et reviennent pour la voie touchée ; bouton « Agrandir la photo » : vue plein écran,
  pincer ou molette pour zoomer, glisser pour se déplacer, double toucher, image haute définition au besoin.
- Accueil du site web : « Télécharger un PDF » ouvre une fenêtre qui propose le topo complet et le PDF de chaque
  site, avec la miniature de leur couverture (première page rendue par Typst), une légende et leur taille.
- Page web d'un site : en-tête photo comme l'accueil, avec nombre de secteurs et de voies, cotations extrêmes, boutons
  PDF et carte ; fiches visibles sans défiler (approche, orientations, histogramme des cotations).
- Éditeur de secteur, **barre de la voie** posée sur la photo à côté du tracé choisi : type de nœud, « Retirer »,
  « Prolonger le pied / le sommet », Simplifier…, Départ commun… et ⋯ (aimant, positions automatiques, effacer le
  tracé). Elle remplace le menu « Outils avancés » et les boutons de nœud sous la photo.
- Éditeur de secteur, **l'outil Tracer crée la voie** : le premier clic crée une voie au numéro suivant (plus de
  dialogue « Quelle voie ? ») ; à la fin du tracé, le nom est prêt à être saisi et « Numéroter N (à sa place) » est
  proposé quand les numéros suivent l'ordre des pieds.
- Éditeur, **saisie rapide** dans la liste des voies : nom et cotation dans chaque ligne, Entrée pour la voie
  suivante, Entrée sur la dernière pour une nouvelle voie.
- Éditeur : filtre « À tracer (n) » ; voie choisie dans l'adresse (`#voie-12`) et retenue par l'onglet ; bouton à
  bascule « Aperçu PDF » dans l'en-tête.

### Modifié
- Éditeur : plus d'outil Gomme (touche `E`) ; un point se retire par clic droit, `Suppr` ou « Retirer » dans la barre
  de la voie. Le bouton Tracer (ou `T`) repart d'une voie neuve quand la voie choisie est déjà tracée ; prolonger passe
  par la barre de la voie.
- Éditeur : phrase d'aide courte dans la barre d'outils (détail en infobulle) ; flèches Annuler / Rétablir dessinées ;
  topo autonome ouvert directement (sans accueil à une carte), explication réductible à une ligne ; sur téléphone,
  Historique et Aperçu en icônes, la page ne déborde plus.

## [0.7.0] - 2026-11-28

### Ajouté
- Site : en mode sombre, une illustration dessinée sur fond blanc est détourée (fond transparent, contour
  adouci, trous du dessin compris) au lieu d'apparaître comme un rectangle blanc. Une photo, ou un dessin
  pleine page, est inchangée. Le mode clair est inchangé. PNG à palette de 256 couleurs : de 110 à 250 Ko
  pour le dessin des Enfants rois.
- Application de bureau (`desktop/`, Wails) : l'éditeur dans une fenêtre native, sans `topo serve` à lancer ;
  accueil (ouvrir un dossier, nouvelle bibliothèque, dossiers récents), dernier dossier rouvert au démarrage ;
  page web, PDF et liens externes ouverts dans le navigateur du système ; éditeur protégé par un jeton connu
  de la seule fenêtre. Tâches `desktop:build`, `desktop:run`, `desktop:check` ; compilée en CI sous Linux.
- Publier le site depuis l'éditeur (menu Aperçu › « Publier le site… ») : réglages enregistrés dans
  `topo.yaml` (`publish:` dépôt, branche, PDF joint), site et PDF construits à neuf puis poussés en un commit
  unique sur la branche GitHub Pages, avec les garde-fous de `task publish:pages`. Les accès sont ceux de git
  sur la machine : aucun jeton n'est saisi ni stocké, et une adresse qui en contient est refusée.
- Paquets de l'application de bureau, Typst fourni : Linux (tar.gz avec `install.sh` dans `~/.local`), macOS
  (Topo.app, Apple Silicon et Intel), Windows (zip). Construits sur chaque système par le workflow
  `desktop-release.yml` à chaque version et joints à la release ; Typst téléchargé de sa release officielle et
  vérifié par empreinte SHA-256, sa licence jointe.
- Paquet Arch Linux (`packaging/arch/PKGBUILD`, `pacman -U`) : commande `topo` et application de bureau,
  Typst, GTK 4 et WebKitGTK 6 venant des paquets d'Arch ; construit par makepkg dans un conteneur Arch et
  joint à chaque release.
- Typst cherché d'abord à côté du programme (application fournie avec Typst), puis dans le `PATH` ;
  `TOPO_TYPST` pour en désigner un autre.

## [0.6.1] - 2026-11-27

### Corrigé
- Site : la photo d'un secteur n'est plus réduite sur grand écran (bandeau à 42 % de la hauteur ou demi-largeur
  depuis la 0.5.0) ; elle reprend toute la largeur, pour rester lisible.

## [0.6.0] - 2026-11-27

### Ajouté
- Historique des versions dans l'éditeur (Git) : versions automatiques après un moment de calme, « Enregistrer une
  version » avec un message, journal par secteur ou du topo entier (auteur, date, résumé lisible : voies ajoutées,
  modifiées, supprimées, renumérotées), détail des changements, retour à une version sans rien perdre. Première étape
  de l'architecture service central / application (#13).

## [0.5.0] - 2026-11-27

### Ajouté
- Site, page de secteur sur grand écran : la photo reste visible pendant qu'on lit la liste des voies, à côté de la
  liste (photo en hauteur ou carrée) ou en bandeau au-dessus (photo en largeur) ; fiches de voies plus aérées.
  Téléphone, impression et secteurs à plusieurs photos : disposition inchangée.

## [0.4.1] - 2026-11-27

### Modifié
- PDF plus léger : images bornées à 2000 px sur leur plus grand côté (une photo en hauteur n'est plus gardée en
  3000 px de large), JPEG qualité 78 ; le topo PNCC passe de 54 Mo à 24 Mo sans différence visible, loin de la
  limite de 100 Mo de GitHub Pages.

## [0.4.0] - 2026-11-27

### Ajouté
- Bannière du site web au choix : `banner:` dans `topo.yaml`, réglable dans l'éditeur (Informations du topo, rubrique
  Images) ; sans elle, l'en-tête garde la couverture, le panorama ou la mosaïque des sites.

### Corrigé
- Site : l'en-tête de l'accueil a une hauteur fixe ; avec la mosaïque, il grandissait avec les photos et le titre
  tombait en bas, voire sous l'écran, sur ordinateur.
- Éditeur : l'envoi d'une nouvelle image pour la vignette d'un site (ou la bannière) n'est plus refusé.

## [0.3.0] - 2026-11-27

### Ajouté
- Vignette du site au choix : `thumb:` dans `site.yaml`, réglable dans l'éditeur (Informations du site, carte
  « Vignette » : n'importe quelle image du site ou du topo ; « Automatique » = la première photo des secteurs).
  Elle sert aux cartes de l'accueil et à l'en-tête.

## [0.2.0] - 2026-11-27

### Modifié
- Crédits (PDF et site) : liste des ouvreurs consolidée ; les variantes d'un même nom sont regroupées (précisions
  entre parenthèses, accents, ponctuation, une lettre d'écart, initiale ou prénom seul sans ambiguïté). Les fiches
  des voies gardent l'écriture des données.
- Site : bandeau supérieur compact, quel que soit le nombre de sites ou de secteurs : titre, menu déroulant
  « Sites » (ou « Secteurs ») qui affiche l'endroit courant et liste les autres avec leurs chiffres, lien vers
  l'index des voies (dans le menu sur téléphone). Fonctionne sans JavaScript ; Échap ou un clic ailleurs le ferme.

### Ajouté
- Site : nouvel en-tête d'accueil (mosaïque des sites ou panorama, chiffres clés, boutons « Explorer » et PDF),
  palette « calcaire et ciel », motif de courbes de niveau, cartes avec titre sur la photo et plage de cotations.
- Illustrations intégrées au texte, sans cadre : sur le site, chacune prend une case de plusieurs rangées dans la
  grille des voies, que les cartes entourent (fond du dessin fondu dans la page en mode clair) ; dans le PDF, elle
  ouvre la colonne de droite de la liste et les voies coulent autour, sinon elle se loge à côté de la liste ou sous
  la photo, sinon sur sa page. Un petit secteur illustré a aussi droit à la photo et la liste sur une même page.

### Corrigé
- Tracés et cotations de couleur claire (jaune, vert pomme, lilas, gris) : liseré foncé au lieu de blanc, sur le
  site, dans le PDF et dans l'éditeur.
- Site hors ligne : les pages, feuilles de style et scripts viennent d'abord du réseau ; une publication est visible
  dès la visite suivante (le cache ne sert plus qu'hors connexion ou si le réseau tarde).

## [0.1.2] - 2026-11-27

### Ajouté
- Test de non-régression de la mise en page du PDF (`TestPDFLayout`) : nombre de pages et pages peu remplies.

### Corrigé
- PDF : quand la table des sites tient sur la page de présentation, ses colonnes sont équilibrées ; les crédits ne
  partent plus seuls sur une page presque vide.

## [0.1.1] - 2026-11-27

### Corrigé
- Sécurité : Go 1.27.4 (faille GO-2026-6859 de `net/http`, qui touche `topo serve`).
- Éditeur : polices de l'interface servies en WOFF2 (elles manquaient sans polices installées sur la machine).
- Éditeur : Ctrl+S enregistre tout de suite (appelait une fonction inexistante).
- Site : les filtres par cotation de l'index n'interfèrent plus avec ceux d'une page de secteur (variables partagées).

### Ajouté
- Éditeur : version de topo et lien vers le code source dans l'aide « ? » (AGPL v3, article 13).
- `task js` : ESLint et contrôle de types TypeScript du JavaScript (éditeur, site, service worker), dans la CI.

## [0.1.0] - 2026-11-27

Première version publiée : tout ce qui a été construit du 23 au 27 novembre 2026.

### Format et modèle
- Topos décrits en données : `topo.yaml`, sites (`sites/<slug>/site.yaml`), secteurs, voies, photos, Markdown.
- Topos à plusieurs sites ; bibliothèque de sites partagés entre topos ; `topo migrate` pour convertir les anciens topos.
- Tracés à nœuds à poignées, relais typés, grandes voies (longueurs, halo, étiquettes), départ commun entre voies.
- Interdictions et avertissements (site, secteur, voie) en bandeau rouge.
- Annotations libres sur les photos et les panoramas : chemins, textes, pictogrammes, zones interdites avec période.

### PDF (Typst)
- Couverture générée, présentation, crédits, table des sites et des secteurs, index des voies, QR code d'accès.
- Pages remplies : photo et liste côte à côte pour les petits secteurs, listes resserrées ou réparties en « (suite) ».
- Pastilles placées sans chevauchement, nom de la voie écrit le long du tracé.

### Site web statique
- Pages d'accueil, de site et de secteur ; infobulle de voie, recherche, lecture hors ligne, accès GPS.
- Site léger : polices WOFF2, images dédoublonnées, précache ; PDF joint au site publié.
- Publication sur GitHub Pages (`task publish:pages`) ou par rsync, workflow de publication automatique modèle.

### Éditeur (`topo serve`)
- Édition complète dans le navigateur : sites, secteurs, voies, tracés, photos, apparence, aperçu PDF en direct.
- Enregistrement automatique, annuler / rétablir, renumérotation des voies, images de référence, tablette et téléphone.

### Outils et qualité
- Import des anciens topos Inkscape (`tools/shiroa`).
- CI : format, vet, tests (dont race, PDF avec Typst et Chromium headless), golangci-lint, govulncheck ; audits de sécurité.

### Licence
- Code sous GNU AGPL v3 ou ultérieure, thème par défaut sous MIT, licences des polices publiées avec le site.

[Non publié]: https://github.com/puppetmaster/topos/compare/v0.41.1...HEAD
[0.41.1]: https://github.com/puppetmaster/topos/compare/v0.41.0...v0.41.1
[0.41.0]: https://github.com/puppetmaster/topos/compare/v0.40.3...v0.41.0
[0.40.3]: https://github.com/puppetmaster/topos/compare/v0.40.2...v0.40.3
[0.40.2]: https://github.com/puppetmaster/topos/compare/v0.40.1...v0.40.2
[0.40.1]: https://github.com/puppetmaster/topos/compare/v0.40.0...v0.40.1
[0.40.0]: https://github.com/puppetmaster/topos/compare/v0.34.4...v0.40.0
[0.34.4]: https://github.com/puppetmaster/topos/compare/v0.34.3...v0.34.4
[0.34.3]: https://github.com/puppetmaster/topos/compare/v0.34.2...v0.34.3
[0.34.2]: https://github.com/puppetmaster/topos/compare/v0.34.1...v0.34.2
[0.34.1]: https://github.com/puppetmaster/topos/compare/v0.34.0...v0.34.1
[0.34.0]: https://github.com/puppetmaster/topos/compare/v0.33.1...v0.34.0
[0.33.1]: https://github.com/puppetmaster/topos/compare/v0.33.0...v0.33.1
[0.33.0]: https://github.com/puppetmaster/topos/compare/v0.32.0...v0.33.0
[0.32.0]: https://github.com/puppetmaster/topos/compare/v0.31.1...v0.32.0
[0.31.1]: https://github.com/puppetmaster/topos/compare/v0.31.0...v0.31.1
[0.31.0]: https://github.com/puppetmaster/topos/compare/v0.30.1...v0.31.0
[0.30.1]: https://github.com/puppetmaster/topos/compare/v0.30.0...v0.30.1
[0.30.0]: https://github.com/puppetmaster/topos/compare/v0.29.0...v0.30.0
[0.29.0]: https://github.com/puppetmaster/topos/compare/v0.28.1...v0.29.0
[0.28.1]: https://github.com/puppetmaster/topos/compare/v0.28.0...v0.28.1
[0.28.0]: https://github.com/puppetmaster/topos/compare/v0.27.3...v0.28.0
[0.27.3]: https://github.com/puppetmaster/topos/compare/v0.27.2...v0.27.3
[0.27.2]: https://github.com/puppetmaster/topos/compare/v0.27.1...v0.27.2
[0.27.1]: https://github.com/puppetmaster/topos/compare/v0.27.0...v0.27.1
[0.27.0]: https://github.com/puppetmaster/topos/compare/v0.26.2...v0.27.0
[0.26.2]: https://github.com/puppetmaster/topos/compare/v0.26.1...v0.26.2
[0.26.1]: https://github.com/puppetmaster/topos/compare/v0.26.0...v0.26.1
[0.26.0]: https://github.com/puppetmaster/topos/compare/v0.25.1...v0.26.0
[0.25.1]: https://github.com/puppetmaster/topos/compare/v0.25.0...v0.25.1
[0.25.0]: https://github.com/puppetmaster/topos/compare/v0.24.0...v0.25.0
[0.24.0]: https://github.com/puppetmaster/topos/compare/v0.23.0...v0.24.0
[0.23.0]: https://github.com/puppetmaster/topos/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/puppetmaster/topos/compare/v0.21.0...v0.22.0
[0.21.0]: https://github.com/puppetmaster/topos/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/puppetmaster/topos/compare/v0.19.1...v0.20.0
[0.19.1]: https://github.com/puppetmaster/topos/compare/v0.19.0...v0.19.1
[0.19.0]: https://github.com/puppetmaster/topos/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/puppetmaster/topos/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/puppetmaster/topos/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/puppetmaster/topos/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/puppetmaster/topos/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/puppetmaster/topos/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/puppetmaster/topos/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/puppetmaster/topos/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/puppetmaster/topos/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/puppetmaster/topos/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/puppetmaster/topos/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/puppetmaster/topos/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/puppetmaster/topos/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/puppetmaster/topos/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/puppetmaster/topos/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/puppetmaster/topos/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/puppetmaster/topos/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/puppetmaster/topos/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/puppetmaster/topos/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/puppetmaster/topos/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/puppetmaster/topos/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/puppetmaster/topos/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/puppetmaster/topos/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/puppetmaster/topos/releases/tag/v0.1.0
