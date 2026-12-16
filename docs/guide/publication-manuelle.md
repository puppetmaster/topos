# Publication manuelle et automatique, sans l'éditeur

Le bouton **Publier** de l'éditeur fait tout cela pour vous (voir [Publier](publier.md)). Cette page sert à ceux qui
veulent publier depuis la ligne de commande, ou mettre en place eux-mêmes une publication automatique sur GitHub.

## Publier la page web sur une branche git

`task publish:pages` pousse le contenu de `build/site` sur la branche `gh-pages` d'un dépôt :

```sh
git remote add site git@github.com:moi/mon-topo-site.git    # le dépôt public du site
task publish:pages TOPO=mon-topo PAGES_REMOTE=site
```

- seul le site est poussé (plus un `.nojekyll`) : jamais vos YAML, vos photos d'origine, `.corbeille/` ni les `.bak` ;
- le contenu de la branche est remplacé, son historique est conservé et un `CNAME` existant est repris ;
- `PAGES_REMOTE` est obligatoire, et l'adresse est affichée avant confirmation ;
- la publication est signée d'une identité neutre (`topo <topo@users.noreply.github.com>`), jamais de la vôtre ;
  `PAGES_AUTHOR_NAME` et `PAGES_AUTHOR_EMAIL` en choisissent une autre ;
- `PAGES_PDF=1` joint le PDF au site (bouton « Télécharger le PDF » sur l'accueil) ;
- `PAGES_BRANCH` choisit une autre branche (jamais `main` ni `master`).

Activez ensuite GitHub Pages sur la branche `gh-pages` du dépôt (Settings › Pages).

Pour un serveur à vous : `task publish:rsync DEST=moi@serveur:/var/www/topo`.

## Publication automatique par GitHub Actions

Le principe : à chaque envoi sur `main` du dépôt de **données**, GitHub reconstruit le site et le PDF et les publie
sur la branche `gh-pages` d'un dépôt **public**. Il y a donc trois dépôts, par exemple :

| Dépôt | Visibilité | Contenu |
|---|---|---|
| `moi/topos` | public ou privé | le code de croquis |
| `moi/topos-donnees` | privé | les données (`topo.yaml`, `sites/`…) ; **le workflow y est installé** |
| `moi/topos-site` | public | seulement le site généré, branche `gh-pages` |

Le modèle de workflow est [`docs/ci/publication.yml`](../ci/publication.yml). Il extrait les données puis le code,
installe Go et Typst (version et empreinte vérifiées, voir [`scripts/typst-release.env`](../../scripts/typst-release.env)),
lance `croquis check` puis `croquis build --site-pdf`, et publie par le même script que `task publish:pages`. Les actions
sont épinglées, les droits du workflow réduits au minimum, et un nouvel envoi annule une publication en cours.

### Quel jeton ?

| | Jeton « fine-grained » (recommandé) | Deux clés de déploiement SSH |
|---|---|---|
| Secrets à créer | 1 (`TOPO_PUBLISH_TOKEN`) | 2 clés privées (et 2 publiques à déclarer) |
| Portée | les deux dépôts choisis | une clé par dépôt |
| Lecture seule sur le code | non (lecture et écriture sur les deux dépôts) | oui |
| Expiration | oui (un an au plus : à renouveler) | aucune |
| Mise en œuvre | immédiate | `ssh-agent`, `known_hosts`, workflow adapté |

Prenez le **jeton fine-grained**, limité aux deux dépôts et avec une date d'expiration. Ne créez jamais de jeton
« classic », qui donne accès à tous vos dépôts.

### Pas à pas

1. **Créer le jeton** : GitHub › Settings › Developer settings › Personal access tokens › *Fine-grained tokens* ›
   *Generate new token*. Nom `topo-publication`, expiration un an (notez la date). *Repository access* : *Only select
   repositories*, le dépôt du code et celui du site (pas les données). *Permissions* : **Contents : Read and write**,
   rien d'autre. Copiez la valeur : elle ne se réaffiche pas.
2. **Ajouter le secret** dans le dépôt des données : Settings › Secrets and variables › Actions › *New repository
   secret*, nom `TOPO_PUBLISH_TOKEN`. (Ou : `gh secret set TOPO_PUBLISH_TOKEN --repo moi/topos-donnees`.)
3. **Copier le workflow** dans le dépôt des données et l'envoyer :

   ```sh
   mkdir -p ../topos-donnees/.github/workflows
   cp docs/ci/publication.yml ../topos-donnees/.github/workflows/publication.yml
   cd ../topos-donnees && git add .github && git commit -m "Publication automatique" && git push
   ```

   Si vos dépôts ont d'autres noms, adaptez `TOPOS_REPO`, `PAGES_REPO` et `PAGES_BRANCH` en tête du fichier. Cet envoi
   lance déjà une première publication.
4. **Activer GitHub Pages** sur le dépôt du site : Settings › Pages, *Deploy from a branch*, branche `gh-pages`, dossier
   racine.
5. **Lancer à la main** si besoin : dépôt des données, onglet *Actions*, workflow *publication*, *Run workflow* (ou
   `gh workflow run publication.yml --repo moi/topos-donnees -f topos_ref=main`).
6. **Vérifier** : l'exécution est verte, le site est en ligne (comptez une à deux minutes), le bouton « Télécharger le
   PDF » fonctionne.

**Quand le code de croquis change**, le workflow ne se relance pas seul : lancez-le à la main (étape 5), ou déclenchez-le
depuis le dépôt du code par `repository_dispatch` (type `topos-updated`).

**Renouveler le jeton** avant son expiration : regénérez-le avec les mêmes droits et remplacez le secret. En cas de
fuite, révoquez-le dans GitHub.

### Si la publication échoue

Ouvrez l'exécution dans l'onglet *Actions* du dépôt des données et regardez l'étape en rouge :

- *Vérifier la présence du secret* ou *Extraire le code* (« repository not found », 403, 404) : secret absent, jeton
  expiré, ou jeton sans accès au dépôt du code ;
- *Installer Typst* : réseau, ou empreinte incorrecte ;
- *Vérifier les données* : `croquis check` signale l'erreur, la même qu'en local ;
- *Générer le site et le PDF* : lancez `croquis build <données> --site-pdf` en local pour voir ;
- *Publier* : branche `gh-pages` protégée, fichier de plus de 100 Mo, ou jeton sans écriture sur le dépôt du site ;
- rien de neuf en ligne alors que tout est vert : attendez le déploiement de GitHub Pages, puis videz le cache du
  navigateur.

Une exécution « Canceled » est normale : un envoi plus récent l'a remplacée. `task ci:publication:check` vérifie le
modèle de workflow (actionlint, actions épinglées, version de Typst, droits).
