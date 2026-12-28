# Recette : plan de test manuel

Les tests automatiques (`task test`) couvrent la logique ; ce plan couvre ce qu'ils ne voient pas : les vrais
hébergeurs (GitHub, Codeberg), l'application de bureau et le rendu sur téléphone. À dérouler avant de fusionner une
branche qui touche la publication, les hébergeurs, l'ouverture de dossiers ou le site web, et avant une version.

Notez pour chaque point : OK, ou ce qui coince avec le message exact affiché.

## Préparation

- **Comptes** : un compte GitHub et un compte Codeberg de test (pas ceux d'un vrai topo).
- **Binaire** à jour :
  ```sh
  go build -o /tmp/croquis ./cmd/croquis
  ```
- **Éditeur isolé** (compte rangé à part, pas dans votre configuration) :
  ```sh
  XDG_CONFIG_HOME=/tmp/topo-recette /tmp/croquis serve <copie d'un topo> --addr 127.0.0.1:8099
  ```
  Utilisez une copie d'un topo qui a un parking ou un pied de falaise (section Accès du site).
- **Application de bureau** (votre vrai compte, `~/.config/topo/`) :
  ```sh
  task desktop:run
  ```
- **Jetons Codeberg** (Paramètres › Applications) : un **complet** (`repository` et `user` en lecture et écriture) et
  un **incomplet** (`user` en lecture seule).

## 1. Publier sur Codeberg

1. Publier › carte « Codeberg ».
2. Collez le jeton **incomplet**, « Connecter », puis « Publier » : « Le jeton donné à croquis n'a pas tous les droits
   nécessaires », avec le droit manquant (`write:user`) et le bouton « Créer un nouveau jeton ». Aucun dépôt créé.
3. « Créer un nouveau jeton », collez le jeton **complet**, « Publier » : étapes jusqu'à « Envoi du site à Codeberg
   Pages », puis « C'est en ligne ! ». Deux dépôts créés : `<titre>-donnees` (privé), `<titre>` (public, branche
   `pages`). **Aucun webhook** sur le dépôt du site (Paramètres › Webhooks).
4. Le site `https://<compte>.codeberg.page/<titre>/` s'affiche, PDF compris.
5. Modifiez un texte visible, « Publier à nouveau » : la modification est en ligne à la fin, sans rien faire sur
   Codeberg.

## 2. Utiliser un dépôt existant (Publier › Options)

1. « Utiliser un dépôt existant… » à côté de **Site** : seuls les dépôts **publics** où le compte écrit sont listés ;
   le filtre marche ; « Annuler » ne change rien.
2. Créez un dépôt public vide `essai-site`, choisissez-le, publiez : le site est en ligne sur
   `https://<compte>.codeberg.page/essai-site/`, et `topo.yaml` a `publish: {git: …/essai-site.git, branch: pages}`.
3. **Données** vers un dépôt privé **vide** (`essai-donnees`) : publiez ; les données y sont.
4. **Données** vers un dépôt **public** : la fenêtre avertit que les données seraient visibles par tous.
5. **Données** vers un dépôt dont un fichier contredit le dossier (par exemple un `topo.yaml` différent) : « Le dépôt
   choisi pour les données ne correspond pas à ce dossier », bouton « Choisir un autre dépôt » ; le dossier n'a pas
   changé (Historique).
6. **Données** vers un dépôt rempli sur une autre branche (`master`) : même écran, le message cite la branche.
7. Remettez les dépôts d'origine.

## 3. Ouvrir un topo depuis GitHub ou Codeberg

### En ligne de commande

Avec un compte connecté dans `~/.config/topo/` :

1. `/tmp/croquis clone <compte>/<titre>-donnees /tmp/essai-clone` : « copié dans … ». Le dossier contient le topo ;
   `git -C /tmp/essai-clone remote -v` montre l'adresse du dépôt, **sans jeton** ; `.git/config` n'en contient pas.
2. `/tmp/croquis serve /tmp/essai-clone`, Publier : « Tout est publié et sauvegardé », mêmes dépôts que l'original.
3. Même commande une deuxième fois : refus, le dossier n'est pas vide.
4. Un dépôt qui n'est pas un topo (le dépôt du site, par exemple) : « n'est pas un dépôt de données de topo », aucun
   dossier laissé.
