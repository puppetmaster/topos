# croquis — climbing topos, from the crag to print

*[Version française](README.md)*

**croquis** makes climbing topos: you add photos of the crag, draw the routes with a mouse, a finger or a stylus, fill
in the information, and croquis produces at once:

- a polished **PDF**, ready to print or share;
- a **web page** that reads well on a phone, even with no signal at the foot of the crag, with route search,
  directions to the car park and clearly visible restrictions;

and publishes them online in one click, with a free GitHub or Codeberg account.

Seven styles dress it all in one click. One of them, **1955**, renders the crag in line art, as in old guidebooks: skyline,
forest, ledges, dihedrals and overhangs are drawn over the photo, with a finger or a stylus.
A topo can also keep its own style and offer the 1955 version as an extra: a second PDF, and a button on the website that
switches from the photo to the drawing. The editor can take on that old-guidebook look too, with the **Topo 1955** theme.

Your topos stay your own files (text, Markdown and photos), readable without croquis, easy to back up and share.
Several topos can share the same crags: a correction is made only once. A topo can be published in several languages,
with one web page and one PDF per language.

croquis itself speaks French and English: it follows the system language (`LANG`, or `CROQUIS_LANG=en`), and the
editor has a language switch in its help (“?”).

## Install

**The desktop application** (Linux, macOS, Windows) is the simplest: one window, nothing else to start. See
[desktop/README.md](desktop/README.md).

**On Android** (phones and tablets), with a **field mode** to draw routes at the foot of the crag; there, GitHub builds
the website and the PDF. See [android/README.md](android/README.md).

To **publish** from a computer you also need [git](https://git-scm.com): if it is missing, croquis explains how to install
it. The Android application includes it.

**From the command line**, with Go installed:

```sh
go install github.com/puppetmaster/topos/cmd/croquis@latest
```

The PDF also needs [Typst](https://typst.app): the tested version is Typst 0.15.1, which
`scripts/install-typst.sh` installs. croquis looks for it next to itself, in the `PATH`, or where `TOPO_TYPST` points.
The fonts are included.

**With Docker**, Typst included:

```sh
docker run --rm -p 8080:8080 -v "$PWD/my-topo:/topo" ghcr.io/puppetmaster/croquis   # the editor (token shown at startup)
docker run --rm -v "$PWD/my-topo:/topo" ghcr.io/puppetmaster/croquis build /topo
```

Ready-made binaries, desktop packages and the Android APK are on the
[releases page](https://github.com/puppetmaster/topos/releases).

## Your first topo

1. Open the application, or run `croquis serve` and open <http://127.0.0.1:8080>.
2. On the home page, click **New topo** and give it a title. croquis creates the topo, a first site and a first
   sector in your topos folder (`~/Topos`).
3. A **First steps** card guides you: drop a **photo** of the crag into the sector.
4. Pick the **Draw** tool, click from the foot to the top of a route, then give it a name and a grade.
5. Fill in the **access** (crag position, car park) and the topo **information**.
6. Look at the result with the **PDF** button (the preview next to the page) or **Preview › Web page**.
7. Click **Publish**: connect your GitHub or Codeberg account, and your topo is online.

Everything saves itself, and work on a sector can be undone with `Ctrl+Z`. A deleted site, sector or topo goes to a trash
folder and is never erased.

To see a complete topo: `croquis build examples/demo`, then open `examples/demo/build/site/index.html` in a browser.
The demo is published in French and English.

## The words of croquis

- A **topo** is the document you publish: a title, information, a look, and one or more sites.
- A **site** is a crag; it is divided into **sectors**, which hold the photos and the routes.
- A **library** gathers several topos that share their sites: a crag is corrected once, for every topo that contains
  it.
- The **web page** is the website generated for a topo; the **PDF** is the version to print.

## Command line

| Command | What it does |
|---|---|
| `croquis serve [folder]` | the editor; with no folder, the home page |
| `croquis init <folder>` | a new topo (one site, one example sector, with a placeholder photo `sites/<site>/images/photo.jpg` to replace) |
| `croquis init --library <folder>` | a new library |
| `croquis new-site`, `new-topo`, `new-sector` | add a site, a topo or a sector (the example sector cites a photo to add before `croquis check`) |
| `croquis check [folder]` | check a topo or a library: numbers, images, grades, lines |
| `croquis build [folder]` | build the PDF and the web page into `build/` (`--pdf`, `--site`, `--site-pdf`, `-o`) |
| `croquis build --print [folder]` | PDF for a print shop in `build/print/`: inner pages and flat cover (`--spine`, `--pdfx`) |
| `croquis translations export\|import` | a topo's texts to translate, as a gettext catalogue (`.po`) for a translator |
| `croquis clone <account/repository>` | fetch a topo saved on GitHub or Codeberg |
| `croquis migrate` | convert an old topo, or gather topos into a library |
| `croquis version` | the version of croquis and of the file format |

`croquis help` summarises the commands; `croquis <command> -h` (for example `croquis build -h`) lists all their options.

## Going further

The guides are in French for now:

- [Utiliser l'éditeur](docs/guide/editeur.md) (using the editor): fine drawing, shortcuts, touch and stylus, history,
  look.
- [Le PDF et la page web](docs/guide/contenu.md) (the PDF and the web page): layout, multi-pitch routes, restrictions,
  access, themes.
- [Faire imprimer le topo](docs/guide/impression.md) (printing): files for a print shop, bleed, spine, CMYK.
- [Traduire un topo](docs/guide/traduire.md) (translating a topo): one web page and one PDF per language, translations
  to review, `.po` catalogues.
- [Bibliothèques](docs/guide/bibliotheque.md) (libraries): several topos sharing their sites.
- [Publier et sauvegarder](docs/guide/publier.md) (publishing and backing up): GitHub, Codeberg, working together,
  hosting.
- [Sécurité](docs/guide/securite.md) (security): what croquis protects, and how.
- [Le format des fichiers](docs/format.md) (file format): the reference, key by key.
- [Le service hébergé](docs/guide/service-heberge.md) (hosted service): croquis online for a club or a federation
  (`croquis-host`).

## Contributing

Contributions are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to set up the environment, run the tests
and propose a change (and how to add a language to croquis); [docs/architecture.md](docs/architecture.md) presents the
code, and [DESIGN.md](DESIGN.md) the detailed specification. What's new in each version is in
[CHANGELOG.md](CHANGELOG.md). These documents are in French; issues and pull requests in English are welcome.

## Licence

Copyright © 2026 Philippe Caseiro and the croquis contributors.

- **The code** is under the [GNU AGPL v3 or later](LICENSE): you may use, modify and redistribute it; a modified
  version that is distributed **or made available over a network** must be under the same licence, with its source
  code.
- **The default theme and the bundled styles** (`themes/`), copied into every PDF and web page, are under
  [MIT](themes/default/LICENSE): you publish your topos as you wish, with no obligation from the AGPL.
- **The fonts**: Kalam under [SIL OFL 1.1](themes/default/fonts/OFL-Kalam.txt), Open Sans under
  [Apache 2.0](themes/default/fonts/LICENSE-OpenSans.txt); those of the Balisage, Relief,
  Affiche and 1955 styles under SIL OFL, except the 1955 typewriter, TeX Gyre Cursor, under the GUST licence (licence
  next to each).
- **Your topos** (texts, photos, lines) remain yours: their licence is chosen in the topo information.
