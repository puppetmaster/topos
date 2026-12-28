# Croquis, l'application de bureau

L'éditeur de topos dans une vraie fenêtre, sur Windows, macOS et Linux : rien à lancer à côté, pas de navigateur à
ouvrir. C'est la façon la plus simple d'utiliser croquis.

## Installer

Téléchargez le paquet de votre système sur la [page des versions](https://github.com/puppetmaster/topos/releases).
Typst, qui fabrique le PDF, est fourni. Pour publier ou garder un historique, il faut aussi git : s'il manque, la fenêtre Publier explique comment
l'installer.

**Windows** (`Croquis-<version>-windows-x86_64.zip`) : décompressez le dossier où vous voulez, puis lancez `Croquis.exe`.
L'application n'est pas signée : Windows peut afficher un avertissement SmartScreen ; cliquez sur « Informations
complémentaires », puis « Exécuter quand même ».

**macOS** (`Croquis-<version>-macos-arm64.zip` pour les Mac Apple Silicon, `-x86_64` pour les Mac Intel) : décompressez,
puis glissez `Croquis.app` dans Applications. L'application n'est pas encore validée par Apple : au premier lancement,
faites un clic droit sur Croquis › Ouvrir, puis Ouvrir (ou Réglages Système › Confidentialité et sécurité › « Ouvrir quand
même »).

**Linux** (`croquis-desktop-<version>-linux-x86_64.tar.gz`) : décompressez, puis lancez `./install.sh`. Croquis s'installe
dans votre dossier personnel (`~/.local`), sans droits d'administration, et apparaît dans le menu des applications.
Il a besoin de GTK 4 et WebKitGTK 6, déjà présents sur la plupart des distributions récentes ; sinon :

| Distribution | Paquets |
|---|---|
| Debian, Ubuntu 24.04 et plus récent | `libgtk-4-1 libwebkitgtk-6.0-4` |
| Fedora | `gtk4 webkitgtk6.0` |
| Arch | `gtk4 webkitgtk-6.0` |

**Arch Linux** : le dépôt pacman `topos` apporte l'application et la commande `croquis` (paquet `croquis`, qui remplace l'ancien paquet `topos` ; `topo` reste un autre nom de la commande), et les met à jour avec le
reste du système. Une fois, importez la clé qui signe le dépôt et vérifiez son empreinte
(`9B9D39EEE8E95AA4D89000E6C10D4A1829564783`) :

```sh
curl -LO https://github.com/puppetmaster/topos/releases/download/arch/topos.asc
sudo pacman-key --add topos.asc
sudo pacman-key --lsign-key 9B9D39EEE8E95AA4D89000E6C10D4A1829564783
```

puis ajoutez le dépôt à la fin de `/etc/pacman.conf` et installez :

```ini
[topos]
Server = https://github.com/puppetmaster/topos/releases/download/arch
```

```sh
sudo pacman -Syu croquis
```

Le paquet de chaque version (`croquis-<version>-1-x86_64.pkg.tar.zst`) est aussi joint à sa page de version :
`sudo pacman -U croquis-*.pkg.tar.zst` l'installe sans le dépôt.

Les fichiers `SHA256SUMS-desktop` et `SHA256SUMS-macos` donnent l'empreinte de chaque paquet, pour vérifier un téléchargement.

## Premiers pas

Au premier lancement, l'**accueil** s'ouvre :

- **Nouveau topo** : donnez un titre, croquis crée le topo dans votre dossier des topos (`~/Topos`) et l'ouvre ;
- **Ouvrir depuis un compte en ligne** (GitHub, Codeberg) : retrouver un topo déjà sauvegardé, sur une nouvelle machine ou pour
  travailler à plusieurs ;
- **Ouvrir un dossier** : un topo ou une bibliothèque déjà sur votre ordinateur ;
- **Nouvelle bibliothèque** : pour plusieurs topos qui partagent leurs falaises ;
- vos **dossiers récents**.