5. Une adresse complète d'un autre hébergeur que celui du compte : copiée avec l'accès de git de la machine.

### Dans l'application de bureau

1. Accueil › « Ouvrir depuis un compte en ligne… » sans compte connecté : l'assistant propose GitHub, Codeberg ou
   un autre hébergeur. Se connecter (GitHub : code ; Codeberg : jeton, ou page « Autoriser » si l'application OAuth
   est inscrite) : la liste arrive sans fermer l'assistant.
2. La liste ne montre que les **topos** : chaque dépôt de données avec son site (`compte/dépôt` et adresse en ligne) ;
   une bibliothèque, le site de chacun de ses topos ; ni le dépôt du site, ni les autres dépôts du compte. Plus de six
   topos : un champ de recherche.
3. Un topo déjà copié dans le dossier des topos : « Déjà sur cet appareil », bouton **Ouvrir** (pas de nouvelle
   copie).
4. « Se déconnecter » : confirmation, puis retour au choix de l'hébergeur (Publier demande aussi de se reconnecter) ;
   le bouton Compte de l'en-tête repasse à « Se connecter ».
5. « Copier et ouvrir » : un sous-dossier au nom du dépôt (sans « -donnees ») est créé dans le dossier des topos et
   ouvert dans l'éditeur ; il apparaît dans « Récemment ouverts ».
6. Avec un topo ouvert : menu « Mes topos › Ouvrir depuis un compte en ligne… » : le même assistant.
7. Les liens (page de GitHub, page des jetons, sites) s'ouvrent dans le navigateur du système.

## 4. Naviguer entre les topos (menu « Mes topos »)

### `croquis serve`

