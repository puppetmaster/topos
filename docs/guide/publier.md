# Publier et sauvegarder

Publier, c'est mettre la page web et le PDF de votre topo en ligne, et sauvegarder vos fichiers de travail (photos,
tracés, textes) hors de votre machine. Dans croquis, les deux se font d'un seul bouton : **Publier**, en haut de chaque
page d'un topo, dans l'éditeur comme dans l'application.

Il faut un compte gratuit chez un hébergeur de code : **GitHub** ou **Codeberg** (une association à but non lucratif).
croquis s'occupe de tout le reste.

## Sommaire

- [Votre compte](#votre-compte)
- [La première publication](#la-première-publication)
- [Les publications suivantes](#les-publications-suivantes)
- [Recevoir les erreurs signalées](#recevoir-les-erreurs-signalées)
- [Quand quelque chose bloque](#quand-quelque-chose-bloque)
- [Codeberg, Forgejo, Gitea](#codeberg-forgejo-gitea)
- [Utiliser des dépôts existants](#utiliser-des-dépôts-existants)
- [Ouvrir un topo depuis un compte en ligne](#ouvrir-un-topo-depuis-un-compte-en-ligne)
- [Publication automatique à plusieurs](#publication-automatique-à-plusieurs)
- [Héberger la page web soi-même](#héberger-la-page-web-soi-même)
- [Comment ça marche](#comment-ça-marche)

## Votre compte

Un appareil a **un seul compte** à la fois, GitHub ou Codeberg : c'est là que croquis sauvegarde vos topos et publie
leur page web. Le bouton **Compte**, en haut à droite de l'éditeur et de l'accueil (dans le menu ⋯ sur un petit
écran), dit qui est connecté : une pastille verte et votre identifiant, ou « Compte ». Il ouvre la fenêtre
**Compte** :

- **sans compte**, le choix de l'hébergeur, chacun avec ce qu'il permet :
  - **GitHub**, le plus courant : page web gratuite, publication automatique quand vous êtes plusieurs ;
  - **Codeberg**, une association à but non lucratif, en Europe : page web gratuite ;
  - **Mon propre serveur** (Forgejo ou Gitea) : sauvegarde seulement, pas de page web ;
- **avec un compte** : « Mes topos en ligne » (les retrouver sur un autre appareil) et « Se déconnecter ». Pour changer
  de compte, déconnectez celui-ci : rien n'est supprimé en ligne, vos topos et leur page web restent.

Publier se sert du même compte, et le demande s'il n'y en a pas encore.

## La première publication

1. Cliquez sur **Publier**.
2. Si git n'est pas installé sur la machine, la fenêtre explique comment faire, puis « C'est installé, continuer ».
3. **Connectez votre compte**, une fois pour toutes sur cet appareil (les mêmes cartes que la fenêtre Compte) :
   - **GitHub** : « Se connecter à GitHub » affiche un code de 8 caractères ; « Copier le code et ouvrir GitHub »,
     collez-le, cliquez sur *Authorize*. La fenêtre continue toute seule. Dans l'application Android, il n'y a pas de
     code : *Authorize*, et Croquis se rouvre, connecté ;
   - **Codeberg** : voir [plus bas](#codeberg-forgejo-gitea).
4. La fenêtre montre l'adresse qu'aura votre site, par exemple `https://moi.github.io/bouilland/`. Cochez « Proposer
   aussi le PDF » si vous voulez qu'il soit téléchargeable, puis **Publier**.

En un geste, croquis :

1. crée deux dépôts sur votre compte : la **sauvegarde**, privée, pour vos données (`bouilland-donnees`), et la
   **page web**, publique (`bouilland`). Vous n'avez aucun nom à choisir ; si un nom est déjà pris, croquis en prend un libre (`-2`, `-3`…),
   jamais un dépôt existant ;
2. **sauvegarde vos données** dans le dépôt privé ;
3. **construit le site** et le PDF, et les met en ligne ;
4. attend que l'hébergeur ait bien mis la nouvelle version en ligne, puis affiche « C'est en ligne ! » avec le lien.
   Pendant l'attente, un lien « le voir » ouvre déjà le site.

Vous pouvez fermer la fenêtre pendant la publication : elle se poursuit.

**Dans l'application Android**, c'est GitHub qui construit le site et le PDF, à partir des données envoyées : un téléphone n'a
pas la mémoire qu'il faut. La première publication met la publication automatique en service ;
ensuite, comptez quelques minutes, que Croquis soit ouvert ou non. Avec Codeberg, l'application ne fait que
sauvegarder les données.

## Les publications suivantes

Après chaque modification, le bouton **Publier** porte une pastille avec le nombre de modifications pas encore
publiées. Un clic suffit : croquis récupère d'abord ce qui a été modifié ailleurs (une autre machine, un autre membre de
l'équipe), le réunit avec votre travail, envoie le tout, puis remet le site à jour.

À l'ouverture d'un topo, croquis regarde si une version plus récente a été envoyée d'ailleurs, et le dit sous
l'en-tête : la recherche, le téléchargement, puis « Topo à jour » avec la date de la version affichée. Si votre topo n'est
pas à jour, un bandeau reste, avec la date de votre version, celle de la plus récente et son auteur ; **Mettre à jour**
enregistre vos modifications en cours et récupère la nouvelle version, sans rien envoyer. Sans réseau, le bandeau dit que
la vérification n'a pas pu se faire ; il se ferme.

Sans attendre de publier, croquis récupère aussi tout seul, toutes les deux minutes tant que l'éditeur est ouvert, ce que
les autres ont envoyé : les pages ouvertes se mettent à jour et un message dit qui a modifié le topo (« Topo mis à jour :
une version faite ailleurs par Camille récupérée », avec un lien vers l'**Historique**). Le message vient aussi pour
ce qui est arrivé juste à l'ouverture de croquis, et une seule fois par appareil. La fenêtre Publier dit quand croquis a
vérifié pour la dernière fois et ce qu'il a reçu. Rien n'est envoyé sans vous. Si
vous êtes en train de modifier un fichier, la récupération attend la prochaine version (quelques minutes de calme) :
une flèche ↓ sur le bouton **Publier** le signale, et un clic sur Publier la fait tout de suite ;
si les mêmes lignes ont changé des deux côtés, rien n'est touché : le bouton **Publier** porte un « ! » et vous laisse
choisir, fichier par fichier, quelle version garder.

## Recevoir les erreurs signalées

Relais abîmé, cotation à revoir, voie interdite : les grimpeurs le voient avant vous. Dans les **Informations** du topo,
la carte **Signaler une erreur** dit où arrivent leurs messages :

- une **adresse e-mail** : le lien ouvre leur messagerie. Elle est visible de tous sur le site : prenez de préférence une
  adresse faite pour cela ;
- un **dépôt GitHub ou Codeberg** (`https://github.com/compte/dépôt`) : le lien ouvre un nouveau ticket. Il faut un compte
  pour l'envoyer, et le dépôt doit être public ;
- toute autre adresse `https://…`, par exemple un **formulaire en ligne**, ouverte telle quelle.

À la publication suivante, chaque voie porte un lien « Signaler », et chaque page un lien « Signaler une erreur » en bas.
Le message est déjà rempli (voie, secteur, site, édition du topo, et l'adresse de la page si elle est connue) : il ne
reste qu'à dire ce qui ne va pas. Rien n'est envoyé sans le visiteur. Champ vide : aucun lien.

## Montrer la météo

Dans les informations du topo, la carte **Météo** ajoute au site la météo du jour et les conditions de grimpe. Chaque falaise
reçoit une note sur 10 et le meilleur moment de la journée ; le bloc se déplie pour montrer les jours suivants et ce qui la compose :

- **Rocher** : la pluie des sept derniers jours et le temps de séchage, heure par heure (plus lent au nord et sans soleil) ;
- **Adhérence** : la température du rocher, l'humidité de l'air, la condensation ;
- **Confort** : la température ressentie, le vent, le soleil ;
- **Temps** : le risque de pluie dans les heures qui viennent.

Le critère le plus mauvais plafonne la note, et un orage annoncé la met à 0. C'est une estimation, pensée pour du calcaire
vertical : elle ne remplace pas un coup d'œil sur place.

Il faut la **position** de la falaise (informations du site). Un secteur qui a une **orientation** montre aussi ses heures de
soleil, sans compter les arbres ni le relief. Le navigateur du visiteur interroge [Open-Meteo](https://open-meteo.com/), qui voit
son adresse IP ; ce service est gratuit pour un usage non commercial. Sans réseau, le bloc n'apparaît pas.

## Quand quelque chose bloque

croquis dit toujours quoi faire, avec un bouton pour le faire :

- **accès refusé** ou connexion expirée : « Se reconnecter » ;
- **jeton sans les bons droits** (Codeberg) : « Créer un nouveau jeton », avec le droit qui manque ;
- **git absent** : comment l'installer ;
- **PDF impossible** (Typst absent ou trop lent) : « Publier sans le PDF » ;
- **erreurs dans le topo** : la liste, avant même de publier ;
- **pas de réseau** : vérifier la connexion ;
- **quelqu'un a modifié les mêmes fichiers ailleurs** : « Choisir les versions à garder… ». Pour chaque fichier, les
  deux versions s'affichent côte à côte, les lignes qui diffèrent surlignées ; vous gardez la vôtre ou l'autre (ou
  tout d'un côté), puis croquis réunit, envoie et publie. Tant que vous n'avez rien choisi, rien n'est perdu ni publié.

## Codeberg, Forgejo, Gitea

[Codeberg](https://codeberg.org) est une alternative à GitHub gérée par une association. Dans Publier ou la fenêtre
Compte, choisissez **Codeberg** ; pour une autre instance, **Mon propre serveur**, puis son adresse.

**Se connecter.** Deux cas :

- quand l'application croquis est enregistrée sur Codeberg, « **Se connecter à Codeberg** » ouvre la page « Autoriser » de
  Codeberg, puis revient tout seul : rien à créer, rien à coller. Ce mode n'est disponible que si l'éditeur tourne sur
  cette machine ;
- sinon (ou en choisissant « utiliser un jeton d'accès ») : « Ouvrir la page des jetons », créez un jeton en cochant
  **repository : Lecture et écriture** et **user : Lecture et écriture** (nécessaire pour créer les dépôts), puis
  collez-le dans la fenêtre.

**Ce qui est publié** :

- sur **Codeberg**, le site va sur **Codeberg Pages**, à l'adresse `https://moi.codeberg.page/bouilland/`. croquis
  l'envoie directement au serveur de Codeberg Pages : aucun réglage à faire sur Codeberg ;
- une autre instance **Forgejo ou Gitea** n'héberge pas de site : le bouton devient **Sauvegarder** et range vos
  données dans un dépôt privé.

La publication automatique à plusieurs n'existe que sur GitHub.

## Utiliser des dépôts existants

Par défaut, croquis crée ses dépôts. Pour en utiliser d'autres : **Options** de la fenêtre Publier, « Utiliser un dépôt
existant… », à côté des données ou du site. La liste montre les dépôts où votre compte peut écrire.

- **Pour le site** : un dépôt public. Le **contenu** de sa branche du site (`gh-pages`, ou `pages` sur Codeberg) est remplacé à
  chaque publication, son historique est gardé ; ses autres branches ne sont pas touchées.
- **Pour les données** : un dépôt privé, de préférence (un dépôt public est signalé : vos photos y seraient visibles
  par tous). S'il contient déjà des données de topo, elles sont réunies avec les vôtres à la publication suivante ; si
  elles se contredisent, rien ne change et croquis propose d'en choisir un autre.

## Ouvrir un topo depuis un compte en ligne

Sur une nouvelle machine, ou pour travailler sur le topo d'un ami : **Ouvrir depuis un compte en ligne** (accueil, ou
menu « Mes topos »). Un assistant connecte votre compte s'il ne l'est pas encore (le même que pour Publier), puis
liste **vos topos** :

- un topo publié, ce sont deux dépôts : celui des **données** (le topo lui-même) et celui du **site**. L'assistant
  ne montre que les dépôts de données, chacun avec son site et son adresse en ligne ; une bibliothèque montre le
  site de chacun de ses topos ;
- **Copier et ouvrir** fait une copie du dépôt des données dans votre dossier des topos et l'ouvre ; Publier
  continue ensuite sur les mêmes dépôts ;
- un topo déjà copié sur l'appareil s'**ouvre** directement, sans nouvelle copie.

Les autres dépôts du compte n'apparaissent pas. Pour un dépôt qui n'est pas à vous (le topo public d'un ami), « Copier
un autre topo par son adresse » : collez l'adresse du dépôt des données.

En ligne de commande :

```sh
croquis clone moi/bouilland-donnees            # dépôt du compte connecté : copie dans ./bouilland
croquis clone https://codeberg.org/moi/bouilland-donnees.git mon-topo
croquis serve bouilland
```

La copie utilise le compte connecté dans Publier (dépôts privés compris), ou l'accès de git sur la machine pour un
autre hébergeur. Aucun jeton n'est écrit dans la copie. Le dépôt doit contenir un topo ou une bibliothèque, et le
dossier de destination être vide.

## Publication automatique à plusieurs

Quand plusieurs personnes travaillent sur un même topo, chacune publie ses données ; il serait pratique que le site
suive tout seul. Cochez **Publication automatique** (Options de Publier, sur GitHub, une fois le site publié) : à
chaque sauvegarde des données par n'importe qui, GitHub reconstruit et republie le site, même si votre machine est
éteinte. GitHub le construit avec la version de croquis du dernier envoi.

croquis installe pour cela un petit programme (un « workflow » GitHub Actions) dans le dépôt des données, avec une clé qui
ne donne accès qu'au dépôt du site. Décocher retire tout.

Pour mettre en place la même chose à la main, sans l'éditeur, voir
[publication automatique manuelle](publication-manuelle.md).

## Héberger la page web soi-même

La page web générée (`build/site/`, ou `croquis build --site`) est un simple dossier de fichiers : elle se publie sur
n'importe quel hébergement statique.

- **GitHub Pages ou Codeberg Pages** : le bouton Publier s'en charge.
- **Sans compte, à la main** : menu **Aperçu ▾ › Télécharger le site…** de l'éditeur : le site complet, en archive zip, à déposer chez n'importe quel hébergeur.
- **Votre serveur** : `task publish:rsync DEST=moi@serveur:/var/www/topo`.
- **La branche d'un dépôt git** : `task publish:pages PAGES_REMOTE=<remote>` (voir
  [publication manuelle](publication-manuelle.md)).
- **Une clé SSH ou un autre hébergeur** : la clé `publish:` de `topo.yaml` est toujours lue ; Publier utilise alors
  l'accès de git de la machine :

  ```yaml
  publish: {git: git@github.com:moi/mon-topo.git, branch: gh-pages, pdf: true}
  ```

Réglages conseillés du serveur : HTTPS ; `Cache-Control: no-cache` pour `sw.js`, `manifest.webmanifest` et les
`.html` ; un cache court (10 minutes à 1 jour) pour `assets/` et les images ; compression gzip ou brotli pour HTML,
CSS, JS et JSON.

**Aperçu quand on partage le lien.** Collée dans une messagerie ou sur un réseau social, l'adresse d'une page du site
affiche une carte : titre, description, photo (la photo du secteur pour une page de secteur). Pour la photo et le lien,
le site doit connaître son adresse complète : celle de GitHub Pages est devinée ; pour un domaine à vous, Codeberg ou
votre serveur, renseignez-la dans **Informations › Adresse du site publié** (clé `url:` de `topo.yaml`). Le site
publie alors aussi `sitemap.xml`, la liste de ses pages pour les moteurs de recherche, et, à la racine d'un domaine,
`robots.txt` qui l'indique.

**Limites de GitHub Pages** : un fichier de plus de 100 Mo est refusé (un PDF trop lourd : réduisez la taille des
photos), un site ne devrait pas dépasser 1 Go, et tout ce qui est publié est public, PDF compris.

## Comment ça marche

- **Le compte** est rangé sur la machine, lisible par vous seul (`~/.config/topo/github.json` sous Linux). Il n'est
  jamais envoyé au navigateur. git reçoit l'accès le temps d'une commande, par l'environnement : rien n'est écrit dans
  sa configuration ni dans l'adresse d'un dépôt. « Se déconnecter » oublie le compte ; on peut aussi retirer l'accès
  depuis GitHub (*Settings › Applications*).
- **Droits demandés à GitHub** : `repo` (créer et écrire les dépôts) et `workflow` (publication automatique).
- **Sur Codeberg**, une connexion par « Autoriser » donne un jeton avec les droits du compte (Forgejo ne permet pas de
  les limiter) ; il expire au bout d'une heure et croquis le renouvelle tout seul.
- **Le dépôt du site** ne contient que le site, jamais vos fichiers de travail. Chaque publication y ajoute une
  version, signée d'une identité neutre (`topo`), sans jamais effacer l'historique ; un fichier `CNAME` (domaine
  personnalisé) est conservé. Garde-fous : aucun fichier caché ni lien symbolique, fichiers de moins de 100 Mo.
- **Les données** sont un dépôt git ordinaire : un dossier déjà relié à un autre dépôt (adresse SSH, autre hébergeur)
  est sauvegardé avec l'accès de git de la machine.
- Le code de chaque hébergeur est dans `internal/forge` ; en ajouter un, c'est écrire une implémentation de plus.
