# Paquets Typst embarqués

topo lance Typst sans accès aux paquets en ligne (`--package-path` vide, réseau coupé) : les paquets dont le
gabarit a besoin sont copiés ici, figés dans leur version, et importés par chemin relatif.

| Paquet | Version | Licence | Usage | Modifications |
|---|---|---|---|---|
| [meander](https://github.com/Vanille-N/meander.typ) | 0.4.2 | MIT | texte qui habille les images des pages (gauche, droite) | imports `/src/…` et `@preview/hy-dro-gen` rendus relatifs |
| [hy-dro-gen](https://github.com/Vanille-N/hy-dro-gen) | 0.1.1 | MIT | césure, pour meander | chemins `/assets/…` rendus relatifs |

Pour changer de version : recopier le paquet depuis le cache de Typst (`~/.cache/typst/packages/preview/`), refaire
les mêmes modifications, mettre ce tableau à jour.
