# Faire imprimer le topo

Le PDF habituel est fait pour l'écran et l'imprimante de bureau. Une imprimerie, elle, demande des fichiers
prêts à imprimer : `croquis build --print` les produit, pour une **reliure dos carré collé** (le format des topos du
commerce).

## Depuis l'éditeur

Menu **Aperçu ▾**, « **Pour l'imprimerie…** » : choisissez le papier des pages intérieures (dans le doute, gardez le
couché mat 115 g proposé : croquis en déduit l'épaisseur du dos), cochez « L'imprimeur m'a donné l'épaisseur du dos » si
vous l'avez, et PDF/X-4 seulement si l'imprimerie l'exige, puis « Préparer et télécharger ». Le récapitulatif s'affiche
une fois les fichiers prêts. Les fichiers arrivent dans
une archive zip (une dizaine de secondes pour 80 pages, une minute de plus avec le PDF/X-4). Ils ne sont ni écrits
dans le dossier du topo ni publiés avec la page web : c'est un téléchargement, à refaire après chaque modification.

Si des photos sont **trop petites pour le papier**, la même fenêtre les nomme, avec la largeur qu'il faudrait : en dessous de
150 points par pouce à leur taille imprimée, le flou se voit. Une photo reçue par messagerie est souvent réduite : demandez
l'original, celui de l'appareil photo.

## En ligne de commande

```bash
croquis build --print mon-topo
```

Dans `mon-topo/build/print/` :

| Fichier | Contenu |
|---|---|
| `<topo>-interieur.pdf` | les pages intérieures, sans la couverture |
| `<topo>-couverture.pdf` | la couverture à plat, sur une seule page : 4e de couverture, dos, 1re |
| `<topo>-impression.txt` | ce qu'il faut dire à l'imprimeur : format fini, nombre de pages, épaisseur du dos, taille de la couverture |

## Ce qui change par rapport au PDF à l'écran

- **Fond perdu** : chaque page dépasse de 3 mm tout autour (`--bleed`). La page coupée est indiquée dans le PDF
  (TrimBox), comme les imprimeurs l'attendent. Les fonds de la couverture vont jusqu'au bord du fond perdu, pour
  qu'aucun liseré blanc ne reste après la coupe.
- **Marge de reliure** : 4 mm de plus côté dos (`--binding`), à gauche des pages impaires et à droite des pages
  paires : la colle en mange une partie. Les numéros de page passent côté extérieur.
- **Un seul format** : toutes les pages ont le même format (pas de pages portrait dans un topo paysage : un livre
  relié ne peut pas en avoir).
- **Nombre de pages pair** : une page blanche est ajoutée à la fin s'il le faut.
- **Images en haute définition** : jusqu'à 3600 pixels de côté (environ 300 dpi sur une page A4 paysage), au lieu de
  2000. Les fichiers sont plus lourds, c'est normal.
- **Pas de liens cliquables** : inutiles sur papier, et interdits dans un PDF/X.
- **Textes noirs et gris** : écrits avec la seule encre noire une fois en CMJN, pour rester nets.
- **4e de couverture** : titre, nombre de sites, secteurs et voies, premier paragraphe de l'introduction, auteurs,
  date et licence. Le **dos** porte le titre et la date, lisibles de bas en haut, s'il fait au moins 6 mm.

## L'épaisseur du dos

Elle dépend du nombre de pages et du papier : nombre de feuilles (pages ÷ 2) × épaisseur d'une feuille. Par défaut,
croquis compte 0,1 mm par feuille (papier couché mat de 115 g) ; l'éditeur propose les papiers courants (couché mat ou
brillant de 115 à 150 g, offset de 90 ou 120 g). Ce sont des moyennes : un imprimeur en ligne calcule souvent le dos
lui-même d'après le papier commandé, et le donne dans son devis ou son gabarit de couverture. L'imprimeur donne la valeur exacte une fois le papier choisi : refaites alors la couverture avec
elle.

```bash
croquis build --print --spine 8.4 mon-topo
```

`--paper 0.12` change seulement l'épaisseur d'une feuille utilisée pour l'estimation.

## Les couleurs : RVB ou CMJN

Les PDF sont en RVB. La plupart des imprimeurs en ligne les acceptent et les convertissent eux-mêmes en CMJN, les
quatre encres de l'impression. Les couleurs très vives (certaines bandes de cotation) peuvent alors être un peu
ternies.

Une imprimerie qui exige du **PDF/X-4 en CMJN** l'obtient avec `--pdfx` :

```bash
croquis build --print --pdfx mon-topo
```

Il faut [Ghostscript](https://www.ghostscript.com/) (`gs`) sur l'ordinateur (sur Arch Linux : `pacman -S
ghostscript`). Les fichiers `-x4` s'ajoutent aux autres, convertis avec le profil FOGRA39 (papier couché, Europe) s'il
est installé (il vient par exemple avec TeX Live), sinon avec le profil générique de Ghostscript. `--icc profil.icc`
utilise celui que fournit l'imprimeur. La conversion prend une minute environ pour un topo de 80 pages.
Si le fichier obtenu n'est pas conforme au PDF/X-4, croquis s'arrête avec le message de Ghostscript au lieu de le donner.

## Avant d'envoyer

- Regardez le PDF intérieur en entier : une page presque vide à la fin vient de l'ajout d'une page blanche.
- Ouvrez la couverture : le dos est bien entre la 4e et la 1re, et le titre y tient.
- Joignez `<topo>-impression.txt` à la commande, ou recopiez ses valeurs dans le formulaire de l'imprimeur.
