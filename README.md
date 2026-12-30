# croquis — des topos d'escalade, du terrain à l'imprimé

*[English version](README.en.md)*

**croquis** sert à fabriquer des topos d'escalade : vous ajoutez les photos de la falaise, vous tracez les voies à la
souris, au doigt ou au stylet, vous remplissez les informations, et croquis produit en même temps :

- un **PDF** soigné, prêt à imprimer ou à partager ;
- une **page web** qui se lit sur téléphone, même sans réseau au pied de la falaise, avec recherche de voies,
  itinéraire jusqu'au parking et interdictions bien visibles ;

et les publie en ligne d'un clic, avec un compte gratuit GitHub ou Codeberg.

Sept styles habillent le tout d'un clic. L'un d'eux, **1955**, rend la falaise au trait comme dans les vieux topos : crête,
forêt, vires, dièdres et surplombs se dessinent par-dessus la photo, au doigt ou au stylet.
Un topo peut aussi garder son style et proposer la version 1955 en plus : un second PDF, et sur le site un bouton qui passe
de la photo au dessin. L'éditeur aussi peut prendre cet air de vieux topo, avec le thème **Topo 1955**.

Vos topos restent des fichiers à vous (texte, Markdown et photos), lisibles sans croquis, faciles à sauvegarder et à
partager. Plusieurs topos peuvent partager les mêmes falaises : une correction se fait une seule fois. Un topo peut être
publié en plusieurs langues, avec une page web et un PDF par langue.

croquis parle français et anglais : il suit la langue du système (`LANG`, ou `CROQUIS_LANG=en`), et l'éditeur a un
changement de langue dans son aide (« ? »).

## Installer

**L'application de bureau** (Linux, macOS, Windows) est le plus simple : une fenêtre, rien à lancer à côté. Voir
[desktop/README.md](desktop/README.md).

**Sur Android** (téléphones et tablettes), avec un **mode terrain** pour tracer au pied de la falaise ; le site et le PDF
y sont construits par GitHub. Voir [android/README.md](android/README.md).