1. Lancez `croquis serve` sur un dossier : le menu « Mes topos » (à gauche de l'en-tête) porte son nom.
2. « Ouvrir un dossier… », chemin d'un autre topo : l'éditeur passe à ce dossier sans rechargement manuel, même
   adresse ; le premier reste dans la liste. Revenez-y d'un clic.
3. « Ouvrir depuis un compte en ligne… » : liste des dépôts du compte connecté (ou adresse), dossier où ranger la
   copie ; la copie s'ouvre.
4. « Nouveau topo… », titre « Essai » (dossier proposé d'après le titre) : le topo s'ouvre, sans erreur (un site,
   un secteur vide) ; `croquis check` sur son dossier ne signale rien.
5. « Nouvelle bibliothèque… », un dossier vide : elle s'ouvre ; son menu propose alors « Nouveau topo dans … » (le
   formulaire de l'onglet Topos), et le topo créé s'ouvre.
6. `croquis serve <dossier> --addr 0.0.0.0:8080` (avec le jeton) : le menu ne propose que les dossiers récents ; un
   chemin tapé est refusé.
7. Un dossier récent supprimé du disque : grisé, « introuvable » ; « Les retirer tous de la liste ».

### Application de bureau

1. Le menu « Mes topos » liste les mêmes dossiers récents que `croquis serve`.
2. « Ouvrir un dossier… » ouvre le dialogue du système ; la fenêtre passe à l'autre dossier.
3. « Ouvrir depuis un compte en ligne… » : choix du dépôt, puis dialogue du dossier parent.

### Service hébergé

1. Le menu liste les espaces du compte ; un clic ouvre l'éditeur de l'espace ; « Tous mes espaces » mène à la page du
   compte. Aucune action « Ouvrir un dossier ».
2. Administration › Créer un espace avec « Importer depuis un dépôt » : un dépôt public de données de topo ; l'espace
   contient le topo importé. Avec un dépôt privé et son jeton : même chose ; le jeton n'apparaît nulle part
   (journaux, page).
3. Adresse refusée : `http://…`, `https://localhost/…`, une adresse IP interne, un dépôt qui n'est pas un topo ; aucun
   espace créé.

## 5. Accueil, premiers pas, connexion et conflits

1. `croquis serve` lancé dans un dossier vide : l'accueil (Nouveau topo, Ouvrir depuis un compte en ligne, Ouvrir un
   dossier, Nouvelle bibliothèque, dossiers récents). « Nouveau topo », titre « Essai » : le topo s'ouvre ;
   « Mes topos › Tous mes topos » y ramène. `croquis serve --addr 0.0.0.0:8080` sans dossier : refus clair.
2. Le topo neuf montre « Premiers pas » 0 sur 5 ; ajouter une photo, tracer une voie, renseigner le parking, changer
   les auteurs : chaque ligne se coche ; « Masquer » la retire pour ce topo.
3. Un secteur qui cite une photo absente : bandeau « Une image est introuvable dans le secteur … » et bouton « Ouvrir
   le secteur ».
4. Codeberg avec l'application enregistrée (`TOPO_CODEBERG_CLIENT_ID=…`) : « Se connecter à Codeberg » ouvre la page
   « Autoriser » ; après autorisation, l'onglet dit « Connecté à Codeberg » et l'assistant passe à la publication sans
   rien coller. Une heure plus tard, publier marche encore (jeton renouvelé).
   Sur un téléphone Android (APK avec `CROQUIS_GITHUB_CLIENT_SECRET`) : Compte › GitHub ouvre la page « Authorize » ;
   l'accord rouvre Croquis, connecté, aussi quand l'application a été fermée entre-temps (balayée des récentes).
5. Conflit : modifier le même secteur sur deux copies, publier l'une puis l'autre : « Choisir les versions à garder… »
   montre les deux versions ; garder l'autre version, puis la publication se termine ; l'autre copie récupère le
   résultat.
6. Pendant « Mise en ligne », le lien « le voir ↗ » ouvre le site.
7. Dossier des topos : l'accueil affiche « Vos topos sont rangés dans ~/Topos » ; « Nouveau topo » ne demande qu'un
   titre et crée `~/Topos/<titre>` ; « Changer… » vers un autre dossier, puis vers un topo (refusé).
8. Téléphone : `croquis serve <topo> --addr <ip>:<port>`, lien avec jeton ouvert depuis une messagerie : l'éditeur
   s'ouvre (pas de « jeton manquant ») ; « Nouveau topo » crée dans le dossier des topos ; un chemin hors de ce
   dossier est refusé.

## 6. Version du format des fichiers

1. `/tmp/croquis version` : « (format des fichiers : N) », N étant le format courant (`FormatVersion` de `internal/model/format.go`).
2. `/tmp/croquis init /tmp/nouveau` : `topo.yaml` commence par `format: 1` (un fichier ne passe à un format plus récent que s'il en utilise une nouveauté).
3. Dans une copie d'un topo, `format: 99` en tête de `topo.yaml`, puis `croquis check` : « au format 99, plus récent que
   celui que lit cette version de croquis (format N) : mettez croquis à jour : … ». Même chose dans l'éditeur.
4. `format: 0` ou `format: deux` : erreur « format … invalide ».

## 7. Site web sur téléphone : section Accès

Sur un vrai téléphone, page du site (ou accueil d'un topo à un seul site) :

1. La section « Accès » est **repliée** au chargement ; un toucher l'ouvre. Sur ordinateur, elle est ouverte.
2. Une ligne par point (parking, pied de la falaise, position du site) : nom, coordonnées, « Itinéraire », ⋯.
3. Toucher les coordonnées : « Copié », puis le collage donne `lat, lon`.
4. ⋯ : « Application de cartes » (sur iPhone : vérifier que quelque chose s'ouvre), Google Maps, « Voir sur la
   carte » ; toucher ailleurs ferme le menu ; un seul menu ouvert à la fois.
5. Impression (aperçu) : la section est ouverte, sans les boutons.

## 8. GitHub (non-régression)

1. Publier avec un compte GitHub : connexion par code, puis jusqu'à « C'est en ligne ! » (GitHub Pages).
2. Options › « Utiliser un dépôt existant… » : vos dépôts GitHub.
3. Publication automatique à plusieurs : la case est toujours là (GitHub seulement).

## 9. Application Android

Sur la tablette, dans Termux : `git pull`, puis `go-task android:install` (APK construit et signé par votre clé, installé
par-dessus l'ancien). Un compte de test GitHub ou Codeberg.

1. **Dossier des topos** : au lancement, l'ancien dossier s'ouvre comme avant. Retour (tout en haut) › « Changer de
   dossier… » › un dossier **vide** (`Documents/topos-essai`) : « Mon topo » y est créé et s'ouvre.
2. **Mes topos** : le menu liste les topos du dossier ; « Nouveau topo… » (un titre) crée et ouvre le topo, sans
   relancer l'application ; revenir au premier par le menu. Aucune page « jeton d'accès manquant ».
3. **Ouvrir depuis un compte en ligne** : l'assistant connecte le compte (la page de connexion s'ouvre dans le
   navigateur ; revenir à Croquis), liste vos topos ; « Copier et ouvrir » un topo privé : il s'ouvre, rangé dans le
   dossier des topos. Puis un topo **public** d'un autre compte par son adresse `https://…`.
4. **Publier** depuis la tablette, en Wi-Fi puis en 4G (le réseau change pendant que l'application tourne) : jusqu'à
   « C'est en ligne ! », le site et le PDF construits par GitHub (étape « Construction par GitHub »). Aucun aperçu PDF ni
   « PDF complet » proposé. Avec un compte Codeberg : « Données sauvegardées », sans site.
5. **Historique** : modifier un secteur, ouvrir l'historique, une version apparaît ; revenir à une version.
6. **Travail à plusieurs** : modifier le même secteur sur l'ordinateur, publier ; sur la tablette, publier : la fusion
   (ou la résolution d'un conflit) se fait.
7. **Liens** : dans les informations d'un topo, un lien `https://…` s'ouvre dans le navigateur ; le catalogue
   « Exporter (.po) » de l'onglet Traductions arrive dans Téléchargements.
8. En cas d'échec, Retour (tout en haut) affiche les dernières lignes du journal : notez-les.

9. **Mode terrain** (téléphone) : le bouton plein écran, sur la photo d'un secteur ; « Prendre une photo » ouvre l'appareil photo ;
   glisser le doigt du pied au sommet crée la voie, puis cotation et « Voie suivante » ; deux doigts zooment ; tourner le
   téléphone ne perd rien ; « Tous les outils » puis « Terrain » : la voie choisie le reste ; le bouton du coin quitte.

## 10. Topos multilingues

Un topo avec `langs: [en]` (onglet Informations › « Publier aussi en »), au moins une traduction faite.

1. Page web sur téléphone : le sélecteur FR | EN en haut de chaque page passe à la même page dans l'autre langue ;
   `/en/` est servi.
2. `croquis build --pdf` : un PDF par langue (`build/pdf/`, `build/en/pdf/`) ; l'anglais porte les textes traduits.
3. `croquis translations export <topo>` : le `.po` s'ouvre dans Poedit ; une traduction faite là, puis
   `translations import`, apparaît dans l'onglet Traductions.

## 11. Voies choisies et fascicule

Un topo dont au moins une voie est mise en avant (carte « Voie choisie », 1 à 3 dégaines) et `pdf.booklet: true`.

1. PDF imprimé ou à l'écran : fiches « Voies choisies » (page entière pour 3 dégaines, demi-page sinon), gros plan
   lisible, textes sans débord.
2. `build/pdf-choices/<site>/` contient le fascicule ; avec le PDF joint au site, il est dans les téléchargements.

## 12. Aperçus de partage

Un topo publié avec une adresse de site (`url:`, ou GitHub Pages devinée).

1. Coller le lien d'une page de secteur dans une vraie messagerie : titre, description et photo s'affichent.
2. `<adresse>/sitemap.xml` répond et liste les pages (et les langues).

## 13. Carnet, signalement et sentier sur le site publié

Sur un vrai téléphone, le site d'un topo enregistré avec la version à essayer.

1. **Carnet** : cocher une voie, recharger : elle reste cochée, à la date du jour ; « Mon carnet » dans « Toutes les
   voies » la compte. « Garder une copie » donne un fichier ; « Reprendre une copie » le relit sur un autre appareil.
2. Renuméroter ou renommer cette voie dans l'éditeur, publier : elle est toujours cochée.
3. **Signaler** : Informations › « Signaler une erreur » avec une adresse e-mail, publier ; le lien d'une voie ouvre la
   messagerie, message déjà rempli. Champ vidé, publier : plus aucun lien.
4. **GPX** : importer la trace d'une marche dans les informations du site, publier ; le fichier GPX de la section Accès
   s'ouvre dans une application de randonnée, avec le parking et le sentier.

## Après la recette

Supprimez les dépôts de test sur GitHub et Codeberg, et les jetons créés pour l'occasion.