Ensuite, Croquis rouvre tout seul le dernier topo ouvert. Pour la suite, le [guide de
l'éditeur](../docs/guide/editeur.md) explique tout, du premier tracé à la publication.

## Au quotidien

- **Changer de topo** : le menu « Mes topos », en haut à gauche de l'éditeur, ou le menu **Fichier** (`Ctrl+O` pour
  ouvrir un dossier, `Ctrl+N` pour une nouvelle bibliothèque, « Accueil » pour revenir à l'accueil).
- **Publier** : le bouton **Publier** de l'éditeur met votre topo en ligne et sauvegarde votre travail (voir
  [Publier et sauvegarder](../docs/guide/publier.md)).
- **Voir la page web ou le PDF complet** : ils s'ouvrent dans votre navigateur habituel (la fenêtre n'a pas
  d'onglets).
- **Ouvrir le dossier d'un topo** dans le gestionnaire de fichiers : menu Fichier.
- **Masquer la barre de menu** (Linux, Windows) : menu Affichage ; `Ctrl+Maj+M` la fait revenir.
- **Fermer** : rien n'est perdu, l'éditeur s'arrête proprement et garde une dernière version si l'historique est
  activé.

Un dossier peut aussi être donné au lancement : `croquis-desktop mon-topo`.

Vos préférences sont dans le dossier de configuration (`~/.config/topo/` sous Linux) : `recent.json` (dossiers
récents et dossier des topos, partagés avec `croquis serve`) et `desktop.json` (barre de menu).

## Pour les développeurs

### Comment ça marche

L'application lance l'éditeur de croquis (`internal/editor`) sur `127.0.0.1`, sur un port libre, et l'affiche dans sa
fenêtre. L'éditeur exige toujours un jeton d'accès que seule la fenêtre connaît : aucun autre programme de la machine
ne peut écrire par lui.

L'éditeur sait qu'il tourne dans l'application (`desktop: true` dans `/api/workspace`). Les liens « nouvel onglet »
passent alors par `POST /api/desktop/open` (`internal/editor/desktop_api.go`) et s'ouvrent dans le navigateur du
système ; une adresse de l'éditeur y reçoit le jeton, puisque ce navigateur n'a pas le cookie de la fenêtre.

L'accueil est celui de `croquis serve` (`editor.HomeHandler`), avec les dialogues de fichiers du système.

Typst est cherché d'abord à côté de l'exécutable, puis dans le `PATH` (ou là où `TOPO_TYPST` l'indique) : un paquet
peut donc le fournir.

### Compiler

Le module Go est à part (`desktop/go.mod`), parce que Wails exige cgo : le module principal, ses tests et sa CI n'en
dépendent pas. Il faut :

- Linux : GTK 4 et WebKitGTK 6 (`libgtk-4-dev libwebkitgtk-6.0-dev` sous Debian et Ubuntu, `gtk4 webkitgtk-6.0`
  sous Arch) ;
- macOS : les Xcode Command Line Tools ;
- Windows : WebView2 (présent sur Windows 10 et 11 à jour).

```sh
task desktop:build     # bin/croquis-desktop
task desktop:run       # DIR=<dossier> facultatif
task desktop:check     # vet, tests, vulnérabilités
```

### Paquets

`scripts/package-desktop.sh <cible> <version> <sortie>` construit le paquet d'un système. Le workflow
`desktop-release.yml` le lance sur chaque système à la pose d'un tag, puis joint les paquets à la version ; lancé à
la main depuis l'onglet Actions, il ne produit que des paquets d'essai. En local : `task desktop:package` (Linux) et
`task desktop:package:arch` (Arch Linux, avec makepkg et `packaging/arch/PKGBUILD`). Le paquet Arch d'une version
(pas d'une version d'essai `-rc`) entre aussi dans le dépôt pacman, servi par la release GitHub `arch` :
`scripts/arch-repo.sh` le signe et met à jour la base `topos.db`, avec la clé GPG du secret `ARCH_REPO_GPG_KEY`
(créée et déposée une fois par `scripts/arch-repo-key.sh`, clé publique dans `packaging/arch/topos.asc`). Typst vient de sa version
officielle (`scripts/fetch-typst.sh`), vérifiée par l'empreinte inscrite dans `scripts/typst-release.env`.

### Pas encore fait

- Signature et validation par Apple et Microsoft : il faut des certificats payants. En attendant, le système avertit
  au premier lancement.
- Installeurs natifs (.dmg, .msi, .deb, AppImage) et mises à jour automatiques.