Pour **publier** depuis un ordinateur, il faut aussi [git](https://git-scm.com) : s'il manque, croquis explique comment
l'installer. L'application Android le contient.

**En ligne de commande**, avec Go installé :

```sh
go install github.com/puppetmaster/topos/cmd/croquis@latest
```

Pour produire le PDF, il faut aussi [Typst](https://typst.app) : la version testée est Typst 0.15.1, que
`scripts/install-typst.sh` installe. croquis le cherche à côté de lui-même, dans le `PATH`, ou à l'emplacement donné
par `TOPO_TYPST`. Les polices sont fournies.

**Avec Docker**, Typst compris :

```sh
docker run --rm -p 8080:8080 -v "$PWD/mon-topo:/topo" ghcr.io/puppetmaster/croquis   # l'éditeur (jeton affiché au démarrage)
docker run --rm -v "$PWD/mon-topo:/topo" ghcr.io/puppetmaster/croquis build /topo
```

Des binaires prêts à l'emploi, les paquets de bureau et l'APK Android sont sur la
[page des versions](https://github.com/puppetmaster/topos/releases).

## Votre premier topo

1. Ouvrez l'application, ou lancez `croquis serve` puis ouvrez <http://127.0.0.1:8080>.
2. Sur l'accueil, cliquez sur **Nouveau topo** et donnez-lui un titre. croquis crée le topo, un premier site et un
   premier secteur dans votre dossier des topos (`~/Topos`).
3. Une carte **Premiers pas** vous guide : déposez une **photo** de la falaise dans le secteur.
4. Choisissez l'outil **Tracer**, cliquez du pied au sommet d'une voie, puis donnez-lui un nom et une cotation.
5. Indiquez l'**accès** (position de la falaise, parking) et complétez les **informations** du topo.
6. Regardez le résultat avec le bouton **PDF** (l'aperçu à côté de la page) ou **Aperçu › Page web**.
7. Cliquez sur **Publier** : connectez votre compte GitHub ou Codeberg, et votre topo est en ligne.

Tout s'enregistre tout seul, et le travail sur un secteur s'annule avec `Ctrl+Z`. Un site, un secteur ou un topo supprimé
part dans une corbeille, jamais effacé.

Pour voir un topo complet : `croquis build examples/demo`, puis ouvrez `examples/demo/build/site/index.html` dans un
navigateur. La démo est publiée en français et en anglais.

## Les mots de croquis

- Un **topo** est le document que l'on publie : un titre, des informations, une apparence, et un ou plusieurs sites.
- Un **site** est une falaise ; il est découpé en **secteurs**, qui portent les photos et les voies.
- Une **bibliothèque** réunit plusieurs topos qui partagent leurs sites : on corrige une falaise une seule fois, pour
  tous les topos qui la contiennent.
- La **page web** est le site Internet généré pour un topo ; le **PDF** est la version à imprimer.

## En ligne de commande

| Commande | Rôle |
|---|---|
| `croquis serve [dossier]` | l'éditeur ; sans dossier, l'accueil |
| `croquis init <dossier>` | un nouveau topo (un site, un secteur d'exemple, avec une photo d'attente `sites/<site>/images/photo.jpg` à remplacer) |
| `croquis init --library <dossier>` | une nouvelle bibliothèque |
| `croquis new-site`, `new-topo`, `new-sector` | ajouter un site, un topo ou un secteur (le secteur d'exemple cite une photo à déposer avant `croquis check`) |
| `croquis check [dossier]` | vérifier un topo ou une bibliothèque : numéros, images, cotations, tracés |
| `croquis build [dossier]` | générer le PDF et la page web dans `build/` (`--pdf`, `--site`, `--site-pdf`, `-o`) |
| `croquis build --print [dossier]` | PDF pour une imprimerie dans `build/print/` : pages intérieures et couverture à plat (`--spine`, `--pdfx`) |
| `croquis translations export\|import` | les textes d'un topo à traduire, en catalogue gettext (`.po`) pour un traducteur |
| `croquis clone <compte/dépôt>` | récupérer un topo sauvegardé sur GitHub ou Codeberg |
| `croquis migrate` | convertir un ancien topo, ou réunir des topos en bibliothèque |
| `croquis version` | la version de croquis et du format de fichiers |

`croquis help` résume les commandes ; `croquis <commande> -h` (par exemple `croquis build -h`) donne toutes leurs options.

## Pour aller plus loin

- [Utiliser l'éditeur](docs/guide/editeur.md) : tracer finement, raccourcis, tactile et stylet, historique, apparence.
- [Le PDF et la page web](docs/guide/contenu.md) : mise en page, grandes voies, interdictions, accès, thèmes.
- [Faire imprimer le topo](docs/guide/impression.md) : fichiers pour une imprimerie, fond perdu, dos, CMJN.
- [Traduire un topo](docs/guide/traduire.md) : une page web et un PDF par langue, traductions à revoir.
- [Bibliothèques](docs/guide/bibliotheque.md) : plusieurs topos qui partagent leurs sites.
- [Publier et sauvegarder](docs/guide/publier.md) : GitHub, Codeberg, travail à plusieurs, hébergement.
- [Sécurité](docs/guide/securite.md) : ce que croquis protège, et comment.
- [Le format des fichiers](docs/format.md) : la référence, clé par clé.
- [Le service hébergé](docs/guide/service-heberge.md) : croquis en ligne pour un club ou une fédération (`croquis-host`).
- Anciens topos Typst / Inkscape (« shiroa ») : des scripts de migration sont dans [tools/shiroa/](tools/shiroa/README.md).

## Contribuer

Les contributions sont bienvenues. [CONTRIBUTING.md](CONTRIBUTING.md) explique comment installer l'environnement,
lancer les tests et proposer une modification ; [docs/architecture.md](docs/architecture.md) présente le code, et
[DESIGN.md](DESIGN.md) la spécification détaillée. Les nouveautés de chaque version sont dans
[CHANGELOG.md](CHANGELOG.md).

## Licence

Copyright © 2026 Philippe Caseiro et les contributeurs de croquis.

- **Le code** est sous [GNU AGPL v3 ou ultérieure](LICENSE) : vous pouvez l'utiliser, le modifier et le redistribuer ;
  une version modifiée distribuée **ou mise à disposition sur le réseau** doit l'être sous la même licence, avec son
  code source.
- **Le thème par défaut et les styles fournis** (`themes/`), recopiés dans chaque PDF et chaque page web, sont sous
  [MIT](themes/default/LICENSE) : vous publiez vos topos comme vous l'entendez, sans obligation liée à l'AGPL.
- **Les polices** : Kalam sous [SIL OFL 1.1](themes/default/fonts/OFL-Kalam.txt), Open Sans sous
  [Apache 2.0](themes/default/fonts/LICENSE-OpenSans.txt) ; celles des styles Balisage, Relief, Affiche et 1955 sous SIL
  OFL, sauf la machine à écrire de 1955, TeX Gyre Cursor, sous licence GUST (licence à côté de chacune).
  Besley, police du thème Topo 1955 de l'éditeur, sous [SIL OFL 1.1](internal/editor/web/fonts-ui/OFL-Besley.txt).
- **Vos topos** (textes, photos, tracés) restent les vôtres : leur licence se choisit dans les informations du topo.
