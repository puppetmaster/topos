# Audit de sécurité — `topo` (github.com/puppetmaster/topos)

Date : 2026-11-23. Audit en lecture seule. Vérifications dynamiques faites sur une copie du dépôt et
des copies de `examples/bouilland` dans `…/scratchpad/audit/`. Tous les processus lancés ont été arrêtés.

> Des fichiers (`internal/editor/api.go`, `internal/model/save.go`, `internal/render/*`, `edit.js`) ont
> été modifiés par un autre développeur pendant l'audit. Les numéros de ligne correspondent à l'état
> du dépôt vers 22 h 10.

## Modèle de menace

1. **Éditeur local** (`topo serve`, 127.0.0.1, sans authentification) : site web malveillant visité
   pendant que le serveur tourne (CSRF, DNS rebinding), hôte du LAN si l'écoute est élargie.
2. **Topo partagé non fiable** (git/zip, liens symboliques conservés), avec un thème éventuel : la
   victime lance `check`/`build`/`serve` puis publie le site.
3. Sorties, Taskfile, dépendances, site généré.

Sévérités : **Élevée** = atteinte à l'intégrité/confidentialité de fichiers hors du topo par un usage
normal d'un topo partagé ; **Moyenne** = effet hors périmètre ou DoS sous conditions ; **Faible** =
défense en profondeur ; **Info**.

## Synthèse

