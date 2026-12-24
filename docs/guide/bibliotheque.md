# Bibliothèques : plusieurs topos qui partagent leurs sites

Une même falaise figure souvent dans plusieurs topos : un topo « Bouilland », un topo « Arcenant », et un topo « Côte-d'Or »
qui réunit les deux. Dans une **bibliothèque**, chaque site est écrit et corrigé **une seule fois**, puis choisi par
autant de topos que l'on veut. Corriger une voie de Bouilland la corrige dans tous les topos qui contiennent
Bouilland.

## Créer une bibliothèque

Dans l'éditeur : « Nouvelle bibliothèque » sur l'accueil ou dans le menu « Mes topos ». On y crée ensuite des sites
(page **Sites**, « + Site »), puis des topos (page **Topos**, « + Topo », en cochant leurs sites dans l'ordre voulu).

En ligne de commande :

```sh
croquis init --library mes-topos                       # library.yaml + sites/ + topos/
croquis new-site mes-topos "Bouilland"                 # un site, avec son premier secteur
croquis new-topo mes-topos "Bouilland seul" --sites bouilland
croquis new-sector mes-topos --site bouilland "Petit mur"
# avant check : déposez une vraie photo dans sites/bouilland/images/photo.jpg (ou changez `file:` dans le secteur)
croquis check mes-topos                                # tous les topos et tous les sites
croquis build mes-topos                                # tous les topos ; --topo x pour un seul
```

## Comment elle est rangée

```
mes-topos/
  library.yaml                c'est ce fichier qui fait du dossier une bibliothèque (son nom)
  sites/bouilland/            un site : site.yaml, sectors/, images/, pages/
  topos/cote-d-or/topo.yaml   un topo, avec « sites: [bouilland, arcenant] »
  topos/cote-d-or/            et à lui seul : intro.md, images/ (couverture), theme/, build/
  .corbeille/                 sites et topos supprimés depuis l'éditeur, jamais détruits
```

Ce qui change par rapport à un topo seul :

- un topo de bibliothèque liste ses sites dans `topo.yaml` (`sites:`, obligatoire, dans l'ordre de publication) et n'a
  pas de dossier `sites/` à lui ;
- l'identifiant d'un topo est le nom de son dossier : le PDF s'appelle `cote-d-or.pdf`. Le titre, lui, est libre et
  peut changer sans renommer le dossier ;
- le **système de cotation** reste propre à chaque topo. Si un site contient une cotation illisible dans le système
  d'un topo, `croquis check` le dit avec le nom de ce topo ;
- **chacun chez soi** : les fichiers d'un site (photos, secteurs, panorama) restent dans le dossier de ce site, et un
  topo ne lit que son propre dossier. Un site ne dépend jamais d'un autre site ni d'un topo.

## Au quotidien

- `croquis serve mes-topos` ouvre l'éditeur sur toute la bibliothèque ; `croquis serve mes-topos/topos/cote-d-or` ou
  `mes-topos/sites/bouilland` l'ouvre directement sur ce topo ou ce site.
- Un site ne peut pas être supprimé tant qu'un topo l'utilise : l'éditeur donne la liste de ces topos.
- `croquis check mes-topos` vérifie chaque site une seule fois, même s'il sert à plusieurs topos. Un topo cassé n'empêche
  pas de vérifier les autres. Un site qu'aucun topo n'utilise est simplement signalé.
- `croquis build mes-topos` génère tous les topos, chacun dans `topos/<topo>/build`, et ne génère rien si l'un d'eux est
  invalide. Le PDF et la page web d'un topo de bibliothèque sont les mêmes que ceux d'un topo seul qui aurait les mêmes
  sites.
- Si vous donnez le mauvais dossier (un site là où un topo est attendu, par exemple), le message dit lequel donner.

## Réunir des topos existants

Vous avez déjà plusieurs topos séparés ? Deux façons de les réunir :

- dans l'éditeur, sur un topo seul : « **Convertir en bibliothèque…** » ;
- en ligne de commande, pour plusieurs topos d'un coup :

  ```sh
  croquis migrate --library mes-topos --dry-run bouilland arcenant     # voir le plan seulement
  croquis migrate --library mes-topos bouilland arcenant               # copier
  ```

La conversion **copie** : les topos d'origine ne sont jamais modifiés ni supprimés. Chaque site d'un topo devient un
site de la bibliothèque, chaque topo un topo qui liste ses sites dans le même ordre. Couverture, introduction, images
et thème suivent ; `build/`, `.corbeille/` et les `.bak` restent derrière.

Quelques précisions :

- une image qu'un site partageait avec un autre est **copiée** dans le dossier du site, et son chemin réécrit ;
- si un site ou un topo du même nom existe déjà, rien n'est écrasé : `--rename-site bouilland=bouilland-2024` et
  `--rename-topo a=b` règlent le conflit, `--name` nomme une nouvelle bibliothèque ;
- tout est préparé à part, **vérifié** (les topos se chargent, `croquis check` ne trouve rien, le nombre de voies est le
  même), puis mis en place ; au moindre problème, rien n'est laissé derrière. Le PDF et la page web d'un topo converti
  sont identiques à l'original.

Un très ancien topo (dossier `sectors/` à la racine) est d'abord converti sur une copie temporaire. Pour convertir un
tel topo sans bibliothèque : `croquis migrate mon-topo` (`--dry-run` pour voir le plan).
