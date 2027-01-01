# croquis — conception

Outil en ligne de commande pour écrire des topos d'escalade sous forme de
**données** (YAML + Markdown + photos) et produire, à partir de la même source :

- un **PDF** imprimable (rendu par Typst) ;
- un **site web statique** (HTML/CSS/JS sans framework, hébergeable n'importe où) ;
- un **éditeur local** dans le navigateur pour tracer les voies sur les photos.

Référence visuelle : le topo de Bouilland (A4 paysage, photos à bords arrondis, titres
manuscrits Kalam, listes de voies en Open Sans, pastilles de cotation colorées par
niveau, ouvreur aligné à droite, trait coloré sous le titre de chaque voie), dont `examples/demo`
reprend l'esprit.

## Principes

1. **La donnée est la source de vérité.** Les tracés ne sont plus « cuits » dans
   les photos : ce sont des points normalisés (0..1) stockés dans le YAML. On peut
   changer de photo, de couleur, de mise en page sans retoucher d'image.
2. **Simple.** Un binaire Go unique, aucun runtime JS côté build. Seule dépendance
   externe : `typst` dans le PATH pour le PDF.
3. **Extensible.** Thèmes surchargeables fichier par fichier, systèmes de cotation
   déclaratifs, rendus derrière une interface `Renderer`.
4. **Beau par défaut.** Le thème par défaut reproduit l'esprit du topo de Bouilland.

## Arborescence du dépôt

```
internal/cli/                   CLI (appelée par cmd/croquis, ancien nom cmd/topo) : init, new-topo, new-site, new-sector, migrate, check, build (--print), serve, clone, translations, version
internal/model/             types, chargement YAML, validation (sites, secteurs), migrate ;
                            library*.go : bibliothèques de sites partagés, écritures, conversion ; workspace.go
internal/grade/             systèmes de cotation (rang, bande de couleur)
internal/geom/              lissage Catmull-Rom -> Bézier cubiques, utilitaires
internal/imgproc/           redimensionnement JPEG (web: srcset, pdf: ≤ 300 dpi), cache durable, préchauffage parallèle, purge
internal/render/            interface Renderer + contexte commun
internal/render/pdf/        génère build/pdf/data.json + appelle typst
internal/render/site/       génère build/site/ via html/template
internal/editor/            serveur HTTP de l'éditeur + API JSON (phase 2)
themes/default/             thème embarqué (go:embed)
  theme.yaml                couleurs, polices, bandes de cotation
  fonts/                    Kalam, Open Sans (OFL), TTF complets — passés à typst et à l'éditeur, jamais publiés dans le site
  web/assets/fonts/         WOFF2 sous-ensemble latin des 6 graisses de style.css (tools/fonts/subset.sh), publiés dans le site
  typst/topo.typ            gabarit Typst principal (lit data.json)
  web/*.html.tmpl, web/assets/{style.css, topo.js}
examples/demo/             topo de démonstration autonome (1 site, 2 secteurs, images synthétiques)
```

## Format d'un topo (projet utilisateur)

Un topo = 1..n **sites** d'escalade ; un site = plusieurs **secteurs** ; un secteur = des voies.

```
mon-topo/
  topo.yaml
  intro.md                  (optionnel, Markdown)
  sites/<slug>/site.yaml    name, description, approach, location, panorama, sectors: (ordre, facultatif)
  sites/<slug>/sectors/01-petites-voies.yaml ...   (ordre = ordre alphabétique des fichiers, ou `sectors:` de site.yaml)
  sites/<slug>/images/      (ou images/ à la racine : tout reste confiné au dossier du topo)
  .corbeille/               sites et secteurs supprimés depuis l'éditeur (jamais détruits)
```

### Modèle (`internal/model`)

`Topo{… Sites []*Site, SiteOrder, LegacyLocation, LegacyOrder}` ; `Site{Name, Description, Approach, Location,
Panorama, Order, Sectors + Slug, Dir, Path, Implicit}`. `Topo.Sectors` n'existe plus : `AllSectors()` (itérateur
`site, secteur`), `SectorRefs()`, `Site(slug)`, `FindSectors(slug)`, `SiteOf(secteur)`, `MultiSite()`, `NumSectors()`.

- **Deux formats, un modèle.** Le format à sites (`sites/<slug>/site.yaml`, slug = nom du dossier, validé comme un slug
  de secteur ; `assets`, `images`, `secteurs` réservés) et le format hérité (`sectors/` à la racine, pas de `sites/`) :
  ce dernier est lu comme **un site implicite** (`Implicit`, nom = titre du topo, `Dir` = dossier du topo, `Path` =
  `topo.yaml`, `location`, `panorama` et `sectors:` de `topo.yaml`). Les deux à la fois : erreur de chargement ;
  `location:` ou `sectors:` dans un `topo.yaml` à sites : erreur qui renvoie vers `site.yaml`. `panorama` de `topo.yaml`
  reste permis (vue générale du topo).
- **Ordre.** `sites:` de `topo.yaml`, sinon dossiers de `sites/` ayant un `site.yaml` par ordre alphabétique ;
  `sectors:` de `site.yaml` (de `topo.yaml` pour un site implicite), sinon fichiers de `sectors/` par ordre alphabétique.
  Un nom sans dossier désigne un fichier de `sectors/` du site ; les chemins d'images d'un secteur sont relatifs à
  son fichier, ceux de `panorama` de `site.yaml` au dossier du site.
