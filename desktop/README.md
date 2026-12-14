# Topo — application de bureau

L'éditeur de topo dans une fenêtre native (Windows, macOS, Linux), sans `topo serve` à lancer ni navigateur à
ouvrir. C'est l'étape 2 de l'architecture décrite dans l'issue #13 (mode « local seul »).

## Installation

Chaque version publie les paquets sur la page des releases (https://github.com/puppetmaster/topos/releases).
Typst est fourni dans chaque paquet : rien d'autre à installer pour le PDF.

- **Linux** (`topo-desktop-<version>-linux-x86_64.tar.gz`) : décompresser, puis lancer `./install.sh`. Topo
  s'installe dans `~/.local`, sans droits d'administration, et apparaît dans le menu des applications. GTK 4 et
  WebKitGTK 6 doivent être présents : `libgtk-4-1 libwebkitgtk-6.0-4` (Debian, Ubuntu 24.04 et plus récents),
  `gtk4 webkitgtk6.0` (Fedora), `gtk4 webkitgtk-6.0` (Arch).
- **Arch Linux** (`topos-<version>-1-x86_64.pkg.tar.zst`) : `sudo pacman -U topos-*.pkg.tar.zst`. Le paquet
  installe la commande `topo` et l'application (menu des applications, ou `topo-desktop`). Typst, GTK 4 et
  WebKitGTK 6 viennent des paquets d'Arch. Pour le construire soi-même : `task desktop:package:arch`
  (`packaging/arch/PKGBUILD`).
- **macOS** (`Topo-<version>-macos-arm64.zip` pour Apple Silicon, `-x86_64` pour Intel) : décompresser et glisser
  `Topo.app` dans Applications. L'application n'est pas notarisée par Apple : au premier lancement, clic droit
  sur Topo › Ouvrir, puis Ouvrir (ou Réglages Système › Confidentialité et sécurité › « Ouvrir quand même »).
- **Windows** (`Topo-<version>-windows-x86_64.zip`) : décompresser le dossier où l'on veut, puis lancer `Topo.exe`.
  WebView2 est déjà présent sur Windows 10 et 11 à jour. L'exécutable n'est pas signé : SmartScreen peut avertir
  (« Informations complémentaires » › « Exécuter quand même »).

`SHA256SUMS-desktop` donne l'empreinte de chaque paquet.

## Utilisation

- **Au démarrage**, le dernier dossier ouvert se rouvre. Sinon, l'accueil (le même que `topo serve` sans dossier)
  propose « Nouveau topo » et :
  - **Ouvrir un dossier…** : un topo autonome (`topo.yaml`), une bibliothèque (`library.yaml`), ou un topo ou un
    site d'une bibliothèque ;
  - **Nouvelle bibliothèque…** : dans un dossier vide ; les topos et les sites se créent ensuite dans l'éditeur ;
  - **Ouvrir depuis GitHub ou Codeberg…** : la liste des dépôts du compte connecté (celui de « Publier »), ou
    l'adresse d'un dépôt collée ; topo en fait une copie dans le dossier choisi (un sous-dossier au nom du dépôt,
    sans « -donnees »), puis l'ouvre. « Publier » y continue sur les mêmes dépôts. Pour retrouver ses topos sur une
    nouvelle machine, ou travailler à plusieurs ;
  - les **dossiers récents** (12 au plus, partagés avec `topo serve` ; ✕ pour en retirer un).
- **Dans l'éditeur**, le menu « Mes topos » (à gauche de l'en-tête) fait la même chose sans repasser par l'accueil :
  dossiers récents, ouvrir un dossier, depuis GitHub ou Codeberg, nouveau topo, nouvelle bibliothèque (dialogues du
  système).
- **Menu Fichier** : les mêmes actions (Ctrl+O, Ctrl+N, « Ouvrir depuis GitHub ou Codeberg… »), « Accueil », « Ouvrir le dossier dans le gestionnaire
  de fichiers ». Un dossier peut aussi être passé en argument : `topo-desktop mon-topo`.
- **Publier** : menu Aperçu › « Publier le site… » de l'éditeur (GitHub Pages, voir le README principal).
- **Page web, PDF complet, OpenStreetMap, licence** : ils s'ouvrent dans le navigateur du système (la fenêtre
  n'a pas d'onglets).
- **À la fermeture**, l'éditeur s'arrête proprement : les modifications en attente sont versionnées si
  l'historique est activé.
- **Préférences** : `<dossier de configuration>/topo/desktop.json` (barre de menu) et `recent.json` (dossiers
  récents, partagés avec `topo serve`), par exemple dans `~/.config/topo/` sous Linux.

## Fonctionnement

L'application lance l'éditeur de `internal/editor` sur `127.0.0.1`, sur un port libre. Le jeton d'accès y est
toujours exigé (`Options.RequireToken`) et seule la fenêtre le connaît : aucun autre programme de la machine
ne peut écrire par l'éditeur. La fenêtre affiche l'éditeur tel quel, avec la même interface que `topo serve`.

L'éditeur sait qu'il tourne dans l'application (`desktop: true` dans `/api/workspace`). Les liens « nouvel
onglet » et `window.open` passent alors par `POST /api/desktop/open` (voir `internal/editor/desktop_api.go`).
Une adresse de l'éditeur ou de l'aperçu y reçoit le jeton, car le navigateur du système n'a pas le cookie de
la fenêtre.

Pour le PDF, Typst est cherché d'abord à côté de l'exécutable, puis dans le `PATH` (ou désigné par
`TOPO_TYPST`). Un installeur peut donc fournir Typst avec l'application.

## Compiler

Le module Go est à part (`desktop/go.mod`), parce que Wails exige cgo : le module principal, ses tests et sa
CI n'en dépendent pas.

- Linux : GTK 4 et WebKitGTK 6 (`libgtk-4-dev libwebkitgtk-6.0-dev` sous Debian et Ubuntu, `gtk4 webkitgtk-6.0`
  sous Arch).
- macOS : Xcode Command Line Tools.
- Windows : WebView2 (présent sur Windows 10 et 11 à jour).

```sh
task desktop:build     # -> bin/topo-desktop
task desktop:run       # DIR=<dossier> facultatif
task desktop:check     # vet, tests, vulnérabilités
```

## Paquets

`scripts/package-desktop.sh <cible> <version> <sortie>` construit le paquet d'un système. Le workflow
`desktop-release.yml` le lance sur chaque système à la pose d'un tag, puis joint les paquets à la release.
Lancé à la main depuis l'onglet Actions, il ne produit que des artefacts d'essai. En local : `task desktop:package`
(Linux), `task desktop:package:arch` (Arch Linux, avec makepkg). Typst vient de sa release officielle (`scripts/fetch-typst.sh`), et chaque archive est vérifiée par son
empreinte SHA-256, inscrite dans `scripts/typst-release.env`.

## Pas encore fait

- Signature et notarisation (macOS, Windows) : il faut des certificats payants. En attendant, le système
  avertit au premier lancement.
- Installeurs natifs (.dmg, .msi, .deb, AppImage) et mises à jour automatiques.
