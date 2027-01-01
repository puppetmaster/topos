# Utiliser l'éditeur

L'éditeur est l'endroit où l'on fabrique un topo : on y ajoute les photos, on trace les voies à la souris, au doigt
ou au stylet, on remplit les informations, et l'on voit le PDF et la page web se construire au fur et à mesure.

Il s'ouvre de trois façons, avec la même interface :

- l'**application de bureau** (voir [desktop/README.md](../../desktop/README.md)) ;
- l'**application Android** (voir [android/README.md](../../android/README.md)) ;
- `croquis serve`, dans un navigateur :

  ```sh
  croquis serve                      # l'accueil : vos topos, « Nouveau topo »…
  croquis serve mon-topo             # directement un topo
  croquis serve ma-biblio            # une bibliothèque (plusieurs topos qui partagent leurs sites)
  ```

  L'éditeur est alors sur <http://127.0.0.1:8080/edit> et la page web du topo sur le port suivant (8081). Les deux
  adresses sont affichées au démarrage.

## Sommaire

- [Les mots de croquis](#les-mots-de-croquis)
- [L'accueil et le menu « Mes topos »](#laccueil-et-le-menu--mes-topos-)
- [Se repérer dans l'éditeur](#se-repérer-dans-léditeur)
- [Les pages : topos, sites, informations](#les-pages--topos-sites-informations)
- [L'éditeur de secteur](#léditeur-de-secteur)
- [Tracer finement](#tracer-finement)
- [Au doigt et au stylet](#au-doigt-et-au-stylet)
- [Numéros des voies](#numéros-des-voies)
- [Enregistrement, conflits et historique](#enregistrement-conflits-et-historique)
- [Aperçu PDF et apparence](#aperçu-pdf-et-apparence)
- [Raccourcis clavier](#raccourcis-clavier)
- [Pour les curieux : sous le capot](#pour-les-curieux--sous-le-capot)

## Les mots de croquis

Le même vocabulaire sert partout :

- un **topo** est le document que l'on publie : un titre, des informations, une apparence, et un ou plusieurs sites ;
- un **site** (d'escalade) est une falaise : ses secteurs, leurs photos et leurs voies. Un site peut figurer dans
  plusieurs topos d'une même **bibliothèque** ; il n'est alors corrigé qu'une fois ;
- un **secteur** regroupe des photos et les voies tracées dessus ;
- la **page web** est le site Internet généré pour un topo (on ne dit jamais « le site » pour elle, pour ne pas la
  confondre avec la falaise) ; le **PDF** est le topo à imprimer.

Dans l'éditeur, chaque niveau a toujours la même icône, la même couleur et le même mot (**Topo**, **Site**,
**Secteur**) : on voit d'un coup d'œil où l'on se trouve.

## L'accueil et le menu « Mes topos »

### L'accueil

C'est la première page quand aucun topo n'est ouvert : `croquis serve` lancé hors d'un topo, ou l'application de bureau
au premier lancement. Elle propose :

- **Nouveau topo** : il suffit d'un titre. croquis crée le dossier, un premier site et un premier secteur, puis l'ouvre ;
- **Ouvrir depuis un compte en ligne** (GitHub, Codeberg ou votre serveur) : reprendre un topo déjà sauvegardé en ligne (voir
  [Publier](publier.md#ouvrir-un-topo-depuis-un-compte-en-ligne)) ;
- **Ouvrir un dossier** : un topo ou une bibliothèque déjà sur la machine ;
- **Nouvelle bibliothèque** : pour plusieurs topos qui partagent leurs sites ;
- vos **dossiers récents**.

### Le dossier des topos

Vos topos vivent par défaut dans `~/Topos`. Tout ce que ce dossier contient apparaît dans l'accueil, et les nouveaux
topos, bibliothèques et copies y sont rangés dans un dossier nommé d'après leur titre : vous n'avez jamais de chemin à
taper. Pour en changer : « Changer… » sur l'accueil, « Mes topos › Dossier des topos… », ou `croquis serve --root
<dossier>`. Le réglage est gardé dans `~/.config/topo/recent.json`, partagé avec l'application de bureau.

### Le menu « Mes topos »

En haut à gauche de chaque page, au nom du dossier ouvert, ce menu sert à changer de topo sans quitter l'éditeur. Il
tient en peu de lignes et n'affiche aucun chemin : passez la souris sur un nom pour voir le dossier complet.

- **En tête** : le dossier ouvert (nom en gras, puis « Topo » ou « Bibliothèque »). Ce n'est pas un bouton.
- **Les cinq derniers dossiers** ouverts, un par ligne. Au-delà, « Tous mes topos… » mène à l'accueil. Sur le réseau,
  qui n'a pas d'accueil, « N autres » déplie le reste.
- **« N dossiers introuvables »**, replié : les dossiers disparus, à retirer un par un, ou avec « Les retirer tous de la
  liste ».
- **Les actions** : « Nouveau topo… », « Ouvrir un dossier… » (absent sur le réseau), « Ouvrir depuis un compte
  en ligne… ». Dans une bibliothèque ouverte, la première devient « Nouveau topo dans « … »… » ; le topo dans un
  dossier à part est alors sous « Plus ».
- **La ligne du bas** : « Tous mes topos » (l'accueil) et « Plus », qui déplie « Nouvelle bibliothèque… » et « Dossier des topos… ».

Au clavier : ↑ et ↓ parcourent les lignes, → déplie un groupe (« Plus », dossiers introuvables), ← le referme.
Avec `croquis serve`, le changement se fait sans redémarrer : même adresse, même accès.

Dans le service hébergé, le bouton devient « Mes espaces » : le menu liste vos espaces (votre rôle à droite de chacun)
et « Tous mes espaces » mène à la page de votre compte. Le logo Croquis y ramène aussi ; le bouton **Compte** dit qui
est connecté et propose « Vos espaces » et « Se déconnecter… ». Page **Membres** : la portée d'une invitation se
choisit dans la liste des topos et des sites de l'espace ; « Retirer… » demande confirmation, et le seul propriétaire
de l'espace ne peut pas être retiré.

> **Sur le réseau** (`croquis serve --addr 192.168.1.10:8080`, pour travailler depuis un téléphone ou une tablette) :
> on ne peut ouvrir et créer que dans le dossier des topos, jamais ailleurs sur le disque, et l'accueil n'est pas
> servi. Voir aussi [Sécurité](securite.md).

### Premiers pas

Un topo neuf affiche une carte **Premiers pas** qui dit ce qui reste à faire pour le publier : ajouter une photo,
tracer une voie, indiquer l'accès, compléter les informations, publier. Chaque ligne se coche toute seule ; la carte
disparaît quand tout est fait (ou avec « Masquer »).

## Se repérer dans l'éditeur

### L'en-tête

Il est le même sur toutes les pages, toujours dans le même ordre :

1. **Mes topos**, puis la navigation **Topos** et **Sites** ;
2. l'état d'enregistrement (« Enregistré », « Enregistrement… », ou « Non enregistré : » et la raison), Annuler et
   Rétablir ;
3. **PDF** (l'aperçu PDF à côté de la page, touche `P`) et le menu **Aperçu ▾** : aperçu PDF, page web, PDF complet, fichiers pour l'imprimerie ([Faire imprimer le topo](impression.md)), et **Télécharger le site…** (le site en archive zip, sans compte : voir [Héberger la page web soi-même](publier.md#héberger-la-page-web-soi-même)) ;
4. **Publier** (sur les pages d'un topo) ;
5. **Compte** : le compte GitHub ou Codeberg de cet appareil (voir [Votre compte](publier.md#votre-compte)) ;
6. **⋯** : l'**Historique** des versions, le [thème de l'interface](#le-thème), puis **Aide et raccourcis** (touche `?`) ; on y choisit aussi la langue de
   l'interface (français ou anglais).

Il n'y a pas de bouton Enregistrer : tout s'enregistre tout seul (voir
[Enregistrement](#enregistrement-conflits-et-historique)).

### La langue

L'interface suit la langue de l'ordinateur ou du navigateur : en anglais si c'est la sienne, en français sinon. Pour
la changer, ouvrez l'aide (menu ⋯, ou touche `?`) ou regardez en bas de l'accueil : la liste des langues s'y trouve, et le choix est
gardé. En ligne de commande, `CROQUIS_LANG=en croquis serve` force l'anglais. Le PDF et la page web du topo ne
changent pas : ils suivent la langue du topo, réglée dans ses informations.

### Le thème

Menu ⋯ › **Thème de l'interface** (aussi dans l'aide et en bas de l'accueil) :

- **Système** : clair ou sombre, comme l'ordinateur ou le téléphone. C'est le réglage de départ.
- **Clair** ou **Sombre** : toujours l'un ou l'autre.
- **Topo 1955** : l'éditeur en vieux topo imprimé, papier jauni, encre noire et rouge, falaise à la plume.

Le choix vaut pour cet appareil, sur tous vos topos. Il ne change que l'éditeur : l'allure du PDF et de la page web se règle
dans l'onglet Apparence, où le [style 1955](contenu.md) est un autre réglage.

### Le fil d'Ariane

Sous l'en-tête, un fil d'Ariane dit où vous êtes, et chaque niveau est un lien : `Topos › Côte-d'Or › Apparence`, ou
`Sites › Arcenant › Ultime atome`. Sur un secteur, il contient aussi le sélecteur des autres secteurs du site.

### Sur petit écran

Sous 900 px de large, la photo passe en haut et le panneau en bas ; une glissière règle leur partage. Quand la place
manque, les boutons de l'en-tête ne gardent que leur icône, et le compte passe dans le menu ⋯. La page ne déborde jamais. Sur un téléphone, le **mode
terrain** sert à tracer sur place ; le reste de l'éditeur, à consulter et à faire de petites corrections.

### Sur téléphone

Un secteur s'ouvre sur sa photo entière, avec la liste des voies dessous. Touchez une voie, dans la liste ou sur la photo : la
liste se ferme et la photo prend toute la hauteur de l'écran, centrée sur la voie. Une **vignette** montre alors quelle partie
de la photo est à l'écran ; touchez-la pour vous déplacer. **Ajuster** montre toute la photo.

En bas, `✕` ramène à la liste et `‹` `›` passent d'une voie à l'autre. **Fiche** ouvre l'essentiel : nom, cotation, longueur et
description ; statut, ouvreurs, grande voie et interdiction sont repliés dessous, et `‹` referme la fiche.

**Nouvelle voie** et **+ Ajouter** sont en tête de la liste, sous le pouce. Pour tracer, **glissez le doigt** du pied au
sommet, ou touchez point par point ; un second trait continue la voie, deux doigts zooment. **Terminer** demande alors la
cotation, sur de grosses touches, et le nom si vous le connaissez ; **Voie suivante** enchaîne.

L'en-tête tient sur une ligne : `‹` vers tous les secteurs, le secteur affiché (touchez-le pour en changer), annuler et ⋯, où
se trouvent aussi Rétablir, Aperçu et Publier.

Sur la page d'un topo ou d'un site, un appui long sur une carte permet de la déplacer.

### Tracer sur le terrain

Au pied de la falaise, ouvrez le secteur sur votre téléphone et touchez le bouton **plein écran**, dans le coin de la photo (un secteur créé
depuis un téléphone s'ouvre directement ainsi). La photo occupe l'écran, et une carte en bas ne montre que l'étape en
cours :

1. **Prendre une photo** (ou la choisir dans la galerie), de face, avec le pied des voies et leur sommet ;
2. **glisser le doigt** du pied au sommet de la voie, d'un seul trait : la voie est créée avec le numéro suivant. Un trait
   fait du haut vers le bas est retourné. Deux doigts zooment et déplacent la photo ; toucher la photo pose les points un
   par un, pour un passage précis ;
3. choisir la **cotation** sur les touches, et le nom si vous le connaissez (il peut attendre) ; « Refaire » efface le tracé
   et le recommence ;
4. **Voie suivante**.

Les voies déjà tracées, et celles qui restent « à tracer », sont en bas : touchez-en une pour la rouvrir. La flèche en haut
annule la dernière action. **Tous les outils** garde le plein écran et ouvre la barre complète (relais, annotations,
retouches), avec la voie choisie ; **Terrain**, sur la photo, en revient. Le bouton plein écran rouvre ensuite celui des
deux qui a servi en dernier. Le bouton du coin quitte le plein écran. Tout s'enregistre au fur et à mesure dans le topo : à la
maison, vous retrouvez les voies pour les nommer, les corriger et ajouter les relais.

## Les pages : topos, sites, informations

### Topos

`/edit` liste les topos de la bibliothèque, chacun en carte (couverture, titre, sites inclus, nombres de secteurs et
de voies). « **+ Topo** » en crée un : un titre, puis les sites à cocher, dans l'ordre voulu. Le menu ⋯ d'une carte
propose Dupliquer, Renommer (seul le titre change) et Supprimer (il faut taper le titre ; le dossier part dans la
corbeille `.corbeille/`, les sites ne sont pas touchés).

Un topo qui ne se charge pas est présenté en erreur, avec le fichier à corriger, sans empêcher d'ouvrir les autres.

### Un topo

La page d'un topo a cinq onglets :

- **Sites** : ses sites, dans l'ordre de publication, en grandes cartes (panorama, secteurs, interdictions, autres
  topos qui les utilisent). On les réordonne, on en ajoute (« + Ajouter un site » : un site de la bibliothèque ou un
  nouveau), on en retire (« Retirer du topo » ne supprime jamais le site ; un topo garde au moins un site) ;
- **Informations** : titre, sous-titre, date, langue, **système de cotation**, papier et orientation du PDF (carte « Format du PDF », avec le fascicule des [voies choisies](contenu.md#voies-choisies)), « Publier aussi en » (les langues du topo, voir [Traduire un topo](traduire.md)), « Adresse du site publié » et « Signaler une erreur » (voir [Publier](publier.md)), licence,
  couverture (« Composer… » : image, textes et polices, voir [Couvertures](contenu.md#couvertures)), panorama, crédits et introduction (Markdown, avec un aperçu à droite). Changer le système de cotation
  ne convertit rien : croquis compte d'abord les cotations qui deviendraient illisibles et demande confirmation ;
- **Pages** : l'introduction du topo et les pages libres de ses sites (histoire, conseils…), écrites directement mises
  en forme comme dans un traitement de texte (« Mode avancé » : le Markdown et son aperçu) ;
- **Apparence** : voir [Apparence](#apparence) ;
- **Traductions** : les textes du topo dans chaque langue publiée, voir [Traduire un topo](traduire.md).

### Sites

`/edit/sites` montre une carte par site, avec les topos qui l'utilisent. Un site ne peut pas être supprimé tant qu'un
topo l'utilise : la liste de ces topos est donnée.

### Un site

La page d'un site a trois onglets :

- **Secteurs** : une carte par secteur, avec la photo et l'avancement (« 12/12 voies tracées »). Le bouton
  « **Tracer (k)** » ouvre directement la première voie sans tracé ;
- **Informations** : nom, description, accès, interdiction, position GPS, parking et pied de la falaise, panorama ;
- **Pages** : les pages libres du site (histoire, anecdotes, conseils), publiées sur la page web et dans le PDF.

Quand le site sert à plusieurs topos, un bandeau le rappelle : « Modifié ici, changé dans : A, B ».

**Aperçu avec.** Un site partagé se dessine avec le thème et le système de cotation d'un topo. Sur la page d'un site
et dans l'éditeur de secteur, « Aperçu avec : » choisit lequel. Un site qu'aucun topo n'utilise est montré avec un topo
provisoire, en mémoire.

### Topo autonome

Un topo seul (sans bibliothèque) a la même interface, avec un seul topo : l'accueil ouvre directement sa page. Pour
partager des sites entre plusieurs topos, « **Convertir en bibliothèque…** » copie le topo et ses sites dans un
nouveau dossier, après vous avoir montré le plan. Les sources ne sont jamais modifiées.

Les très anciens topos (dossier `sectors/` à la racine, sans `sites/`) restent lus tels quels. L'éditeur ne les
convertit jamais de lui-même : « + Site » montre d'abord le plan de conversion (comme `croquis migrate
--dry-run`) et attend votre accord.

### Gestion des secteurs

Créer, réordonner ou supprimer un secteur se fait depuis la page du site (« + Secteur », menu ⋯ d'une carte ; l'onglet
Infos de l'éditeur y mène). Ces actions sont immédiates et confirmées. Supprimer demande de taper le nom du secteur ; le fichier est
déplacé dans `.corbeille/`, jamais effacé, et le dernier secteur d'un site ne peut pas être supprimé.

### Ordonner

Sites, secteurs, voies, photos et illustrations se réordonnent de la même façon : glisser la poignée ⠿ (souris,
doigt, stylet), les flèches du clavier sur la poignée, ou le menu ⋯ « Monter » / « Descendre ». Un déplacement de
site ou de secteur propose « Annuler » ; pour les voies, c'est `Ctrl+Z`.

## L'éditeur de secteur

C'est là que l'on trace. La photo occupe la gauche, la liste des voies la droite. Au-dessus de la photo, deux boutons :
**Nouvelle voie** et **+ Ajouter**. Les autres réglages apparaissent quand ils servent : ceux d'une voie quand elle est
choisie, ceux d'un point quand il est choisi. Ce qui concerne tout le secteur est dans le menu **⋯** de l'en-tête : infos,
photos, mise en page du PDF, saisie rapide, renumérotation, découpage en zones.

### Un secteur vide

Une grande zone invite à déposer une photo ou à choisir un fichier ; quelques étapes guident ensuite (photo, voie,
tracé) puis s'effacent. Une photo glissée sur l'écran est ajoutée à tout moment.

### Tracer, corriger, ajouter

Il n'y a pas d'outil à choisir pour consulter ou corriger : cliquer une voie (tracé, pastille ou nom) la choisit ; glisser un
point, une pastille, une cotation ou un nom le déplace ; glisser le fond déplace la vue. Un clic n'ajoute **jamais** de point
en dehors d'un tracé. Une phrase d'aide, au bout de la barre, dit quoi faire.

- **Nouvelle voie** (`T`) : cliquez du pied au sommet ; le premier clic crée la voie, au numéro suivant. `Retour arrière` ou
  « Retirer le point » retire le dernier point posé. On termine par le bouton Terminer, `Entrée`, `Échap`, un double-clic
  ou un clic sur le dernier point. Un seul `Ctrl+Z` juste après retire tout le tracé (et la voie qu'il a créée). Le nom est
  alors prêt à être saisi. Si la voie choisie n'a pas encore de tracé, le bouton devient « **Tracer cette voie** ».
- **Corriger une voie déjà tracée** : choisissez-la. `Maj`+clic sur le trait insère un point sans
  déformer la courbe. Pour aller plus haut (ou plus bas), choisissez le dernier (ou le premier) point, puis
  « **+ Prolonger le sommet** » (ou « + Prolonger le pied ») : les clics suivants ajoutent des points.
- **Relais** : le menu **Relais** de la voie choisie règle tous ses relais. Au clavier, `R` : cliquer un point en fait un
  relais (ou plus), cliquer sur le trait ajoute un point relais, du type choisi dans le menu « Type ».
- **+ Ajouter** : un sentier, une flèche, un texte, une zone interdite, un panneau de danger, un arbre ; « **Tous les
  symboles…** » ouvre la **boîte à outils**, avec tout ce qui se pose et vos styles enregistrés. Cliquez ensuite sur la photo.
  On déplace la boîte par son titre ; × la ferme. Le bouton de la barre montre ce que le prochain clic posera et en change ;
  il s'applique aussi à l'annotation choisie. Une fois l'élément posé depuis **+ Ajouter**, on revient aux voies. Pour en modifier un, cliquez-le : son réglage principal et
  **Supprimer** s'affichent, le reste est sous « Autres réglages ». « **✓ Terminé** » (ou `Échap`) revient
  aux voies. `D` ouvre directement les annotations.
  Le même menu ajoute une **photo**, une **voie sans tracé** ou une **voie d'un secteur voisin**, et ouvre le **dessin de la
  falaise** au trait (`K`), pour le style 1955 (voir plus bas).

**Retirer un point** : clic droit ou `Suppr` ; au doigt, le sélectionner puis « Retirer ». Une voie garde au moins
deux points ; effacer tout le tracé : menu ⋯ de la voie, à côté de Relais › Effacer le tracé.

### Dessiner la falaise

L'outil **Schéma** fait de la photo un dessin de vieux topo. Il ne se voit que dans le style
[1955](contenu.md#sept-styles) ; les autres styles gardent la photo, sauf à cocher « Proposer aussi la version 1955 »
(Apparence) : le dessin est alors proposé en plus.

1. **« Proposer la forêt et la crête »** pose une ébauche d'après la photo. Elle est bonne quand les arbres sont verts,
   moins quand ils sont nus : à corriger.
2. **Choisissez un symbole, suivez la forme** sur la photo, au doigt, au stylet ou à la souris : crête, forêt, clairière (du
   rocher entouré d'arbres), trait, vire, dièdre, surplomb, grotte, fissure, bloc. Les zones se referment toutes seules.
   Deux doigts zooment et déplacent la photo.
3. **Corrigez** : touchez un élément pour le choisir, puis repassez dessus. Un trait qui en part et y revient remplace la
   partie longée ; parti d'un bout, il le prolonge. On peut aussi tirer ses points, le **Retourner** (barbes d'un dièdre,
   bande d'une vire) ou le supprimer.
4. **Mot** : touchez l'endroit où écrire « vire », « dalle » ou « grande arche ».

Le fond se choisit dans la barre : **Photo**, **Calque** (la photo pâlie) ou **Dessin seul**. Les voies, les relais, les
cotations et les numéros viennent du topo et n'ont pas à être redessinés ; une voie dont le pied est caché par les arbres
part de leur lisière. Quand deux secteurs montrent la même photo, elle ne se dessine qu'une fois : l'autre secteur montre
le dessin et un bouton pour aller le modifier.

### Le panneau Annotations

Il s'ouvre dans la colonne avec les annotations. Il liste les annotations de la photo, la plus haute (dessinée au-dessus des autres) en tête, et règle celle qui est
sélectionnée :

- **Chemin** : style (sentier en pointillés, flèche, double flèche, descente en rappel, linkup possible, limite en tirets, trait
  simple), couleur, épaisseur, et un libellé facultatif (« Sentier d'accès ») : le chemin entre alors dans la légende, avec son trait.
  Une descente en rappel et un linkup y entrent toujours.
  **Linkup** : des points ronds et une pointe, d'une voie à l'autre ; cliquez près d'un nœud de chaque voie, le trait s'y
  accroche. **Trait simple** : une vire, une fissure, un ruisseau (en bleu), une main courante.
- **Relais hors voie** : un relais posé hors des voies (relais de rappel, arbre, sortie au sommet…), avec les symboles des
  voies, et une précision (« 2 × 30 m ») montrée au survol sur la page web.
- **Picto** : danger, chute de pierres, rocher instable, faune, escalade interdite, accès, descente, abri, point de
  vue, point d'eau, parking, information, passage interdit, point de secours, bivouac, plein soleil. Et des dessins du
  **terrain** : sapin, arbre, arbre mort, buisson, herbe, bloc, éboulis, grotte, cairn, échelle, corde fixe, grimpeur.
  Les dessins qui se comprennent seuls (arbre, bloc, herbe…) n'entrent pas dans la légende.
- **Zone** : motif, période, remplissage (hachures, teinte ou contour seul) et couleur. Une zone rouge hachurée est une
  **zone interdite** : son motif et sa période rejoignent les avertissements du secteur. Les autres zones (pied de voie
  glissant, éboulis…) n'apparaissent que dans la légende.
- **Texte** : texte (jusqu'à huit lignes), **police**, gras, italique, alignement des lignes, fond (**étiquette**
  blanche, **contour** blanc autour des lettres, ou **aucun**), taille, couleur, **rotation**, et un **trait de
  rappel** : une ligne de l'étiquette jusqu'à un point de la photo (un relais, un passage), dont on glisse le bout.

  La police se choisit parmi celles du thème (titres, texte) et **celles installées sur votre ordinateur**. Une police
  de l'ordinateur est copiée dans le site et dans le PDF à leur création : elle doit donc être installée sur la machine
  qui construit le topo (la vôtre, en général). Ailleurs, et dans le service en ligne, qui ne propose que les polices du
  thème, le texte prend la police des titres. Vérifiez que la licence de la police permet de la publier (les polices
  libres, OFL par exemple, le permettent).

Le nuancier propose neuf couleurs, une couleur libre et **Défaut** (celle du style).

**Styles enregistrés** : réglez une annotation (un sentier brun épais, un texte d'avertissement rouge sur contour…),
puis **Enregistrer…** sous **Style enregistré** et donnez-lui un nom. Le style vaut pour tout le topo : toutes les
photos et tous les panoramas. Dans la barre, choisissez-le pour que vos prochaines annotations de ce type le reçoivent,
ou appliquez-le à une annotation déjà posée (**Appliquer…**). Un style ne retient que l'apparence (style, taille,
couleur, police, fond…), jamais la position ni le texte. **Oublier** (dans la barre) le retire du topo ; les
annotations déjà posées gardent leurs réglages.

- **Choisir plusieurs annotations** : `Maj`+clic sur la photo ou dans la liste, `Maj`+glisser sur le fond pour un cadre,
  `Ctrl+A` pour toutes. Glisser l'une d'elles déplace le groupe ; les flèches du clavier le décalent d'un pixel
  (`Maj` : dix).
- **Dupliquer** (`Ctrl+D`), **copier** puis **coller** (`Ctrl+C`, `Ctrl+V`) : le collage marche aussi sur une autre
  photo, voire un autre secteur, au même endroit de l'image.
- **Avancer**, **Reculer** : changent l'ordre d'affichage.
- **Œil** : masque l'annotation le temps de la séance, pour travailler dessous ; elle reste dans le topo.
- **Cadenas** : verrouille l'annotation (enregistré dans le topo) ; elle ne se choisit plus sur la photo, seulement
  dans la liste. Pratique pour une zone ou un sentier qui couvre la photo.
- **Masquer les voies** (aussi `H`) : la photo seule, pour annoter un secteur chargé.
- **Aimant** : un point posé ou glissé près d'un nœud de voie ou du sommet d'une autre annotation s'y accroche (anneau
  orange) ; `M` maintenu le suspend.

### La liste des voies

À partir de neuf voies, un champ la filtre (`/` l'ouvre toujours). « **À tracer (n)** » ne montre que les voies sans tracé. Dans un secteur découpé en
sous-secteurs, l'onglet d'une zone (au-dessus de la photo, voir [Zones](#zones)) ne garde dans la liste que ses voies. La voie sélectionnée est dans l'adresse
(`#voie-12`) : un rechargement ou un lien la rouvre.

- **+ Ajouter › Voie sans tracé** ajoute une voie au numéro suivant, curseur sur le nom, puis propose « Tracer cette voie ».
- La **fiche** d'une voie a son numéro et son nom en titre, puis ses données (cotation, longueur, statut, ouvreurs,
  description, interdiction), puis les cartes repliables **Départ** (au pied ou depuis une autre voie), **Grande
  voie** (longueurs), **Sur la photo** (étiquettes, nom écrit le long du tracé, style du trait) et **Voie choisie**
  (mise en avant, voir [Voies choisies](contenu.md#voies-choisies)). Les outils du tracé
  sont dans la barre au-dessus de la photo (voir plus bas).
  
  Son menu ⋯ ne sert qu'à la liste : voie après, variante, monter, descendre, renuméroter, supprimer.
- **Secteurs voisins**, sous la liste : les voies d'autres secteurs tracées ici en tirets, à titre indicatif.
  **+ Ajouter › Voie d'un secteur voisin…** en ajoute une (secteur, voie, « Ajouter et tracer »). Voir
  [Voies des secteurs voisins](contenu.md#voies-des-secteurs-voisins).
- **Saisie rapide** (menu ⋯ de l'en-tête) : chaque ligne de la liste devient éditable, nom et cotation. `Tab` passe au
  champ suivant, `Entrée` au même champ de la voie suivante ; `Entrée` sur la dernière crée une nouvelle voie. Idéal
  pour saisir un secteur depuis un vieux topo papier.

### La barre de la voie

Une seule barre au-dessus de la photo, la même en plein écran ; elle ne montre que ce qui sert. Une voie choisie : sa pastille,
le menu **Relais** (tous ses relais et le type de chacun ; le relais du point choisi y est ouvert) et un menu ⋯ : **Aimant**,
**Simplifier**, **Départ commun**, **Autre départ**, positions automatiques de la cotation et de la pastille, retirer les
autres départs, **Effacer le tracé**. Un ou plusieurs points choisis : leur **type** (un bouton qui montre le type actuel et
ouvre la liste), « Retirer », « + Prolonger le pied / le sommet ». Pendant un tracé : « Retirer le point », « Terminer » et
un menu ⋯ avec **Aimant**, **À la chaîne** et recommencer. La consigne est au bout, sur une ligne (le texte entier en infobulle).

### Infos, PDF et Photos

Ces panneaux s'ouvrent par le menu ⋯ de l'en-tête ; « ‹ Retour » ramène aux voies.

- **Infos du secteur** : nom, approche, orientation, description et interdiction du secteur, et un lien vers la page du
  site pour réordonner, ajouter ou supprimer des secteurs. La description s'écrit mise en forme, avec le même éditeur
  que les pages en plus petit (gras, italique, liste, lien ; « Markdown » montre les symboles) ; celle d'une voie
  aussi, sur une seule ligne (gras, italique, lien).
- **Mise en page du PDF** : la mise en page du secteur dans le PDF et ses **illustrations** (voir [Le PDF et la page
  web](contenu.md#mise-en-page-dun-secteur-dans-le-pdf)).
- **Photos du secteur** ouvre par-dessus la photo le panneau des photos : ajouter, réordonner, légende,
  crédit, remplacer ; pour la photo choisie, son **affichage** (ce qui est dessiné dessus, taille du texte) et son
  **image de référence**. `Échap` ou × le ferme. Le champ **Sous-secteur** nomme la zone que montre la photo (vue
  zoomée d'un secteur très large) : le PDF et la page web en font une partie titrée, avec les voies tracées sur elle ;
  vide, la photo est la vue d'ensemble (voir [Sous-secteurs](../format.md#sous-secteurs)).
- <a id="zones"></a>**Zones** : un secteur découpé en sous-secteurs a, au-dessus des outils de la photo, une barre
  d'onglets : « Tout le secteur », puis chaque zone avec son nombre de voies. Un onglet montre la photo de la zone et ne
  garde que ses voies dans la liste ; une zone de plusieurs photos les propose à droite de la barre. Le menu ⋯ d'un
  onglet **renomme** la zone (toutes ses photos d'un coup ; un double-clic sur l'onglet aussi), la **déplace** vers la
  gauche ou la droite (l'ordre des parties dans le PDF et la page web) ou la **supprime** : ses vues zoomées sont
  retirées et les tracés qu'elles portaient reviennent sur la vue d'ensemble (l'image reste sur le disque ; Ctrl+Z
  annule). Sans zone, la barre n'apparaît pas.
- Sur la vue d'ensemble, les numéros des voies tracées dans les zones sont en rangée sous la falaise, reliés au pied de leur
  voie, et le nom de chaque zone est dessous. S'ils sont trop serrés, seules les zones s'affichent : les numéros
  reviennent en zoomant. Touchez un numéro pour ouvrir la voie, un nom pour ouvrir la zone.
- **Nouvelle zone** : « + Zone » au bout de la barre des zones, ou « **Découper en zones…** » dans le menu ⋯ de
  l'en-tête pour la première (ou **Créer un sous-secteur…** dans les réglages d'une vue d'ensemble). Tirez un cadre sur la zone, puis donnez-lui un
  nom (« Toute la hauteur de la photo », coché par défaut, en fait une bande verticale). L'éditeur découpe la zone dans
  l'image d'origine, en pleine résolution, l'ajoute comme vue zoomée nommée, et y déplace les tracés qui tiennent dans
  le cadre. La vue d'ensemble montre toujours ces voies, en tirets pâles, déduites du zoom : elles ne s'y modifient
  pas ; un clic sur l'une ouvre le zoom où elle est tracée. Les voies tracées ensuite sur le zoom apparaissent aussi
  sur la vue d'ensemble. Les images de référence de la vue d'ensemble suivent : chacune est ajoutée au zoom, recalée
  pour tomber au même endroit (même fichier, pas de copie).
- **Pas de photo d'ensemble** : chargez une photo par zone et donnez-lui son nom de sous-secteur. Dès qu'aucune photo
  ne reste sans nom, l'éditeur assemble lui-même la vue d'ensemble : les photos des zones côte à côte, à la même
  hauteur, séparées par une petite marge. Elle s'ajoute en tête des photos (`<secteur>-ensemble.jpg`), chaque photo
  de zone devient le zoom de son emplacement, et la vue montre cadres et tracés comme une vraie photo d'ensemble.
  Une photo ajoutée plus tard à une zone refait la vue ; après un changement d'ordre ou d'image, **Recomposer la vue
  d'ensemble** (réglages de la vue ou d'une de ses photos) la refait. Une vraie photo d'ensemble, sans nom de zone,
  arrête l'assemblage : retirez la vue assemblée et créez les zones par cadres si vous en avez une.

### Ce que vous voyez est ce qui sera imprimé

Sur la photo, l'éditeur dessine tracés, cotations, noms, relais et pastilles exactement comme le PDF : même police,
mêmes épaisseurs, mêmes tailles par rapport à la photo. Placer une pastille ou une cotation à la main donne donc le
résultat du papier. Le zoom agrandit tout comme une loupe ; seuls les points et poignées gardent une taille constante. En gros plan,
pendant que vous tracez, chaque relais devient un petit point noir, pour ne pas cacher le bout du tracé ; la voie tracée,
il reprend sa forme. Le trait cesse de s'élargir, pour laisser
voir le rocher ; tout reprend son aspect imprimé en dézoomant.

Au pied des voies serrées, les pastilles numérotées ne se recouvrent jamais : chacune s'écarte au minimum, avec un
petit trait vers son pied. Une pastille déplacée à la main ne bouge plus ; les autres s'écartent d'elle.

## Tracer finement

### Nœuds à poignées

Par défaut, la courbe passe en douceur par vos points. Pour la régler, sélectionnez un point : ses poignées
apparaissent. Le marqueur dit le type du nœud :

| Marqueur | Type | Comportement |
|---|---|---|
| rond | auto | la courbe est calculée ; tirer une poignée le rend lisse |
| carré arrondi | lisse | les deux poignées restent alignées |
| carré arrondi pointé | symétrique | alignées et de même longueur |
| losange | angle | chaque poignée est libre (`Alt` en fait un angle à tout moment) |

Changer de type (menu du type de nœud dans la barre, ou `N`) ne déforme pas la courbe. « Retirer les poignées » donne un
angle net.

### Plusieurs nœuds à la fois

Sur la voie sélectionnée : `Ctrl`+clic ajoute ou retire un nœud de la sélection, `Ctrl`+glisser sur le fond trace un
rectangle de sélection, `Ctrl+A` prend tous les nœuds de la voie. On peut alors les déplacer ensemble, les supprimer
(`Suppr`), changer leur type, ou en faire des relais (`B`). Au doigt, le bouton **Multi** de la barre fait office de
`Ctrl`.

### Voies qui partagent des points

Départ commun, traversée, relais partagé au sommet : les voies d'une même photo peuvent avoir des points exactement
confondus.

- L'**aimant** (actif par défaut, case **Aimant** du menu ⋯ de la voie ou du tracé) accroche un point déplacé à moins de 10 px d'un
  point d'une autre voie ; maintenir `M` le coupe le temps d'un geste.
- Un point partagé est marqué d'un anneau pointillé. Sélectionné, il propose « Déplacer ensemble » : le glisser
  déplace aussi les points confondus des autres voies. `Alt`+glisser ne déplace que la voie sélectionnée.
- **Départ commun…** fait partir la voie d'un relais d'une autre voie : la partie commune n'est dessinée qu'une fois.
- La carte **Départ** de la fiche fait de même pour toute voie : « Part d'une autre voie », puis la voie et l'endroit
  (un relais, ou un point de son tracé). Une voie déjà tracée qui suit le début d'une autre devient sa **variante** :
  croquis propose le point où elle s'en sépare et retire la partie tracée en double (`Ctrl`+`Z` annule).
  « Au pied » la détache.
- Un tracé qui **finit** sur un point d'une autre voie (dernier clic, fin d'un trait, ou dernier point glissé avec
  l'aimant) la rejoint : c'est un départ variant. Pas de relais à la jonction ; la voie continue par le tracé de l'autre
  jusqu'à son sommet. Menu ⋯ du tracé : « Ne plus rejoindre la voie… » la détache.

### Simplifier un tracé

Un tracé fait à main levée peut avoir beaucoup de points. « **Simplifier…** » le remplace par une courbe équivalente
avec moins de points (par exemple « 33 → 9 points, écart max 1,2 px »). Un curseur règle la tolérance ; l'aperçu
montre le résultat par-dessus l'ancien tracé. Les extrémités, les relais et les angles sont gardés exactement.

### Images de référence

Pour retracer vos voies par-dessus le dessin d'un autre ouvreur, une photo peut porter une **image de référence** :
un calque semi-transparent, réservé à l'éditeur (jamais dans le PDF ni la page web). La section « Image de référence »
du panneau **Photos** permet d'en importer une, de choisir celle affichée (l'œil la masque), de régler son opacité et
de la caler :

- **À la main** (`A`) : glisser déplace la référence, `Maj`+molette la met à l'échelle, `Alt`+molette la fait tourner ;
- **Sur 2 points** : cliquer un point sur la référence puis le même sur la photo, deux fois ; croquis calcule le
  calage.

Le panneau Photos se ferme pendant le calage pour libérer la photo. La barre d'outils, en bleu, dit quel calage est
en cours ; **✓ Terminer** (ou `Échap`) garde le calage et revient à l'édition, **Annuler** quitte un calage sur
2 points inachevé. La consigne détaillée est dans le bandeau sous les outils. Le bouton ⟲ annule le calage. **Réglages précis** donne le libellé, les décalages (en % de la photo), la taille
et la rotation au chiffre près. `V` masque ou affiche la référence ; `C` (maintenu) la montre à 100 % pour comparer.

## Au doigt et au stylet

- **Au doigt** : toucher pour choisir ou poser un point, glisser un point ou le fond (pendant un tracé, glisser trace la voie d'un trait), **pincer** pour zoomer, **deux
  doigts** pour déplacer la vue (ce geste ne modifie jamais rien).
- **Au stylet** : dès le premier contact, la paume est ignorée et le doigt ne sert plus qu'à déplacer et zoomer (le
  bouton à main de la barre rend l'édition au doigt). Pendant un tracé, glisser le stylet trace la voie d'un trait :
  au lever, il est simplifié en points ordinaires. La gomme du stylet retire un point.
- **Plein écran** (`E`) : la photo seule. Sur téléphone, il s'ouvre en mode terrain (voir plus haut), puis **Tous les outils**. La barre du bas reprend celle du mode normal (Photos, zoom), avec en plus
  ‹ voie › (sur téléphone, il y est toujours : la liste est sous la photo), Annuler, Rétablir et **Infos** : la fiche courte de la voie (nom, cotation, longueur, statut) prend la place de Photos et du zoom dans la barre ; son bouton **Tout** pose la fiche complète et les onglets du secteur par-dessus la photo (en volet sous la photo sur téléphone, réglable à la poignée). La photo ne change jamais de taille : elle glisse juste ce qu'il faut pour que la voie reste visible.
  Le zoom est gardé d'un mode à l'autre ; une photo vue en entier est réajustée en douceur.
- **Pavé de cotation** : sur écran tactile, un petit clavier compose la cotation (chiffre, lettre, signe, et « / » pour une
  cotation double comme 6a/b ou 6c/7a) et rappelle celles déjà utilisées dans le secteur.
  Une voie à cheval sur deux niveaux (6c/7a, 8c+/9a) est tracée en dégradé, d'une couleur à l'autre.
- **Application Android** : le bouton Retour défait d'abord ce qui est ouvert (menu, panneau, tracé en cours…), puis
  revient à la page précédente.

## Numéros des voies

croquis tient les numéros en ordre pour vous, et dit toujours ce qu'il a fait :

- « + Voie après celle-ci » donne le numéro suivant (11 après 10) ; si 11 existe déjà, les voies suivantes avancent
  d'un cran, et un message propose plutôt « 10b » ;
- supprimer la voie 11 fait remonter les suivantes (« Garder les numéros » l'annule) ;
- déplacer une voie dans la liste, ou saisir un numéro déjà pris, renumérote les voies entre les deux places ;
- ⋯ › « Renuméroter dans l'ordre de la liste… » remet tout en ordre, avec un aperçu.

Les numéros sans chiffre en tête (`A`, `L1`) ne bougent jamais, ni les variantes déplacées (`11b`). Chaque opération
s'annule d'un `Ctrl+Z`.

> **Attention** : les liens vers une voie de la page web (`#voie-12`) suivent le numéro. Après une renumérotation, un
> lien déjà partagé peut viser une autre voie.

## Enregistrement, conflits et historique

### Tout s'enregistre tout seul

Une seconde environ après votre dernière modification, et tout de suite quand vous changez de page, de voie ou
d'onglet. `Ctrl+S` force l'enregistrement. Annuler et Rétablir continuent de marcher après un enregistrement.

croquis n'écrit jamais un fichier invalide : un champ incorrect (cotation illisible, latitude impossible, couleur en
cours de frappe…) garde sa dernière bonne valeur, le reste s'enregistre, et l'en-tête dit « Non enregistré : » avec
la raison. Si le serveur ne répond plus, croquis réessaie ; rien n'est perdu tant que la page reste ouverte.

### Fichier modifié ailleurs

Si un fichier change pendant que vous travaillez (autre onglet, autre personne, éditeur de texte), un bandeau le dit
avec deux choix : **Recharger** ou **Garder ma version** (la liste de ce qui serait remplacé est montrée). Rien n'est
écrasé en silence. À chaque session, croquis garde aussi une copie `.bak` de l'état d'avant votre première modification.

### Historique des versions

Si le dossier est versionné (menu ⋯ › **Historique**, « Activer l'historique », ou dépôt git existant), croquis garde chaque
étape de votre travail :

- une **version** est créée automatiquement après 3 minutes sans modification, avec un message qui nomme les secteurs
  touchés ; « **Enregistrer une version** » en crée une tout de suite ;
- le panneau Historique liste les versions du secteur ouvert (ou de tout le topo), avec ce qui a changé : voies
  ajoutées, renumérotées, cotations, tracés… ;
- **Revenir à cette version** rétablit un secteur, sans rien perdre : l'état actuel est d'abord gardé.

L'auteur des versions est l'identité git de la machine. Les versions restent sur la machine jusqu'à ce que vous
publiiez (voir [Publier](publier.md)).

## Aperçu PDF et apparence

### Aperçu PDF

Le bouton **PDF** de l'en-tête (ou `P`) ouvre à côté de la page le **vrai rendu** du PDF, page par page, avec vos
modifications en cours, même pas encore enregistrées. Sur un secteur, ce sont les pages de ce secteur ; sur les
informations d'un topo, la couverture et la présentation ; sur l'apparence, toutes les pages d'un secteur (le plus représentatif, ou celui que vous choisissez dans l'aperçu). L'aperçu se
rafraîchit tout seul, une seconde ou deux après une modification. Il faut que Typst soit installé.

« PDF complet » (menu Aperçu) construit le PDF de tout le topo et l'ouvre.

### Apparence

L'onglet **Apparence** d'un topo propose d'abord l'essentiel, en quatre étapes (allure d'ensemble, couleurs et
écriture, sur les photos, pages du PDF) :

- un **style** (Classique, Sobre, Compact, Balisage, Relief, Affiche), chacun avec sa vignette ; il donne aussi sa
  liste des voies ;
- une **palette** (Classique, Contrasté, Daltonisme, Doux, Dégradé), toutes vérifiées pour la lisibilité ;
- la **taille du texte** (Petit, Normal, Grand) et l'**écriture** (Manuscrite ou Sobre) ;
- la **liste des voies** de chaque secteur (Classique, Sentier balisé, Légende de carte, Affiche), sur la page web
  comme dans le PDF ; chaque style a la sienne par défaut ;
- le type de relais par défaut et les étiquettes L1, L2… des grandes voies ;
- un **grand aperçu** : les pages d'un secteur dans le PDF, photo et liste des voies, le secteur au choix.

« **Réglages détaillés** » donne accès à tout : couleur de chaque bande de cotation (avec son contraste vérifié et
un bouton « Utiliser du texte noir / blanc »), couleurs du texte et de l'accent, tailles, polices, allure du PDF
(marges, coins, titres, pied de page, rotation automatique des pages). Seules vos modifications sont écrites, dans un thème propre au topo
(`theme/theme.yaml`) ; le thème d'origine n'est jamais modifié. Voir aussi [Thèmes](contenu.md#thèmes).

## Raccourcis clavier

`?` affiche l'aide dans l'éditeur. Les principaux :

| Raccourci | Action |
|---|---|
| `S`, `T`, `R`, `D`, `K` | revenir aux voies, tracer, relais, annoter, dessin de la falaise |
| clic (pendant un tracé) | ajouter un point, du pied au sommet |
| `Maj`+clic (voie choisie) | insérer un point sur la courbe, sans la déformer |
| clic droit, `Suppr` | retirer le point survolé ou sélectionné |
| `B` / `Maj`+`B` | relais oui/non sur le point / type de relais suivant |
| `N` / `Maj`+`N` | type de nœud suivant / précédent (auto, lisse, symétrique, angle) |
| `Alt`+glisser une poignée | poignée indépendante (le nœud devient un angle) |
| `Alt`+glisser un nœud | déplacer ce nœud dans cette voie seulement |
| `Alt`+clic sur un tracé | choisir cette voie |
| `Ctrl`+clic, `Ctrl`+glisser, `Ctrl+A` | sélectionner plusieurs nœuds |
| `Maj`+clic, `Maj`+glisser, `Ctrl+A` (annotations) | choisir plusieurs annotations |
| `Ctrl+D`, `Ctrl+C`, `Ctrl+V` (annotations) | dupliquer, copier, coller des annotations (d'une photo à l'autre) |
| flèches (annotations) | décaler les annotations choisies d'un pixel (`Maj` : dix) |
| `M` (maintenu) | sans aimant, le temps du geste |
| `G` | cotation de la voie : position automatique |
| numéro puis `Entrée` ; `↑` `↓` | aller à une voie ; voie précédente, suivante |
| `/` | filtrer la liste des voies |
| `Échap` | refermer, un cran à la fois : panneau d'outil ou Tout, fiche Infos, tracé en cours, outil, nœuds, voie, plein écran |
| `Retour arrière` (pendant un tracé) | retirer le dernier point posé |
| molette ; glisser le fond | zoomer ; déplacer la vue (aussi `Espace`+glisser) |
| `F`, `+`, `-` | ajuster, zoomer, dézoomer |
| `E` | plein écran |
| `H` | masquer / afficher les tracés (pour comparer avec la photo) |
| `V` ; `C` (maintenu) ; `[` `]` | image de référence : afficher ; à 100 % ; opacité |
| `A` | caler l'image de référence |
| `P` | aperçu PDF |
| `Ctrl+Z`, `Ctrl+Maj+Z` | annuler, rétablir |
| `Ctrl+S` | enregistrer tout de suite |
| `?` | aide et raccourcis |

## Pour les curieux : sous le capot

Ces détails n'ont pas besoin d'être connus pour utiliser croquis, mais expliquent son comportement.

- **Deux adresses.** L'éditeur (et son API d'écriture) et la page web sont sur deux ports différents : le
  JavaScript d'un thème, exécuté par la page web, ne peut donc pas écrire dans vos fichiers.
- **Page web à la demande.** La page web d'un topo est construite à la première visite, puis reconstruite toute seule
  quelques secondes après une modification (une construction en cours est abandonnée si un fichier change encore).
  Modifier un site partagé ne reconstruit que les topos qui l'utilisent et qui ont été ouverts. Le lien « ✎ Éditer »
  de la page web ouvre ce qu'elle montre.
- **Écritures sûres.** Chaque fichier est écrit d'un coup (fichier temporaire puis renommage), en gardant les
  commentaires et l'ordre des clés. Si un fichier a changé sur le disque depuis sa lecture, l'écriture est refusée
  plutôt que d'écraser : c'est ce qui déclenche le bandeau « Fichier modifié ailleurs ». Deux topos qui partagent un
  site peuvent l'enregistrer en même temps sans rien perdre.
- **Confinement.** L'éditeur n'écrit que dans le dossier ouvert (et, dans une bibliothèque, chaque site dans son
  dossier) ; tout chemin qui en sortirait est refusé, et aucun lien symbolique n'est suivi. Les messages d'erreur ne
  montrent jamais de chemin absolu.
- **Anciennes adresses.** Les adresses des premières versions (`/edit/_topo`, `/edit/<secteur>`…) redirigent vers les
  nouvelles.

Le fonctionnement détaillé est décrit dans [DESIGN.md](../../DESIGN.md).
