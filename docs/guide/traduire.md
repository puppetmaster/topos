# Traduire un topo

Un topo s'écrit dans une langue, sa **langue principale** (le français par défaut). Il peut être publié aussi dans
d'autres langues : croquis construit alors une page web et un PDF par langue, à partir des mêmes données. Seuls les
textes sont traduits : les photos, les tracés, les cotations et les numéros restent ceux du topo.

Le topo de démonstration (`examples/demo`, ou « Explorer l'exemple » à l'accueil) est publié en français et en
anglais : il montre le résultat et les fichiers.

## Ce qui se traduit

- **Les textes générés par croquis** (« Voies », « Accès », la légende, les dates…) : ils viennent de croquis, déjà
  traduits. Une langue n'est proposée que si croquis la connaît (aujourd'hui : le français et l'anglais).
- **Vos textes courts** : titre, sous-titre, descriptions des sites, des secteurs, des voies et des longueurs, accès,
  interdictions, légendes des photos, rôles des auteurs… Chacun a sa traduction.
- **Les noms** (topo, sites, secteurs, voies, longueurs) sont des noms propres : ils restent tels quels, sauf si vous
  leur donnez une traduction (« Pilier de la Vigie » → « Lookout pillar »).
- **Les textes longs** : l'introduction et les pages libres se traduisent en entier, dans un fichier à part.

Ce qui n'est pas traduit paraît dans la langue principale : un topo à moitié traduit se publie quand même.

## Dans l'éditeur

1. **Choisir les langues** : onglet Informations du topo, « Publier aussi en » : cochez la langue. Le topo garde sa
   langue principale (le choix « Langue » juste au-dessus).
2. **Traduire** : onglet **Traductions** du topo. Tous les textes y sont, groupés par topo, par site et par secteur :
   le texte d'origine à gauche, sa traduction à droite, enregistrée pendant que vous tapez. En haut, le taux de
   traduction, une recherche, et les filtres « à traduire » et « à revoir ». L'introduction et les pages sont plus
   bas, l'original et la traduction côte à côte.
3. **Suivre l'avancement** : le panneau Infos d'un secteur indique ce qui y reste à traduire (« EN 3 à traduire »),
   avec un lien vers ses lignes dans l'onglet Traductions.
4. **Voir le résultat** : menu **Aperçu ▾**, « Voir la page web en English » et « PDF complet en English ». La
   fenêtre « Pour l'imprimerie… » demande la langue des fichiers.

### Quand le texte d'origine change

Une traduction est attachée à son texte d'origine. Si vous modifiez ce texte dans l'éditeur (corriger une
description, renommer un secteur), la traduction le suit, marquée **à revoir** : la page web et le PDF l'utilisent
encore, mais l'onglet Traductions l'affiche avec le texte qui avait été traduit (« Traduit d'après… »). Corrigez-la,
ou cliquez « Revu » si elle convient toujours. Annuler la modification (Ctrl+Z) rend la traduction à jour.

Pour l'introduction et les pages, c'est pareil : un changement de l'original marque leur traduction à revoir.

## Sur la page web et dans le PDF

- La page web dans la langue principale reste à la racine du site ; chaque autre langue est dans un sous-dossier
  (`/en/`). Un sélecteur FR | EN, en haut de chaque page, passe d'une langue à l'autre sur la même page.
- Le PDF de chaque langue porte le code de la langue dans son nom (`mon-topo.en.pdf`) ; s'il est joint au site,
  chaque langue a le sien.

## Publier un topo traduit

Le bouton **Publier** (et `croquis build`) construit et met en ligne **toutes** les langues publiées (`langs:`, case
« Publier aussi en » de l'onglet Informations) : la page web dans la langue principale à la racine, les autres sous
`/<langue>/` (par exemple `https://moi.github.io/mon-topo/en/`), et les PDF de chaque langue (`mon-topo.en.pdf`) quand
le PDF est joint au site. Rien d'autre à faire : la traduction part en ligne avec le reste.

## En ligne de commande

`croquis build` construit toutes les langues publiées : la page web dans `build/site/` (et `build/site/en/`), les PDF
dans `build/pdf/` et `build/en/pdf/`, les fichiers d'imprimerie dans `build/print/` et `build/en/print/`.

`croquis check` donne l'avancement de chaque langue et ce qui est à revoir :

```text
information: topo.yaml: en : 17 texte(s) traduit(s) sur 17 (100 %), 0 à revoir
```

## Avec un traducteur : le catalogue `.po`

Un traducteur travaille souvent avec ses propres outils (Poedit, Weblate, Lokalize, OmegaT…), qui lisent les
catalogues gettext. croquis exporte les textes du topo dans ce format, et en importe les traductions : dans
l'éditeur, boutons « Exporter (.po) » et « Importer un .po… » de l'onglet Traductions ; en ligne de commande :

```bash
croquis translations export mon-topo
```

écrit `<identifiant du titre du topo>.en.po` dans le dossier courant (par exemple `topo-de-demonstration.en.po` pour
le topo `demo`, dont le titre est « Topo de démonstration » ; `-o mon-topo.en.po` pour un autre nom, `-lang` si le topo est publié en
plusieurs langues). Le catalogue contient chaque texte avec sa traduction actuelle, l'introduction et les pages (en
Markdown, à garder tel quel), une note pour les noms propres et pour le secteur de chaque texte ; les traductions à
revoir y sont « fuzzy », avec le texte qui avait été traduit.

Une fois le catalogue traduit :

```bash
croquis translations import topo-de-demonstration.en.po mon-topo
```

écrit les traductions qui ont changé, comme si elles avaient été tapées dans l'éditeur. Une traduction laissée
« fuzzy » est importée à revoir. Une traduction vide ne retire rien.
Un texte modifié dans le topo depuis l'export est ignoré, et signalé : exportez un nouveau catalogue, l'outil du
traducteur y reportera ses traductions.

## Les fichiers

Les traductions sont des fichiers texte à côté des données, faciles à relire, à comparer et à confier à un
traducteur :

```text
topo.yaml                 langs: [en]
i18n/en.yaml              textes du topo (titre, auteurs…)
intro.en.md               introduction traduite
sites/<site>/i18n/en.yaml textes du site, de ses secteurs et de ses voies
sites/<site>/pages/<page>.en.md
```

```yaml
# sites/demo/i18n/en.yaml
lang: en
texts:
  "Pilier de la Vigie": "Lookout pillar"
  "Dalle facile aux bonnes prises.": "Easy slab with good holds."
```

Le détail (traductions à revoir, empreinte des textes longs) est dans [le format des fichiers](../format.md#traductions).