- **Check.** Zéro site : « aucun site » (le topo se charge, l'éditeur reste utilisable) ; site sans secteur : « aucun
  secteur » (même gravité qu'avant) ; `name` du site obligatoire, slug valide et non réservé, `location`, `panorama`.
  Slugs de secteur uniques **dans un site** (deux sites peuvent avoir un secteur `dernier-cri`). Avec plusieurs sites,
  `Where` est préfixé du site (`bouilland/01-x.yaml voie "3"`, `bouilland/site.yaml`) — `Topo.SiteWhere`.
- **Confinement.** Chaque fichier (site.yaml, secteurs, images) passe par `safefs.Resolve` : liens symboliques qui
  sortent du topo refusés ; écritures par `safefs`/`os.Root`.
- **Écritures.** `SaveSite`/`SiteYAML` (arbre yaml.v3 : commentaires, clés inconnues et `sectors:` conservés, `.bak`,
  conflit par date), `SaveSiteOrder` (`sectors:` du fichier du site, `topo.yaml` si implicite), `SaveSiteListOrder`
  (`sites:`), `CreateSectorIn`, `CreateSite` (dossier + `site.yaml` + premier secteur), `TrashSector`, `TrashSite` /
  `DeleteSite` (dossier entier déplacé dans `.corbeille/<horodatage>-site-<slug>` ; refus pour le dernier site et pour un
  site implicite). `Draft` accepte aussi le contenu de `site.yaml` (aperçu).

### `croquis migrate <dir> [--dry-run]`

Convertit un topo hérité (`model.PlanMigrate` puis `Apply`). Crée `sites/<slug du titre>/` avec `site.yaml` (`name` =
titre ; `location`, `panorama`, `sectors` **déplacés** de `topo.yaml` avec leurs commentaires), déplace `sectors/*.yaml`
(listés ou non) et toutes les images référencées **uniquement** par les secteurs ou par le panorama déplacé, en
gardant leur chemin relatif (la racine du topo devient celle du site : les références des secteurs restent justes).
Couverture, images de l'introduction et images aussi utilisées ailleurs **restent** en place ; les chemins des YAML qui
les désignent sont réécrits (`../../../images/x.jpg`). `.bak`, `.corbeille`, thème : inchangés. Images que rien ne
référence : laissées en place, listées. Tout est vérifié **avant** de toucher au disque (le topo se charge et passe
Check sans erreur, il est hérité, `sites/` n'existe pas, aucun fichier à déplacer n'est un lien symbolique) ; rien
n'est écrasé ; en cas d'échec à une étape, ou si le résultat ne se recharge pas à l'identique (mêmes voies, Check ok),
tout est refait à l'envers. Le site et les données PDF qui en sortent sont identiques à ceux de l'avant-migration.

### `topo.yaml`

```yaml
title: Bouilland
subtitle: Falaise de Côte-d'Or
date: 2025-10            # parution
lang: fr
grading: french          # french | uiaa | yds | font
theme: default           # nom embarqué ou chemin relatif vers un dossier de thème
cover: images/cover.jpg
banner: images/banniere.jpg   # facultatif : en-tête de l'accueil du site web (sinon couverture, panorama ou mosaïque des sites)
panorama:                # image d'ensemble optionnelle (page de présentation)
  image: images/panorama.jpg
  caption: Vue d'ensemble des secteurs
location: { lat: 47.21, lon: 4.78 }   # optionnel → lien carte OSM sur le site
authors:
  - { role: Auteur, names: [Jean-Yves Salin] }
  - { role: Édition, names: [Philippe Caseiro] }
license: CC BY-NC-SA 4.0
intro: intro.md
pdf: { paper: a4, orientation: landscape }   # a4|a5 , landscape|portrait
sites: [bouilland]       # optionnel : ordre des sites (noms de dossiers de sites/)
```

Format à sites : pas de `location:` ni de `sectors:` ici (erreur : ils sont dans `site.yaml`). Format hérité :
`location:` et `sectors: []` (ordre explicite, noms de fichiers) restent permis et décrivent le site implicite.

### `sites/<slug>/site.yaml`

```yaml
name: Bouilland                  # obligatoire
warning: Falaise fermée jusqu'au 30/06.   # facultatif : interdiction valant pour tout le site (voir « Interdictions »)
description: |                   # Markdown
  Falaise de Côte-d'Or…
approach: 10 min depuis le parking
location: { lat: 47.21, lon: 4.78 }   # lien carte OSM
parking: { lat: 47.209, lon: 4.776 }  # facultatif : parking (lien d'itinéraire, QR du PDF)
foot: { lat: 47.210, lon: 4.777 }     # facultatif : point d'accès au pied de la falaise
panorama: { image: images/panorama.jpg, caption: Vue d'ensemble }   # relatif au dossier du site
thumb: images/vignette.jpg            # facultatif : vignette des cartes du site (sinon la 1re photo des secteurs)
sectors: [01-les-enfants-rois.yaml]   # optionnel : ordre (noms ou chemins relatifs au dossier du site)
```

### `sites/<slug>/sectors/<slug>.yaml`

```yaml
name: Les enfants rois
warning: Secteur interdit du 15/02 au 15/06.   # optionnel : tout le secteur (voir « Interdictions »)
description: |           # Markdown, optionnel
  Petit secteur idéal pour les enfants.
approach: 5 min depuis le parking   # optionnel
orientation: S                       # optionnel
photos:
  - id: main
    file: ../images/enfants-rois.jpg
    caption: ""
    credit: ""
    overlay: full        # optionnel : full | lines | badges | none (défaut : automatique) — voir « Superposition »
    references:          # optionnel : calques de calage, ÉDITEUR SEULEMENT (ni PDF ni site)
      - file: ../images/refs/td-ouvreur.jpg
        label: Tracé de René Hopf
        opacity: 0.5                      # 0..1, défaut 0.5
        transform: [0.0, 0.0, 1.0, 0.0]   # [dx, dy, échelle, rotation°] ; défaut identité
illustrations:           # images décoratives (comblent l'espace libre dans le PDF)
  - { file: ../images/phiphi.jpg, caption: "Phi-Phi assure", credit: "@sebrandoescalade" }
routes:
  - num: "1"             # chaîne : "2'", "21b" sont valides
    name: Turlututu
    grade: 6c+           # "?" ou absent = inconnu ; "7a+/b" accepté
    description: Petit pilier ardu.     # Markdown inline
    openers: [Luc Pillet]               # vide = « Inconnu » dans le PDF, rien sur la page web
    warning: Escalade interdite du 15/02 au 15/06.   # optionnel : interdiction de cette voie
    status: project                     # optionnel : project | closed
    length: 25                          # m, optionnel
    pitches:                            # optionnel (grandes voies) : une longueur par relais, du pied au sommet
      - { grade: 6a, length: 30, bolts: 10 }
      - grade: 6c
        length: 25
        bolts: 8                        # dégaines, optionnel
        name: Le toit                   # nom de la longueur, optionnel
        description: Toit puis **dalle** # Markdown inline court, optionnel
    line:                               # optionnel : tracé sur une photo
      photo: main
      points: [[0.12, 0.95], [0.13, 0.60], [0.15, 0.20]]   # x,y normalisés, origine haut-gauche, du pied au sommet
      starts: [{at: 1, points: [[0.2, 0.96]]}]   # optionnel : autres pieds (3 au plus), chacun rejoint le point `at` du tracé
      style: {width: 1.5, dash: dashed, halo: "#000000"}   # optionnel : style du tracé (render.EffLineStyle : thème lines × photo line_style × voie)
      belays: [2, {at: 5, type: rappel}] # relais intermédiaires : entier (type par défaut) ou {at, type}
      nodes:                            # optionnel : nœuds à poignées (voir « Nœuds à poignées ») ; absent = tous auto
        - {at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10]}
      top: moulinette                   # optionnel : type du dernier point (toujours un relais)
      label: [0.11, 0.97]               # optionnel : position du numéro, jamais déplacée (défaut = au pied, écartée des voisines si besoin : voir « Pastilles numérotées »)
      grade_pos: [0.12, 0.5]            # optionnel : position de la cotation (défaut = automatique)
      pitch_pos: {2: [0.3, 0.4]}        # optionnel : position de l'étiquette de L2 (grande voie)
      name: true                        # optionnel : écrire le nom de la voie le long du tracé (défaut false)
      name_at: 0.6                      # optionnel : centre du texte, fraction de la longueur du tracé ]0,1[ (défaut 0.62)
      name_side: left                   # optionnel : left (défaut) | right | on — à gauche / à droite du trait (en allant du pied au sommet), ou dessus
```

### Interdictions et avertissements (`warning`)

Champ facultatif `warning: "texte"` sur `site.yaml`, un secteur et une voie (`model.Site.Warning`, `Sector.Warning`,
`Route.Warning`). Pas de date structurée, aucune logique qui le masque selon la date : écrit = affiché.

- **Modèle.** `model.ValidWarning` : UTF-8 valide, `MaxWarningLen` = 200 caractères, aucune rune de contrôle (donc une
  seule ligne). `Check` le contrôle aux trois niveaux (`warning : …`). Le topo hérité (site implicite) n'a pas de
  warning de site : `Topo` n'a pas le champ, la lecture stricte refuse `warning:` dans `topo.yaml`.
- **Écriture.** `SectorEdit.Warning`, `RouteEdit.WarningText` et `SiteEdit.Warning` sont des `*string` : `nil` = ne pas
  toucher à la clé (un client qui ignore le champ n'efface rien), `""` = retirer, sinon texte rogné et validé
  (`InvalidError`, 400). Arbre yaml.v3 : commentaires conservés, clé placée après `name` (secteur, site) ou `grade`
  (voie) ; valeur inchangée = octets inchangés. Les brouillons d'aperçu passent par les mêmes `SectorYAML` / `SiteYAML`.
- **Cumul : `render.SectorWarnings(site, secteur)`** (`internal/render/warning.go`), partagé par le PDF et le site :
  site, secteur, puis voies regroupées par texte identique (`WarningItem{Scope, Text, Nums}`, `Prefix(lang)` →
  « Voies 11, 12 » / « Voie 11 »), un texte déjà affiché plus haut n'étant pas répété. `RouteWarned`,
  `SectorHasWarning`, `SiteHasWarning` donnent les marques (voie, carte de secteur, carte de site).
- **Marque sur la photo.** `Layout` (`LineInput.Warn`) choisit pour chaque voie concernée le côté de sa pastille
  (`LineGeom.WarnSide` : `r|l|t|b`) où poser un petit sens interdit : le premier côté qui reste dans la photo et ne
  recouvre ni pastille, ni relais, ni nom, ni autre marque ; les marques sont des obstacles de `placeGrades`. Les tailles
  utilisées sont volontairement généreuses (la pastille du PDF fait 5,4 mm quelle que soit la photo). Dans un amas de
  pastilles très serré, le côté le moins gênant est pris : un recouvrement partiel reste possible. `LineView.WarnOwn`
  (avertissement propre à la voie) ajoute un liseré rouge au tracé.
- **Données PDF.** `data.json` n'a **aucun** champ ni libellé d'avertissement quand rien n'en porte (tous `omitempty`, et
  `colors.warning` / `labels.warning` ajoutés seulement s'il y en a) : un topo sans avertissement donne les mêmes pages à
  l'identique. Sinon : `sectors[].warnings[{scope,prefix,text}]`, `sectors[].warn`, `routes[].warn`/`warn_text`,
  `lines[].warn`/`warn_side`/`warn_own`, `index[].warn`, `sites[].warnings`/`warn`, `warnings` (site d'un topo à un seul
  site, page de présentation). `topo.typ` : `no-entry` (disque `c-warn` et barre blanche, ni émoji ni police), `warn-banner`
  (bandeau plein, texte blanc gras 11 pt, 9,9 pt en A5), `warn-h` (hauteur réservée) ; `photo-page` réduit la photo de la
  hauteur du bandeau, qui est aussi réservé dans le test « photo et liste sur la même page » et dans la place de la liste.
- **Site.** `Page.HomeBanner` (topo à un seul site), `SiteView.Banner`/`Warn`, `SectorView.Banner`/`Warn`,
  `RouteView.Warn`/`WarnText`, `LineView.Warned`/`WarnSide`/`WarnOwn`. Gabarit `warnbanner` (`<div class="warning"
  role="note" aria-label="Attention">`) et `warnsign` (`role="img"` avec libellé) ; le sens interdit est dessiné en CSS
  (dégradés : la CSP interdit les images `data:`), `data-warn="r|l|t|b"` sur la pastille (pseudo-élément), `.line.warn`
  pour le liseré. Sans avertissement les gabarits n'émettent pas un octet de plus (les `{{if}}` sont en ligne). La couleur
  est `--warning` dans `assets/theme.css`.
- **Thème.** `colors.warning` (`theme.DefaultWarning` `#b3001b`, contraste 7,3 avec le blanc) : vide = défaut (un thème
  local ancien se charge sans erreur) ; `validate` refuse une couleur non opaque ou dont `theme.Contrast` avec le blanc
  est inférieur à `WarningMinContrast` (4,5, WCAG AA). Le mode sombre du site garde le fond rouge et le texte blanc ;
  le texte rouge sur fond de page est éclairci par `color-mix`. La page Apparence ne l'édite pas (à la main dans
  `theme.yaml`).
- **API éditeur.** `GET /api/sector/…` : `warning`, `site_warning`, `routes[].warning` (toujours une chaîne) et
  `routes[].warned` ; `POST` : `warning` du secteur et `routes[].warning` absents ou `null` = inchangés, `""` = retirés ;
  400 clair (« avertissement du secteur : 200 caractères au plus », « voie "11" : avertissement : une seule ligne… »).
  `GET/POST /api/site/{site}` : `warning` (idem, `limits.warning`) ; `GET /api/topo` : `warn` sur les secteurs et les
  sites. Éditeur : champ « Interdiction / avertissement » (fiche de voie, onglet Infos du secteur, page Site), dans l'historique
  (`warning` est dans l'instantané de `snap()`), `Ctrl+S`, conflit de date comme les autres champs ; sens interdit
  (`.wsign`, dessiné en CSS ou en SVG) dans la liste des voies, sur les pastilles de la photo et sur les cartes de l'accueil.

### Nom le long du tracé (`line.name`)

Comme sur les topos peints à la main, le nom de la voie peut être écrit le long de son tracé, en Kalam gras, à la couleur
de la voie, halo blanc, lu du pied vers le haut. Géométrie unique, en Go :

- `geom.OffsetAlong(segs, aspect, centre, décalage, longueurTexte)` renvoie le tronçon de courbe parallèle (polyligne
  normalisée, pas ≈ 0,008 de la largeur) ; longueurs en fraction de la **largeur** de la photo, décalage > 0 = à gauche
  quand on suit le tracé ; `geom.Length` mesure le tracé.
- `render.Layout` (`name.go`) estime la longueur du texte (`nombre de caractères × 0,0084`, corps 1,75 % de la largeur
  comme les cotations), réduit le corps (`NameScale`, mini 0,45) si le texte dépasse 80 % du tracé, borne le centre pour que
  le texte tienne, décale la ligne de base du côté voulu (les lettres s'élèvent à gauche de la ligne de base ; décalage
  recalculé si le sens est inversé) et **retourne le chemin** si le tracé part vers la gauche/le bas (texte jamais la tête
  en bas). `LineGeom` expose `NameText`, `NamePath` (ligne de base, sens de lecture), `NameScale`. Les boîtes du texte
  servent d'obstacles à `placeGrades` et `placePitchLabels` : les cotations et étiquettes de longueurs automatiques
  glissent le long du tracé pour éviter le nom.
- **Priorités** (`Layout`) : 1. positions imposées (`line.label`, `line.grade_pos`) et pastilles placées par
  `placeBadges` ; 2. le nom, qui s'écarte d'elles ; 3. cotations et étiquettes de longueurs automatiques, qui
  s'écartent du nom. Règle simple : ce que l'utilisateur a posé ne bouge jamais, le nom (réglage de confort) cède
  devant lui, et le calcul automatique de la cotation tient compte du nom final. `nameAlong(…, avoid)` : si
  l'emplacement demandé (`name_at`, `name_side`) recouvre une pastille ou une cotation imposée, essai de `name_at` ± 0,03,
  ± 0,06… (jusqu'à ± 0,45, vers le haut puis vers le bas) du même côté, puis de l'autre côté du trait (`on` : gauche
  puis droite), le tout au corps normal, puis au corps réduit ×0,8 et ×0,65 (jamais sous `nameMinScale`) ; sans place
  libre, la position la moins recouverte (la demandée en cas d'égalité). Sans recouvrement la position demandée est
  conservée à l'identique (`name_at`/`name_side` du fichier ne sont jamais modifiés : affichage seulement). Le serveur
  d'aperçu applique la même règle (`/api/smooth` reçoit `label`/`grade_pos`, renvoie `name_path`) : l'éditeur ne calcule rien.
- Site : `<g class="name-tag" data-route data-band>` dans le SVG de la photo, avec un `<path id="name-…">` invisible et
  `<text><textPath href startOffset="50%" text-anchor="middle">` ; corps en unités du viewBox (1000 de large, même rapport
  que la photo : pas de déformation). Mêmes règles d'estompage / filtre que les tracés ; masqué avec `badges` et `none`
  (révélé pour la voie active).
- PDF : Typst n'a pas de texte sur chemin ; `topo.typ` mesure chaque lettre, la place sur `name_path` (abscisse
  curviligne, centrée) et la tourne selon la tangente (`calc.atan2`) ; halos blancs d'abord, couleur ensuite. Uniquement
  en `overlay: full`. Pas de crénage entre lettres.
- Éditeur : `/api/smooth` reçoit `name`, `name_at`, `name_side` par tracé et renvoie `name_path` (pixels) et
  `name_scale` ; le JS ne recalcule aucune géométrie. Case, côté et curseur dans le formulaire ; glisser le nom le
  déplace (projection sur le tracé affiché → `name_at`) ; annulable ; `H` le masque avec les tracés.
- `croquis check` : `name_at` dans ]0,1[, `name_side` ∈ left|right|on. Sauvegarde : clés omises quand elles valent le défaut.

### Taille du texte (`text`, `text_scale`, `name_size`)

Facteurs **multiplicatifs** (pas des points), bornes `[0,3 ; 3]` (`model.MinTextScale`/`MaxTextScale`), trois niveaux :
`theme.yaml: text: {grade, name, badge}` (fusion par clé, validé par `theme.validate`), `photos[].text_scale`
(`model.TextScale`, `UnmarshalYAML` : nombre → les trois, table → clés absentes = 1, clé inconnue = erreur) et
`line.name_size` (nom seul). Effectif = thème × photo (× voie pour le nom) : `render.PhotoScales(theme, photo)`.

- `render.Layout(in, aspect, Scales)` : `Scales{Grade, Name, Badge}` (thème × photo, 0 = 1) ; `LineInput.NameSize` est le
  facteur de la voie. `gradeBox` / `badgeBox` multiplient leurs dimensions ; le nom utilise `facteur = Name × NameSize` :
  longueur estimée, réduction automatique (`nameMaxFill`, mini `nameMinScale` relatif au facteur) et écart au trait
  `nameGap × facteur` (le nom continue de toucher le tracé). `LineGeom`/`LineView` exposent `GradeScale`, `BadgeScale`,
  `NameFactor` (part utilisateur) et `NameScale` (corps relatif à `NameFontSize` = facteur × réduction auto).
- PDF : `photos[].text_scale {grade,name,badge}` et `lines[].name_factor` dans `data.json` ; `name_size` reste le corps de
  base (réduction auto comprise). `topo.typ` applique le facteur **après** les bornes de la taille de base (`gs` 8 pt…13 pt,
  nom ≥ 6 pt, pastille `bw` et sa police) : un facteur 2 double vraiment le texte.
- Site : `.photo-wrap` reçoit `--grade-scale` et `--badge-scale` (style en ligne, déjà autorisé par la CSP) ; `style.css`
  les multiplie dans `calc()` après les `clamp()` de `.grade-tag` et `.badge` (dimensions et corps). Le nom est un `<text>`
  SVG dont `font-size` (unités du viewBox, calculé côté serveur) intègre déjà le facteur.
- Éditeur : `/api/topo` renvoie `text` (défauts du thème) ; le secteur porte `photos[].text_scale` et `line.name_size`
  (GET/POST, validés) ; `/api/smooth` reçoit `text_scale` (de la photo) et `name_size` par tracé, combine avec le thème
  et renvoie `grade_scale`, `badge_scale`, `name_scale`. Le JS multiplie lui-même cotation et pastille (thème × photo)
  pour les dessiner ; le nom vient du serveur. Annulation : `text_scale` est dans l'instantané de l'historique.
- `croquis check` signale chaque facteur hors bornes. Sauvegarde : `setTextScale` écrit la forme scalaire si les trois
  facteurs (arrondis à 2 décimales) sont égaux, une table sinon, retire la clé s'ils valent tous 1, laisse intact (forme et
  commentaires) un réglage inchangé ; `name_size` est omis s'il vaut 1.

### Pastilles numérotées (placement automatique)

`render.placeBadges` (`internal/render/badges.go`), appelé par `Layout` avant les marques d'interdiction, les cotations et
les étiquettes de longueurs (qui s'écartent donc des pastilles *déjà placées*). Le PDF, la page web et l'éditeur
affichent le même résultat : le Go est la seule source de vérité, l'éditeur reçoit les positions de `/api/smooth` (pas de
portage JS à tenir à jour).

- **Entrées** (par photo, toutes les voies ensemble) : `LineInput.Label` = position imposée (`line.label`), qui ne bouge
  jamais et sert d'obstacle ; `LineInput.LabelHint` = emplacement souhaité non imposé (départ commun : à droite de la
  pastille de la référence, voir « Départ commun ») ; sinon le pied (premier point). `LineInput.Num` = texte, d'où la
  largeur : `badgeWidthFactor` (carrée jusqu'à 2 caractères, puis `0,36 n + 0,3` : « 16bis » ≈ 2,1 de large, comme le PDF
  qui élargit la boîte et la page web qui a un `min-width`). Taille = `badgeSize × Scales.Badge` (fraction de la largeur).
- **Algorithme** (déterministe) : les pastilles imposées sont posées d'abord. Les autres sont traitées de gauche à droite
  (x du pied, puis rang). Une pastille qui ne gêne personne reste **exactement** sur son pied (un secteur aux voies
  espacées est inchangé, même au ras du bord). Sinon, départ du pied ramené dans la photo, puis recherche de la place
  libre la plus proche : à côté de chaque pastille gênante, à gauche, à droite, en dessous, au-dessus (puis, de proche en
  proche, à côté de celles qui gênent à leur tour ; 600 essais au plus), la moins éloignée du pied l'emportant. Écart
  minimal `badgeGapRatio` (0,12 pastille). Descendre coûte moitié moins qu'aller de côté (`badgeDownBias` 0,5, `badgeUpBias`
  1) : des pieds confondus donnent une colonne vers le bas (15, 16, 16bis ; 20, 21), des pieds simplement serrés un léger
  écart horizontal. Les pastilles déplacées restent dans la photo ; sans aucune place, la pastille reste au pied.
- **Trait de rappel** : si la pastille est à plus de `badgeLeaderRatio` (0,75) pastille de son pied (pas pour une position
  imposée), `LineView.Leader` est vrai et `LineView.Foot` donne le pied : PDF `lines[].leader_from` (absent sinon, donc
  `data.json` et pages inchangés sans pastille déplacée ; trait blanc + trait couleur de voie dessinés **sous toutes**
  les pastilles), site `<g class="leader">` (`.lh` halo blanc, `.ls` couleur ; atténué comme les tracés, masqué avec
  `overlay: none`, visible avec `overlay: badges`), éditeur : fil sous toutes les pastilles.
- **Éditeur** : `POST /api/smooth` accepte `num`, `label_hint` par ligne (plus `warn`, `pitch_grades`, `pitch_first` :
  côté du sens interdit et étiquettes de longueurs, voir « Rendu de l'éditeur aux tailles du PDF ») et
  renvoie `badge_pos` (centre), `badge_foot` (pied ou emplacement souhaité), `badge_leader`. Un `line.label` enregistré est
  utilisé tel quel (le glisser reste fluide) ; la réponse du serveur n'est reprise que si `badge_foot` correspond au pied
  actuel. Numéro long : pastille élargie dans l'aperçu aussi. Affichage seulement : `line.label` n'est jamais modifié.
- Tests : `internal/render/badges_test.go` (voies espacées inchangées, pieds serrés avec numéros larges, colonne, écart
  latéral, position imposée intacte, bords de photo, empilement quand tout est occupé, propriétés aléatoires :
  déterminisme, aucun chevauchement hors imposées entre elles), `internal/editor/badges_api_test.go`,
  `internal/render/site/badges_test.go`.

### Relais typés (`line.belays`, `line.top`, `belay.default`)

Paquet `internal/belay` : source unique des 8 types (`relais`, `moulinette`, `rappel`, `chaine`, `non_relie`,
`arbre`, `sommet`, `a_equiper`), de leurs libellés de légende (fr/en) et des symboles SVG (boîte 24 × 24, trait
`#222`, fond blanc, attributs de présentation seuls : rien à autoriser côté CSP). Le site inclut en ligne les
`<symbol>` des types utilisés (`<use href="#bel-…">`) ; la page de l'éditeur les contient tous
(`editPage`, même code) ; le gabarit Typst redessine les mêmes formes avec `circle`/`polygon`/`curve` (aucune police, sauf la
lettre « R »).

- Modèle : `model.Belay{At, Type}` (YAML : entier ou `{at, type}` ; réécrit en entier quand le type est vide, donc
  les anciens fichiers restent inchangés) ; `Line.Top`. `Type` vide = `belay.default` du thème (`relais`), résolu
  au rendu par `render.ResolveRelays` : le dernier point prend `top`, sinon le type d'un relais écrit sur ce point,
  sinon le défaut. `Check` : type inconnu, indice hors des points, doublon.
- Rendu : `Layout` renvoie des `Relay{Pos, Type}` par tracé ; leur boîte (`relaySize` × facteur `badge`) est un
  obstacle du placement des cotations ; `data.json` porte `relays[{x,y,type}]`.
- Légende unique (`internal/render/legend.go`, `TopoLegend`) : plus de légende sous les photos. Elle rassemble ce
  que dessinent toutes les photos du document : relais des voies (habillage complet) et des annotations, fondus en
  un symbole par type ; grande voie (halo) ; projet (pointillés) et voie fermée (habillage complet ou tracés seuls) ;
  pictogrammes, chemins à libellé et zones, une fois chacun, sans les précisions propres à une image. PDF :
  `legend` de `data.json`, encadré « Légende » sous la table des secteurs (`doc-legend`), sur la page de
  présentation pour un petit topo ; le PDF d'un site seul (`Topo.ForSite`) n'a que ses symboles. Site : page
  `legende.html` (gabarit `legende`, absente si le thème ne le fournit pas), liens sous chaque photo qui montre des
  symboles (`HasLegend`) et en pied de page.
- Éditeur : `B` bascule le relais, `Maj+B` fait défiler les types (le défaut du thème s'écrit « vide »), liste
  « Type de relais » pour un relais ou le dernier point ; le thème se règle dans la page Apparence
  (`overrides.belay.default`). Tout passe par l'historique et `Ctrl+S`, l'aperçu PDF suit.

### Grandes voies (`pitches`)

Une voie à plusieurs longueurs (au moins deux) est une **grande voie**. Le lien entre longueurs et tracé est
**implicite, par l'ordre** : la longueur *i* est le morceau du tracé entre le relais *i−1* (ou le pied) et le relais
*i* ; le dernier relais est le sommet (`line.top`). Les relais du tracé sont triés par position
(`Line.PitchEnds`, `Line.PitchRanges` : hors pied, sans doublon, le dernier point en dernier) : aucun indice n'est
stocké dans `pitches`, on réordonne les longueurs sans toucher au tracé. Un fichier sans `pitches` ou à une seule
longueur reste valide et se rend comme avant.

```yaml
- num: "1"
  name: Grande voie
  # grade et length absents : calculés pour l'affichage (6b ci-dessous, 90 m), jamais écrits
  pitches:
    - { grade: 5c, length: 30, bolts: 9 }
    - grade: 6b
      length: 35
      bolts: 11
      name: Le pilier
      description: Beau **pilier**, rocher fragile en haut.
    - { grade: 6a+, length: 25 }
  line:
    photo: main
    points: [[0.1, 0.9], [0.1, 0.7], [0.1, 0.5], [0.1, 0.3], [0.1, 0.1]]
    belays: [1, {at: 3, type: rappel}]   # deux relais intermédiaires + le sommet = trois longueurs
    top: sommet
```

- Modèle : `Pitch{Grade, Length, Bolts, Name, Description}` (tous facultatifs sauf `grade`) ; `Route.Grade` et
  `Route.Length` restent la vérité stockée. S'ils sont vides, `Route.EffGrade()` et `EffLength()` donnent la cotation
  maximale des longueurs (comparaison par rang, `AutoGrade`) et la somme des mètres (`AutoLength`) ; le chargement
  remplit `GradeAuto`/`LengthAuto` et `Parsed` (donc la couleur, le tri et le filtre de l'index) à partir de ces valeurs.
  Rien n'est écrit dans le YAML sans action explicite (bouton « Utiliser » de l'éditeur).
- `croquis check` : **avertissement** si une voie a des longueurs et un tracé dont le nombre de relais (sommet compris)
  est différent du nombre de longueurs ; **erreur** pour une cotation de longueur illisible ou des dégaines négatives.
  Une voie sans longueur n'est jamais signalée.
- PDF : les cotations des longueurs sont sur la ligne du nom, à la place de la pastille de la voie
  (`pitch-grades` : « L1 4a → L2 6a », comme les anciens topos) ; sous l'entrée, un petit tableau (`pitch-table` : L,
  mètres, dégaines, nom et description) ne liste que les longueurs qui disent autre chose que leur cotation
  (`pitch-detailed`), et disparaît s'il n'y en a aucune ; sur la photo, **une seule étiquette par longueur** (étiquettes activées, défaut) : « L2 » en petit
  (0,7 × la cotation) **au-dessus** de la cotation de la longueur, deux lignes centrées, dans la couleur de cette
  cotation et avec le même contour blanc qu'une cotation normale ; « L2 » seul (0,8 ×) si la longueur n'a pas de
  cotation. Deux lignes plutôt qu'une « L2 6a » : l'étiquette est deux fois plus étroite, ce qui compte sur des voies
  serrées côte à côte (1, 1bis, 2), et le lien L/cotation reste évident puisque les deux ne se séparent jamais. Elle
  est posée à côté du milieu du morceau (entre ses relais) : `render.Layout` (`pitches.go`, `LineInput.PitchGrades` =
  cotation de chaque longueur) la place à gauche ou à droite du trait, du milieu vers les extrémités, en évitant
  relais, pastilles, cotations, noms, traits des tracés et autres étiquettes. **La voie n'a alors plus d'étiquette de
  cotation globale** sur la photo (`LineGeom.Grade` vide : les étiquettes la remplacent) ; si aucun morceau n'est
  étiquetable (tracé sans morceau), la cotation de la voie reste. `data.json` : `routes[].pitches[]` et
  `lines[].pitch_labels[]` (`text`, `grade`, `color`, `x`, `y`). Option de thème : `pitches: {labels: false}` : la
  voie se comporte comme une voie simple (une cotation de voie = cotation effective, max des longueurs ; aucune
  étiquette L) ; le tableau reste (et le tracé n'a plus ni morceaux colorés ni halo).
- **Tracé : couleur par longueur et halo.** Le tracé d'une grande voie est découpé aux relais en morceaux
  (`render.PitchPiece`, `LineView.PitchPieces` : un par longueur, recouvrant tous les segments ; un morceau de raccord
  à la couleur de la voie comble tout segment qu'aucune longueur ne couvre, donc jamais de trou). Chaque morceau est
  dessiné **à la couleur de SA cotation** (même palette que les étiquettes ; longueur sans cotation : couleur de la
  voie, c'est-à-dire sa cotation effective), bouts arrondis : au raccord, le morceau suivant recouvre le bout du
  précédent, et le symbole du relais, plus large que le trait, masque la jonction. Sous le contour blanc habituel passe
  un **halo continu**, du pied au sommet, sur le chemin entier : c'est lui qui distingue une grande voie d'une voie
  d'une longueur et qui unit ses morceaux de couleurs différentes. Réglage du thème :
  `pitches: {halo: {color, width, opacity}}`, défaut `#1c1c1c`, `2.3`, `0.9` : un liseré sombre fin, juste
  plus large que le contour blanc (2,3 fois l'épaisseur du trait), qui borde toute la voie. Choix : le blanc existe déjà
  (contour de chaque tracé) et se perd sur le calcaire clair des falaises ; une large bande noire (essai à 5 × 0,5)
  alourdissait la photo et fondait les voies serrées en une tache sombre ; le liseré fin ressort sur le rocher clair
  comme sur la végétation sans rien masquer ; il est translucide et dessiné **sous** tous les contours blancs et
  traits : le halo d'une voie ne masque jamais un trait voisin (1, 1bis, 2 serrées restent lisibles) et deux halos qui se
  recouvrent s'assombrissent seulement. `width: 0` (ou `opacity: 0`) supprime le halo, les morceaux restent colorés ;
  `width` va de 0 à 12 ; `color` est un `#rrggbb` (l'opacité se règle à part). Même rendu partout : PDF
  (`data.json` : `pitch_halo` ; `lines[].pieces[]` = `color`, `start`, `segs`), site (variables CSS `--pitch-halo`,
  `--pitch-halo-w`, `--pitch-halo-o` dans `theme.css`, chemin `.grand-halo` sous `.halo`, un `.stroke` par morceau avec
  sa couleur ; la voie surlignée garde ses couleurs et son halo s'élargit ; le morceau surligné `.pitch-seg` prend la
  couleur de la longueur) et éditeur (`pitch_pieces`, `pitch_halo` envoyés avec le secteur ; `.grandhalo` et
  `.pitchseg` dans le SVG ; la longueur sélectionnée garde son surlignage blanc/coloré par-dessus). Légende : dès qu'une
  photo (overlay complet) porte une grande voie, la légende unique a une entrée « Grande voie » avec un échantillon
  du halo (kind `halo`) ; absente si le halo est supprimé.
- Cotation à cheval sur deux niveaux (`grade.Grade.BandTo`, « 8c+/9a ») : tracé ou morceau en dégradé (`render.Fade`), de sa
  couleur au pied à celle du niveau du dessus au sommet, et liseré de la pastille de même (`render.BadgeRange`) ; la cotation écrite a une couleur par moitié, et tout
  aplat à la couleur du niveau (étiquettes, numéros, filets, marques pleines, profil) est en dégradé : `.two` et `HalvesView` sur le
  site, `level-paint` et `pdf.GradeTo` dans le PDF, `routeBg` et `badgeBg` dans l'éditeur ; sous un numéro, la seconde couleur ne
  commence qu'après la moitié, pour qu'il reste lisible. Un seul axe,
  vertical ou horizontal pour une traversée : Typst mesure un dégradé sur la photo (`relative: "parent"`), un axe oblique ne
  donnerait pas le même dessin qu'en SVG. PDF : `lines[].fade`, `pieces[].fade` ; site : `PhotoView.Fades` ; éditeur : `fadeGrad`.
  Les tirets alternés restent réservés au tronçon commun de deux voies.
- Site : mêmes cotations sur la ligne du nom (`.pitch-grades`, chaque `.pg` porte `data-pr`/`data-pitch` comme les
  lignes du tableau) et même tableau réduit (`table.pitches`, `RouteView.PitchDetails`), étiquettes `.pitch-tag` (`.pt-n` « L2 », `.pt-g` cotation ; couleur de la cotation) sur la photo et morceaux `.pitch-seg`
  (SVG) liés aux lignes par `data-pr` (voie) et `data-pitch` (L1…) ; survoler, mettre au point ou cliquer une ligne
  du tableau, ou survoler une étiquette, surligne le morceau (clic : épingle ; `aria-pressed`).
- Éditeur : section **Grande voie** dans la fiche (repliée tant que la voie n'a pas deux longueurs) : une « échelle »
  du haut (sommet) vers le bas (pied) ; une carte par longueur (cotation colorée, mètres, dégaines, nom facultatif, description) et,
  entre deux cartes, le relais correspondant avec son type modifiable. Sélectionner une carte (ou cliquer un morceau
  du tracé) surligne le morceau sur la photo. Si longueurs et relais diffèrent, un bandeau propose « Ajouter les
  longueurs manquantes » ou « Retirer les longueurs en trop » (confirmation si une saisie non vide serait perdue) ;
  « + Longueur » propose aussi de poser le relais sur le tracé. Réordonnancement par `sortable`, historique et
  enregistrement automatique inchangés. Indications « 6c (max des longueurs) » et « Σ 85 m » avec « Utiliser ».
  API : `pitches[]` accepte `bolts`, `name`, `description` et renvoie `rank` (rang de la cotation). L'aperçu de la photo de
  l'éditeur ne dessine pas les étiquettes L (elles sont propres aux rendus PDF et site) : il garde la cotation de la voie, déplaçable.

### Départ commun (`line.from`)

Deux voies peuvent partager leur première (ou leurs premières) longueur(s) : la seconde « part du relais k de la
première » au lieu de retracer la partie commune.

```yaml
- num: "20"                       # référence : tracé complet
  pitches: [{grade: 6a}, {grade: 6b/6b+}]
  line: {photo: main, points: [[0.80, 0.91], [0.80, 0.74], [0.75, 0.25]], belays: [1]}
- num: "21"
  pitches: [{grade: 6a}, {grade: 6c+/7a}]     # TOUTES les longueurs, la commune comprise (on y met la cotation)
  line:
    photo: main
    from: {route: "20", belay: 1}             # part du 1er relais intermédiaire de la voie 20
    points: [[0.80, 0.74], [0.75, 0.68], [0.77, 0.20]]   # tracé PROPRE, du relais au sommet
- num: "20b"                      # variante : part d'un point quelconque de la voie 20, relais ou non
  grade: 6c
  line:
    photo: main
    from: {route: "20", point: 2}             # point 2 du tracé propre de la voie 20 (0 = son premier point)
    points: [[0.75, 0.25], [0.70, 0.15]]
```

**Départ d'un point** (`point` au lieu de `belay`, jamais les deux) : l'indice est celui du tracé propre de la référence.
`model.Junction` donne l'indice dans le tracé effectif de la référence et le nombre de longueurs communes (relais de la
référence jusque-là inclus) ; `render.commonPrefix` coupe la partie commune à ce point (`LineGeom.PointSegs`), morceaux
colorés compris. Éditeur : un tracé neuf dont le premier point est posé par l'aimant sur un point d'une autre voie (pied
exclu) en part (`autoFrom` ; une voie de même base est préférée), de même qu'une voie déjà tracée dont on glisse le
premier point sur un tel point, ou dont le pied reçoit un point (≥ 1) glissé de la voie d'origine (`adoptFrom`) ; une
seule étape d'annulation avec le glisser ; l'indice suit ensuite le point de la référence sur
lequel est posé le premier point propre (`followFromPoint`, à chaque `syncFrom` : points ajoutés ou retirés avant lui).

- **Modèle** (`model.From{Route, Belay}`, `internal/model/from.go`) : `route` est le numéro d'une voie du même secteur
  (chaîne), `belay` ≥ 1 le rang du relais intermédiaire de son tracé (dans l'ordre du tracé, sommet exclu). Le premier
  point propre coïncide avec ce relais : `AlignFrom` le recolle au chargement et à l'enregistrement s'il est décalé.
  Le chemin effectif (`EffectiveLine`) est celui de la référence du pied au relais, puis le tracé propre ; une référence
  qui a elle-même un `from` fonctionne (récursif, profondeur bornée par `MaxFromDepth`, jamais de cycle). Nombre de
  longueurs attendu = `ExpectedPitches` : relais du chemin effectif, sommet compris (k + relais propres + 1). Sans
  `from`, rien ne change ; la clé s'écrit `from: {route: "20", belay: 1}` (style flux, après `photo`).
- `croquis check` : **erreur** pour une référence inexistante (ou la voie elle-même), un relais k inexistant, une
  référence sur une autre photo ou sans tracé, une chaîne circulaire ; **avertissement** si une longueur commune est cotée
  autrement que chez la référence, ou si le nombre de longueurs ne correspond pas au chemin effectif.
- **Rendu photo** (PDF, site, aperçu) : `render.Lines` ne donne à la voie dérivée que son tracé propre (segments, relais,
  morceaux colorés et halo de sa partie propre ; `PitchFirst` décale les étiquettes : « L2 », pas « L1 ») ; la partie
  commune est dessinée une seule fois, par la référence, avec son unique étiquette « L1 ». `LineView.Common` (chemin de la
  référence jusqu'au relais, morceaux colorés) ne sert qu'à la mise en évidence. Pastilles : celle de la dérivée est au
  pied de la voie commune, à droite de celle de la référence (une pastille de large par voie suivante : `LineInput.LabelHint`,
  non imposé, donc encore écarté des voisines) ; un `line.label` explicite l'emporte.
- **Site** : `<g class="line common">` (copie de la partie commune, invisible au repos : `.line.common { visibility:
  hidden }`) devient visible quand la voie dérivée est active (survol, focus, clic), donc survoler la voie 21 ou sa
  pastille surligne aussi la partie commune ; des `.pitch-seg` `data-pr="voie-21" data-pitch="L1"` sur la partie commune
  suivent le survol de « L1 » dans la ligne du nom de 21. Texte inchangé (« L1 6a → L2 6c+/7a »).
- **Éditeur** : dans la section « Grande voie », liste « Départ commun » : « Aucun » ou « relais k de la voie n » (relais
  intermédiaires des autres voies tracées sur la photo, hors cycle). Choisir : le premier point propre est recollé sur ce
  relais ; si le tracé existe déjà, les points d'avant le point le plus proche du relais (à moins de 4 % de la largeur)
  sont retirés (relais et nœuds réindexés) ; tracé vide : un point est posé. La partie commune apparaît en pointillé
  discret sur la voie sélectionnée ; les cartes des longueurs communes sont marquées « commune avec la voie 20 » (cotation
  éditable) et leurs relais ne se règlent que chez la référence. « Aucun » détache (le tracé repart de son premier point).
  La référence est suivie par un identifiant interne (`rid`, jamais écrit) : renumérotation (`Renum.followFrom`) suivie ;
  suppression de la référence : la voie est détachée, son tracé propre conservé (la confirmation le dit). API : `from`
  (`route`, `belay`) dans `line` (lecture et enregistrement, refusé si `belay` < 1 ou la voie se cite elle-même).
- Importeur `tools/shiroa/svg2topo.py` : pas de détection automatique ; pour les voies qui partagent leur départ, régler
  `from` ensuite dans l'éditeur (il tronque les points déjà tracés jusqu'au relais commun), ou tronquer les points à la main et écrire `from`.

### Nœuds à poignées (`line.nodes`)

Un tracé est lissé par Catmull-Rom ; chaque point peut en plus recevoir des **poignées** de Bézier, comme dans un
éditeur vectoriel. `points` ne change pas ; `nodes` est une liste facultative (modèle : `belays`) :

```yaml
line:
  points: [[0.12, 0.95], [0.13, 0.60], [0.15, 0.20]]
  nodes:
    - {at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10]}
```

- `at` : indice du point (dans `points`, doublons compris). `type` : `smooth` (poignées alignées, longueurs libres),
  `symmetric` (alignées, même longueur), `corner` (indépendantes). Pas d'entrée = nœud **auto** : tangente
  Catmull-Rom actuelle, calculée sur les positions voisines (non modifiée par les poignées des voisins). `auto`
  n'est pas une valeur écrite.
- `in` (côté point précédent) et `out` (côté point suivant) : décalages **relatifs** au nœud, en coordonnées
  normalisées (x fraction de la largeur, y fraction de la hauteur). Point de contrôle = nœud + décalage. Nœud
  intérieur `smooth`/`symmetric` : `in` et `out` obligatoires. Premier nœud : seul `out` sert ; dernier : seul `in`
  (l'autre est toléré, ignoré au rendu, conservé à l'enregistrement). `corner` : poignées facultatives ; absente =
  point de contrôle confondu avec le nœud (deux `corner` sans poignées voisins donnent un segment droit).
- Calcul (`geom.SmoothNodes`) : pour le segment i → i+1, `C1` = point i + `out` si le nœud i impose `out`, sinon
  la valeur Catmull-Rom ; `C2` = point i+1 + `in` si le nœud i+1 impose `in`. Le calcul applique les poignées telles
  quelles : alignement et longueurs ne sont jamais corrigés au rendu. Une poignée absente d'un nœud `smooth` ou
  `symmetric` retombe sur l'auto ; sur un `corner` elle est nulle. Une poignée non finie est ignorée. Les poignées
  sont converties en pixels (x × aspect) comme les positions : résultat identique bit à bit à l'ancien lissage sans nœud
  (test `TestSmoothNodesSansNoeudIdentique`). `Length`, `PointAlong`, `OffsetAlong` échantillonnent la courbe : une
  tangente nulle ou une boucle donne des échantillons confondus (gérés), jamais de NaN.
- **Points fusionnés** : les points consécutifs identiques (distance pixels ≤ 1e-9) sont fusionnés pour le lissage.
  Règle : les indices de `nodes` restent ceux de `points` d'origine ; un groupe de points fusionnés prend le premier
  nœud défini parmi ses indices (le plus petit), les autres sont ignorés. `geom.Spans` donne, par segment, `From` =
  dernier indice du groupe de départ et `To` = premier du groupe d'arrivée (`To == From+1` sans doublon).
- `Check` (`model.CheckNodes`) : erreurs : indice hors des points ou en double, type inconnu, poignée obligatoire
  manquante, valeur non finie ou |v| > 1. Avertissements : `smooth`/`symmetric` aux poignées non colinéaires et
  opposées (écart > ≈ 3° et > 3e-4 de largeur), `symmetric` aux longueurs différentes (> 2 % et > 3e-4), mesurés en
  pixels (aspect de la photo : `Photo.Width/Height`) ; ces deux contrôles sont omis si les dimensions de la photo sont
  inconnues.
- `save.go` : `setNodes`, style flux, 4 décimales, triés par indice ; liste inchangée (aux arrondis près) = nœud YAML non
  touché (commentaires gardés) ; `[]` retire la clé ; `nil` ne touche pas à la clé existante (client qui ignore les
  nœuds) mais refuse (`InvalidError`, 400) un enregistrement dont les points n'ont plus de place pour un nœud existant.
- Rendu : `render.LineInput.Nodes` → `Layout` → `LineView.Segs` : PDF, site et éditeur en profitent ; `render.GeomNodes`
  convertit le modèle en nœuds de géométrie.
- API éditeur : voir « API éditeur : nœuds », plus bas.

#### API éditeur : nœuds

`GET /api/sector/{slug}` : chaque `routes[].line` porte `"nodes"` (toujours une liste, `[]` sans nœud) :

```json
"line": {"photo":"p1","points":[[0.1,0.9],[0.2,0.5],[0.3,0.2]],"belays":[],
  "nodes":[{"at":1,"type":"smooth","in":[0.01,0.08],"out":[-0.01,-0.1]},{"at":2,"type":"corner","in":null,"out":null}], ...}
```

`POST /api/sector/{slug}` : même forme. `nodes` absent ou `null` = ne pas toucher aux nœuds du fichier ; `[]` = les
retirer. Erreurs 400 : plus de nœuds que de points, `at` hors des points ou en double, type inconnu, poignée
obligatoire manquante, valeur non finie ou |v| > 1. Les nœuds doivent suivre les points : un client qui insère ou
supprime des points DOIT renuméroter `nodes`. L'éditeur web (étape 2) renumérote `nodes` dans `insertPoint`/`removePoint` et envoie toujours la liste. Le serveur ne déplace, n'insère
ni ne supprime jamais de points de lui-même (le retrait d'une photo est refusé tant qu'un tracé s'y trouve) : pas de
nœud orphelin créé côté serveur.

`POST /api/smooth` : chaque élément de `lines` accepte en plus `"nodes": [ … ]` (même forme, optionnel ; mêmes
validations, `at` relatif au tableau `points` envoyé). La réponse, par `key`, gagne `segs` :

```json
{"a": {"d":"M100.00 450.00 C…", "grade_pos":[0.3,0.5], "grade_scale":1, "badge_scale":1,
  "badge_pos":[0.1,0.9], "badge_foot":[0.1,0.9], "badge_leader":false,
  "segs":[{"from":0,"to":1,"p0":[0.1,0.9],"c1":[0.13,0.85],"c2":[0.28,0.65],"p1":[0.3,0.6]}, …]}}
```

`segs` : segments de Bézier **effectifs** (poignées imposées ou auto), coordonnées normalisées arrondies à 1e-6, dans
l'ordre du tracé ; `d` en est la version SVG en pixels. Les poignées d'un nœud auto se lisent donc dans `segs` :
`out` = `c1 - p0` du segment qui part du point, `in` = `c2 - p1` du segment qui y arrive. `from`/`to` : indices dans
`points` des extrémités. Sans doublon `to = from+1` et `segs[k]` va du point k au point k+1. Avec des points
consécutifs identiques fusionnés (ex. points 1 et 2 confondus : 4 points distincts → 3 segments), `from` est le dernier
indice du groupe de départ et `to` le premier du groupe d'arrivée (ex. `{0,1}`, `{2,3}`, `{3,4}`). Pour insérer un
point par de Casteljau sur `segs[k]` : scinder le segment à t, insérer le nouveau point à l'indice `to`, puis
renuméroter les `nodes` dont `at >= to` ; le nœud de l'extrémité de départ reçoit comme `out` la moitié de segment
gauche, celui d'arrivée comme `in` la moitié droite (poignées figées par la scission). Un client qui n'envoie pas
`nodes` obtient un tracé tout auto, comme avant.

#### Interface éditeur : nœuds (étape 2, `sector-nodes.js`, `sector-handles.js`, `edit.css`)

- **Un seul couple de fonctions** modifie les points : `insertPoint(l, at, p)` et `removePoint(l, i)` renumérotent
  `belays` et `nodes`, puis `normalizeNodes` garantit l'invariant du serveur (nœud intérieur smooth/symmetric : `in` et
  `out` ; premier : `out` ; dernier : `in`) : une poignée manquante est complétée (opposée de l'autre côté, longueur égale
  pour `symmetric`, tiers de la distance au voisin pour `smooth`, à défaut tangente du voisinage). Moins de deux
  points : plus de nœud. Clic en fin de tracé, Maj+clic, insertion sur la courbe, clic droit, Suppr passent tous par là.
- **Saisie rapide** (`sector-list.js`, `S.quick`, préférence `topo.edit.quick`) : `renderList` délègue à `renderQuick`, qui ne
  reconstruit les lignes que si la suite des identifiants affichés change (`#routes[data-quick]`), sinon met à jour sur place
  pastille, sélection, valeurs (sauf le champ qui a le focus) et cotation illisible : une frappe garde le curseur. Le focus
  d'une ligne choisit la voie (`selectRoute`) ; `syncRoutesView` garde alors la liste et `renderForm` ne touche pas au
  défilement. Une étape d'historique par champ (`field` + `focusout` qui remet `S.typing` à faux).
- **Tracer crée la voie** (`sector-tools.js`) : `setMode('draw')` sans `keep` désélectionne une voie déjà tracée ;
  `startDraw` et `startExtend` passent `keep`. Sans voie sélectionnée, `addPoint` crée la voie (`newDrawnRoute`, numéro
  `nextNum`, `S.drawnNew`) dans la même étape d'historique que son pied ; `dropLonePoint` retire la voie avec son point
  seul. `finishDraw` sélectionne le nom et propose `placeNum` : si les bases (sans suffixe) des autres voies de la photo
  suivent l'ordre des x de leur pied (croissant ou décroissant, strict), la base de la première voie qui suit le nouveau
  pied dans ce sens, appliquée par `Renum.planMove` en une étape d'historique à part.
- **Prolonger par le pied** (`pts.js`, `addPoint` dans `sector-tools.js`) : l'outil Tracer prolonge le bout le plus proche du
  clic en pixels (`PointMath.nearestEnd`, égalité : sommet) ; `S.extendEnd` ('foot' | 'top', posé par le bouton « Prolonger
  depuis le pied / le sommet » de la barre de la voie, quand le premier ou le dernier nœud est seul sélectionné, remis à
  zéro au changement d'outil ou de voie) impose le bout. Le trait provisoire (`sector-render.js`) part du même bout
  (`drawEnd`), en rouge quand le pied est verrouillé ; l'aimant s'applique au point posé aux deux bouts. L'ordre d'un clic
  reste : insertion sur la courbe (14 px) d'abord, prolongement ensuite. `PointMath.prependPoint(l, pt, {W, H})` met le point
  à l'indice 0 : `belays[].at` et `nodes[].at` +1 (le nouveau point est auto, sans nœud ; l'ancien premier nœud devient
  intérieur, `normalizeNodes` lui complète la poignée `in`), `name_at` recalé sur la longueur de polyligne pour que le nom
  garde sa place (approximation), `label`, `grade_pos`, `top` inchangés (coordonnées ou rang du sommet) ; la pastille
  automatique suit `points[0]`. Une voie avec `line.from` a son premier point imposé par le relais de la référence
  (`syncFrom`) : le prolongement par le pied est refusé (toast), le sommet reste libre. Pour une voie qui sert de référence,
  le point ajouté au pied entre dans la partie commune de ses voies dépendantes (`effLine` reprend ses points avant le relais).
- **Segments effectifs** : `ensurePaths` demande `/api/smooth` avec les `nodes` de chaque voie ; `freshSegs(r)` renvoie
  `segs` seulement si la clé de la ligne (points + nœuds) n'a pas changé depuis la requête, sinon `segsOf(r)` les redemande
  (une requête, une voie). Les poignées d'un nœud auto, l'insertion sur la courbe et le gel des poignées au changement de
  type en dépendent.
- **Poignées** : seul le nœud sélectionné (`S.selPt`) de la voie sélectionnée en montre, dans une couche au-dessus des
  cotations ; taille d'écran constante (k = 1/zoom), zone de prise de 20 px, réduite pour une poignée très courte afin
  de ne jamais recouvrir le point (zoomer la sépare). Priorité de prise : poignée > point > pastille/cotation > tracé > fond.
  Le marqueur du point suit le type ; sur un relais, une petite marque s'ajoute au symbole.
- **Glisser une poignée** : alignements calculés en pixels (S.W, S.H), bornes |v| ≤ 1, 4 décimales, une entrée d'annulation.
  Pendant le glisser aucune requête : la courbe vient d'une copie des `segs` modifiée localement (`S.local`, valable tant
  que la clé de la ligne ne change pas) ; une réponse du serveur arrivant pendant le glisser est ignorée, une seule requête
  part au relâchement.
- **Type** (`nodeFor`) : auto → autre type fige les poignées effectives (la forme ne change pas) ; symétrique moyenne
  les longueurs ; lisse aligne sur `out` ; angle garde les valeurs ; auto supprime l'entrée ; « Retirer les poignées » =
  angle sans poignée. Raccourci `N` / `Maj+N` (libre : `S`, `Z`, `Y`, `P`, `B`, `G`, `F`, `H`, `V`, `A`, `C` sont pris).
- **Insertion sans déformation** (Maj+clic à moins de 14 px écran de la courbe) : de Casteljau sur le segment `segs[k]`
  le plus proche (normalisé : l'opération est affine, l'aspect ne compte pas). Nouveau point à l'indice `to`, nœud lisse
  `in = D − P`, `out = E − P` ; voisin de départ `out = A − p0`, voisin d'arrivée `in = C − p1` (A…E : points
  intermédiaires de Casteljau). Voisin auto → lisse avec l'autre poignée figée ; symétrique → lisse ; angle reste angle.
  Écart mesuré avec la courbe d'origine < 1e-4 en normalisé. Loin de la courbe : insertion sur le segment de polyligne.
- Voie choisie dans la barre d'outils (`syncCtxBar`, `sector-handles.js`) : une seule barre au-dessus de la photo,
  dans les deux modes, rien sur la photo ; sur téléphone, `placeToolbar` la met en tête de la feuille. `syncToolbar`
  (`sector-tools.js`) décide de ce qui se voit : au repos `#f-new` et `#f-add` (`addItems`) ; une voie choisie, `.ctxroute`
  et `el.traceGrp` ; un mode en cours, ses actions (`.toolextra`) et sa sortie (`#f-exit`). `.ctxacts` (`#f-ctxbar`, mode
  `select` seulement, sans panneau d'outil ni calage) : « Prolonger », le type des nœuds (`#f-nodetype`, un menu qui montre le type actuel),
  « Retirer » ; puis le nœud partagé (`.sharedgrp`). Avec des actions, la barre reste sur une ligne (`:has`) : le nom
  s'abrège et les actions défilent. La consigne de l'outil (`#f-toolhelp`) est au bout de la barre d'outils, sur une ligne (texte entier en infobulle). Les outils du tracé de la voie sélectionnée suivent dans la barre (`el.traceGrp`, mode `select` ; état : `syncBelayBox`) : menu Relais (`relayMenuItems`, un groupe par relais avec ses types), puis un ⋯ (`barItems` : aimant, simplifier, départs, positions, effacer). La fiche de la voie tient sur une page : ses données, puis les cartes « Départ », « Grande voie » et « Sur la photo » ; le menu ⋯ de la voie (`routeMenuItems`) ne garde que la liste et Supprimer.
  Une seule famille de boutons dans la barre (fin d'`edit.css`) : un seul bouton plein à la fois (« Nouvelle voie » au
  repos, « Terminer » pendant un tracé) ; le reste sans cadre, même hauteur ; enfoncé ou menu ouvert : teinte légère.
  Ctrl+Z dans `#f-name` pas encore modifié (`!S.typing`, le curseur y est posé à la fin d'un tracé) : annulation de
  l'éditeur.

#### Simplification d'un tracé : `geom.Simplify`, `POST /api/simplify`

`internal/geom/simplify.go` remplace un tracé par une courbe équivalente à moins de points.

- **Entrée** : points, nœuds (comme `SmoothNodes`), indices obligatoires (relais), dimensions de la photo en pixels,
  tolérance en pixels. La courbe EFFECTIVE (`SmoothNodes`, poignées auto comprises) est convertie en pixels et échantillonnée
  (pas 0,4 px ; le pas grossit pour que le tout reste sous 60 000 échantillons).
- **Points de passage obligatoires** : les deux extrémités, chaque point qui porte un relais, chaque nœud `corner` (exacts, un
  `corner` reste `corner`). Entre deux points obligatoires, la portion est ajustée par des Bézier cubiques (méthode de
  Schneider, *Graphics Gems I* : moindres carrés sur les longueurs de poignées, reparamétrage de Newton, découpe au point le
  plus éloigné, tangentes de départ et d'arrivée lues sur la courbe d'origine, tangente continue aux points de coupe).
  Un ajustement est refusé s'il boucle (la tangente tourne de presque un demi-tour) ou si une poignée dépasse [-1, 1].
- **Garantie** : le candidat est arrondi à 4 décimales (points et poignées), tracé par `SmoothNodes` comme le fera le rendu,
  puis comparé à la courbe d'origine par l'écart de Hausdorff dans les deux sens (échantillonnage dense, distance à la
  polyligne via une grille). Il n'est retenu que si l'écart est <= tolérance ; sinon on réessaie avec 0,9 ; 0,6 ; 0,35 ; 0,2 fois
  la tolérance, puis la portion d'origine est gardée telle quelle (poignées figées). `MaxErr` est l'écart mesuré. Au-dessous
  de quelques dixièmes de pixel l'arrondi à 4 décimales peut lui-même dépasser la tolérance (limite : 0,1 px côté API).
- **Sortie** : jamais plus de points qu'au départ ; un nœud explicite par point (`smooth` si les poignées sont alignées et
  opposées, `corner` sinon ou si imposé ; poignée nulle d'un `corner` omise) ; `Index` : indice d'origine -> indice nouveau
  des points obligatoires (renumérotation des relais). Points confondus consécutifs : fusionnés comme au rendu ; deux relais
  sur des points confondus restent deux points confondus. Moins de 3 points distincts, valeurs non finies : tracé inchangé.
  Coût borné (budget de travail d'ajustement, échantillons plafonnés) : ~2 s au pire pour 5 000 points en marche aléatoire.

`POST /api/simplify` (mêmes protections que `/api/smooth` : Origin stricte, JSON seulement, corps <= 4 Mio, <= 5 000 points) :

```json
{"w":4638,"h":2982,"points":[[0.39,0.98], …],"nodes":[…],"belays":[{"at":10,"type":""}],"tolerance":3}
→ {"points":[…],"nodes":[{"at":0,"type":"smooth","in":null,"out":[…]}, …],"belays":[{"at":4,"type":""}],
   "max_error":2.81,"segs":[…]}
```

`tolerance` : pixels de la photo, dans [0,1 ; 1000] (400 sinon, comme pour des dimensions de photo invalides ou plus de 5 000 points). `belays` : relais de la ligne, renvoyés renumérotés (mêmes
types ; `top` n'est pas concerné : le dernier point reste le dernier). `segs` : la courbe effective du résultat, comme
`/api/smooth` (pour l'aperçu). Au moins 2 points ; < 3 : renvoyé tel quel, `max_error` 0.

#### Interface éditeur : sélection multiple, voies communes, outils (`sector-*.js`)

- **Sélection** : `S.selPts` (indices triés de la voie sélectionnée) ; `S.selPt` est un accesseur (l'unique nœud, sinon `null` ;
  l'écrire sélectionne ce seul nœud), donc le code d'avant (poignées, relais, saisie…) ne voit un nœud « sélectionné » que s'il
  est seul. Pas dans l'historique, vidée par undo/redo, changement de voie ou de photo.
- **Pointeur** (`pointerdown`) : nœud : Ctrl/Cmd bascule (`down.ctrl`), sinon sélection unique (en gardant le groupe si le
  nœud en fait partie, réduit au relâchement sans glisser) ; fond ou tracé avec Ctrl/Cmd : rectangle (`down.type = 'rect'`,
  `.selrect`), au relâchement remplace la sélection (Maj : ajoute) ; Ctrl+clic sans glisser : vide ou, sur le tracé d'une autre
  voie, la sélectionne (comme Alt+clic). Le pan, Maj+clic, Alt+clic, la poignée, la pastille, la cotation et le nom gardent
  leur priorité et leur rôle. `contextmenu` ignore Ctrl+clic (macOS).
- **Tactile et stylet** (`sector-pointer.js`) : `penFilter` (écouteur en capture, avant les autres) ignore les contacts
  pendant qu'un stylet est proche (paume) ; une fois un stylet vu, `fingerPans` réserve le doigt au déplacement et au
  zoom (`S.fingerEdit`, bouton à main, le rend à l'édition). Bouton **Multi** (`S.multi`, `syncMulti` depuis
  `updateHint`, offert seulement dans Sélection sur une voie tracée de la photo, relâché sinon) : `down.ctrl` et
  `down.add` vrais sans clavier ; un toucher à côté d'un nœud ne vide pas la sélection. Outil Tracer, voie sélectionnée : les
  étiquettes (`data-badge`, `data-ntag`, `data-gtag`) des autres voies sont ignorées au `pointerdown` sauf Alt / Ctrl.
- **Tracé à main levée** (`sector-tools.js`, `free*`) : stylet, outil Tracer ; une `polyline` dans `#free` créée au
  `pointerdown`, à laquelle chaque image (`requestAnimationFrame`) ajoute les seuls nouveaux points
  (`SVGPointList.appendItem`, coût constant) ; échantillons espacés d'au moins `FREE_STEP` px d'écran (événements
  regroupés `getCoalescedEvents`, une mesure de `#world` par événement) ; au lever, Douglas-Peucker (`simplifyPts`,
  `FREE_TOL` px d'écran) puis `insertPoint` : des points ordinaires, une entrée d'historique.
- **Survol de Tracer** (`provMove`, `sector-render.js`) : quand seul le pointeur bouge, seuls les deux traits du trait
  provisoire (`line.prov`) suivent ; `data-key` (`provKey` : voie, bout, pied verrouillé, nombre de points, point
  d'attache, zoom, couleur) dit si le reste du dessin est encore juste, sinon rendu complet (`scheduleSvg`).
- **Plein écran** (`sector-view.js`) : `S.fs`, classe `.sfs` sur `.editor`, Fullscreen API sur `documentElement` (les
  boîtes de dialogue et messages restent visibles) ; `S.fsSide` / `.sfs-side` : la fiche dans une colonne de la grille
  (en bas sous 900 px), la photo rétrécit. La barre du bas (`.fsgrp` : ‹ voie ›) est la même dans les deux modes ;
  `.fsonly` (Infos, Annuler, Rétablir avec les icônes de l'en-tête) n'apparaît qu'en plein écran.
- **Recadrage** (`reframe`, `ResizeObserver` de `#stage`) : à tout changement de taille de la zone photo (plein écran,
  Infos, rotation, glissière), une vue « tout voir » (`nearFit`) est recalculée pour la nouvelle taille ; sinon zoom et
  centre sont gardés et `keepSelVisible` décale juste assez pour que la voie sélectionnée reste en vue. `animateView` passe de
  l'une à l'autre en 220 ms (échelle interpolée en logarithme ; immédiat avec `prefers-reduced-motion`) ; les étapes de
  taille successives (Android) repartent de la cible en cours. Zoom ou panoramique de l'utilisateur : `stopViewAnim`.
- **Échap** et Retour partagent `stepBack` (`sector-view.js`) : outil, Infos, étalonnage, tracé, numéro tapé, outil
  actif, nœuds, voie, plein écran.
- **Mode terrain** (`sector-field.js`) : ni état ni format à part. `setField` pose `S.field` et `S.fs` (mise en page du plein
  écran, sans l'API Fullscreen que l'appareil photo fermerait) ; `renderField` déduit l'étape de `S` (`fieldStep`) après
  chaque `updateStatus` ou `syncMode`, et laisse en place une saisie en cours. Le doigt y trace à main levée comme le stylet
  (`freeStart`) ; un second doigt posé avant 32 px de trait en fait un zoom (`fieldPinch`). Sur petit écran tactile
  (`fieldFit`), `toggleFullscreen` l'ouvre à la place du plein écran, sauf si « Tous les outils » a servi en dernier
  (`fieldPref`, localStorage).
- **Téléphone, écran normal** : le doigt trace aussi par `freeStart` (l'outil Tracer seulement) ; un trait qui continue une voie
  part du bout le plus proche, quel que soit son sens. `finishDraw` pose `S.ask` quand la voie n'a pas de cotation :
  `renderForm` rend alors `renderAsk` à la place de la fiche, et fermer la feuille efface la question. L'en-tête du secteur
  (`.secbar`, `appHeader`) cache ce que le menu ⋯ reprend. Annotations : `S.annotPlace` (une pose demandée par « Ajouter ») et
  `S.annotOne` (une annotation touchée : `C.card` au lieu du panneau) ramènent aux voies par `annotAfter`.
- **Photos couchées** (`imgproc.Upright`, à l'envoi) : une orientation EXIF est appliquée aux pixels, car ni le PDF ni les
  images réduites du site ne la lisent. Les photos déjà dans un topo ne sont pas touchées : leurs tracés suivent leurs pixels.
- **Séance de tracé** (`S.drawMark`, `squashDraw`, `sector-tools.js`) : à la sortie de l'outil Tracer, les étapes
  d'annulation posées pendant la séance sont fondues en une (celle d'avant le premier point) : un `Ctrl+Z` retire le
  tracé entier et la voie qu'il a créée. Pendant le tracé, `Retour arrière` hors d'un point survolé retire le dernier
  point posé (`dropDrawPoint`).
- **Retour d'Android** (`topoBack`, `common.js`) : l'application l'appelle avant de reculer. Menu ou `.modal` ouverts :
  un `Échap` simulé (leurs écouteurs sont sur `document`) ; sinon `backHook` de la page (éditeur de secteur :
  outil, Infos, étalonnage, tracé, nœuds, voie, plein écran). `false` : rien à défaire, l'application recule.
- **Pavé de cotation** (`gradePad`, `sector-list.js`, visible si `pointer: coarse`) : `GRADE_PADS` par échelle
  (`topo.grading`) ; il écrit dans le champ et déclenche `input`, donc même validation et même enregistrement.
- **Glisser** (`startPtDrag`, `dragPoints`) : un seul nœud : sous le pointeur, borné, aimant ; groupe : décalage commun (arrondi à
  4 décimales une seule fois, donc groupe non déformé) borné pour que tous restent dans la photo. Les nœuds confondus des autres
  voies de la photo (`otherPoints`, clé = position texte) sont déplacés à la même position si `S.moveTogether` et pas Alt ; un
  seul `pushHistory` au premier mouvement. Alt+glisser un nœud ne change jamais de voie : le changement de voie par Alt se
  décide au relâchement d'un clic sans mouvement, sur un tracé, jamais sur un nœud.
- **Aimant** : `magnetFind` (autre voie de la photo, 10 px d'écran, `S.magnet` -> anneau + numéro dans la couche du dessus) ;
  actif au survol (pour un clic qui ajoute), au glisser d'un seul nœud (les nœuds qui bougent avec lui sont exclus) ; pas pour
  Maj+clic, groupes, Ctrl/Alt ; `M` maintenu (`S.noMagnet`) ou l'interrupteur (`localStorage` `topo.edit.magnet`) le coupent.
- **Types, relais** : `setNodeTypes(idxs, type)` (un `pushHistory`), `toggleBelaySel`, `cycleBelaySel` ; `aria-pressed="mixed"`
  pour les types présents quand ils diffèrent.
- **Outils** (`S.tool`, panneau `#toolbox` en tête de la fiche) : `openSimplify` (curseur, requêtes antidatées par `seq`,
  aperçu `S.tool.preview` dessiné par `previewMarks`), `openCommon` / `buildCommon`. Pendant qu'un panneau est ouvert : photo
  non modifiable (le glisser déplace la vue), raccourcis inactifs sauf `Échap` (annule, focus rendu au bouton) et `Entrée`
  (applique) ; un changement de voie, de photo, un undo/redo ou « Effacer le tracé » le ferme.
- **Départ commun** (`buildCommon`) : segments effectifs de l'autre voie (`segsOf`), point de sa courbe le plus proche du pied
  (`nearestOnCurve`) ; refus si ce point est à moins de 2 px du pied de l'autre voie ; sinon de Casteljau au paramètre trouvé
  (comme `insertOnCurve` : le nœud de départ du segment reçoit `out = A - p0`, un nœud auto est figé en lisse ; le nouveau
  nœud de jonction reçoit `in = D - P`). À moins de 0,5 px d'une extrémité du segment, on prend le point existant. Le pied de la
  voie courante est remplacé par la jonction (`out` = poignée effective sortante de la voie courante ; `smooth` si alignée,
  `corner` sinon), les relais de la partie reprise ne sont pas copiés, ceux de la voie courante sont renumérotés, la pastille
  est fixée à l'ancien pied si elle suivait le pied. L'aperçu demande la courbe à `/api/smooth`.

### Annotations libres (`photos[].annotations`, `panorama.annotations`)

Éléments dessinés hors des voies, sur une photo de secteur ou un panorama (topo ou site). Modèle :
`internal/model/annot.go` (`Annotation`, `ValidateAnnotations`, écriture par `setAnnotations`) ; coordonnées
normalisées comme les tracés.

```yaml
annotations:
  - {kind: path, style: fleche, points: [[0.6, 0.8], [0.7, 0.7]]}   # style : sentier (défaut) | fleche | limite
  - {kind: text, at: [0.2, 0.78], text: Accès par la vire, size: 1.5}
  - {kind: picto, picto: interdit, at: [0.9, 0.3], text: arrêté préfectoral}
  - {kind: zone, points: [[0.78, 0.15], [0.95, 0.12], [0.96, 0.55]], text: Nidification du faucon, period: 15 fév. – 30 juin}
  - {kind: path, points: [[0.1, 0.9], [0.4, 0.85]], locked: true}   # verrouillée dans l'éditeur, sans effet au rendu
  - {kind: path, style: rappel, points: [[0.9, 0.1], [0.92, 0.8]], color: '#1565c0', size: 1.5}
  - {kind: belay, belay: rappel, at: [0.9, 0.08], text: 2 × 30 m}      # symboles d'internal/belay
  - {kind: zone, fill: teinte, color: '#ef6c00', points: [[0.3, 0.3], [0.5, 0.3], [0.5, 0.5]], text: Éboulis}
  - kind: text
    at: [0.3, 0.25]
    text: |-
      Descente à pied
      par le sentier
    font: Noto Serif     # thème ou machine ; vide : police des titres
    weight: regular      # vide : gras
    italic: true
    bg: contour          # etiquette (défaut) | contour | aucun
    align: left          # center (défaut) | left | right
    rotate: -12          # degrés, de -180 à 180
    leader: [0.2, 0.45]  # bout du trait de rappel
```

- Styles de tracé : `sentier` (défaut), `fleche`, `double` (pointe à chaque bout), `rappel` (trait mixte, pointe au
  bout), `linkup` (liaison entre deux voies : points ronds, pointe au bout), `limite`, `trait` (sans pointe). `size` règle l'épaisseur d'un tracé, la taille d'un texte, d'un pictogramme ou d'un relais.
- `color` (`#rrggbb`, tracé, zone, texte ; vide = couleur du style, `annotDefaultColor`). `fill` (zone) : `hachures`
  (défaut, non écrit), `teinte`, `contour`. Seule une zone rouge hachurée (la zone par défaut) est une zone interdite
  (`AnnotLegendItem.NoClimb`) : libellé « Zone interdite » et avertissement du secteur ; les autres sont des « Zone ».
- Site : couleur et épaisseur passées en variables CSS (`--c`, `--s`) ; un motif hachuré par couleur
  (`annot-hatch-<rrggbb>`) ; relais par `<use href="#anbel-…">` (sprite propre aux annotations, pour ne pas doubler
  les `bel-…` des voies). PDF : `relay-symbol` du gabarit, `annot-fill` pour le remplissage.
- Textes : huit lignes au plus (`MaxAnnotLines`) ; police, graisse, italique, fond, alignement, rotation et trait de
  rappel réservés au type `text`. Le centre du bloc est `at` ; la rotation tourne autour de lui ; le trait part de
  lui (sous l'étiquette) jusqu'à `leader`. Les polices viennent de la même liste que celles des couvertures
  (`GET /api/fonts` : thème, puis machine sauf en mode hébergé) : l'éditeur les charge sous un nom à part
  (`coverFontCSS`), le PDF copie les familles de la machine absentes du thème dans `fonts/system/`
  (`copyCoverFonts`, qui reçoit aussi `Data.annotFonts`), le site publie sous `assets/fonts/annot/` les seuls
  fichiers utiles (graisse la plus proche, italique) et les déclare dans `theme.css` (`annotFontCSS`). Le nom est
  contrôlé (`FontNameOK` : ni guillemet, ni `\ ; { } < >`) avant d'entrer dans une déclaration CSS. Police
  introuvable : signalée au build, texte dans la police des titres.
- Styles enregistrés : `annot_styles:` de topo.yaml (`AnnotStyle`, 50 au plus, noms uniques sans égard à la casse),
  lus et écrits par `GET|POST /api/annot-styles` (`SaveTopoAnnotStyles`, qui garde les commentaires du fichier ; la
  réponse donne `topo_mtime`, propagé par l'évènement `topo-mtime` pour éviter un faux conflit sur la page Topo). Un
  style n'est qu'un raccourci de l'éditeur : appliqué, il copie ses réglages dans l'annotation ; le rendu ne le lit
  jamais. Clés retenues par type : `ANNOT_SAVED_KEYS` (annot.js). Contrôle : celui d'une annotation du même type.
- Entrées de légende d'une image (`AnnotLegend`, reprises par la légende unique) : pictogrammes, relais, puis chaque chemin qui porte un libellé (`text`) ou une descente en
  rappel ou un linkup, une fois par style, couleur et libellé, avec son trait, puis les zones.

Au plus 500 annotations par image (`MaxAnnotations`).

- Tracés lissés comme les voies (Catmull-Rom centripète, `geom.SmoothAspect`) ; une flèche reçoit une pointe orientée
  selon la tangente finale. Zone : polygone fermé, hachuré rouge, contour en tirets.
- Pictogrammes : `internal/picto` (identifiants, libellés fr/en, SVG 24 × 24 dessinés pour le projet, `art.go`) :
  panneaux (rouge : interdit ; jaune : danger ; bleu : service ; vert : nature et accès) et dessins du terrain (`Land`).
  Ceux qui se comprennent seuls (`Plain` : arbre, bloc…) n'entrent pas dans la légende. Le site les pose
  par `<use href="#pic-…">`, l'éditeur par `/_edit/pictos.svg`, le PDF lit le SVG de chacun dans `data.json` (`pictos`).
- Géométrie et légende communes : `internal/render/annot.go` (`AnnotLayout`, `AnnotLegend`). Leurs entrées vont
  dans la légende unique du document (`TopoLegend`) ; les précisions restent au survol sur la page web.
- Une zone qui a un motif ou une période ajoute une ligne « Zone interdite : … » au bandeau d'avertissement du
  secteur (`ScopeZone` dans `SectorWarnings`) ; le secteur est alors signalé comme les autres avertissements.
- Dessinées quel que soit `overlay` ; tracés et zones sous les voies, textes et pictogrammes au-dessus.
- Éditeur : outil « Annoter » (touche D) du secteur et bouton « Annoter… » du panorama (pages Site et Topo, boîte
  modale), partagés par `annot.js` (`annotController`, `annotLayer`). Les annotations voyagent avec la photo
  (`photos[].annotations`) ou le panorama (`panorama.annotations`, absent = inchangé) dans les enregistrements existants.
  Le contrôleur tient une sélection multiple (`C.sels`, la dernière est la principale `C.sel`) ; `C.toolbar()` donne
  la barre (types, réglage du prochain objet), `C.panel()` la liste (ordre, masquer `_hid` le temps de la séance,
  verrouiller `locked`) et les réglages de la sélection : panneau « Annotations » du secteur, colonne de la boîte du
  panorama. Presse-papiers (`Ctrl+C` / `Ctrl+V`) dans `localStorage` (`croquis-annot-clip`), d'une photo à l'autre.
  Aimant (10 px d'écran) sur les sommets des autres annotations et, au secteur, les nœuds des voies (`o.snapPts`).

### Superposition (`photos[].overlay`)

`overlay` règle ce que les rendus dessinent par-dessus la photo (toute autre valeur est une erreur de
`croquis check`). Vide = automatique : `lines` pour une vue d'ensemble qui porte des cadres de sous-secteurs
(`Sector.EffOverlay` : numéros, cotations et relais sont sur les vues zoomées ; en petit, tout se chevaucherait),
`full` sinon. `badges` et `none` servent aux photos qui portent déjà des tracés peints. Les tracés restent dans le YAML.

| valeur | PDF (Typst) | site | éditeur |
|---|---|---|---|
| `full` | tracés, relais, cotations, pastilles | idem | tout, modifiable |
| `lines` | tracés et numéros écrits seuls (liseré blanc, placés par `render.PlaceNums`) | idem ; relais, cotations et pastille révélés pour la voie active | tout (avec avertissement) |
| `badges` | pastilles seules | pastilles seules ; tracés masqués, révélés pour la voie active | tout (avec avertissement) |
| `none` | photo nue | rien de visible ; tracés et pastilles révélés pour la voie active | tout (avec avertissement) |

- PDF : `data.json` porte `photos[].overlay` ; c'est le gabarit qui décide quoi dessiner.
- Site : les tracés, relais, cotations et pastilles sont toujours émis dans le HTML ; `.photo-wrap` reçoit la classe
  `overlay-badges` ou `overlay-none` et le CSS les met en `visibility: hidden`, sauf `.is-active` (voie survolée,
  touchée ou ayant le focus dans la liste ; pastille survolée en `badges`) avec la logique d'estompage habituelle.
  Sans JS rien n'est visible ; les puces de bande ne rendent rien visible. L'indication « Touchez une voie… » n'apparaît que
  si le secteur a au moins un tracé.
- Éditeur : l'API porte `overlay` (GET et POST, validé côté serveur) ; les tracés sont toujours dessinés. Le raccourci
  `H` masque temporairement tracés, pastilles et cotations (état d'interface, jamais enregistré).

## Bibliothèque de sites partagés

Une application pour construire **plusieurs topos** à partir de **sites** que l'on écrit une seule fois. Une
bibliothèque est un dossier (`library.yaml`) qui contient les sites et les topos ; un topo choisit ses sites dans une
liste ordonnée. Le topo autonome (un dossier avec `topo.yaml` et `sites/`, ou le format hérité) reste lu et rendu **à
l'octet près** comme avant.

```
<biblio>/library.yaml                 name (obligatoire) ; marqueur de bibliothèque (LibraryMeta, lecture stricte)
<biblio>/sites/<site>/site.yaml       inchangé (+ sectors/, images/)
<biblio>/topos/<topo>/topo.yaml       comme aujourd'hui ; sites: [arcenant, bouilland] OBLIGATOIRE
<biblio>/topos/<topo>/{intro.md,images/,theme/,build/}
<biblio>/.corbeille/                  sites et topos supprimés (<horodatage>-site-<slug>, <horodatage>-topo-<slug>)
```

### Modèle (`library.go`, `workspace.go`)

- **Détection.** `model.LibraryOf(dir)` : le parent de `dir` s'appelle `topos` et le grand-parent contient `library.yaml`
  (fichier ordinaire). `model.Load(dir)` fait le reste : `Topo.LibDir` (racine de la bibliothèque, `InLibrary()`),
  `Topo.Slug` = **nom du dossier** (validé ; pour un topo autonome, toujours l'identifiant du titre : le nom du PDF ne
  change pas). `Classify(dir)` donne la nature d'un dossier (`KindStandalone`, `KindLibrary`, `KindLibraryTopo`,
  `KindLibrarySite`, `KindUnknown` ; `library.yaml` et `topo.yaml` ensemble = erreur) et `WrongDirHint` le message qui dit quoi
  donner à la place (utilisé par `Load`, `check`, `build`, `serve`…).
- **Chargement d'un topo de bibliothèque** (`Topo.loadLibrarySites`) : `sites/` ou `sectors/` dans le dossier du topo,
  `location:`, `sectors:` : erreurs claires ; `sites:` absent ou vide, slug invalide ou réservé, doublon, site inconnu
  (la liste des sites disponibles est donnée) : erreurs. Chaque site est lu par `Topo.readSite` — le même code que le format
  à sites — avec **`Site.Root` = dossier du site** (pour un topo autonome `Site.Root` = dossier du topo). Le site est chargé
  avec le système de cotation de CE topo (`Route.Parsed`) : un même site est donc relu une fois par topo, jamais partagé en mémoire.
- **Confinement.** Fichiers d'un site (secteurs, photos, références, illustrations, panorama, liste `sectors:`) : racine de
  `safefs.Resolve` = dossier du site (`refErrScope("site", …)` ajoute « un site de bibliothèque ne lit que ses propres
  fichiers »). Fichiers du topo (couverture, introduction, panorama, thème : `theme.Load(t.Dir, …)`) : dossier du topo. Un
  site n'est ni un topo ni un autre site ; `sites/`, `topos/`, `sites/<s>` et `topos/<t>` en lien symbolique sont refusés.
  Écritures : `os.Root`, jamais de lien suivi (`safefs`). Sorties : `topos/<t>/build` (`CheckOutputDir(t.Dir, …)`,
  marqueur `.topo-output`, cache d'images durable hors de `build/`, voir « Cache d'images ») comme pour un topo autonome.
- **`Library{Dir, Name, Virtual, Topos []*TopoSummary, Sites []*SiteSummary}`** (`OpenLibrary(dir)`) : seule une bibliothèque
  inutilisable (library.yaml absent/invalide) est une erreur. `TopoSummary{Slug, Dir, Title, Subtitle, SiteSlugs, MTime, Err,
  Topo, Sectors, Routes}` existe **même si le topo est cassé** (`Err` ≠ nil, `Topo` nil ; titre et `sites:` lus sans validation) ;
  `SiteSummary{Slug, Dir, Name, MTime, Err, Site, Sectors, Routes, UsedBy}` (site chargé sans cotations). `Library.UsedBy(site)`,
  `Topo(slug)`, `Site(slug)`, `LoadTopo(slug)`.
- **`Library.Check()`** : par topo, `topo.yaml` et cotations (`Topo.check(scopeMeta|scopeGrade)`, le message nomme le topo :
  `cotation illisible "6a" (système yds du topo "t3")`), par site, **une seule fois**, tout le reste (`scopeData` : champs,
  secteurs, voies, images ; `Where` = `sites/<site>/<fichier>`). Erreurs : topo qui ne se charge pas, topo sans site,
  site inconnu, doublon, site cassé. **Information** (`Issue.Info`, implique `Warning`, jamais bloquante) : site qu'aucun topo
  n'utilise. `Topo.Check()` = `check(scopeAll)` : inchangé pour un topo autonome (`Issue.scope` est interne).
- **`Workspace`** (`OpenWorkspace(dir)`) : la vue que l'éditeur ouvrira. Une bibliothèque, ou — pour un seul code — un topo
  autonome présenté comme une `Library` **virtuelle** (`Virtual`, un `TopoSummary` chargé, ses sites) avec `Standalone`.
  `Workspace.Check()`, `Reload()`, et les écritures ci-dessous (`CreateSite`, `DeleteSite`, `RenameSite`, `RenameTopo`,
  `SetTopoSites` ; `CreateTopo`, `DeleteTopo`, `DuplicateTopo` répondent `ErrStandalone`). Un topo ou un site de bibliothèque
  est refusé avec « ouvrez la bibliothèque ».

### Écritures (`library_edit.go`)

Mêmes principes que `SaveSite`/`SaveTopo` : arbre `yaml.Node` (commentaires et clés inconnues conservés), `.bak`, écriture
atomique, conflit (`ErrConflict`) si une date de modification non nulle ne correspond plus, jamais d'écrasement (nom pris =
erreur), rien n'est détruit (corbeille de la bibliothèque), refus de données invalides en `InvalidError`.

| Fonction | Effet |
| --- | --- |
| `CreateLibrary(dir, name)` | `library.yaml`, `sites/`, `topos/` ; refuse un dossier qui a déjà library.yaml, topo.yaml, sites ou topos |
| `(*Library).CreateTopo(title, sites) (slug, err)` | `topos/<slug>/{topo.yaml,intro.md}` ; rechargé et vérifié, retiré si échec |
| `RenameTopo(slug, title, mtime)` | `title:` seulement (le dossier ne change pas) |
| `DuplicateTopo(slug, title) (slug, err)` | copie à côté puis renommage (sans build/ ni .bak, lien symbolique refusé), mêmes sites |
| `SetTopoSites(slug, sites, mtime)` | liste ordonnée : ajouter, retirer, réordonner ; refus de la vider, doublon, site inconnu |
| `DeleteTopo(slug)` | → `.corbeille/<horodatage>-topo-<slug>` ; la confirmation du nom est à faire côté API |
| `CreateSite(name, firstSector, example)` | `sites/<slug>/` (même code que pour un topo autonome) |
| `RenameSite(slug, name, mtime)` | `name:` de `site.yaml` seulement |
| `DeleteSite(slug)` | refusé avec `*SiteInUseError{Site, Topos}` (reconnu comme `*InvalidError`) si un topo le liste (`sites:` lu même d'un topo cassé) ; sinon `.corbeille/<horodatage>-site-<slug>` |

**Verrous.** `LockLibrary(dir)` (= `LockSector(dir/library.yaml)`) protège la composition (création, suppression, duplication,
liste de sites) ; l'édition d'un fichier tient `LockSector` du fichier, comme `SaveSector`. **Ordre : bibliothèque d'abord,
fichiers ensuite.** Côté éditeur, ces opérations sont « structurelles » : verrou de migration (`Server.migMu`) exclusif ;
les enregistrements de fichier gardent le verrou partagé. Pour enregistrer un site de bibliothèque avec `SaveSite`/`applySite`,
passer `Site.Root` (et non le dossier du topo) comme racine de confinement.

### Conversion (`library_convert.go`) : `croquis migrate --library <cible> <topo>...`

`PlanConvert(target, sources, ConvertOptions{Name, RenameSite, RenameTopo})` → `ConvertPlan` (`Describe`, `Apply`, `Close`) ;
`ConvertToLibrary(…, dryRun)` enchaîne. **Copie** : les sources ne sont jamais ouvertes en écriture.

1. *Plan* (rien n'est écrit) : sources distinctes, cible hors des sources (ni dedans, ni autour), cible = bibliothèque
   existante ou dossier absent/vide ; chaque source est un topo autonome qui se charge, passe `Check` sans erreur, n'a pas de
   lien symbolique à copier et dont le thème local est dans le topo. Format hérité : copié dans un dossier temporaire
   (`os.MkdirTemp`, retiré par `Close`) et migré par `Migrate` — la source n'est pas touchée. Identifiants : site et topo
   (`Slugify(titre)`) ; conflit avec la cible ou entre sources = refus avec la commande `--rename-site a=b` (ou `topo/a=b`) /
   `--rename-topo a=b` ; renommage sans objet = erreur. Les images qu'un site référence **hors de son dossier** sont repérées
   (`planSiteRefs`) pour être copiées dans son `images/` (nom libre, `-2`…) avec réécriture du chemin du YAML.
2. *Application* : préparation dans `<cible>/.convert-<aléa>/` (sites copiés sans `.bak`, images partagées copiées, chemins
   réécrits ; topos copiés sans `sites/`, `sectors/`, `build/`, `.corbeille/`, `.bak`, avec `sites:` écrit), **vérification de la
   préparation** (chargement, `Check` sans erreur, mêmes nombres de voies par topo et par site), mise en place par `Rename`
   (jamais d'écrasement), `library.yaml` en dernier pour une cible neuve, nouvelle vérification en place. Au moindre échec :
   éléments mis en place retirés, préparation retirée, dossiers créés pour la cible retirés s'ils sont vides. Verrou
   `LockLibrary(cible)`. `convertHooks` simule une panne (tests). Résultat vérifié : le site et `data.json`/pages PDF d'un topo
   converti sont identiques à ceux de l'original.

### Éditeur et bibliothèque (étape 2 : serveur et interface)

`croquis serve` ouvre une bibliothèque, un de ses topos ou sites (la bibliothèque s'ouvre dessus : `editor.EditPath`), ou un topo
autonome (`Workspace.Standalone`, présenté comme une bibliothèque d'un seul topo : même interface, mêmes routes).

**Vocabulaire** (code, interface, README) : *topo* = le document (informations, apparence, sites choisis) ; *site* (d'escalade) =
la falaise, partagée ; *secteur* ; *page web* = le site Internet généré d'un topo (jamais « le site »). L'application s'appelle
« Topo » ; `<title>` = « Ultime atome · Arcenant · Topo ».

**Serveur** (`internal/editor`)
- `Server` est l'espace de travail : `dir` (racine de la bibliothèque ou dossier du topo autonome), `workspace()` (un
  `model.Workspace` relu à la demande, invalidé par toute écriture et par le surveillant de fichiers), un registre de **vues**.
- Une **vue** (`topoView`, `views.go`) est l'état d'UN topo : topo et thème chargés (cache invalidé à chaque écriture), page web
  générée, PDF, erreur de construction. Clés : identifiant du topo (nom de son dossier), `Server.soleKey` (topo autonome :
  nom du dossier, **stable** quand le titre change), ou `_<site>` : le **topo provisoire** d'un site qu'aucun topo n'utilise
  (`LoadDraft` d'un `topo.yaml` fabriqué en mémoire, thème par défaut, dossier fictif `topos/sans-topo`, jamais créé ni
  écrit ; aucun identifiant de croquis ne commence par « _ »).
- Une **portée** (`scope`) est ce que voit une requête : la vue, `dir` (dossier du topo : `topo.yaml`, introduction, thème,
  images du topo) et `root` (racine des chemins de site : le dossier du topo autonome, ou la **bibliothèque**) ; `siteBase(site)`
  confine les écritures d'un site (son propre dossier en bibliothèque : `SaveSite`, envois de photos, contrôle des images
  de référence). Tous les gestionnaires de l'ancien éditeur sont des méthodes de `scope` (même code, résolu par
  `Server.scoped`) ; `topoLock()` est le verrou du fichier de liste (topo autonome) ou de la bibliothèque.
- **Routes** (`Handler`) : `/api/workspace` (cartes de topos et de sites : couverture, sites inclus, « utilisé par », erreurs
  lisibles avec le fichier à corriger) ; `/api/library/…` (créer, renommer, dupliquer, supprimer un topo ; ses sites ; créer,
  supprimer un site ; `convert`) ; `/api/t/{topo}/…` : **toutes** les anciennes routes `/api/…` (topo, theme, images, secteurs,
  sites, smooth, simplify, grade, preview…), qui restent valables sans préfixe pour un topo autonome (400 en bibliothèque).
  La page de l'application (`/edit`, `/edit/{a}[/{b}[/{c}]]`) est unique : JS résout l'adresse. Les polices du thème passent
  par `/api/t/{topo}/theme/font/…`.
- **Médias confinés** : `/media/site/{site}/…` (racine = dossier du site), `/media/topo/{topo}/…` (racine = dossier du topo),
  `/media/…` (topo autonome seulement). `mediaURL` fabrique l'adresse d'après le chemin absolu ; aucune route ne lit d'un site
  à un topo, ni d'un site à un autre (`SafeJoin` : absolu, `..`, liens).
- **Protections** inchangées et communes (`guard`) : Host, jeton, Origin, `jsonOnly`, corps bornés, CSP, mtime/409.
- **Pages web** (`PreviewHandler`) : topo autonome à la racine ; bibliothèque : `/<topo>/…` (`/{topo}/_events`,
  `/{topo}/_reload.js`, `/{topo}/topo.pdf`), la racine liste les topos (noms échappés). **Génération à la demande** : la première
  requête marque la vue « voulue » (`requestBuild`) et répond 503 « Construction… » (rafraîchi toutes les secondes). Le
  surveillant (`signature` de toute la bibliothèque, hors `build/`) calcule les vues touchées par les fichiers modifiés
  (`changedKeys` : `sites/<s>/…` → topos dont la dernière liste de sites contient `s`, et `_<s>` ; `topos/<t>/…` → `t` ;
  tout autre fichier → tous), invalide leur cache et ne reconstruit que celles qui sont « voulues » (une file `dirty`, un
  seul `buildLoop`, regroupement 150 ms). Message SSE `reload:<topo>` (le script de la page filtre sur sa clé).
  `reloadScriptFor` fabrique le lien « ✎ Éditer » : `/edit/topo/<t>`, `/edit/site/<s>?topo=<t>`, `/edit/site/<s>/<secteur>?topo=<t>`
  (pour un topo à un seul site, le script embarque son identifiant : `/secteurs/<x>.html` n'indique pas le site).
- **Coût au repos** (téléphone, stockage partagé d'Android : un `stat` y passe par FUSE, 18 ms la passe de 130 fichiers
  contre 1 ms sur disque). Le surveillant relit la `signature` toutes les 500 ms tant qu'une requête est arrivée dans les
  15 dernières secondes (une page visible sonde toutes les 4 s), toutes les 5 s sinon ; `Server.active` (autour de
  `Handler` et `PreviewHandler`) note l'heure de chaque requête (`lastReq`) et réveille aussitôt le surveillant ralenti
  (`wake`) : une page qui revient ne voit rien plus tard qu'avant. `topoView.check` garde le résultat de `Topo.Check()`
  (20 ms et plus sur un gros topo) pour le topo en cache, qu'il suit : remplacé à toute modification d'un fichier du
  dossier, images comprises, il emporte la vérification avec lui. Le sondage d'une page de secteur passe `?since=<mtime>` :
  inchangé, `204` sans rien construire ni envoyer.
- **Cohérence contenu / date** (`model.ReadFileStable`, `writeBytes`) : `Topo.MTime`, `Topo.IntroMTime`, `Site.MTime`, `Sector.MTime` sont les dates
  des fichiers **telles que lues** (date relevée avant la lecture, revérifiée après avec `os.SameFile` ; sinon `ErrConflict`) ; les API
  renvoient ces valeurs, jamais un `os.Stat` fait après coup, et `Topo.Stale()` / `Workspace.Stale()` (dates relues) invalident le cache d'une vue
  dès qu'un fichier a changé. `writeBytes(path, data, base)` refuse (409) si le fichier n'a plus la date `base` de sa lecture, relit et compare
  juste avant le renommage, pose la date sur le **fichier temporaire** (`safefs.Writer.CommitAt`, strictement après l'ancienne) puis renomme, et
  renvoie la date de CET écriture ; une écriture inchangée renvoie la date du contenu comparé. Les réponses d'enregistrement
  (secteur, site, topo + introduction, thème, listes de sites et de secteurs) portent la date de leur propre écriture. `model.TestHook` donne des
  points d'arrêt déterministes aux tests (`internal/editor/consistency_test.go`). `scrubPaths` retire les chemins absolus de toute erreur d'API.
- **Verrous** : `migMu` exclusif pour les opérations structurelles (`Server.exclusive` : créer/supprimer/dupliquer topos et
  sites, liste de sites d'un topo, `convert`, `migrate`), partagé pour toute sauvegarde (`Server.shared`) ; `model.LockSector`
  par fichier. Deux topos qui partagent un site et l'enregistrent ensemble : sérialisés par le verrou du fichier, le second,
  fondé sur une date périmée, est refusé (409) : rien n'est perdu (test `TestSharedSectorConcurrentSaves`).
- **Suppressions** : `Library.DeleteSite` refuse tant qu'un topo l'utilise (`SiteInUseError`, liste des topos avec leurs titres
  dans la réponse) **et** si un `topo.yaml` existe mais est illisible (on ne sait pas s'il utilise le site) ; supprimer un
  secteur d'un site de bibliothèque le met dans `<biblio>/.corbeille/`.
- **Conversion** (`POST /api/library/convert {name, dry_run}`, topo autonome seulement) : cible = dossier **frère** du dossier
  ouvert (un simple nom validé : pas de chemin, de `..`, de point initial), qui ne doit pas exister ; `ConvertToLibrary` copie,
  les sources ne sont jamais modifiées (test d'empreinte) ; la réponse donne le plan, le chemin et la commande `croquis serve`.

**Interface** (`internal/editor/web`) — pas de framework, DOM construit par `h()`, jamais d'`innerHTML`
- **Fichiers JavaScript** (`web/`, ordre de chargement de `edit.html` ; scripts classiques, ni bundler ni module ES : la CSP
  `script-src 'self'` les autoriserait, mais un `<script>` classique garde le même chargement qu'avant et partage ses
  déclarations de premier niveau — `const`, `let`, `function` — dans la portée globale des scripts, sans `window.x`) :
  - `pts.js` : fonctions pures du prolongement par le pied (`prependPoint`, `nearestEnd`), testées sous Node (`testdata/pts_test.js`, `TestPtsJS`) ;
  - `align.js`, `renum.js` : fonctions pures, sans DOM, testées sous Node (`testdata/`, `TestAlignJS`, `TestRenumJS`).
  - `common.js` : utilitaires (`h`, `sv`, `$`, `toast`), `api()` (qui préfixe automatiquement tout `/api/…` par
    `/api/t/<topo de contexte>/…` : `CTX.topo`), `appHeader` (marque, navigation Topos | Sites, contrôles, état, actions, puis
    `crumbBar` et `tabBar`), niveaux `LEVELS` (`lvChip` : icône SVG + mot + couleur `--lv-topo/site/sector`, AA clair et
    sombre), `kebab`, aide, `dialog()` (corps et pied fonctionnels : `ctl.sync()`), adresses (`secAPI`, `siteURL`…), `warnSign`.
  - `manage.js` : actions immédiates sur les sites et secteurs (`jsonPost`, `refreshTopo`, renommer, déplacer, supprimer).
  - `sortable.js`, `autosave.js`, `preview.js` : listes ordonnables, enregistrement automatique (`Autosave`), aperçu PDF (`PV`).
  - `topo.js`, `site.js`, `theme.js`, `library.js` : les pages (Informations du topo, du site, Apparence, Topos/Sites…).
  - `sector-*.js` : l'éditeur de secteur. Il tenait dans une seule fermeture (`editorPage`) ; ses déclarations sont maintenant
    de premier niveau (état `S`, DOM `el`, fonctions) et ses instructions d'initialisation sont rangées dans une fonction
    `init<Nom>()` par fichier, appelée dans cet ordre par `editorPage()` (`edit.js`), qui charge d'abord le secteur
    (`site`, `slug`, `API`, `data`) :
    `sector-state.js` (état `S`, enregistrement automatique `payload`/`send`, historique), `sector-dom.js` (construction du
    DOM, barre d'outils, colonne de droite), `sector-view.js` (statut, zoom/panoramique, géométrie serveur), `sector-nodes.js`
    (relais typés, nœuds à poignées), `sector-render.js` (rendu SVG, nœuds partagés, aimant), `sector-overview.js` (vue d'ensemble : numéros et zones sous la falaise), `sector-list.js` (liste et
    formulaire d'une voie), `sector-pitches.js` (départ commun, grande voie), `sector-photos.js` (Photos, Illustrations),
    `sector-tools.js` (outils de la photo, actions sur les voies et les points, renumérotation), `sector-handles.js` (glisser
    une poignée, Simplifier, Départ commun avec…, type du nœud), `sector-pointer.js` (pointeur, glisser des nœuds, clavier),
    `sector-refs.js` (images de référence), `sector-field.js` (mode terrain : `S.field`, une carte par étape, `fieldStep`), `sector-start.js` (conflit et rechargement, envoi de photos, démarrage).
    Toute nouvelle déclaration de premier niveau doit avoir un nom unique parmi **tous** les scripts (un doublon est une
    `SyntaxError` au chargement) ; une valeur calculée à partir de `data`, `S` ou `el` se déclare en `let x;` et s'affecte
    dans l'`init…()` du fichier. `TestEditorPagesChromium` charge toutes les pages dans Chromium (zéro erreur console) et
    rejoue un parcours sur un secteur de `examples/demo` (sélection, relais, départ commun, point déplacé, longueur ajoutée,
    annuler/rétablir, autosave).
  - `edit.js` (chargé en dernier) : routage (`main`), anciennes adresses, page de choix, `editorPage()`.
- `library.js` : pages Topos, Sites, topo (onglet Sites), site (onglet Secteurs), `previewWith` (« Aperçu avec »), flux de création,
  renommage, duplication, suppression, ajout et retrait de sites, conversion. `topo.js` (Informations), `theme.js` (Apparence),
  `site.js` (Informations d'un site) : mêmes formulaires qu'avant, avec fil d'Ariane et onglets.
- **Topo de contexte** d'une page de site : `?topo=`, sinon le dernier choisi pour ce site (`localStorage`), sinon le premier
  topo qui l'utilise, sinon le topo provisoire. Un choix recharge la page (garde « modifications non enregistrées »).
- Ne fait PAS : choisir une partie des secteurs d'un site dans un topo ; déplacer un secteur entre sites.

## Cotation et couleurs

`internal/grade` : chaque système fournit `Parse(s) (Grade, ok)` avec un **rang**
numérique comparable entre voies, et la **bande** (`"3"`, `"4"`, ... `"9"`, `"?"`).
`theme.yaml` associe une couleur à chaque bande. Défaut (inspiré du PDF) :
3 → violet clair, 4 → jaune, 5 → vert, 6 → bleu, 7 → orange, 8 → rouge, 9 → noir, ? → gris.
Les grades composés (`6b+/c`, `5c+/6a`) prennent la bande du premier.
Un projet (`status: project`) est tracé en pointillés.

## Géométrie partagée PDF / web

`internal/geom.SmoothNodes(points, nodes, aspect) []Bezier` (`Smooth`/`SmoothAspect` = sans nœud) : spline
Catmull-Rom centripète convertie en segments cubiques, en coordonnées normalisées, calculée dans l'espace pixels
(x × aspect). Les points de contrôle imposés par des nœuds à poignées remplacent ceux du Catmull-Rom (voir
« Nœuds à poignées »). Le **même** résultat alimente :

- le web : `<svg viewBox="0 0 W H">` superposé à la photo (W/H = ratio de l'image),
  chaque voie = `<path>` avec contour blanc sous le trait coloré (lisibilité sur rocher),
  pastille numérotée en bas, relais en symboles selon leur type ;
- le PDF : `data.json` contient les segments ; le gabarit Typst les dessine
  nativement avec `curve()` par-dessus l'image (`place`), mêmes styles.

## Rendu PDF (Typst)

`croquis build --pdf` :
1. prépare `build/pdf/` : images redimensionnées (max ~3000 px de large, JPEG q85 —
   corrige le PDF de 30 Mo), `data.json` (tout le modèle résolu : couleurs, Béziers,
   textes en Markdown converti en sous-ensemble Typst : gras, italique, liens).
2. copie le gabarit du thème, lance `typst compile --font-path <theme>/fonts topo.typ out.pdf`.

Mise en page par défaut (A4 paysage) :
- couverture pleine page (photo + titre Kalam vertical comme l'original, auteurs) ;
- page de présentation : intro, panorama, liste des ouvreurs (agrégée depuis les voies),
  crédits, licence ;
- table des secteurs (`table-group`, `table-pack`, `table-layout`) : un tableau par site, une ligne par secteur, une colonne par
  niveau ; un site reste entier quand il peut, sinon il continue avec son en-tête répété ; les lignes se resserrent
  jusqu'à 0,8 si cela économise une page, légende comprise ; même tableau sur la page d'ouverture d'un site ;
- par secteur : page photo (photo arrondie, titre Kalam incrusté, tracés) puis
  liste des voies en 2 colonnes ; si ≤ ~8 voies et place disponible, photo + liste
  sur la même page ; illustrations placées dans l'espace libre ;
- index alphabétique des voies en fin de document ;
- pied de page `n/total`.

Périmètre (`render.Context.PDFScope`, champ `scope` de `data.json`, absent pour un build complet) : `front`
(couverture, présentation, crédits ; la table des secteurs sans numéros de page), `sector:<slug>` ou `sector:<site>/<slug>` (les pages de ce
secteur) ou `sample` (le secteur le plus représentatif : photo portant des tracés et le plus de bandes). Le gabarit lit
`data.at("scope", default: "")` : vide = document complet inchangé ; sinon couverture / présentation / crédits
(`show-front`), pages de secteurs (`show-sectors`) et index (`show-index`) sont activés à la carte et le pied de page
est « aperçu » (pas de total). `pdf.BuildData` n'écrit alors que les images utiles. `render.Context.PreviewPPI > 0`
rend des PNG (`typst compile --format png --ppi N --pages 1-12 p-{0p}.png`, numéros complétés au nombre de chiffres du
total) au lieu d'un PDF, images redimensionnées à 1800 px ; mêmes options hors-ligne et même délai que le PDF.

**Plusieurs sites** (`data.sites` présent ; absent avec un seul site, `data.json` et le PDF sont alors ceux d'avant les
sites, octet pour octet) : chaque site de `data.sites` (`name`, `slug`, `description`, `approach`, `position`, `map_url`,
`panorama`, `num_routes`, `sectors` = clés de ses secteurs) a une **page d'ouverture** (nom, description, accès,
position, panorama, table de ses secteurs avec numéro de page) avant ses secteurs ; chaque secteur et chaque entrée de
l'index portent `site` (slug) et `key` (`<site>-<secteur>`, ancre des renvois de page et préfixe des images `img/`,
uniques dans le document) ; la table des matières (crédits) et l'index alphabétique sont **groupés par site** (l'index
reste trié par nom dans chaque site). Libellés supplémentaires dans `labels` (`sites`, `access`, `position`). Les
périmètres d'aperçu n'ajoutent pas de page d'ouverture.

Entrée de voie (disposition `classic`) : `num - Nom` (gras italique) … étiquette de cotation (fond = couleur
de bande, texte blanc/noir selon contraste), soulignés d'un trait de cette couleur qui se fond dans l'étiquette ;
description ; ouvreurs alignés à droite en italique. Les autres dispositions : voir « Styles ».

## Styles (variantes embarquées)

Sept styles, tous des couches sur le thème par défaut (`themes/<nom>/theme.yaml`, plus `fonts/` et
`web/assets/variant.css`), embarqués par `themes/embed.go` : `default` (Classique), `sobre`, `compact`, `balisage`,
`relief`, `affiche`, `1955`. Ils changent couleurs, polices et marges comme tout thème, et trois groupes de clés propres :

- **`routes.layout`** (`theme.RouteLayouts`, `Theme.RouteLayout()`, `classic` par défaut) : disposition de la liste des
  voies d'un secteur, la même dans le PDF (`route-entry` de `topo.typ`, d'après `data.route_layout`) et sur le site
  (`data-layout` sur `<body>`, règles `[data-layout=…]` de `style.css`) :
  `classic` (ci-dessus) ; `trail` (marque peinte de la couleur du niveau, reliée à la suivante par un pointillé ;
  cotation en étiquette au bout d'un pointillé, ouvreurs en gras à droite) ; `legend` (pavé numéroté, points de conduite jusqu'à la cotation, dans un pavé de même couleur, et **profil de la paroi** sous
  la photo) ; `poster` (filet entre les voies, cotation en grand dans la couleur du niveau, ouvreurs au bout de la ligne du nom) ; `typed` (un paragraphe tapé à la machine : numéro, nom souligné, cotation de la voie,
  description, ouvreurs entre parenthèses ; police `routes.font`, `data.list_font` et `--font-list`). Les entrées gardent l'ordre de
  `sec.routes` (les illustrations du PDF s'y repèrent) ; le profil est posé dans la première entrée. Classique, Sobre et
  Compact prennent `classic`, Balisage `trail`, Relief `legend`, Affiche `poster`, 1955 `typed` ; l'onglet Apparence la change pour tout le topo.
- **`look`** (`theme.Look`, validé par `Look.validate`) : `badge` (`theme.BadgeShapes` : `square` par défaut, `blaze`
  marque peinte, `ring` anneau, `disc` disque plein ; `Theme.BadgeShape()`) pour les numéros sur les photos (`photo-badge`
  de `topo.typ`, `data-badge` sur `<body>` côté site ; voisines et fermées gardent le carré) ; `pattern: contours`
  (courbes de niveau en fond des pages du PDF, `page-pattern` ; fond SVG de `variant.css` côté site) ; `duotone:
  [foncé, clair]` (photos des secteurs en deux tons) ; `schema: true` (la photo est remplacée par son dessin, voir plus bas).
- **`pdf.titles`** (`theme.PDFTitleStyles`) : en plus de `rule`, `plain`, `band`, `trail` (marque blanc et rouge des GR
  avant le titre), `map` (titre à gauche sur un filet), `poster` (bandeau d'accent et son soleil), `frame` (cadre noir et son ombre). Côté site, l'équivalent
  est dans le `variant.css` de chaque style.

**Profil de la paroi** (`render.Profile`) : une barre par voie tracée de la photo (ni voisine, ni fermée, cotation
connue), au pied de la voie (`Foot.X`), de `MinProfileLevel` (la plus facile de la photo) à 1 (la plus dure), 0,6 si
toutes se valent ; triées de gauche à droite. Calculé seulement pour `legend` et une photo dont l'overlay n'est pas `none`
(`Photo.Profile` de `data.json`, `PhotoView.Profile` du site, positions en % côté site). `wall-profile` de `topo.typ`
décale d'un cran les cotations de deux barres trop proches.

**Deux tons** (`imgproc.Cache.Duotone`) : la variante JPEG prend, selon la luminance, une couleur entre les deux du
thème (table de 256 entrées) ; résultat en cache sous une clé sha256 (`duo`, version de l'algorithme, variante source,
couleurs, qualité), `singleflight` comme les autres variantes. Seules les photos de secteur le prennent : suffixe
`photoMark` dans la préparation des images du PDF, `builder.photoImages` sur le site ; mêmes couleurs, même rendu.

**Schéma** (`model.SchemaItem`, clé `schema:` d'une photo) : le dessin au trait de la falaise. `internal/schema` le rend
en SVG aux proportions de la photo (`SVG`), sans hasard : le tremblé de la plume vient des points de chaque trait, et les
étoiles de la végétation d'un semis commun à tout le dessin, si bien qu'une retouche ne dérange pas le reste. Avec
`look.schema`, `render.HasDrawing` dit si la photo est dessinée ; `render.Drawing` la remplace alors dans la préparation
des images du PDF (`photo` de `BuildData`) et sur le site (`builder.photoImages`) : les tracés se posent dessus avec les
mêmes coordonnées. `render.PhotoAnnots` y ajoute les mots (textes d'annotation, donc aux polices du thème) et le rang des
relais ; `trimFeet` fait partir les voies de la lisière sans changer le nombre de leurs points. Deux secteurs sur la même
image partagent le dessin (`Topo.shareSchemas`, `Photo.EffSchema`). `schema.Propose` ébauche la végétation et la crête :
couleurs réparties en groupes, rocher reconnu à sa clarté et aux voies qui y passent. Éditeur : `sector-schema.js`,
dessin par `POST /api/schema`, ébauche par `POST …/sector/{slug}/schema/propose` (rien n'est écrit).

**Polices** des styles : instances statiques (Typst ne lit pas les axes variables), familles renommées quand Typst
retirerait un mot de graisse ou de largeur (« Overpass Balise », « Barlow Relief », « Jost Affiche » ; licences OFL sans
nom réservé), licences `OFL-*.txt` dans `fonts/`, publiées avec le site.

**Éditeur** : `theme.Variants()` renvoie les styles dans l'ordre `variantOrder` avec un `VariantLook` (couleurs résolues
par `FromYAML("base: <nom>")`, bandes 3 à 8, disposition, pastilles, titres, coins, deux tons, fond) : `theme.js` en
dessine une vignette (`miniPage`). Noms et descriptions traduits par `VARIANT_TEXT` de `theme.js` (le `theme.yaml` reste
en français).

## Cache d'images (`internal/imgproc`)

- **Emplacement** : `$TOPO_CACHE_DIR` s'il est défini, sinon `os.UserCacheDir()/topo/img` (`imgproc.DefaultDir`) ; partagé par
  `croquis build` (tous les topos, tous les `-o`) et `croquis serve` (qui garde ses sorties dans `serve-<hash>/`). Sans dossier de
  cache utilisateur, `build` retombe sur `<sortie>/.cache/img`, `serve` sur `serve-<hash>/img`. Le dossier est ouvert par
  `safefs.OpenDir` (jamais un lien) et tout passe par `os.Root`.
- **Clés** : `sha256(version de l'algorithme | sha256 du contenu | largeur demandée | qualité)` ; fichier
  `<24 hexa>-<largeur>.jpg`. `algoVersion` s'incrémente dès que le calcul des pixels change. Écritures atomiques (`safefs.Create`
  + renommage) : deux processus peuvent calculer la même variante, le dernier renommage gagne, jamais de fichier partiel.
- **Sources** : le sha256 et les dimensions d'une source sont recalculés à chaque appel (le contenu fait foi, pas la date
  ni la taille : correctif #49) ; aucun index n'est gardé sur disque. Les dimensions sont relues sur le fichier juste
  avant le décodage (`decodeChecked`) : une source remplacée entre-temps est refusée avant toute allocation.
- **Purge** : elle ne touche que les variantes JPEG, les PNG détourés et les marqueurs `-nocut` (nom reconnu strictement).
  `?w=N` de l'éditeur est arrondi au palier supérieur (`mediaWidths`) : le nombre de variantes par image est borné.
- **Cascade** : pour une image, la plus large variante vient de la source, chacune des autres de la précédente (en mémoire,
  RGBA, sans repasser par du JPEG) : 2400 → 1600 → 800. Mesuré sur 3 photos réelles (3000 px) : SSIM direct/cascade
  ≥ 0,9994, PSNR ≥ 49 dB (sous le bruit de JPEG q80). Le résultat ne dépend pas de ce qui est déjà en cache (une largeur
  présente mais utile aux suivantes est recalculée sans être réécrite).
- **Redimensionneur** (`imgproc/resample.go`) : Catmull-Rom séparable « en flux », identique au bit près à
  `xdraw.CatmullRom.Scale` (mêmes poids, conversions et arrondis ; vérifié par `TestScaleMatchesXDraw` sur tous les types
  d'image des décodeurs), mais sans son tampon intermédiaire de 32 o × largeur cible × hauteur source (163 Mo pour une
  photo de 17 Mpx réduite à 1 500 px, 520 Mo à 4 000 px) : seules les lignes réduites horizontalement dont le noyau
  vertical a besoin sont gardées dans un anneau (quelques centaines de Ko). Les variantes déjà en cache restent valides.
- **Mémoire rendue au système** : quand plus aucun calcul ne tourne, `debug.FreeOSMemory` 2 s après le dernier
  (`releaseSoon`), sinon le runtime garde les bitmaps libérés jusqu'au GC suivant (jusqu'à 2 min au repos). Sous Android,
  `croquis` se relance une fois au démarrage avec `GODEBUG=madvdontneed=1` (`internal/cli/madvise_android.go`) : avec le défaut
  `MADV_FREE`, la mémoire rendue restait comptée dans celle du processus (≈ 200 Mo après une photo, 28 Mo avec).
- **Préchauffage** (`Cache.Warm`, `render.WarmImages`) : au début de `Render` (site, et PDF complet), toutes les sources
  de `render.ImageSources` sont calculées en parallèle (`min(NumCPU, 8)` tâches, ou `$TOPO_IMG_WORKERS`) ; le rendu retrouve
  les variantes dans le cache. Un `singleflight` maison regroupe les demandes identiques. Mémoire bornée : un budget
  (décodage, 4 o/pixel ou 8 pour un JPEG progressif, + deux plus grandes images réduites, par calcul en cours ; un calcul plus gros passe seul) égal au quart de
  `MemAvailable` (le navigateur qui affiche l'éditeur partage la mémoire d'un téléphone) (`/proc/meminfo`), entre 128 Mio et `BudgetBytes` (1,25 Gio, valeur prise si la mémoire est inconnue), ou
  `$TOPO_IMG_BUDGET_MB` ; et `debug.SetMemoryLimit(imgproc.MemoryLimit())` dans `build` et `serve` (sauf `GOMEMLIMIT`) :
  budget + 128 Mio (limite serrée mais peu coûteuse : les bitmaps ne contiennent aucun pointeur), entre 256 Mio et 2 Gio, au plus la moitié de la mémoire totale (`imgproc/memory.go`). Sur un téléphone
  (Termux, Android), le budget fixe dépassait la mémoire disponible et le système tuait le processus. Une image illisible n'arrête pas le reste : le rendu
  la signale à sa place.
- **Purge** : à la fin de `build` et au démarrage de `serve`, au plus une fois par jour (`.purge`), suppression des
  variantes non utilisées depuis 60 jours (`DefaultMaxAge`) puis des plus anciennes au-delà de 4 Gio (`DefaultMaxBytes`),
  et des temporaires abandonnés depuis plus d'une heure. L'usage « touche » la variante (mtime, au plus une fois par mois).
  Seuls les fichiers réguliers nommés comme une variante (ou `.topo-*.tmp`) sont supprimés, par `os.Root`. Supprimer le
  dossier à la main est toujours sans danger.
- **Copies vers la sortie** : `CopyTo` ne recopie pas un fichier identique (même taille, même mtime que la variante ; la copie
  reçoit le mtime de la variante). `build/site/images` et `build/pdf/img` survivent à `ResetDirKeep` ; ce qui n'a pas été
  produit par la génération est élagué ensuite (`safefs.Prune`).

## Site web statique

`croquis build --site` → `build/site/` :
- `index.html` : couverture plein écran, intro, panorama, cartes des secteurs
  (vignette, nombre de voies, mini-histogramme), lien carte ;
- `secteurs/<slug>.html` : photo + overlay SVG interactif ; liste des voies.
  Survol/tap d'une voie dans la liste ↔ mise en évidence du tracé (les autres
  s'estompent) et inversement ; filtre par bande de cotation ; lien direct
  `#voie-12` ; navigation secteur précédent/suivant ;
  infobulle de voie (`div.route-tip` créée par `topo.js`, clone de la fiche `li.route`, libellés via `data-see-in-list` sur
  `main`) : souris = survol, tactile = appui court (`pointer*`, appui long 450 ms / tolérance 10 px = épingle + défilement,
  clic suivant neutralisé), clavier = focus-visible + Échap ; chaque `g.line` porte un `path.hit` invisible de 22 px ;
- `voies.html` : index de toutes les voies, recherche instantanée et tri ;
- images responsives (`srcset` 800/1600/2400 px ; les vignettes des cartes y ajoutent une 480 px, `sizes` ≈ 360 px), `loading=lazy` ;
- mobile d'abord, mode sombre automatique, CSS d'impression ;
- aucun framework, `topo.js` < 10 Ko, fonctionne sans JS (tracés statiques visibles).

**Plusieurs sites** (`Page.Multi`). Avec un seul site, rien de ce qui suit n'existe : URL, pages, HTML et assets sont
ceux d'avant les sites (octet pour octet ; le panorama est celui du site s'il en a un, sinon celui du topo). Avec
plusieurs :
- `index.html` : couverture, intro, panorama du topo, **cartes des sites** (vignette, secteurs, voies, histogramme) ;
- `<site>/index.html` (gabarit `site`) : fil d'Ariane, nom, description, accès, carte OSM, panorama, cartes des secteurs ;
- `<site>/<secteur>.html` : fil d'Ariane `Accueil › Site › Secteur`, précédent/suivant **dans le site** ; images
  nommées `<site>-<secteur>-<photo>-<largeur>.jpg` (uniques) ;
- `voies.html` : toutes les voies de tous les sites ; la colonne secteur devient « Site · Secteur · n » et `data-sector`
  « Site — Secteur » : la recherche trouve un site, le tri par secteur groupe par site (`topo.js` inchangé) ;
- navigation : un lien par site (`aria-current` sur le site courant) puis l'index des voies ;
- la feuille `sites.css` (fil d'Ariane, page de site) n'est ajoutée qu'alors, **fusionnée dans `assets/theme.css`** (`multiOnlyAssets`) : plus de feuille bloquante ni de fichier à part (un gabarit de thème utilisateur qui référence encore `assets/sites.css` continue de la recevoir) ;
- libellés fr/en : `sites`, `sectors_lc`, `access`, `breadcrumb`… Les gabarits d'un thème local qui ne connaissent pas
  les sites continuent de fonctionner (`Page.Sectors` reste la liste de tous les secteurs, avec leur `URL`) ; un thème
  doit fournir `site.html.tmpl` (le thème embarqué le fait) pour un topo à plusieurs sites, sinon `build` s'arrête avec
  un message clair. Les `<site>` sont des slugs : `assets`, `images`, `secteurs` sont réservés (Check).

### Performances du site publié

Mesures Lighthouse mobile (simulation 4G lente, serveur gzip local, sans police installée) sur les vraies données
(47 secteurs, 811 voies ; chromium headless, `FONTCONFIG_FILE` vide), avant → après :

| | accueil | secteur | voies.html |
|---|---|---|---|
| score performance | 60 → 99 | 57 → 98 | 71 → 96 |
| LCP | 11,8 s → 2,3 s | 8,7 s → 2,0 s | 1,1 s → 1,1 s |
| CLS | 0,269 → 0,004 | 0,367 → 0 | 0,511 → 0,001 |
| poids transféré (gzip) | 1988 → 334 Ko | 1391 → 141 Ko | 1146 → 94 Ko |

Polices copiées : 2,85 Mo → 65 Ko ; précache du service worker : 124 fichiers / 23,3 Mo → 117 fichiers / 9,0 Mo. Choix :

- **Polices** : `style.css` ne déclare que 6 graisses ; `tools/fonts/subset.sh` (fonttools via `uvx`) en tire des WOFF2
  latin (≈ 9-14 Ko chacun, 65 Ko au total contre 2,85 Mo de TTF), versionnés dans `themes/default/web/assets/fonts/`.
  `@font-face` : `unicode-range` (la même plage que le script : Latin de base et Latin-1, Œ/œ, ponctuation typographique
  U+2000–206F dont guillemets, espaces fines, €, ™, −, flèches ←→↑↓), `font-display: swap`, `local()` d'abord. Les TTF du
  thème embarqué ne sont plus copiés dans le site (`copyAssets` saute les `FontFace.Builtin`) ; ceux d'un thème
  utilisateur le sont toujours, déclarés par `Theme.FontFaceCSS` (inchangé). L'éditeur lit `/assets/fonts/*.ttf` du
  thème (`edit.css`) : inchangé. Les trois polices du premier écran (Open Sans Regular et Bold, Kalam Bold) sont
  préchargées (`<link rel="preload">`) : sans cela le remplacement de la police de secours décale toute la page
  (CLS 0,27 mesuré).
- **CLS** : les éléments révélés par le JS (`.js-only`, `[data-chips]`, boutons `[data-copy]`) sont visibles dans le HTML,
  donc leur place est réservée ; sans JS, un `<noscript><style>` du `<head>` les masque (CSP : `style-src
  'unsafe-inline'` est déjà permis, aucun script en ligne).
- **CSS** : `theme.css` (variables du thème + `sites.css` des topos à plusieurs sites) est un seul fichier généré : 2
  feuilles bloquantes (`style.css`, `theme.css`) au lieu de 3. Minification maison `minifyCSS` (commentaires, blancs ;
  chaînes intactes) appliquée à toutes les feuilles ; le JavaScript n'est pas minifié (littéraux regex, ASI : trop risqué
  pour un gain faible une fois compressé).
- **Images** : une copie par contenu (`builder.publish`, clé = nom dans le cache d'images = empreinte de la source ×
  largeur × qualité) : deux photos de même source (dalle gauche/droite) partagent leurs fichiers, la seconde page
  référence ceux de la première. Les largeurs 800/1600/2400 et la qualité JPEG sont inchangées ; les vignettes de cartes
  reçoivent en plus une 480 px (`builder.thumb`).
- **Marqueur de sortie** : `safefs` pose `<sortie>/.<dossier>.topo-output` à côté de `site/` et de `pdf/` (plus dedans) :
  le site publié ne contient aucun fichier caché. La protection est la même (dossier non vide sans marqueur : refus
  `ErrNotOwned`) ; le marqueur interne des anciennes sorties reste reconnu ; `safefs.RemoveOutput` supprime dossier et
  marqueur (aperçus de l'éditeur).

#### Hébergement

Le site est statique : n'importe quel hébergeur de fichiers convient (GitHub Pages, Netlify, rsync + nginx…).
En-têtes recommandés :

| Fichiers | `Cache-Control` | Pourquoi |
|---|---|---|
| `sw.js`, `manifest.webmanifest`, `*.html` | `no-cache` (revalider à chaque visite) | un nouveau build doit être vu tout de suite ; `sw.js` jamais en cache long (le navigateur le revérifie de toute façon au plus toutes les 24 h) |
| `assets/*` (CSS, JS, polices, icônes) | `max-age=600` à `1 jour` | noms sans empreinte : un cache long garderait l'ancien style ; le service worker re-télécharge tout (`cache: 'reload'`) à chaque build |
| `images/*` | `max-age` long possible (1 semaine) | les noms ne changent pas quand une photo change : un cache très long (`immutable`) est déconseillé |

Compression : activer gzip (ou brotli) pour `text/html`, `text/css`, `application/javascript`, `application/json`,
`application/manifest+json`, `image/svg+xml` ; les `.woff2` et `.jpg` sont déjà compressés (type MIME `font/woff2`).
Servir en HTTPS (obligatoire pour le service worker, `localhost` excepté).

GitHub Pages : l'en-tête `Cache-Control` est fixé à `max-age=600` pour tout, non modifiable ; il n'y a pas de brotli
(gzip seulement) ; un `sw.js` ou un HTML modifié peut donc rester jusqu'à 10 min en cache HTTP (le `cache: 'reload'` du
service worker contourne ce cache pour tout ce qu'il précharge). Un site de projet vit sous `/<dépôt>/` : tous les
chemins du site sont relatifs, et le cache du service worker est nommé d'après ce dossier. Aucun dotfile n'est publié dans `site/`. Limites : 1 Go de dépôt, 100 Go/mois de bande passante ; le
précache (~9 Mo sur l'exemple) est téléchargé une fois par visiteur.

### Accès GPS, recherche, hors ligne

- Modèle : `Site.Parking` et `Site.Foot` (`*Location`, clés `parking` et `foot`), comme `location`. Topo hérité :
  `Topo.LegacyParking` / `LegacyFoot` décrivent le site implicite (refusés en format à sites et en bibliothèque, déplacés
  par `migrate`). `Check` applique `CheckLocation` aux trois points ; les erreurs portent le nom de la clé.
  L'éditeur les expose (page Informations du site, page Topo d'un topo hérité ou à un seul site) : un champ « latitude, longitude » chacun ; clé absente de la requête = inchangée, `null` = retirée.
- `render/geo.go` : liens communs (`GeoURI`, `OSMPlace`, `OSMRoute`, `GoogleRoute`, `Coords`), `AccessPoints`, `RouteTarget`
  (parking, sinon pied, sinon position). Site : `AccessView` (gabarit `access` de `base.html.tmpl`) ; l'URI `geo:` est un
  `template.URL` (html/template refuse ce schéma sinon). PDF : `data.json` porte `access` (sites et, pour un topo à un
  seul site, racine) = `{points, route_label, hint, url, qr}` ; `qr` est la matrice (`"1"` sombre) de `internal/qr`,
  dessinée par `qr-draw` (rectangles) dans `topo.typ`. Aucun champ sans coordonnées.
- `internal/qr` : encodeur QR maison, octets, correction M, versions 1 à 10 (213 octets), masque choisi par pénalité ;
  ~300 lignes plutôt qu'une dépendance (un seul usage, URL courte). Test : décodage par `zbarimg` s'il est installé
  (toutes longueurs de 1 à 213 octets), sinon structure.
- Index des voies : `voies.html` porte `data-length`, `data-site`, `data-sector`, `data-rank`, `data-text` (texte brut
  cherché : description, avertissement propre, noms et descriptions des longueurs, sans Markdown : `searchText`),
  `data-status`, `data-multi` (grande voie) et `data-warn` sur chaque ligne ; `Page.GradeSteps` (une cotation par rang
  présent, `gradeSteps`) remplit la fourchette de cotation. `topo.js` filtre (texte, bandes, fourchette sur le rang —
  voie non cotée écartée dès qu'on s'en sert —, site/secteur, longueur, grandes voies, avertissement, projets et voies
  fermées masqués) sans dépendance ; hors recherche et bandes, les filtres sont dans `<details data-more>` « Filtres (n) »,
  replié sous 700 px sauf si l'adresse en active un ; une case qui ne changerait rien (aucune voie ou toutes) est retirée. État dans
  l'adresse (`history.replaceState`) : `q`, `b`, `site`, `sec`, `min`, `max`, `gmin`/`gmax` (la cotation écrite, pas le
  rang), `gv`, `warn`, `open`. Recherche de l'en-tête (`base.html.tmpl`, toutes les pages sauf l'index) : un formulaire
  `data-nav-search` que `topo.js` transforme en navigation vers `voies.html?q=…` — la CSP garde `form-action 'none'` ;
  sans JS il est masqué (`.js-only`) et le lien « Toutes les voies » reste. `?q=` vide (la loupe seule, sur téléphone)
  place le curseur dans la recherche. Test navigateur : `TestRouteIndexChromium` (`testdata/index_chromium.mjs`).
- Hors ligne (`render/site/offline.go`, `sw.js` embarqué) : après l'écriture des pages, `writeOffline` publie
  `manifest.webmanifest`, `assets/icon-{180,192,512}.png` (dessinées en Go) et `sw.js` dont `__VERSION__` (SHA-256 du
  contenu des fichiers préchargés, 12 hexa) et `__FILES__` (chemins relatifs à `sw.js`) sont remplacés. Précache : tout
  sauf `images/` ; d'`images/`, seule la variante 800 px de chaque image (`builder.cached`, `precacheWidth`) : ~9 Mo sur
  les vraies données au lieu de ~23 Mo. Jamais de fichier caché (nom commençant par « . », `isHidden`) : un hébergeur
  qui refuserait un dotfile ferait échouer `cache.addAll` et le hors-ligne ne s'installerait jamais. L'empreinte
  `__VERSION__` couvre tout le site (images non préchargées comprises : celles mises en cache à la volée changent avec le
  build). Installation : pages, CSS, JS, polices en `addAll` (tout ou rien, `cache: 'reload'`), images une à une (un échec
  n'empêche pas l'installation ; cache HTTP du navigateur : pas de second téléchargement de l'image que la page vient
  de charger) ; rien du tout si `navigator.connection.saveData`. Fetch : cache d'abord
  (`ignoreSearch`, `dossier/` → `index.html`), sinon réseau (une image vue, 1600 ou 2400 px comprises, est ajoutée),
  sinon, hors ligne, la taille de la même image la plus proche en cache (à égalité la plus grande : la 800 sert quand la
  1600 manque), sinon `index.html` pour une navigation. Cache nommé `topo:<chemin du dossier>:<version>` : plusieurs
  topos d'une même origine ne se suppriment pas. `skipWaiting` + `clients.claim` : le nouveau build prend la main à la
  visite suivante. `topo.js` enregistre `sw.js` (à côté du lien `rel="manifest"`) après l'événement `load` puis au repos
  (`requestIdleCallback`, repli `setTimeout` 2 s) pour ne pas concurrencer l'image principale, sauf avec l'économiseur de
  données, et affiche `[data-offline]`.
  `Renderer.NoOffline` (aperçu de l'éditeur) supprime manifeste, icônes et service worker.

## Éditeur (phase 2)

`croquis serve [dir]` : serveur local (éditeur sur 127.0.0.1:8080) qui
- sert la page web de chaque topo, générée à la demande et reconstruite à chaque modification (watch fichiers, rechargement
  auto), sur un second port (8081, autre origine : le JavaScript du thème ne peut pas appeler l'API d'écriture) ;
- `/edit` : Topos → page d'un topo → site → secteur `/edit/site/<site>/<secteur>` (anciennement `/edit/<site>/<secteur>`) : photo
  en grand, liste des voies à côté. Voir « Éditeur et bibliothèque » pour la navigation, les routes `/api/t/<topo>/…` et les vues ;
  les sections ci-dessous décrivent l'éditeur d'un topo (leurs routes `/api/…` sont aussi servies sous `/api/t/<topo>/…`).
  Sélectionner une voie, cliquer sur la photo pour ajouter des points (du pied
  au sommet), glisser pour déplacer, clic droit/Suppr pour retirer, `R` marquer
  relais, déplacer la pastille ; formulaire pour les champs de la voie (dont les
  longueurs `pitches`, chaque cotation colorée par `/api/grade`) ; ajout
  de voie ; images de référence superposées pour tracer d'après le dessin
  d'un autre ouvreur (calage manuel ou sur 2 points, `internal/geom/align.go`) ;
  annuler (Ctrl+Z) ; enregistrer → réécrit le YAML du secteur en
  préservant au mieux l'ordre et les commentaires (yaml.v3 `Node`).

### Sites : API éditeur et interface (étapes 1 et 2)

Un topo à un site (hérité ou à sites) marche **sans changement visible** : les routes `/api/sector/{slug}`,
`/api/sectors`… restent valables. Avec plusieurs sites, une route sans site répond **409** si le slug existe dans
plusieurs sites (`plusieurs sites ont un secteur « x » : utilisez /api/site/<site>/sector/x`), **404** s'il n'existe
pas ; les routes qui créent ou ordonnent (`POST /api/sectors`, `/api/sectors/order`) répondent **400** (précisez le site).
Mêmes protections que le reste de l'API d'écriture (en-tête Host, Origin ou `Sec-Fetch-Site`, jeton, `jsonOnly`,
corps bornés, conflit par date de modification en chaîne, un verrou de gestion par topo).

`GET /api/topo` et `GET /api/topo/meta` ajoutent `sites` et `multi` ; `sectors` reste la liste plate de tous les
secteurs, chaque entrée portant son `site` :

```json
{ "multi": true,
  "sites": [ { "slug": "bouilland", "name": "Bouilland", "implicit": false,
               "sectors": [ { "site": "bouilland", "slug": "dernier-cri", "name": "Dernier cri",
                              "file": "01-dernier-cri.yaml", "routes": 25, "drawn": 25, "photos": 1, "cover": "/media/…" } ] } ],
  "sectors": [ { "site": "bouilland", "slug": "dernier-cri", … } ] }
```
(`/api/topo` : entrées complètes comme ci-dessus ; `/api/topo/meta` : `{site, slug, name}` seulement.) `GET /api/sector/…`
renvoie en plus `"site": "<slug>"` (un topo hérité a un site implicite : slug du titre).

Secteurs d'un site (mêmes traitements et mêmes corps que les routes sans site) :

| Route | Corps / réponse |
| --- | --- |
| `GET /api/site/{site}/sector/{slug}` | secteur (champ `site`) |
| `POST /api/site/{site}/sector/{slug}` | enregistrement (`mtime`…), comme `/api/sector/{slug}` |
| `POST /api/site/{site}/sector/{slug}/photo` | envoi d'image (`kind=photo|replace|reference|illustration`) ; les images vont dans `sites/<site>/images/` |
| `POST /api/site/{site}/sector/{slug}/delete` | `{"name":"<nom exact>","topo_mtime":"…","site_mtime":"…"}` → `{"trashed":".corbeille/…-<site>-NN-x.yaml","topoMTime","siteMTime"}` ; le site garde au moins un secteur |
| `POST /api/site/{site}/sectors` | `{"name"}` → `{"site","slug","file":"sites/<site>/sectors/NN-x.yaml","topoMTime","siteMTime"}` ; ajoute le fichier à `sectors:` si la liste existe |
| `POST /api/site/{site}/sectors/order` | `{"slugs":[…],"site_mtime":"…"}` (`topo_mtime` pour un site implicite) → `sectors:` de `site.yaml` |

Sites :

| Route | Corps / réponse |
| --- | --- |
| `GET /api/sites` | `{"sites":[siteJSON…],"topoMTime","manualOrder","multi","legacy"}` |
| `GET /api/site/{site}` | `siteJSON` |
| `POST /api/site/{site}` | `{"mtime":"…","name","description","approach","location":{"lat","lon"}\|null,"panorama":{"image","caption"}\|null}` (état complet ; champ inconnu refusé) → `siteJSON` ; 400 pour un site implicite |
| `POST /api/sites` | `{"name","sector"?,"topo_mtime"?}` → `{"site","slug","file",…}` ; crée `sites/<slug>/site.yaml` + un premier secteur ; 400 : nom invalide ou réservé, site existant, topo hérité (migrer d'abord) |
| `POST /api/sites/order` | `{"slugs":[…],"topo_mtime":"…"}` (permutation de tous les sites) → écrit `sites:` de `topo.yaml` |
| `POST /api/site/{site}/delete` | `{"name":"<nom exact>","topo_mtime"?}` → `{"trashed":".corbeille/<horodatage>-site-<slug>"}` ; dossier déplacé, jamais détruit ; 400 pour le dernier site et pour le site implicite |
| `POST /api/migrate` | `{"dry_run"?: true}` → `{"dry_run","site","name","moves":[{"from","to"}],"rewrites":[…],"kept":[…],"unreferenced":[…],"topoMTime"}` ; convertit un topo hérité (voir `croquis migrate`), 400 sinon |

```json
siteJSON = { "slug": "bouilland", "name": "Bouilland", "description": "Markdown…", "approach": "10 min…",
             "implicit": false, "file": "sites/bouilland/site.yaml", "mtime": "1764000000000000000",
             "location": {"lat": 47.1, "lon": 4.7} | null,
             "panorama": {"image": "images/p.jpg", "caption": "…", "url": "/media/…"} | null,   // image relative au TOPO
             "sectors": [ {"site","slug","name"} ], "routes": 60,
             "limits": {"name": 120, "approach": 300, "description": 65536, "caption": 500} }
```
Les erreurs sont `{"error": "…"}` : 400 validation, 404 inconnu, 409 conflit de date (`mtime`/`topo_mtime`/`site_mtime`
périmé) ou secteur ambigu. Les chemins d'image de l'API sont relatifs au dossier du topo (comme `/api/images`) ; le
serveur les convertit en chemins relatifs au dossier du site dans `site.yaml`.

Page « Topo » d'un topo à **un seul** site de `sites/` : `location` et `panorama` de `/api/topo/meta` sont ceux du
site (le site si présent, sinon le panorama du topo) et `POST /api/topo` les écrit dans `site.yaml` (retirés de
`topo.yaml`), après contrôle préalable de `site.yaml` ; avec **plusieurs** sites, `location` est refusée (400, par
site) et `panorama` reste celui de `topo.yaml`. Aperçu PDF : `scope` accepte `sector:<site>/<slug>` (409 si `sector:<slug>`
est ambigu) ; les brouillons de secteur, de topo et de site (`site.yaml` d'un topo à un site) sont appliqués en mémoire.

### Sites : interface de l'éditeur (étape 2)

- **Adresses** (`edit.js`, `main()` ; constructeurs dans `common.js`) : voir « Éditeur et bibliothèque » (`/edit`, `/edit/sites`, `/edit/topo/<topo>[/_infos|/_apparence]`,
  `/edit/site/<site>[/_infos|/<secteur>]`). Le préfixe `_` est réservé : jamais un identifiant de topo, de site ou de secteur. Les
  anciennes adresses (`/edit/_topo`, `/edit/_theme`, `/edit/_site/<site>`, `/edit/<site>/<secteur>`, `/edit/<secteur>`) redirigent
  (`location.replace`) ; `/edit/<secteur>` : si le slug est unique, sinon page de choix (`choicePage`) ; inconnu : message. Le
  serveur sert la même page pour toutes ces adresses (`GET /edit/{a}[/{b}[/{c}]]`). Toutes les requêtes d'un secteur passent par `/api/site/{site}/sector/{slug}` (lecture, enregistrement, photos, supprimer) et
  `/api/site/{site}/sectors[/order]` (`secAPI`, `siteAPI` dans `common.js`) ; l'état d'une page (annuler, conflit, non
  enregistré) est celui de la page, donc propre à `site/secteur` : deux secteurs de même slug dans deux sites sont deux
  états distincts, écrits chacun dans son fichier. L'aperçu PDF d'un secteur a le périmètre `sector:<site>/<slug>`.
- **Accueil** : résumé du topo (sites, secteurs, voies, tracées, photos ; « Modifier le topo », PDF, **+ Site**), puis un
  bloc par site (`.siteblock`) : nom (lien vers la page du site), totaux, « + Secteur », « Modifier le site », menu ⋯
  (Modifier le site, Monter, Descendre, Supprimer…), cartes de ses secteurs. Un seul site : même présentation, titre de
  site plus discret. Supprimer un site : il faut taper son nom, le dossier va dans `.corbeille/` ; désactivé pour le dernier
  site, avec l'explication écrite dans le menu (`kebab` accepte `note`). `GET /api/topo` ajoute à chaque site `mtime`
  (date de `site.yaml`, `"0"` pour un site implicite), `routes`, `drawn`, `photos` ; `/api/topo/meta` ajoute `mtime`.
- **Page Site** (`site.js`, `PAGES['_site']`) : nom, accès, description (Markdown, aperçu par `POST /api/markdown`),
  position, panorama (image choisie parmi `sites/<site>/images/` et `images/`, ou envoyée dans le dossier du site :
  `GET /api/images?site=<slug>`, `POST /api/topo/upload` avec `site=<slug>`), ordre des secteurs (immédiat), suppression du
  site. Mêmes mécanismes que la page Topo : annuler / rétablir par instantanés, état, `Ctrl+S`, avertissement avant de quitter,
  conflit de date (409 à l'enregistrement, et détection toutes les 4 s d'un `site.yaml` modifié dehors : enregistrement
  bloqué, « Recharger depuis le disque »). Aperçu PDF : le brouillon part dans `previewRequest.site` `{slug, …corps d'un
  enregistrement}`, appliqué en mémoire (`model.SiteYAML` → `Draft.Sites`) ; périmètre `front`. **Site implicite** (topo
  hérité) : lecture seule (nom = titre du topo, position et panorama = page Topo, description et accès indisponibles),
  ordre des secteurs possible (écrit dans `topo.yaml`), bouton « Convertir au format à sites ».
- **Conversion** (`convertFlow`) : jamais automatique. Proposée par « + Site » (accueil, topo hérité : la conversion
  précède la création) et par la page Site implicite. Dialogue : plan de `POST /api/migrate {"dry_run":true}` (fichiers
  déplacés, chemins réécrits, images laissées en place ou sans référence), confirmation explicite, puis
  `POST /api/migrate {}`. Refus (sans appel) si la page appelante signale des modifications non enregistrées
  (`isDirty`). L'identifiant du site créé (slug du titre) est celui qu'avait le site implicite : les adresses
  `/edit/<site>/<secteur>` restent valables après la conversion.
- **Verrou de conversion** (`Server.migMu`, `RWMutex`) : toute écriture (enregistrement de secteur, photos, secteurs, sites,
  topo, thème) et les lectures de secteur / de `/api/topo` tiennent le verrou **partagé** pendant tout le traitement, y compris
  la lecture du topo qui désigne les fichiers ; `POST /api/migrate` tient le verrou **exclusif**. Un enregistrement n'écrit donc
  jamais à l'ancien emplacement d'un fichier en cours de déplacement : il passe avant (et la conversion déplace son
  résultat) ou après (il vise le nouvel emplacement, ou 409 si le fichier a été réécrit). `TestMigrateVersusConcurrentSaves`.
- **Informations du topo** : plusieurs sites (ou bibliothèque) → la carte « Lieu » devient un renvoi vers les pages des sites, le
  panorama est celui du topo (« Panorama du topo ») ; l'ordre des sites se règle dans l'onglet Sites du topo (`POST /api/sites/order`
  pour un topo autonome, `POST /api/library/topos/<topo>/sites` en bibliothèque), celui des secteurs dans l'onglet Secteurs d'un site.
- **Lien « ✎ Éditer » de la page web** (`reloadScriptFor`) : `/<site>/<secteur>.html` → `/edit/site/<site>/<secteur>`,
  `/<site>/index.html` → `/edit/site/<site>`, `/secteurs/<secteur>.html` (un seul site) → `/edit/site/<l'unique site>/<secteur>`.
- **Hors périmètre** : déplacer un secteur d'un site à un autre (il faudrait réécrire les chemins d'images et déplacer
  les fichiers entre deux dossiers de site : non trivial).

### Édition complète d'un secteur (étape 1)

Principe : **tout ce que le YAML d'un secteur sait faire s'édite dans `/edit`**.

- *Brouillon* (annulable, enregistré par `POST /api/sector/{slug}`, `model.SaveSector`) : `name`, `description`,
  `approach`, `orientation`, photos (`caption`, `credit`, `no_title`, ordre, retrait), illustrations (liste complète),
  longueurs des voies. Les champs sont des pointeurs / absents = « ne pas toucher » : un client qui n'envoie pas un
  champ ne l'efface jamais. Ordre et retrait des photos : `photo_order` = photos à garder dans l'ordre ; le modèle refuse
  (`lineRef`) tout enregistrement qui laisserait une voie tracée sur une photo retirée. Les nœuds YAML sont réutilisés
  par position d'origine (`orig`) : commentaires et champs inconnus survivent aux réordonnancements.
- *Envois d'images* (`POST /api/sector/{slug}/photo`, multipart, mêmes plafonds `imgproc`, noms réservés par `O_EXCL`,
  écriture `safefs`) : `kind` = `photo` (ajout immédiat au YAML), `replace` (+`photo=<id>` : nouveau fichier, le YAML
  pointe dessus, l'ancien reste), `reference` et `illustration` (fichier seul ; le client l'ajoute au brouillon).
- *Gestion des secteurs* (`internal/editor/sectors_api.go`, actions immédiates, confirmées côté client, refusées côté
  client tant que le secteur courant est modifié) : `POST /api/sectors` (création, `model.CreateSector`, partagé avec
  `croquis new-sector`), `POST /api/sectors/order` et `POST /api/sector/{slug}/delete` (corbeille `<topo>/.corbeille/`,
  `model.TrashSector`, le nom exact du secteur est exigé). L'ordre vit dans `sectors:` de `topo.yaml`
  (`model.SaveTopoOrder` : édition `yaml.Node`, `.bak`, écriture atomique, conflit par date de modification
  `topo_mtime`) ; création/suppression tiennent la liste à jour si elle existe. Tout passe par le verrou de `topo.yaml`.
- *Composants communs* (`common.js`, avant les pages) : `appHeader()` construit l'en-tête de **toutes** les pages (marque,
  onglets, contrôles de la page, état, annuler/rétablir, voir le site, aperçu PDF, enregistrer, aide) ; `ibtn()`/`ilink()`
  font des boutons icône + libellé dont le libellé se replie par *container query* sur la largeur de l'en-tête
  (classes `c1`…`c4`, `.appbar` dans `edit.css`) ; `statusEl()`/`setStatus()` l'indicateur d'état ; `kebab()` le menu ⋯ ;
  `toggleHelp()` l'aide, commune à toutes les pages (`HELP_COMMON`, complétée par `HELP_SECTOR` sur un secteur). Les
  pages à défilement utilisent `.shell` > `.pagescroll` > `.pagewrap` (largeur maximale commune, 88 rem). Éditeur de secteur :
  barre sous la photo (`.stagebar`), colonne de droite sans onglets : un panneau à la fois (`showTab`, `openPanel`, `PANELS`, titre et
  « ‹ Retour » : `panelHead`), ouvert par le menu ⋯ de l'en-tête (`sectorItems`) ; panneau Voies = liste
  filtrable (`visibleRoutes`, champ à partir de `FILTER_MIN` voies) ou fiche (`syncRoutesView`). Jetons d'espacement `--s1…--s6`, rayons `--r-sm/--r/--radius`,
  hauteurs `--ctl-h`; couleurs de texte sur fond d'alerte `--on-danger/--on-warn` (contraste vérifié clair et sombre).
- *Navigation* : `NAV` (Topos | Sites), `PAGES`, `crumbBar` et `tabBar` dans `common.js`. Une page = une fonction dans `PAGES[...]` appelée
  par `main()` selon l'adresse (préfixe `_` réservé : jamais un identifiant).

### Onglet « Informations » d'un topo (étape 2 ; anciennement page « Topo »)

- *Lecture* `GET /api/topo/meta` (valeurs effectives, `topo_mtime`, `intro.mtime`, ouvreurs agrégés par
  `Topo.OpenerCounts`, listes de choix) ; *écriture* `POST /api/topo` (JSON strict, champs inconnus refusés, état complet de
  la page) → `model.SaveTopo` : arbre `yaml.Node`, mêmes règles que le chargement (`TopoEdit.validate`, `Check`),
  valeur vide ou par défaut = clé retirée, valeur effective inchangée = nœud intact, rien n'est réécrit si rien n'a changé.
  Images (`cover`, `panorama.image`) : contrôlées sur le disque (`safefs.Resolve`, extension, plafonds `imgproc`) seulement
  si elles changent. L'introduction passe par le même appel (`IntroEdit`) : tout est validé avant la première écriture,
  puis fichier d'introduction, puis `topo.yaml` ; `writeBytes` (temporaire + renommage, `.bak`) ne suit aucun lien et un
  lien symbolique comme fichier d'introduction est refusé ; `intro:` absent → `intro.md` (ou `intro-2.md`…) créé avec la clé.
- *Erreurs* : `model.InvalidError` (donnée refusée) → 400 avec le message français ; `ErrConflict` → 409 ; le reste 500
  (`apiWriteError`, pour tous les enregistrements).
- *API annexes* : `GET /api/images` (niveau supérieur de `images/` seulement, fichiers ordinaires, lu par `os.Root`),
  `POST /api/topo/upload` (`kind` = cover | panorama ; même `readImageUpload`, plafonds et réservation de nom que les
  photos de secteur ; le YAML n'est pas touché), `GET /media/…?w=N` (réduction via le cache d'images, N ≤ 4096 ; l'éditeur n'affiche jamais un original : `mediaAt` de `common.js`, paliers 320 à 4096 px d'après la taille à l'écran, densité comptée jusqu'à 2 ; la photo d'un secteur monte de palier au zoom, et sur un appareil lent les tracés ne sont redessinés qu'une fois le zoom posé : `scheduleZoomSvg`),
  `GET /api/topo/grading-impact?grading=` (essai à blanc), `GET /api/license?l=` (`model.LicenseURL`, source unique du PDF,
  du site et de l'éditeur), `POST /api/markdown`.
- *Aperçu Markdown* : `site.MarkdownTree` analyse avec **le même goldmark et la même politique de liens** que le site, puis
  renvoie un arbre JSON à types fermés (`MDNode` : p, h, ul, ol, li, bq, pre, hr, br, t, em, strong, code, a). Jamais de
  HTML : le client construit ses éléments (`h()`), le HTML brut est supprimé, les images deviennent leur texte alternatif,
  seuls http, https et mailto deviennent des liens (`rel="noopener noreferrer"`), un lien relatif n'est qu'une indication.
  Différence connue : le PDF (mdtypst) affiche le HTML brut comme texte, le site et l'aperçu le suppriment.
- *Ajouter une page* (étape 3, thème) : un fichier `web/<page>.js` chargé après `common.js` dans `edit.html`, qui fait
  `PAGES['_nom'] = async () => …` de façon synchrone ; une entrée dans `NAV` ; lecture `GET` JSON, écriture `POST` `jsonOnly`
  avec les mtimes en chaînes (409 → bandeau « Recharger ») ; modèle d'état : `F` + instantanés JSON (annuler/rétablir),
  `mount()` pour re-rendre une carte seule, aucune donnée du serveur dans `innerHTML`.

### Onglet « Apparence » d'un topo (étape 3 ; anciennement page « Apparence »)

- *Cibles* (`theme.Resolve`) : `embedded` (thème `default` : la première sauvegarde crée `<topo>/theme/theme.yaml` puis règle
  `theme: theme`), `local` (dossier du thème dans le topo, sans lien symbolique, `theme.yaml` modifié sur place),
  `external` (lecture seule : hors du topo, thème embarqué autre que `default`, lien symbolique). Le thème embarqué et tout
  chemin hors du topo ne sont jamais écrits ; un `theme/theme.yaml` déjà présent mais non déclaré n'est pas écrasé (400).
- *Lecture* `GET /api/theme` : thème effectif (`theme.Load`, cache du serveur), valeurs par défaut, clés surchargées
  (`theme.ReadOverridden`, lecture par `os.Root`), bandes du système de cotation + « ? » avec une cotation d'exemple,
  familles de polices (`Theme.FontFaces` : nom lu dans la table `name` du TTF/OTF, lecture bornée), `mode`, `topo_mtime`,
  `theme_mtime`. `GET /api/theme/font/{name}` sert les polices reconnues du thème (aperçus ; `font-src 'self'`, objets `FontFace`
  sous des noms internes : aucun style en ligne, aucun `innerHTML`).
- *Écriture* `POST /api/theme` (`jsonOnly` + Origin, JSON strict) `{mode, topo_mtime, theme_mtime, overrides}` ; `overrides` =
  `model.ThemeOverrides` (`colors`, `bands`, `text`, `fonts`, `belay`, `pitches` : `{labels: bool}`, défaut `true`, dont la
  valeur par défaut retire la clé et la section) ; clé absente = intacte, `null` = surcharge retirée. `theme.Save`
  valide (clés connues, `#rrggbb`, échelles 0,3 à 3, police ∈ familles disponibles) puis revalide le YAML produit avec la même
  lecture stricte que `Load` avant toute écriture. Mode `local` : `model.EditYAMLFile` (arbre `yaml.Node`, commentaires conservés,
  `.bak`, atomique, 409 si `theme_mtime` périmé, refus d'un `theme.yaml` lien). Mode `embedded` : `model.SetTopoTheme` valide
  `topo.yaml`, crée `theme/theme.yaml` (`safefs`, annulé si l'écriture de `topo.yaml` échoue) puis écrit `topo.yaml`
  (`topo_mtime`) ; aucune valeur = rien n'est créé. Un `mode` périmé côté page (le thème a changé entre-temps) est un conflit.
  Verrous : `topoLock` de l'éditeur puis ceux de `model`. `invalidateLoad()` après chaque écriture (le site se reconstruit, `themeText`
  est rafraîchi).
- *Rendu* : le site écrit les variables `--band-*`, `--accent`, `--font-*` dans `assets/theme.css` (plus des `@font-face`
  pour les polices ajoutées par le thème du topo, `Theme.FontFaceCSS`) ; le PDF reçoit couleurs, bandes et polices dans `data.json`
  et exporte `fonts/` pour Typst. Texte, fond, texte secondaire et pastille de date ne concernent que le PDF.
- *Client* (`web/theme.js`) : état `F` (valeurs effectives) + instantanés JSON ; le diff avec l'état enregistré donne les
  surcharges (valeur = défaut → `null`). `ThemeColor` reprend `NormalizeHex`, `TextOn` (seuil de luminance 0,30) et le rapport
  de contraste WCAG ; aperçu en SVG construit par `sv()` avec les valeurs en cours.
- *Organisation* : quatre groupes (allure d'ensemble : style et liste des voies ; couleurs et écriture ; sur les photos ;
  pages du PDF), puis « Réglages détaillés ». Style et liste des voies : boutons à vignette (`miniPage`, vignettes des
  listes aux couleurs en cours, `currentLook`). Choisir un style (`chooseBase`) remet aussi `routes.layout` à celle du
  style avant l'enregistrement : ce n'est donc pas une surcharge.
- *Aperçu* : `POST /api/preview` au périmètre `sample`, ou `sector:<site>/<slug>` choisi dans « Secteur montré »
  (secteurs de `/api/topo`, choix gardé dans `sessionStorage`), avec les surcharges en cours ; toutes les pages rendues
  (4 au plus) sont affichées, photo et liste des voies comprises.

### Aperçu PDF en direct (étape 4)

- *Modèle en mémoire* : `model.Draft{TopoYAML, Sectors, Intro}` + `model.LoadDraft` (Load remplace les fichiers donnés
  par leur contenu ; images toujours lues sur le disque, mêmes contrôles de confinement). `model.SectorYAML` (même
  `applySector` / `encodeDoc` que `SaveSector`, sans conflit ni écriture) et `model.TopoYAML` (idem pour `SaveTopo`, renvoie
  aussi le texte d'introduction) produisent les octets du brouillon ; `theme.Draft` charge le thème du topo puis applique
  les surcharges (`checkOverrides`, `ApplyThemeOverrides` sur le `theme.yaml` local, `FromYAML` pour valider et fusionner)
  sur un thème que l'appelant ferme ; un thème externe refuse les surcharges. La validation d'un secteur est partagée
  avec l'enregistrement (`Server.sectorEdit`, erreurs `*badRequest` → 400), celle de la page Topo aussi (`topoEditFrom`).
- **Rendu de l'éditeur aux tailles du PDF** : tracés, cotations, noms, relais, pastilles, traits de rappel et sens
  interdits sont dessinés avec les formules de `draw-photo` (`topo.typ`), en points convertis en pixels d'image
  (`pdfGeom` : `u = largeur de l'image / largeur de la photo dans le PDF`) : pastille carrée blanche à bord de la couleur
  de la voie et numéro noir, cotation et nom dans la police des titres du thème (`title_font` du secteur, chargée par
  `FontFace`, mesurée au canevas pour le centrage sur la hauteur de capitale), pointillé de points ronds pour un projet,
  liseré rouge d'une voie à interdiction propre, étiquettes « L1 5b »… d'une grande voie (`pitch_labels` de
  `/api/smooth`) à la place de sa cotation. Tout est proportionnel à la photo (le zoom agrandit comme une loupe) ;
  seules les poignées d'édition gardent une taille d'écran constante.
  La largeur de la photo dans le PDF dépend de la mise en page (photo à côté de la liste, au-dessus, ou seule sur sa
  page) : `draw-photo` publie `#metadata((id, w)) <topo-photo-w>` et `POST /api/photo-widths` (même corps que
  `/api/preview`, périmètre `sector:` seulement) la mesure sur le brouillon par `typst query` (`pdf.Renderer.PhotoWidths` :
  rien n'est exporté ; dossier `<cache>/measure/<id>` supprimé après ; une mesure à la fois) → `{widths: {id: points}}`.
  L'éditeur la demande à l'ouverture puis 3 s après la dernière modification (rien si le brouillon n'a pas changé) ; en
  attendant, ou sans Typst, il prend la photo seule sur sa page au format du topo (`pdf_page` du secteur :
  `min(largeur utile, hauteur utile × rapport)`). Un gabarit de thème sans cette métadonnée garde l'estimation.
- `POST /api/preview` (`jsonOnly`, Origin/Host/jeton comme les écritures) : `{scope, ppi?, sector?, topo?, theme?}` →
  `{pages: [url], ms, truncated}`. Corps ≤ 2 Mio (413), `ppi` ∈ [40, 220], 40 demandes / 10 s (429), périmètre `sector:` exigé
  pour un brouillon de secteur, secteur inconnu 404, brouillon invalide ou rejeté par `previewIssues` 400, erreur Typst 422
  (texte brut, affiché échappé). Ni `loadMu` ni `pdfMu` ne sont tenus : l'édition n'est jamais bloquée.
- *Un seul rendu à la fois* : une requête annule la précédente (`context.CancelFunc` ; `exec.CommandContext` tue typst) puis
  attend son tour (`previewState.run`) ; l'ancienne reçoit `409 {cancelled: true}`. Le client abandonne aussi son `fetch`.
  `previewState.render` permet de substituer le moteur (tests : rendu lent, cancellation).
- *Sorties* : `<cache serveur>/preview/<id>` (id aléatoire, `safefs.Adopt` + `ResetDir` par `pdf.Renderer`), les 4 derniers
  dossiers conservés, tous supprimés à l'arrêt ; `GET /api/preview/{id}/{p-N.png}` : id et nom validés par expression
  régulière, ouverture par `os.Root` (un lien dans le dossier n'est pas suivi), `ServeContent`. Cache d'images partagé avec
  le site (redimensionnement fait une fois).
- *Client* (`web/preview.js`, `PV.attach({scope, draft})` + `PV.notify()`) : panneau fixe à droite (`#app` rétréci par
  `--pvw`), poignée de redimensionnement (pointeur et clavier), zoom, état dans `localStorage` (`topo.pv`), anti-rebond
  800 ms, requête dédoublonnée par clé JSON, images préchargées avant remplacement (pas de clignotement ; événement `load`,
  car `decode()` ne répond pas dans un onglet masqué), erreurs en `textContent`. Secteur : `payload()` de `sector-state.js`,
  notifié par `updateStatus` ; Topo : même corps que l'enregistrement sans dates (`null` si le formulaire est invalide) ;
  Apparence : `overrides()` de `theme.js`.

### Simplicité d'usage : outils, fiche courte, enregistrement automatique

Principe : rien n'est supprimé, le rare est rangé (repliés, menus). Fichiers : `web/autosave.js` (moteur commun),
`web/common.js` (en-tête), `web/sector-*.js` (secteur), `web/topo.js`, `web/site.js`, `web/theme.js` (pages à formulaire).

- **Outils de la photo** (`S.mode` : `select` | `draw` | `belay` | `erase`, touches `S T R E`). Le clic sur la photo n'ajoute un
  point que dans `draw` (`addPoint(ev, shift, draw)` ; double-clic détecté par `S.lastAdd`, sans doublon ; clic sur le
  dernier point = Terminer). En `select`, `Maj`+clic insère (`insertOnCurve` / segment le plus proche). Un tracé à un seul
  point est « en cours » : retiré en quittant `draw`, et jamais envoyé au serveur (voir `snapshot`). Fiche : `renderForm`
  en deux parties : données de la voie dans la fiche, rendu sur la photo dans « Sur la photo » (`#f-onphoto`, `S.onphoto` /
  `pref('onphoto')`, présent seulement avec un tracé ; son contenu n'est construit qu'à l'ouverture). Panneaux `infos`
  (`#tp-infos` : données du secteur, lien vers la page du site pour gérer les secteurs) et `pdf` (`#tp-pdf` : aperçu,
  mise en page, illustrations) ; photos, affichage et image de référence dans le panneau `#f-photos-panel`, par-dessus
  la photo, ouvert par le menu ⋯ de l'en-tête, ou par `#f-photos` en plein écran (`showPhotos`, `showTab('photos' | 'ref')` ; Échap le ferme via
  `stepBack`). Ce panneau porte la classe `side` pour les styles des champs : la mise en page de la colonne vise `#f-side`. Page d'un site : `first_untraced` (`/api/topo`, numéro de la première voie sans tracé) alimente « Tracer (k) ». Menus : `kebab(label, items, {text, id})`
  (positionnés en `fixed`, éléments cochables, icônes).
- **Moteur d'enregistrement** (`Autosave.create({ snapshot, saved, send, onState, onConflict, readOnly })`). La page fournit
  `snapshot()` → `{ key, body, problems }` : `body` est ce qui serait écrit, les parties invalides y gardent leur dernière
  valeur enregistrée (`problems` dit lesquelles) ; `key` sert à la comparaison (sans les `orig` pour un secteur) ;
  `send(snap, {keepalive})` écrit et mémorise la clé **envoyée** (pas celle de l'état courant : l'utilisateur modifie pendant
  la requête ; les positions `orig` se déduisent de l'état capturé dans `snapshot`). États : `ok`, `pending`, `saving`,
  `blocked` (« Non enregistré : raison »), `offline` (essais à 2, 4, 8, 15 s), `conflict`, `ro`. Délai 1 s (10 s au plus en
  saisie continue) ; `flush()` immédiat (changement de page, de voie, `visibilitychange`, `pagehide`, `Ctrl+S`, actions
  immédiates comme l'envoi d'une photo : `AS.pause()` / `resume()`). Une requête à la fois (`loop`), `keepalive` sous ~55 Ko.
  Refus 400 : la même version n'est pas renvoyée. Conflit : 409 ou détection toutes les 4 s (`pollExternal`, protégée par un
  compteur `seq` contre nos propres écritures) → `setConflict` ; *Recharger* relit, *Garder ma version* montre les différences
  (`diffWithDisk`, `diffFields`), remet à zéro les positions `orig` devenues douteuses et renvoie tout. Les pages à formulaire
  ne reconstruisent plus leur formulaire après enregistrement (pas de perte de focus, l'historique est conservé) ;
  le changement de système de cotation est confirmé au moment du choix.
- **Sauvegarde `.bak`** (`model.writeBytes`) : l'état d'avant la première modification **de ce fichier par ce processus**
  (`bakDone`), plus réécrit ensuite ; une écriture identique au contenu actuel n'écrit rien (ni date, ni `.bak`).
- **Reconstruction** : `Options.BuildQuiet` (5 s pour `croquis serve`) ; `markDirtySoft` (changement de fichier) attend le calme,
  `markDirty` (première demande) non ; une construction en cours est abandonnée si un fichier change encore.

### Renumérotation des voies

`web/renum.js` (fonctions pures, sans DOM, chargé avant `common.js` ; `testdata/renum_test.js` lancé par `TestRenumJS`) :
un numéro est une chaîne `^(\d+)(.*)$` (base + suffixe gardé tel quel) ; sans base entière (`A`, `L1`, vide), il n'est jamais
touché. Tout se calcule **par valeur de base**, jamais par position (l'ordre de la liste peut différer de l'ordre des numéros ;
`Les enfants rois` : 1 2 4 5 5' 6 3 7…) et renvoie des changements `{ id, avant, apres }` ; `null` si le résultat contiendrait
un doublon (rien n'est alors changé).
- `planInsert` (⋯ › « + Voie après celle-ci », ou « + Voie » avec une voie sélectionnée ; voie de base N, pas la dernière de la liste ;
  sans sélection : max + 1, comme avant ; la liste n'est visible que sans sélection, d'où l'entrée du menu de la fiche) : N+1, avec décalage +1 des bases ≥ N+1 si elle
  est prise (variante comprise) ; `alt` = N + premier suffixe libre (« Plutôt 10b »).
- `planDelete` : voie sans suffixe, plus de variante de sa base, bases supérieures −1 ; supprimer `11b` ne décale rien.
- `planMove` (champ Numéro validé par `change`, pas à chaque frappe ; ancien numéro mémorisé au `focus`) : base B déjà prise =
  déplacement (B < A : [B, A−1] +1 ; B > A : [A+1, B] −1). Si la base A reste occupée (variantes) ou n'existait pas, c'est une
  insertion en B (bases ≥ B +1) pour ne jamais produire de doublon. La voie garde le suffixe saisi.
- `planReorder` (glisser, flèches sur la poignée, ↑↓ du menu ; liste APRÈS le déplacement) : la voie prend la base de la
  voisine qu'elle a dépassée (la suivante si elle monte, la précédente si elle descend) puis `planMove`. Rien si la voie est
  une variante, si l'une des deux n'a pas de base, ou si la liste n'est pas dans l'ordre des numéros à cet endroit (monter
  vers un numéro plus grand) ; « Garder les numéros » ne garde que l'ordre. Une seule étape d'historique.
- `planOrder` (⋯ › « Renuméroter dans l'ordre de la liste… », dialogue d'aperçu, toute la liste) :
  bases séquentielles depuis la plus petite ; une variante reprend la base de la voie sans suffixe qui la précède (sinon, ou si
  ce numéro existe déjà : nouvelle base, qui sert alors d'ancre aux variantes suivantes). Idempotent.
- `citesChanged` : motifs « voie(s) 12 », « n° 12 », « 12 à 14 » sur les numéros changés → le message ajoute « Vérifiez les
  textes qui citent des numéros » ; les textes ne sont jamais réécrits.
Dans `sector-tools.js`, chaque opération est **une** étape d'historique (`pushHistory` avant, un seul `updateStatus` donc un seul
enregistrement automatique : l'enregistrement envoie la liste entière, les voies sont identifiées par `orig`, pas par numéro).
Les boutons des messages (« Plutôt… », « Garder les numéros », « Annuler ») agissent dans la même étape d'historique si rien
d'autre n'a été fait depuis (`histSame`), sinon en nouvelle étape, en ne remettant que les numéros qui n'ont pas bougé.
Les ancres de la page web (`#voie-<numéro>`) suivent les numéros : une renumérotation les change.

### Historique Git (`internal/history`, `history_api.go`, `history.js`)

Première étape de l'architecture service central / application (#13) : le moteur sait utiliser Git, ce que la
synchronisation et la validation (#12) réutiliseront. Les trois modes travaillant sur des dossiers (copie locale
synchronisée, copies côté serveur), aucune abstraction du stockage n'est nécessaire.

- `internal/history` pilote la commande `git` (aucune dépendance Go) : `Open` (dépôt contenant le dossier), `Init` (avec
  un `.gitignore` : `build/`, `*.bak`, `.corbeille/`), `Changes`, `Commit` (limité à des chemins, auteur imposé ou
  identité de la machine, sinon « topo »), `Log` (suit les renommages), `Show`, `Parent`, `Files`, `Restore`. Garde-fous :
  aucune invite (`GIT_TERMINAL_PROMPT=0`, `GIT_EDITOR=true`), aucun crochet (`core.hooksPath=/dev/null`, `--no-verify`),
  pas de signature, chemins après `--` et confinés au dépôt, identifiants de version hexadécimaux seulement.
- `model.DiffSector` compare deux versions d'un fichier secteur : champs du secteur, voies ajoutées / supprimées /
  modifiées (cotation, description, ouvreurs, statut, longueur, longueurs, tracé, relais, étiquettes), renumérotations
  (même nom, autre numéro), photos, annotations ; `Summary` en donne une ligne.
- API (`/api/history/…`, hors contexte de topo) : `status`, `log?path=`, `diff?path=&hash=` (hash vide : non versionné),
  `version`, `restore` (versionne d'abord l'état actuel, rétablit le fichier, versionne le retour), `init`.
- Versions automatiques (`autoVersionLoop`) : l'empreinte des modifications non versionnées (chemins et dates) est relevée
  régulièrement ; stable depuis `Options.AutoVersion` (3 min ; négatif : jamais), elle donne une version « Modifications :
  <secteurs>, topo, N images ». À l'arrêt du serveur, ce qui reste est versionné.
- Récupération automatique (`autoPullLoop`, `internal/editor/autopull.go`) : dépôt des données relié, toutes les
  `Options.AutoPull` (2 min ; négatif : jamais) tant qu'une requête est arrivée depuis moins de 10 min, `Repo.Pull` fait
  `fetch` puis fusionne (avance rapide ou version de fusion), sans `push`. Sous le verrou exclusif de `migMu`, rien n'est
  fusionné si un fichier suivi a des modifications non versionnées ; conflit ou historiques sans lien : rien ne change.
  `ghState.smu` sérialise envoi, résolution et récupération (celle-ci passe son tour si le verrou est pris). L'état
  (`data.pull` : `behind`, `merged_at`, `conflict`, `error`) alimente la pastille « Publier » et un message (`pullNotice`).
- Interface : bouton « Historique » de l'en-tête (pastille = fichiers non versionnés, rafraîchie toutes les 20 s) ; fenêtre
  avec « Enregistrer une version », journal « Ce secteur » / « Tout », « Détails » et « Revenir à cette version » (la page
  de secteur enregistre d'abord ses modifications en cours : `HIST.beforeRestore`).

## Commandes

```
croquis init <dir>                 squelette de topo autonome (un site, un secteur) ; alias : croquis new
croquis init --library <dir> [--name n]   bibliothèque vide
croquis new-topo <biblio> <titre> [--sites a,b]   nouveau topo de la bibliothèque (--sites facultatif s'il n'y a qu'un site)
croquis new-site <biblio> <nom>    nouveau site dans la bibliothèque
croquis new-sector <dir> [--site s] <nom>   nouveau fichier secteur (dir : topo ou bibliothèque ; --site obligatoire
                                         s'il y a plusieurs sites)
croquis migrate [--dry-run] <dir>  convertit un topo hérité (sectors/ à la racine) au format à sites
croquis migrate --library <cible> [--name n] [--rename-site a=b] [--rename-topo a=b] [--dry-run] <topo>...
                                copie des topos autonomes dans une bibliothèque (sources intactes)
croquis check [dir]                validation : numéros en double, images manquantes,
                                cotations illisibles, points hors [0,1], photo inconnue ;
                                « ok : "T", N site(s), M secteur(s), K voie(s) » ; bibliothèque : tous les topos et
                                tous les sites, « ok : bibliothèque "B", N topo(s), M site(s), K voie(s) »
croquis build [dir] [--pdf] [--site] [--site-pdf] [-o build] [--topo t]   (par défaut les deux) ; bibliothèque : tous les topos
croquis build --print [dir] [--bleed mm] [--binding mm] [--spine mm] [--paper mm] [--pdfx [--icc profil]]
                                   PDF pour une imprimerie dans build/print/
croquis serve [dir] [--addr a] [--root d] [--app]   éditeur + aperçu ; dir : une bibliothèque, un de ses topos ou de ses
                                   sites, ou un topo autonome
croquis clone <compte/dépôt | adresse> [dossier]   copie le dépôt des données d'un topo
croquis translations export|import   textes du topo en catalogue gettext (.po)
croquis version
```

Le détail de chaque option : `croquis <commande> -h`, ou `usageText` dans `internal/cli/main.go`.

## Extensibilité

- **Thèmes** : `theme: ./mon-theme` ; tout fichier absent du thème utilisateur
  est pris dans le thème embarqué (surcharge fichier par fichier). `web/assets/variant.css` s'ajoute à `theme.css`
  (après `style.css`) au lieu de le remplacer ; les licences des polices ajoutées (`fonts/OFL*.txt`, `LICENSE*.txt`)
  sont publiées avec elles. La mention « Réalisé avec croquis » est sur chaque document ; un gabarit qui l'omet la
  reçoit quand même (fin du PDF, avant `</body>` de chaque page web).
- **Cotations** : ajouter un système = un fichier dans `internal/grade`
  implémentant l'interface `System`.
- **Sorties** : `render.Renderer { Name() string; Render(ctx, *model.Topo, outDir) error }`
  — un futur rendu (EPUB, JSON public, carte…) s'ajoute sans toucher au reste.


### PDF complet à la demande, couverture générée

- `POST /api/pdf` (et `/api/t/<topo>/pdf`, JSON seulement) : `ensurePDF` (views.go) renvoie le PDF s'il est à jour, sinon lance
  `rebuildPDF` (le moteur de `--pdf`) ou attend la construction déjà en cours (`topoView.flight`, une par topo, détachée de la
  requête). Péremption : `topoView.invGen` compte les invalidations, `pdfFor` est le compteur du PDF construit ; sans `--pdf`,
  `handlePDF` ne sert qu'un PDF à jour (404 sinon). Réponse `{url, ms}` ; erreurs : 422 (typst), 501 (typst absent), 409 (fichiers
  modifiés pendant la construction, après 3 essais). `/api/topo` expose `typst`.
- Couverture : sans `cover:`, `data.json` porte `cover_art` (mosaïque de 3-4 premières photos de secteurs différents, sinon
  panorama, sinon rien : aplat) ; `topo.typ` dessine le fond, un voile et un cartouche titre / sous-titre / auteurs / date.
- Gabarit : le titre de l'introduction n'est pas préfixé par « Topo de » s'il commence déjà par « Topo(s) » ; le titre d'un site
  (table des sites, index) est `sticky`, donc jamais seul en bas de page.

## Topos multilingues, voies choisies, partage

Les détails d'implémentation des fonctions de format 5 et 6 (formats : [docs/format.md](docs/format.md)).

### Topos multilingues (`langs:`, `i18n/<langue>.yaml`)

- `Topo.Langs` liste les langues publiées en plus de `Lang` ; `PublishedLangs()` ne garde que celles qui ont un catalogue
  de libellés générés (`internal/i18n/locales`). `croquis check` signale les autres.
- `Topo.Localized(lang)` (`localize.go`) renvoie une copie dont les textes listés par `TopoTexts` et `SiteTexts` sont
  ceux de `lang` (fichiers `i18n/<langue>.yaml`, pages `<nom>.<langue>.md`) ; les tracés, images et réglages sont partagés
  en lecture seule. `FileBase()` suffixe le nom des fichiers (`demo.en`).
- `croquis build` rend chaque langue : `site/` (langue principale) et `site/<langue>/`, `pdf/`, `pdf-1955/`, `pdf-sites/`,
  `pdf-choices/` et `print/` (sous `<langue>/` pour les autres). Le sélecteur de langue du site vient de `render/site`.
- Les traductions ont `{text, review, from}` ; `translate.go` et `translate_carry.go` reportent une traduction quand le texte
  d'origine change (elle passe « à revoir »). `po.go` exporte et importe le catalogue gettext (`croquis translations`).

### Version 1955 en plus (`version_1955:`)

`render.Version1955` rend une copie du contexte avec le thème embarqué `1955` (nil : réglage absent, rien de dessiné, ou
topo déjà dans ce style). Deux usages, le style du topo ne changeant jamais :

- PDF : le topo complet une seconde fois, `pdf-1955/` (CLI) ou à la demande (`POST /api/pdf {v1955}`), joint au site sous
  `<slug>-1955.pdf` ;
- site : `PhotoView.Drawing`, la vue dessinée d'une photo (`builder.photoLayer` appelé avec l'autre contexte), cachée à
  côté de la vue ordinaire ; `topo.js` passe de l'une à l'autre. Tout ce qui dépend du thème y est posé en ligne ou sous
  `.photo-wrap.drawn` : la vue est la même dans les sept styles.

### Voies choisies et fascicule (`choice:`, `pdf.booklet`)

- `model.Choice` (`choice.go`) : de 1 à 3 dégaines, `why`, `crux`, `tips`, cadre du gros plan (`frame`). À partir de
  `FullPageDraws` (3), la fiche occupe une page entière.
- `render/pdf/choices.go` : chapitre « Voies choisies » après les secteurs de chaque site, et fascicule à part par site
  (`BookletTopo`, périmètre `ScopeChoices`), écrit dans `pdf-choices/<site>/<topo>-<site>-voies-choisies.pdf`. Le fascicule
  n'est joint au site (téléchargements) que si le PDF l'est (`--site-pdf`).

### Aperçus de partage et sitemap (`url:`)

- `Topo.SiteURL()` : `url:` de `topo.yaml`, sinon l'adresse GitHub Pages devinée de `publish` (`Publish.PagesURL`). Sans
  adresse complète, le site n'a que des liens relatifs.
- `render/site/share.go` : balises Open Graph de chaque page (`ShareView` : titre, description, image) et `sitemap.xml`
  (`writeSitemap`), seulement si l'adresse est connue.

### Couvertures composées (`cover_design:`)

- `model.CoverDesign` (`cover.go`) : cadrage de l'image (`focus`), fond sans image (`color`) et textes de la couverture, dans
  `topo.yaml` et `site.yaml` (format 2). L'éditeur de couverture est `cover-editor.js`. Les textes se traduisent
  (`localizedCover`).
