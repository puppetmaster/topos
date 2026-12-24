# Sécurité

croquis est pensé pour une personne qui travaille sur sa propre machine. Deux principes guident tout le reste :

- **ce que l'on reçoit d'autrui n'est pas de confiance** : un topo ou un thème copié d'Internet ne doit pouvoir ni
  lire ni écrire hors de son dossier, ni exécuter quoi que ce soit chez vous ;
- **l'éditeur écrit dans vos fichiers** : il n'écoute que sur votre machine, sauf si vous le demandez.

Pour signaler une faille, voir [SECURITY.md](../../SECURITY.md).

## Ce qu'il faut savoir

### L'éditeur sur votre machine

`croquis serve` écoute sur `127.0.0.1` par défaut : seul votre ordinateur peut l'atteindre. Aucun mot de passe n'est
demandé, pour que l'adresse `http://localhost:8080` tapée à la main ou un favori continuent de marcher. Mais **tout
utilisateur de la même machine** pourrait l'atteindre : sur un ordinateur partagé, préférez l'application de bureau,
ou un conteneur.

L'**application de bureau** exige toujours un jeton secret, que seule sa fenêtre connaît : aucun autre programme de
la machine ne peut écrire par elle.

### L'éditeur sur le réseau

Pour travailler depuis un téléphone ou une tablette : `croquis serve mon-topo --addr 192.168.1.10:8080`. croquis exige alors
un **jeton d'accès**, affiché au démarrage dans l'adresse à ouvrir (`?token=…`) ; il est gardé en cookie à la première
visite. Sur le réseau :

- on ne peut ouvrir et créer des topos que **dans le dossier des topos**, jamais ailleurs sur le disque ;
- l'accueil n'est pas servi ;
- le trafic n'est pas chiffré (HTTP) : ne le faites que sur un **réseau de confiance** (chez vous), ou derrière un
  tunnel SSH (`ssh -L 8080:127.0.0.1:8080 machine`).

L'aperçu des pages web (site, PDF, rechargement automatique) est servi à part, sur le port qui suit celui de
l'éditeur (8081 pour `--addr …:8080`), ou sur un port libre s'il est pris. Pour le choisir, par exemple pour un
pare-feu ou un tunnel : `--preview-addr 192.168.1.10:9090` (ou `:9090`, ou `9090`) ; croquis refuse alors de
démarrer si ce port est occupé ou s'il est celui de l'éditeur.

### Les thèmes sont du code

Un thème contient des gabarits, du JavaScript et du code Typst : n'utilisez que des thèmes de source sûre. Un thème
situé hors du dossier du topo est refusé, sauf avec `--allow-external-theme`.

### Vos comptes en ligne

Le compte GitHub ou Codeberg connecté par Publier est rangé sur la machine, lisible par vous seul, et n'est jamais
envoyé au navigateur ni écrit dans un dépôt. Voir [Publier › Comment ça marche](publier.md#comment-ça-marche).

## Détails techniques

### Fichiers

- Tous les chemins d'un topo (introduction, couverture, panorama, secteurs, photos, illustrations, références)
  doivent rester dans son dossier ; dans une bibliothèque, ceux d'un site dans le dossier de ce site, ceux d'un topo
  dans celui du topo. Sinon `croquis check`, `build` et `serve` s'arrêtent avec un message.
- Aucune écriture ne suit un lien symbolique ; un dossier `build/` (ou `-o`) qui en serait un est refusé.
- Les noms réservés de Windows (`CON`, `NUL`, `COM1`…) et les noms finissant par un point ou une espace sont refusés,
  sur toutes les plateformes. Les identifiants de photo suivent `^[a-z0-9][a-z0-9_-]{0,63}$`.
- `croquis build -o <dossier>` ne supprime que ce que topo a créé : `site/` et `pdf/` sont marqués par un fichier voisin
  (`.site.topo-output`, `.pdf.topo-output`). Un dossier existant, non vide et sans ce marqueur est refusé.
- Images limitées à 80 mégapixels, 20 000 px de côté et 512 Mo une fois décodées (un PNG 16 bits compte 8 octets par
  pixel : enregistrez-le en 8 bits).

### Page web et PDF

- Liens Markdown : sur la page web, seuls les liens relatifs, les ancres (`#id`) et les adresses `http`, `https`,
  `mailto` sont gardés ; tout autre schéma (`javascript:`, `data:`, `file:`…) et les liens `//hôte` deviennent du
  texte. Dans le PDF, seuls les liens absolus `http`, `https` et `mailto` sont actifs.
- La page web générée interdit tout script en ligne et toute ressource externe (en-tête CSP) : les cartes et
  itinéraires sont de simples liens.
- Seuls les fichiers `css`, `js`, `woff2`, `woff`, `ttf`, `otf`, `svg`, `png`, `jpg`, `jpeg`, `webp` et `ico` d'un
  thème sont publiés (plus les licences des polices) ; ses liens symboliques sortants sont refusés.
- Typst est lancé avec un délai maximal (5 minutes, `--typst-timeout` ou `TOPO_TYPST_TIMEOUT`), sans dossier de
  paquets, et le réseau lui est coupé.

### Éditeur

- L'en-tête `Host` est toujours vérifié (`--allow-host` pour d'autres noms), contre le « DNS rebinding ». Les écritures
  exigent une `Origin` identique à celle de l'éditeur.
- Le jeton d'accès, quand il est exigé, est gardé dans un cookie propre au port (`topo_token_<port>`, HttpOnly,
  SameSite=Strict). Un lien avec jeton ouvert depuis une autre application dépose le cookie puis repart vers l'éditeur
  par une navigation du même site, pour que le cookie suive.
- La page web de l'aperçu est servie sur un autre port, donc une autre origine : son JavaScript ne peut pas appeler
  l'API d'écriture.
- L'accueil (`croquis serve` sans dossier) n'est servi que sur cette machine et vérifie lui aussi l'en-tête `Host`.
- Le retour de Codeberg après « Autoriser » (`/oauth/callback`) est la seule adresse servie sans jeton : il n'est
  accepté qu'avec le paramètre `state` tiré au départ, une seule fois, pendant 10 minutes.
- Aperçu PDF et PDF complet : mêmes contrôles que les écritures, brouillon limité à 2 Mio, 40 demandes par
  10 secondes au plus, un seul rendu à la fois ; rien n'est écrit dans le topo.
- Application de bureau : les liens « nouvel onglet » s'ouvrent dans le navigateur du système (`http` et `https`
  seulement).
- Application Android : jeton exigé (les autres applications du téléphone joignent `127.0.0.1`), ni accueil ni chemin
  tapé ; la WebView ne charge que l'origine de l'éditeur et celle de ses pages web (le cookie du jeton vaut pour tout
  `127.0.0.1`, quel que soit le port) ; les liens extérieurs (`http`, `https`, `mailto`, `geo`, `tel` seulement)
  partent dans le navigateur. git n'accepte que les dépôts du dossier des topos (`safe.directory`).

### Service hébergé

Le service hébergé (`croquis-host`) a son propre modèle : comptes, rôles, espaces. Voir
[docs/hebergement.md](../hebergement.md). Créer un espace depuis un dépôt n'accepte qu'une adresse `https` vers un
hôte public (ni fichier local, ni réseau interne, ni redirection) ; le jeton éventuel ne sert qu'à la copie.

Les audits de sécurité passés sont dans [docs/](../).