| ID | Sévérité | Résumé | Reproduit |
|---|---|---|---|
| F01 | Élevée | Le `.bak` écrit à l'enregistrement suit un lien symbolique → écrasement d'un fichier hors du topo avec un contenu contrôlé par l'auteur du topo | Oui |
| F02 | Élevée | Les fichiers écrits dans `build/pdf/` (data.json, gabarits Typst, polices) suivent les liens symboliques | Oui |
| F03 | Élevée | Thème : `os.DirFS` suit les liens sortants → fichiers locaux copiés dans le site / la racine Typst | Oui |
| F04 | Moyenne | Chemins du topo non confinés (`intro`, images, `sectors:`) → lecture hors du dossier, intégrée aux sorties | Oui |
| F05 | Moyenne | `photos[].id` non assaini utilisé dans un nom de fichier → écriture hors du dossier de sortie | Oui |
| F06 | Moyenne | `build/` lien symbolique → `RemoveAll` et écritures hors du topo | Oui |
| F07 | Moyenne | Bombe de décompression d'image (aucune limite de dimensions) | Oui |
| F08 | Moyenne | Écoute non-loopback : aucun contrôle `Host` → DNS rebinding / LAN sans authentification | Oui |
| F09 | Faible | Contrôle de conflit non atomique : enregistrements concurrents tous acceptés | Oui |
| F10 | Faible | Couleurs de thème non validées (`template.CSS`, `innerHTML` de l'éditeur) ; aperçu et API sur la même origine | Oui (site) / analyse (éditeur) |
| F11 | Faible | Garde CSRF perfectible (`Origin` absent accepté, comparaison par suffixe), pas d'anti-clickjacking ni `nosniff` | Partiel |
| F12 | Faible | `mdtypst` : `//` non échappé → commentaire Typst → échec du PDF (pas d'injection de code) | Oui |
| F13 | Faible | Course sur le nom de fichier à l'upload | Non (analyse) |
| F14 | Faible | `.bak` toujours en 0644 | Non (analyse) |
| F15 | Faible | Taskfile : `push -f` sans garde-fou, URL du remote affichée, `rsync --delete` sans garde, variables non quotées | Non (analyse) |
| F16 | Info | Liens Markdown à schéma arbitraire conservés dans le PDF | Oui |
| F17 | Info | Cache d'images : clé non liée au contenu ; repli dans `/tmp` | Non |
| F18 | Info | Typst sans délai maximal ; imports de paquets possibles depuis un thème | Non vérifié |
| F19 | Info | Site généré : CSP faisable, `Referer` | Analyse |
| F20 | Info | Dépendances ; `govulncheck` non exécuté | — |

---

## Constats

### F01 — `.bak` écrit en suivant les liens symboliques (Élevée)
- **Où** : `internal/model/save.go:130-134` (`writeDoc`), appelé par `SaveSector` (`api.go:393`) et `AddPhoto` (`api.go:555`).
- **Description** : `os.WriteFile(path+".bak", old, 0o644)` suit les liens symboliques, sans `SafeJoin`
  ni `Lstat`. Le contenu écrit est le YAML du secteur, contrôlé par l'auteur du topo. Un `.bak` est
  écrit à chaque enregistrement, même sans modification. Un topo partagé dont le `.bak` d'un secteur
  est un lien vers un fichier de l'utilisateur provoque l'écrasement de ce fichier dès le premier
  `Ctrl+S` ; si la cible est un fichier interprété (configuration de shell…), cela peut aller jusqu'à
  l'exécution de code.
- **Vérification** : reproduit sur une copie (cible = fichier factice dans le dossier d'audit) :
  l'enregistrement renvoie 200 et la cible contient le YAML du secteur.
- **Correctif** : écrire le `.bak` par `os.CreateTemp` + `os.Rename` (le renommage remplace le lien
  sans le suivre), ou faire toutes les écritures via `os.OpenRoot(dir)` (`root.WriteFile`,
  `root.Rename`) ; à défaut `Lstat` + refus des liens + `O_NOFOLLOW`.

### F02 — Écritures dans `build/pdf/` en suivant les liens (Élevée)
- **Où** : `internal/render/pdf/pdf.go:41` (data.json), `pdf.go:45-53` (fichiers `typst/*` du thème),
  `pdf.go:54` → `internal/theme/theme.go:171-175` (`Export`), `pdf.go:346-354` (`copyFile`) ; sortie par
  défaut `<topo>/build/pdf` (`cmd/topo/main.go:148-151`).
- **Description** : contrairement au site (vidé par `RemoveAll`), `build/pdf` n'est pas recréé (seul
  `img/` l'est) et les fichiers y sont écrits par `os.WriteFile`. Un topo partagé contenant des liens
  dans `build/pdf/` fait écraser leurs cibles par `topo build`, avec le contenu du gabarit Typst du
  thème (contrôlé par l'auteur) ; l'écriture a lieu avant l'appel à Typst.
- **Vérification** : reproduit (cibles factices) : la cible reçoit le contenu du gabarit du thème ;
  la variante `data.json` écrase aussi la cible.
- **Correctif** : recréer `build/pdf` à chaque génération en refusant tout composant de chemin qui
  est un lien, ou écrire via `os.Root` / `CreateTemp`+`Rename` ; idem pour `theme.Export` et `copyFile`.

### F03 — Thème : liens symboliques sortants suivis (Élevée)
- **Où** : `internal/theme/theme.go:107-116` (`os.DirFS`, chemin relatif ou absolu accepté),
  `internal/render/site/site.go:455-492` (`copyAssets` copie tout `web/assets/` tel quel, plus
  `fonts/*.ttf|woff2`), `pdf.go:45-54` (copie dans la racine `--root` de Typst).
- **Description** : `os.DirFS` ne bloque pas les liens qui sortent du dossier. Un thème livré avec un
  topo peut faire copier n'importe quel fichier local lisible dans `build/site/assets/` (sans que cela
  se voie dans les pages), puis le faire publier ; côté PDF, le fichier atterrit dans la racine Typst
  où un gabarit de thème peut le lire.
- **Vérification** : reproduit avec un faux secret : il se retrouve dans `build/site/assets/` et,
  avec un gabarit de thème qui le lit, dans le texte du PDF.
- **Correctif** : `r, _ := os.OpenRoot(dir); sub := r.FS()` (liens sortants refusés) ; refuser un
  thème hors du topo sauf option explicite ; limiter `copyAssets` à une liste d'extensions ;
  documenter qu'un thème est du code (gabarits HTML/JS/Typst) à n'accepter que de source sûre.

### F04 — Références de fichiers non confinées (Moyenne)
- **Où** : `internal/model/load.go:59-64` (`intro`), `load.go:75-80` (`sectors:`), `load.go:111,115,121`
  (photos, références, illustrations), `site.go:285-296` et `pdf.go:239-252` (`cover`, `panorama`).
- **Description** : `filepath.Join(dir, valeur)` sans contrôle : `..` et liens symboliques sont acceptés.
  Le fichier `intro` (n'importe quel texte) est rendu sur `index.html` et dans le PDF ; les images
  hors du dossier (JPEG/PNG) sont réencodées dans le site. Les erreurs `yaml.v3` sur un secteur
  extérieur peuvent citer un extrait du fichier (affichage local uniquement).
- **Vérification** : reproduit avec un faux secret référencé par `intro` : il apparaît dans le site et le PDF.
- **Sévérité** : Moyenne (le texte d'`intro` est visible en page d'accueil avant publication).
- **Correctif** : résoudre toutes les références via un helper commun (déplacer `SafeJoin` dans
  `internal/model` ou utiliser `os.Root`), erreur de `check` si un chemin sort du topo.

### F05 — `photos[].id` utilisé dans un nom de fichier (Moyenne)
- **Où** : `site.go:319` → `site.go:237-238` ; `pdf.go:271` → `pdf.go:218` ; `imgproc.Copy` et `copyFile` font `MkdirAll`.
- **Description** : l'identifiant de photo n'est pas assaini (contrairement aux slugs de secteur et aux
  numéros de voie). Un identifiant contenant des séparateurs et `..` fait écrire les variantes JPEG
  (suffixe `-<largeur>.jpg` pour le site, `.jpg` pour le PDF) et créer des dossiers hors du dossier de
  sortie. Impact limité à des fichiers `.jpg` (création ou écrasement). L'éditeur ne crée que des
  identifiants slugifiés : seul un topo partagé est concerné.
- **Vérification** : reproduit (fichiers `.jpg` créés dans un dossier voisin de la copie de test).
- **Correctif** : valider `id` dans `check` (`^[a-z0-9][a-z0-9_-]*$`) et utiliser `model.Slugify(id)`
  (ou un index) pour les noms de fichiers ; confiner les écritures avec `os.Root`.

### F06 — `build/` lien symbolique : suppression et écritures hors du topo (Moyenne)
- **Où** : `site.go:143` (`RemoveAll(out)`), `pdf.go:209` (`RemoveAll(img)`), `cmd/topo/main.go:148-157`.
- **Description** : si `build` (livré dans le topo) est un lien, `RemoveAll(<build>/site)` et
  `RemoveAll(<build>/pdf/img)` suppriment des dossiers de la cible ; les sorties et `.cache` y sont écrits.
- **Vérification** : reproduit sur un dossier factice : son sous-dossier `site/` est supprimé puis remplacé.
- **Correctif** : avant toute génération, `Lstat` de chaque composant du chemin de sortie situé sous
  le topo et refus des liens ; ne jamais `RemoveAll` un dossier qu'on n'a pas créé soi-même (marqueur).

### F07 — Bombe de décompression d'image (Moyenne)
- **Où** : `internal/editor/api.go:466` (upload validé par `image.DecodeConfig` seulement),
  `internal/imgproc/imgproc.go:72` (`image.Decode` sans limite) ; `model.imageSize` n'impose rien.
- **Vérification** : un PNG de 389 Ko (20000×20000) est accepté par l'upload (200) ; la génération avec
  cette image monte la mémoire de pointe de 0,76 Go à 3,9 Go. Avec 40 Mo autorisés, l'arrêt du
  processus par manque de mémoire est atteignable.
- **Correctif** : `DecodeConfig` avant tout `Decode` et refus au-delà d'un plafond (par ex. 100 Mpx et
  20000 px de côté), à l'upload comme dans `imgproc` et au chargement (`check`).

### F08 — Écoute non-loopback sans contrôle `Host` (Moyenne)
- **Où** : `internal/editor/server.go:140-157` (`setAllowedHosts` ne fait rien hors loopback), `server.go:200`.
- **Description** : avec `--addr 0.0.0.0:…`, `allowedHosts` vaut nil : toute valeur de `Host` est
  acceptée, et le contrôle d'`Origin` compare à ce `Host` ; un domaine malveillant qui pointe vers la
  machine (DNS rebinding) ou un hôte du LAN peut lire et écrire via l'API. Un avertissement est affiché.
- **Vérification** : reproduit : avec `Host` et `Origin` étrangers concordants, enregistrement → 200, YAML modifié.
- **Correctif** : liste d'hôtes autorisés explicite même hors loopback (`--allow-host`), jeton
  d'authentification aléatoire (affiché dans l'URL au démarrage) exigé sur l'API hors loopback.

### F09 — Conflits d'enregistrement non atomiques (Faible)
- **Où** : `save.go:94-101` (`readDoc`, contrôle mtime) puis `save.go:116-160` ; `api.go:393`, `api.go:505`/`555`.
- **Description** : contrôle de la date puis écriture sans verrou ; les requêtes concurrentes passent
  toutes. La granularité de mtime de certains systèmes de fichiers peut aussi masquer une modification externe.
- **Vérification** : 6 enregistrements simultanés avec la même mtime → 6 × 200, seul le dernier subsiste.
- **Correctif** : `sync.Mutex` par fichier secteur côté serveur autour de lecture + contrôle + écriture ;
  contrôler un hash du contenu plutôt que la seule mtime.

### F10 — Couleurs de thème non validées ; origine partagée (Faible)
- **Où** : `site.go:277-283` (`ThemeCSS` construit par `fmt` puis `template.CSS`, inséré dans `<style>`),
  `internal/editor/web/edit.js:386-411` (`col`/`r.text` interpolés dans `innerHTML`), `theme.go:75-85`
  (`NormalizeHex` n'effectue aucune validation).
- **Description** : une valeur de couleur ou de police de `theme.yaml` peut sortir du contexte CSS/SVG
  et injecter du HTML/JS dans le site et dans l'éditeur. Un thème contrôle déjà les gabarits et
  `topo.js` (donc est du code) ; mais l'aperçu est servi sur la même origine que l'API, si bien que
  tout script du site peut piloter l'API d'écriture. Le contenu du topo lui-même (hors thème) n'a
  pas permis de XSS (voir « Points vérifiés »).
- **Vérification** : la page générée contient le balisage injecté (site) ; éditeur : analyse de code.
- **Correctif** : valider les couleurs (`^#[0-9a-f]{6}$`) et les noms de police au chargement du thème ;
  dans l'éditeur, construire le SVG via `createElementNS`/`setAttribute` ; servir l'aperçu sur un port
  distinct de l'éditeur/API, ou exiger un jeton CSRF sur l'API.

### F11 — Garde CSRF et en-têtes (Faible)
- **Où** : `server.go:193-207`.
- **Constats** : `Origin` étranger → 403, `Origin: null` → 403, `Host` étranger → 403 (DNS rebinding bloqué
  en loopback). Mais une requête sans `Origin` est acceptée (normal pour curl, plus faible face à
  d'anciens navigateurs) ; la comparaison est un suffixe (`HasSuffix(o, "//"+Host)`) et non une égalité ;
  `/api/sector` accepte `text/plain` ; `/edit` n'a ni `X-Frame-Options` ni `frame-ancestors` (cadrage
  possible) ; pas de `X-Content-Type-Options: nosniff`.
- **Correctif** : exiger `Origin` égal à `http://`+Host (ou `Sec-Fetch-Site: same-origin`) sur toute
  méthode non sûre ; exiger `Content-Type: application/json` sur les routes JSON ; ajouter
  `X-Frame-Options: DENY`, `Content-Security-Policy: frame-ancestors 'none'`, `nosniff`.

### F12 — `//` non échappé dans `mdtypst` (Faible)
- **Où** : `internal/mdtypst/mdtypst.go:28-33` (la lecture du caractère suivant ne sert pas, car `convert`
  appelle `Escape` caractère par caractère, ligne 196).
- **Description** : `a // b`, `\/\/`, `foohttp://…` produisent `//` brut → commentaire Typst jusqu'à la
  fin de la ligne → crochet non fermé et échec de `eval`, donc pas de PDF (ou texte tronqué).
- **Vérification** : reproduit avec typst 0.15.1 (« unclosed delimiter »). Aucune injection de code
  trouvée : `#`, `$`, `@`, `<`, `[`, `\`… sont échappés ; liens et `raw` passent par `String()`.
  Une vingtaine de charges ont été compilées sans exécution.
- **Correctif** : dans `convert`, échapper `/` quand le caractère précédent émis ou le suivant est `/`
  ou `*` (passer le contexte à `Escape`), ou toujours émettre `\/`.

### F13 — Course sur le nom de fichier à l'upload (Faible, analyse)
- **Où** : `api.go:493-499` (`Stat` pour trouver un nom libre) puis `api.go:525` (`os.Rename`, qui écrase).
- **Description** : deux uploads simultanés du même nom aboutissent au même fichier ; le premier est écrasé.
- **Correctif** : réserver le nom avec `os.OpenFile(..., O_CREATE|O_EXCL)` ou `os.Link(tmp, dst)`, qui échoue si `dst` existe.

### F14 — Permissions du `.bak` (Faible, analyse)
- **Où** : `save.go:131`. Le `.bak` est toujours en 0644 alors que le fichier principal garde son mode
  (`save.go:151-157`) : un secteur en 0600 voit sa copie devenir lisible par tous.
- **Correctif** : reprendre le mode du fichier d'origine (intégré au correctif F01).

### F15 — Taskfile (Faible, analyse)
- `publish:pages` (`Taskfile.yml:215-238`) : `git push -f` vers l'URL du remote **du dépôt de l'outil**
  (`git remote get-url` lancé depuis `ROOT_DIR`), quel que soit `TOPO`, sans contrôle que `PAGES_BRANCH`
  n'est pas `main`/`master` ; l'URL (qui peut contenir un jeton) est affichée.
- `publish:rsync` (`:240-246`) : `--delete` vers `DEST` sans vérification ni `--dry-run` préalable.
- Variables interpolées sans guillemets dans le shell (`TOPO`, `OUT`, `DEST`, `DIR`, `NAME` entre `"…"`) :
  risque de casse sur des chemins avec espaces (valeurs fournies par l'utilisateur lui-même).
- `vuln` : `govulncheck@latest` non épinglé.
- `release` : `VERSION` validée par une expression régulière (correct).
- **Correctif** : refuser `PAGES_BRANCH` ∈ {main, master}, demander confirmation et prendre le remote
  du dépôt du topo (`git -C {{.TOPO}}`), masquer les identifiants dans l'URL ; `rsync -n` puis
  confirmation ; guillemets autour des variables ; épingler la version de govulncheck.

### F16 — Schémas de lien dans le PDF (Info)
`mdtypst` transmet toute URL à `#link(...)` (`file:`, `smb:`, `javascript:`). Le site, lui, est filtré
par goldmark. Recommandation : liste blanche `http`, `https`, `mailto` dans `convert`.

### F17 — Cache d'images (Info)
`imgproc.go:28-31` : clé = sha1(chemin|mtime|taille|largeur|qualité) tronquée à 64 bits ; un fichier
remplacé à mtime et taille identiques sert une variante périmée. `writeJPEG` crée `path+".tmp"` (nom
prévisible, `os.Create` suit les liens) ; sans dossier de cache utilisateur, repli dans
`/tmp/topo/serve-…` (partagé). Clés non prédictibles en pratique. Recommandation : `CreateTemp`, inclure
un hash du contenu, ne pas se replier dans `/tmp`.

### F18 — Typst (Info, non vérifié)
Exécution sans délai maximal (`pdf.go:63`, contexte de fond dans `serve`). Arguments passés sans
shell (pas d'injection de commande) ; `--root` = dossier de sortie, `--ignore-system-fonts`. Un gabarit
de thème peut importer des paquets `@preview` (accès réseau de Typst) : non testé.
Recommandation : `context.WithTimeout`, `--package-path`/`--package-cache-path` vers un dossier vide.

### F19 — Site généré (Info)
Requêtes externes : seulement les liens cliquables OSM (`index.html.tmpl:47`) et Creative Commons ;
polices, CSS, JS et images locaux ; pas de contenu mixte. Une CSP par `<meta>` est faisable :
`default-src 'self'; img-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'none'`,
après avoir retiré `onsubmit="return false"` (`voies.html.tmpl:10`) au profit de `topo.js` (le bloc `<style>`
et les attributs `style=` imposent `'unsafe-inline'` ou des hash). Ajouter
`<meta name="referrer" content="strict-origin">` (ou `no-referrer`) pour les liens sortants.

### F20 — Dépendances (Info)
`gopkg.in/yaml.v3 v3.0.1` (corrige CVE-2022-28948 ; protection contre l'aliasing excessif vérifiée),
`github.com/yuin/goldmark v1.8.7`, `golang.org/x/image v0.48.0` ; transitives : `golang.org/x/sys v0.50.0`,
`golang.org/x/text v0.44.0`, `gopkg.in/check.v1` (tests). Go 1.27.3. goldmark et x/image sont importés
directement mais marqués `// indirect` (`go mod tidy`). `govulncheck` n'est pas installé : son module est
en cache, mais il lui faut la base de vulnérabilités en ligne, donc il n'a **pas** été exécuté (à lancer en CI).

---

## Points vérifiés sans faille

- **DNS rebinding en loopback** : `Host` exact exigé (`localhost`, `127.0.0.1`, `[::1]` + port) ; testé :
  `evil:port`, `127.0.0.1.:port`, `LOCALHOST:port` → 403. Les GET (`/api/*`, `/media`, `/_events`,
  `/topo.pdf`) sont donc protégés contre la lecture depuis une autre origine.
- **CSRF** : POST avec `Origin` étranger ou `null` → 403 ; préflight `OPTIONS` étranger → 403 ; aucun
  en-tête CORS émis ; aucun GET n'a d'effet de bord.
- **Liaison par défaut** sur 127.0.0.1 ; avertissement affiché sinon.
- **`SafeJoin`** (`safepath.go`) : refuse vide, NUL, `\`, chemins absolus, volumes, `..` après
  `Clean`, liens sortants (résolution du plus long préfixe existant). Testé : `..%2f`, `%2e%2e`, `/media/../`
  → 403/404/redirection. Reste une fenêtre TOCTOU face à un attaquant local (hors modèle).
- **Écritures de l'éditeur** : secteur (via `sectorPath` + `SafeJoin`, extension YAML), uploads dans
  `images/` ou `images/refs/` (sous-dossier vérifié, nom slugifié, `CreateTemp` + `Rename`), chemins
  `references[].file` validés par `SafeJoin` ; un secteur lié hors du topo n'est pas modifiable.
- **Upload** : `MaxBytesReader` (41 Mo), lecture limitée, format JPEG/PNG vérifié par `DecodeConfig`,
  extension imposée par le format réel, `kind` en liste blanche, mtime vérifiée (hors course F09).
- **Réécriture YAML** : via `yaml.Node` (clés fixes, valeurs typées `!!str`, aucune concaténation),
  revalidation stricte avant écriture, écriture atomique `CreateTemp`/`Sync`/`Rename`, mode conservé.
- **YAML bombs** : yaml.v3 refuse l'aliasing excessif (« excessive aliasing ») ; décodage strict `KnownFields`.
- **XSS par le contenu du topo** : `html/template` partout ; goldmark sans HTML brut (« raw HTML omitted »)
  et URL dangereuses vidées (`javascript:`, casse mixte, `data:`, `vbscript:`, `file:`, entités) — testé ;
  attributs `style=` échappés par le contexte CSS ; identifiants de voie et slugs assainis ; page
  d'erreur de construction échappée (`html.EscapeString`) ; éditeur : `textContent`/`esc()` pour les textes,
  coordonnées numériques ; `topo.js` n'utilise pas de puits HTML.
- **Typst** : données transmises uniquement par `data.json` (`json()`), seuls les champs Markdown convertis
  passent par `eval` ; `String()` échappe `\` et `"` ; pas d'injection de code (F12 = DoS seulement).
- **Commandes externes** : `exec.CommandContext` avec arguments séparés, nom de sortie slugifié.
- **Rechargement (SSE)** : messages fixes (`reload`/`error`), lecture impossible depuis une autre origine.
- **`/media`** : extensions d'image seulement, confiné au topo ; `Content-Type` issu de l'extension.
- **Site de l'aperçu** : servi depuis un dossier de cache généré, `SafeJoin` appliqué.
- **Licence / carte** : URL à hôte fixe (creativecommons.org, openstreetmap.org), coordonnées formatées en `%.5f`.
- **Sorties** : `-o` choisi par l'utilisateur, seuls `<o>/site` et `<o>/pdf/img` sont supprimés ;
  fichiers 0644 / dossiers 0755 (adapté à un poste mono-utilisateur).
- **Taskfile `release`** : format de `VERSION` vérifié, arbre propre et tag inexistant exigés.

## Correctifs prioritaires

1. **Ne plus suivre les liens symboliques à l'écriture ni à la suppression** (F01, F02, F06) : ouvrir le
   dossier du topo et le dossier de sortie avec `os.OpenRoot` et y faire toutes les écritures ;
   `.bak` par `CreateTemp`+`Rename` ; recréer `build/pdf`.
2. **Confiner toutes les lectures au topo** (F03, F04, F05) : thème via `os.Root.FS()`, références de
   fichiers résolues par un `SafeJoin` partagé, identifiants de photo validés/slugifiés ; documenter
   qu'un thème est du code.
3. **Limiter les ressources et la concurrence** (F07, F09) : plafond de pixels avant décodage, verrou par
   secteur pour l'enregistrement ; ensuite F08/F11 (jeton ou contrôle `Origin` strict, en-têtes anti-cadrage).


---

## Suivi des correctifs

Tous les correctifs sont dans l'arbre de travail (aucun commit). Socle commun : paquet `internal/safefs` (écritures atomiques via `os.Root`, `.tmp` + renommage, refus des liens à l'écriture/suppression, `Resolve`/`Join` pour le confinement).

| ID | Statut | Correctif | Test |
|---|---|---|---|
| F01 | Corrigé | `writeDoc` écrit `.bak` et le secteur via `safefs` (temp + `Rename` dans un `os.Root` du dossier du secteur) : un lien est remplacé, jamais suivi | `TestSaveDoesNotFollowSymlinkedBak`, `TestSaveReplacesSymlinkedSectorFile` (model), `TestSaveAPIDoesNotFollowBakSymlink` (editor), `TestUploadRefusesSymlinkedImagesDir` |
| F02 | Corrigé | `build/pdf` recréé à chaque génération (`safefs.ResetDir`) ; `data.json`, gabarits, polices (`Theme.Export`), images : `safefs` | `TestPDFWritesDoNotFollowSymlinks`, `TestPDFRefusesSymlinkedOutputDir` |
| F03 | Corrigé | Thème utilisateur lu par `os.OpenRoot(dir).FS()` ; thème hors du topo refusé sans `--allow-external-theme` ; `copyAssets` limité à une liste d'extensions ; README : un thème est du code | `TestThemeOutgoingSymlinkRefused`, `TestExternalThemeNeedsOptIn`, `TestAssetsAllowListAndCSP`, `TestBuildExternalTheme` |
| F04 | Corrigé | Toutes les références passent par `safefs.Resolve` (même sémantique que l'ancien `SafeJoin`, liens résolus) ; erreur de chargement explicite (donc `check`, `build`, `serve`) | `TestLoadRefusesPathsOutsideTopo` |
| F05 | Corrigé | `ValidID` / `ValidSlug` en erreur de `Check` ; renderers PDF et site re-vérifient avant tout nom de fichier | `TestCheckRejectsUnsafePhotoIDs`, `TestPDFRejectsUnsafePhotoID` |
| F06 | Corrigé | `safefs.CheckOutputDir` (chaque composant sous le topo, `-o`, `.cache`, `site`, `pdf`) + `ResetDir` ne supprime jamais un lien | `TestBuildRefusesSymlinkedBuildDir`, `TestBuildRefusesSymlinkedOutputs`, `TestSiteRefusesSymlinkedOutput`, `TestSiteOutputDropsInnerSymlinks` |
| F07 | Corrigé | `imgproc.Probe`/`CheckConfig` (80 Mpx, 20 000 px) avant tout décodage : chargement, génération, envoi photo et référence (413) | `TestDecompressionBombRejected`, `TestLoadRefusesHugeImage`, `TestUploadDecompressionBomb` |
| F08 | Corrigé | Contrôle `Host` toujours actif (liste vide = tout refusé) ; hors loopback : jeton aléatoire, cookie HttpOnly SameSite=Strict, exigé sur toute requête (SSE, médias) ; `--allow-host` | `TestNonLoopbackNeedsToken`, `TestAllowedHostsAlwaysOn` |
| F09 | Corrigé | Verrou par secteur (serveur et `model`) ; mtime strictement croissante à chaque écriture (horloge grossière) | `TestConcurrentSavesExactlyOneSucceeds`, `TestSaveAlwaysChangesMTime`, `TestConcurrentSaveAPI` |
| F10 | Corrigé | Couleurs (`^#[0-9a-f]{6}([0-9a-f]{2})?$`), polices, noms de bande validés au chargement ; `edit.js` construit le SVG par `createElementNS`/`setAttribute`/`textContent` (plus d'`innerHTML`) ; CSS du thème servi en fichier | `TestThemeValueValidation` ; vérifié en navigateur (voir ci-dessous) |
| F11 | Corrigé | `Origin` strictement égale à `http://`+Host (absente refusée sauf `Sec-Fetch-Site: same-origin`), JSON exigé (415), `nosniff`, `X-Frame-Options: DENY`, `frame-ancestors 'none'`, `Referrer-Policy`, CSP éditeur sans inline ; rechargement via `/_reload.js` | `TestOriginStrict`, `TestSecurityHeaders`, `TestPreviewHasNoInlineScript` |
| F12 | Corrigé | `//` et `/*` échappés dans `convert` (y compris `\/\/`) | `TestNoTypstComments` |
| F13 | Corrigé | Nom réservé par `O_EXCL` (`safefs.Reserve`, suffixes -2, -3…), sous verrou du secteur | `TestReserveUnique`, `TestConcurrentUploadsDistinctNames` |
| F14 | Corrigé | `.bak` reprend le mode du secteur | `TestSaveDoesNotFollowSymlinkedBak` (0600) |
| F15 | Corrigé | `publish:pages` : branche ≠ main/master/HEAD, `prompt:`, remote du dépôt du topo, URL jamais affichée, variables via `shellQuote` ; `publish:rsync` : refus de `/`, vide, dossiers personnels, `--delete-after`, `prompt:` ; `vuln` épinglé à v1.10.0. Pas de `-n` préalable (confirmation seule) | Vérifié par `task` (préconditions refusent main, `/`, `host:`, `/home/x`) |
| F16 | Corrigé | Liste blanche http/https/mailto (`internal/urlpolicy`) dans `mdtypst` et dans goldmark (transformateur AST) | `TestLinkSchemes` (mdtypst), `TestMarkdownLinkSchemes` (site) |
| F17 | Corrigé | Clé = sha256 du contenu (mémorisé par mtime+taille) ; cache écrit par `safefs`, liens du cache non lus ; plus de repli `/tmp` (sinon `<topo>/build/.cache/serve`) | `TestCacheKeyFollowsContent`, `TestCacheDoesNotFollowSymlinks`, `TestCacheDirNotSymlink` |
| F18 | Atténué | Délai maximal (5 min, `--typst-timeout`, `TOPO_TYPST_TIMEOUT`), `--package-path`/`--package-cache-path` vers des dossiers vides. Typst 0.15.1 n'a pas d'option hors ligne : le réseau est coupé par des variables de proxy factices (au mieux) | Pas de test automatique (dépend de typst) |
| F19 | Corrigé | CSP en `<meta>` + `referrer no-referrer` injectés dans chaque page ; plus de script en ligne (`onsubmit` déplacé dans `topo.js`, CSS du thème en `assets/theme.css`) ; lien OSM `noopener noreferrer`. `style-src` garde `'unsafe-inline'` : des dizaines d'attributs `style=` de position par page ; des classes générées casseraient les thèmes ; sans script permis, le risque est faible et les valeurs sont validées | `TestAssetsAllowListAndCSP` ; console du navigateur sans violation |
| F20 | Accepté | `govulncheck` non installé : non exécuté (pas de téléchargement). Dépendances inchangées | — |

Vérifications d'ensemble : `go build`, `go vet`, `golangci-lint run`, `go test -race ./...` propres ; `topo build examples/bouilland` donne 8 pages PDF (comme avant) ; `topo serve` sur une copie, dans Chromium headless (CDP) : page du site, recherche, chargement d'un secteur, ajout d'un point, enregistrement (`.bak` créé), envoi d'une photo, import d'une référence affichée, aucune violation CSP en console (seul un 404 sur `favicon.ico`, sans lien avec la CSP).
