# Contre-audit des correctifs de sécurité — `topo`

Date : 2026-11-24. Base : arbre de travail non commité (`git diff` sur HEAD) décrit dans
« Suivi des correctifs » de `docs/audit-securite-2026-11-23.md`. Dépôt en **lecture seule** : rien n'y
a été modifié. Tests dynamiques dans `…/scratchpad/reaudit/` sur des copies de `examples/bouilland`
(`t/`, `pub/`), victimes factices dans `victim/`. Binaire construit depuis le dépôt
(`go build -o reaudit/topo ./cmd/topo`). Typst 0.15.1, Go 1.27.3, go-task 3.45.5, Linux (ext4,
sensible à la casse). Tous les processus lancés (3 `topo serve`, typst) ont été arrêtés.

Scripts et outils de test : `poc/lib.sh` (topo hostile + victimes), `poc/ns.sh` (écoute non-loopback
dans un espace de noms réseau isolé `unshare -rn`, interface factice 10.99.0.1 : rien n'a été exposé
sur le réseau réel), `gen/` (PNG/JPEG piégés), `rss/` (mesure de la mémoire de pointe), `fuzz/`
(fuzz mdtypst + `typst compile`).

## 1. Vérification des constats F01–F20

| ID | Statut vérifié | Preuve (PoC rejoué sur le code corrigé) |
|---|---|---|
| F01 | **Corrigé** | `sectors/01-….yaml.bak` → lien vers `victim/file` ; `POST /api/sector/les-enfants-rois` → 200, `victim/file` = `ORIGINAL`, le `.bak` est devenu un fichier régulier. Variante **lien physique** (`ln victim/hl …02-td-moins.yaml.bak`) : 200, `victim/hl` intact, nombre de liens du `.bak` passé de 2 à 1 (remplacé par renommage). |
| F02 | **Corrigé** | `build/pdf/data.json` et `build/pdf/topo.typ` liens vers `victim/file` ; `topo build --pdf` réussit, `victim/file` intact (`build/pdf` recréé par `ResetDir`). |
| F03 | **Corrigé** | Thème `th/` dans le topo : `web/assets/leak.css`, `typst/leak.typ`, `fonts/x.ttf` liens sortants → « path escapes from parent » (échec, rien copié) ; `web/assets` lien de dossier sortant → refusé ; `th` lien vers l'extérieur, `theme: <absolu>`, `theme: ../victim` → « thème refusé : hors du dossier du topo ». Liste blanche : `a.css.html`, `c`, `d.html`, `e.map`, `.htaccess`, `f.css.` non publiés ; `b.JS`, `noext.SVG` publiés (extension en minuscules autorisée, comportement voulu). |
| F04 | **Corrigé** | `intro:` en `../`, absolu, lien de fichier, lien de dossier, chaîne de liens (intérieur → extérieur), antislashs ; `sectors: [../victim/ext.yaml]` ; photo `../../victim/p.jpg` ; `cover` lien sortant ; dossier `sectors` lien sortant → tous refusés au chargement (« sort du dossier du topo »), aucun secret dans `build/`. |
| F05 | **Corrigé** | `id: ../../../x` → erreur de `topo check` et refus de `build`. |
| F06 | **Corrigé** | `build`, `build/site`, `build/pdf`, `build/.cache`, `build/.cache/img` liens vers `victim/` → « lien symbolique refusé (dossier de sortie) », victime intacte. Liens **à l'intérieur** de `build/site` (`assets/style.css`, `secteurs/`) → supprimés sans être suivis. Voir toutefois **N01** (`-o`). |
| F07 | **Partiellement corrigé** | PNG 20000×20000 (1,1 Mo) → refusé au chargement (14 ms, 18 Mo) et à l'envoi (413). Usurpation d'en-tête : PNG à IHDR 10×10 puis second IHDR géant → `png: chunk out of order` ; JPEG à deux SOF (16×16 puis 20000×20000) → `multiple SOF markers` (les décodeurs de la bibliothèque standard ne relisent pas les dimensions ; seuls JPEG et PNG sont enregistrés, pas de GIF/WebP/BMP). **Mais** le plafond est en pixels, pas en octets : voir **N02** (614 Ko → 2,1 Go). |
| F08 | **Corrigé** | Écoute sur 10.99.0.1 (espace de noms isolé) : sans jeton, `/`, `/api/topo`, `/media/…`, `/topo.pdf`, `/_events`, `/_reload.js`, `/edit` → 403 ; mauvais jeton → 403 ; `?token=` sur GET → 303 + `Set-Cookie: topo_token=…; Path=/; HttpOnly; SameSite=Strict` puis 200 ; jeton en paramètre sur POST → 403 ; cookie valide + `Host: evil.com:18732` → 403 ; cookie + `Host` sans port → 403 ; comparaison `subtle.ConstantTimeCompare`. |
| F09 | **Corrigé** | 8 enregistrements simultanés avec la même mtime → `409 ×7, 200 ×1`. |
| F10 | **Partiellement corrigé** | Validation : `accent: "red;}</style><script>…"`, `#fff;x` (texte de bande), nom de bande `x</style>`, police `A'; } body{…}`, police avec U+2028 → tous refusés. `edit.js`/`align.js`/`topo.js` : aucun `innerHTML`/`outerHTML`/`insertAdjacentHTML`/`document.write`/`eval`/gestionnaire en ligne (grep) ; styles par CSSOM. **Reste** : l'aperçu et l'API d'écriture partagent toujours la même origine (correctif « port distinct ou jeton CSRF » non appliqué) → **N03**. |
| F11 | **Corrigé** | Sans `Origin` → 403 ; `Origin: null`, étrangère, suffixe `evil.127.0.0.1`, `https://`, barre finale, `localhost` vs `127.0.0.1` → 403 ; `Sec-Fetch-Site: same-origin` sans `Origin` → accepté (choix documenté) ; `text/plain` → 415. En-têtes présents partout : `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `frame-ancestors 'none'`. |
| F12 | **Corrigé** | Fuzz : 3 × 6 000 chaînes aléatoires (fragments `#`, `$`, `]`, `\`, `//`, `/*`, `*/`, `@`, `<`, accents graves, `#panic("PWN")`, `#{…}`, `$…$`, liens, autoliens, `\/\/`, CRLF, tabulations…), en `Inline` **et** `Blocks`, compilées par `typst compile` via `eval(…, mode: "markup")` : **0 échec de compilation, 0 exécution** (aucun message `PWN`). |
| F13 | **Corrigé** | 4 envois simultanés de `same.jpg` → `same.jpg`, `same-2.jpg`, `same-3.jpg`, `same-4.jpg`, aucun écrasé. |
| F14 | **Corrigé** | Secteur en 0600 : après enregistrement, secteur et `.bak` en 0600. |
| F15 | **Partiellement corrigé** | `PAGES_BRANCH=main` → refusé ; `refs/heads/main`, `heads/main`, `Main` → poussés sur `refs/heads/refs/heads/main`, `refs/heads/heads/main`, `refs/heads/Main` d'un dépôt nu local : `main` reste intact (garde efficace). Remote pris dans le dépôt du topo, URL non affichée, `vuln` épinglé. **Restes** : garde `publish:rsync` contournable par des chemins non normalisés, interpolation non quotée dans la précondition et les tâches `topo:*` → **N04** ; remote du topo non affiché → **N05**. |
| F16 | **Corrigé** | Site : `JaVaScRiPt:`, ` javascript:`, `&#106;avascript:`, `java&#x09;script:`, `javascript&colon;`, `data:`, `vbscript:`, `file:`, `%6Aavascript:`, `<javascript:…>` (destination et autolien), lien de référence `[r1]: javascript:` → texte seul ; `http://a"onmouseover="x` → `href` échappé (`%22`). PDF (`data.json`) : seuls `#link("http…")` et `#link("mailto:…")` présents. Effet de bord fonctionnel : **N07**. |
| F17 | **Corrigé** | Variante du cache remplacée par un lien vers un JPEG secret → non lue (`Lstat`), régénérée, secret absent du site. Source modifiée à taille et mtime identiques → nouvelle clé (16 → 17 entrées) dans un nouveau processus. Plus de repli `/tmp` (`UserCacheDir`, sinon `<topo>/build/.cache/serve` contrôlé). Reste (Info) : dans un `serve` de longue durée, le hash est mémorisé par chemin + mtime + taille. |
| F18 | **Atténué (vérifié)** | Gabarit de thème à boucle 10¹⁰ : `TOPO_TYPST_TIMEOUT=3s` et `--typst-timeout 2s` → « délai dépassé », processus typst tué (aucun résidu `pgrep`). `#import "@preview/zz-nonexistent…"` → « Connection refused » vers le proxy factice 127.0.0.1:1 (aucun accès réseau ; paquet inexistant choisi pour ne rien télécharger) ; `@local/…` → introuvable (dossier vide) ; `read("/../../etc/hostname")` → hors de `--root`. |
| F19 | **Corrigé** (réserve `style-src 'unsafe-inline'`, assumée) | Pages générées : `<meta http-equiv="Content-Security-Policy">` en tête de `<head>`, `<meta name="referrer" content="no-referrer">`, aucun `<script>` en ligne, aucun `on*=`, aucun `<style>`, aucune `url()` externe dans les CSS ; `onsubmit` remplacé par `preventDefault` dans `topo.js` ; lien OSM `noopener noreferrer`. Aperçu : `/_reload.js` externe (`script-src 'self'` respecté). |
| F20 | **Non vérifiable** | `govulncheck` absent (pas de binaire ; module v1.10.0 en cache mais il lui faut la base en ligne) : **non exécuté**, rien téléchargé. Dépendances inchangées (`go.mod`/`go.sum` sans diff). |

### Qualité des tests de non-régression cités

`go vet ./...` et `go test ./...` passent. Les tests nommés existent tous et rejouent bien l'attaque
(liens vers une victime puis vérification du contenu de la victime) pour F01, F02, F03, F04, F06, F09,
F13, F14, F17. Réserves :
- `TestNoTypstComments` (F12) utilise une heuristique textuelle (`hasComment`), sans compiler avec
  Typst ; le fuzz ci-dessus comble ce manque.
- `TestDecompressionBombRejected` (F07) ne teste que des en-têtes ; aucun test ne borne la mémoire
  d'une image sous le plafond (N02).
- `TestUploadRefusesSymlinkedImagesDir` : dans la fixture, le refus peut venir du chargement du topo
  (références d'images résolues hors du topo) plutôt que de `safefs.Reserve` ; même constat en
  dynamique (500 « cover sort du dossier du topo »). L'assertion « rien écrit dans la cible » reste valable.
- `TestPreviewHasNoInlineScript` vérifie une constante, pas une page servie.
- Aucun test pour `-o` (N01).

## 2. Nouveaux constats

### N01 — `build -o <dossier>` supprime désormais tout `<dossier>/pdf` (Faible)
- **Où** : `internal/render/pdf/pdf.go:49` (`safefs.ResetDir(rc.OutDir)`), appelé avec
  `OutDir = <o>/pdf` (`cmd/topo/main.go:155-184`) ; `safefs.ResetDir` fait `os.RemoveAll(dir)`
  (`internal/safefs/safefs.go:356-372`).
- **Description** : régression introduite par le correctif F02. Avant, seul `<o>/pdf/img` était
  supprimé ; désormais tout `<o>/pdf` est effacé sans avertissement, comme `<o>/site`. `-o` est
  choisi par l'utilisateur, mais un `-o ~/Documents` (ou tout dossier qui contient déjà un `pdf/`)
  efface ce sous-dossier entier, de façon irréversible.
- **Sévérité** : Faible (action de l'utilisateur, pas d'attaquant ; perte de données non réversible,
  aggravée par rapport à l'état audité).
- **PoC (reproduit)** : `victim/pdf/thesis.pdf` créé, `topo build -o victim t` → `thesis.pdf`
  supprimé, `victim/pdf` ne contient plus que la sortie ; `victim/site/keep` aussi supprimé.
- **Correctif** : n'effacer qu'un dossier créé par l'outil : écrire un marqueur (`.topo-output`) à la
  création de `site/` et `pdf/` ; si le dossier existe, n'est pas vide et n'a pas de marqueur, refuser
  avec un message (`--force` pour passer outre). Documenter dans l'aide de `-o` que `site/` et `pdf/`
  sont recréés.

### N02 — Plafond d'image en pixels, pas en mémoire : 614 Ko → 2,1 Go (Faible, reste de F07)
- **Où** : `internal/imgproc/limits.go:15-31` (`MaxPixels = 80 000 000`), décodage
  `internal/imgproc/imgproc.go:149-170` ; envoi `internal/editor/api.go:468-477` (seul `Probe`).
- **Description** : un PNG RGBA 16 bits de 8900×8900 (79,2 Mpx, sous le plafond) est décodé en
  `NRGBA64` (8 octets/pixel ≈ 634 Mo), puis redimensionné en RGBA. Le fichier ne pèse que 614 Ko et
  passe l'envoi de l'éditeur (200). Le coût est bien plus faible qu'avant (3,9 Go pour 400 Mpx) mais
  un topo partagé ou un envoi peut encore pousser chaque génération (et chaque reconstruction de
  `serve`) au-delà de 2 Go.
- **PoC (reproduit)** : `gen png big16.png 8900 8900 16 6 8` ; génération du site avec cette photo :
  mémoire de pointe **2142 Mo** (référence sans elle : 761 Mo ; 20000×4000 en 16 bits : 1353 Mo).
- **Correctif** : budget en octets décodés : `bpp` d'après `cfg.ColorModel` (`RGBA64`/`NRGBA64` = 8,
  `Gray16` = 2, YCbCr ≈ 1,5…) et refus au-delà d'environ 256 Mo ; ou abaisser `MaxPixels` à ~40 Mpx
  pour les PNG 16 bits. Option : rapport taille de fichier / pixels minimal à l'envoi.

### N03 — Aperçu et API d'écriture sur la même origine : un thème du topo pilote l'éditeur (Faible, reste de F10, non reproduit en navigateur)
- **Où** : `internal/editor/server.go:274` (`/` → `handleSite` sur le même `mux` que `/api/*`),
  `server.go:620-666` ; thème dans le topo accepté sans option, `internal/theme/theme.go:123-137` ;
  `.svg` publiés par la liste blanche, `internal/render/site/site.go:55-58`.
- **Description** : le `topo.js` d'un thème (ou un SVG avec `<script>` ouvert directement, servi
  sans CSP de page) s'exécute sur `http://127.0.0.1:<port>`, l'origine de l'API. La CSP
  `script-src 'self'` l'autorise et ses `fetch` portent la bonne `Origin` : il peut lire `/api/topo`,
  `/media/*`, et écrire secteurs et images via `POST /api/sector/*`. Les écritures restent confinées
  au topo (safefs), donc pas d'accès hors du dossier. Le README dit qu'un thème est du code, mais un
  thème livré **dans** un topo partagé est chargé par défaut : le topo partagé contrôle alors l'éditeur.
- **Vérification** : analyse du routage, des en-têtes servis et de la CSP (aucune protection
  d'origine entre aperçu et API) ; pas de PoC en navigateur.
- **Correctif** : servir l'aperçu sur un second écouteur (port distinct = autre origine) ou exiger un
  jeton CSRF (en-tête `X-Topo-Token` lu par `edit.js` dans `/edit`, jamais exposé aux pages du site) ;
  ajouter un en-tête `Content-Security-Policy` HTTP sur les fichiers de l'aperçu (`sandbox` pour
  `.svg`). Optionnel : demander une confirmation pour un thème présent dans le topo.

### N04 — Taskfile : gardes contournables, interpolations non quotées (Info, reste de F15)
- **Où** : `Taskfile.yml:249-254` (garde de `publish:rsync`), `Taskfile.yml:220` et `:241`
  (`PAGES_BRANCH` entre `"…"`), `Taskfile.yml:172-212` (`{{.TOPO}}`, `{{.OUT}}`, `{{.DIR}}`,
  `{{.ADDR}}`, `"{{.NAME}}"` non quotés).
- **Description et PoC (reproduits)** :
  - la logique de la précondition rsync, rejouée telle quelle dans bash (sans lancer rsync), **accepte**
    `//`, `/./`, `/home/x/.`, `/home//x`, `/home/x/..`, `/root/.`, `..`, `../..`, `h:/home/x/.`,
    `h://`, `h:..`, et n'a aucune règle pour `/etc` ou `/usr`. `rsync --delete-after` vers
    `/home/x/.` vide le dossier personnel (la confirmation `prompt:` reste la seule barrière) ;
  - `PAGES_BRANCH='$(touch …/pwned)gh'` : la substitution de commande **s'exécute** dans la
    précondition (fichier créé) ; `PAGES_BRANCH='x" ]] || [[ "'` passe la précondition (le script
    échoue ensuite sur une erreur de syntaxe, rien n'est poussé).
  - Valeurs fournies par l'utilisateur lui-même : pas de frontière de confiance franchie.
- **Correctif** : normaliser avant le test (`realpath -m` en local, `${p%/}`, refus de `.`/`..`
  comme composants) et refuser une liste de dossiers système ; passer les variables par `env:` et
  les lire en `"$PAGES_BRANCH"` (ou `| shellQuote`) dans **toutes** les commandes et préconditions.

### N05 — `publish:pages` pousse vers l'URL lue dans le `.git/config` du topo, sans l'afficher (Info, analyse)
- **Où** : `Taskfile.yml:222`, `:229`, `:240`.
- **Description** : depuis le correctif F15, le remote vient du dépôt du topo. Un topo reçu en zip
  avec son `.git/` choisit donc la destination (`remote.origin.url`, ou `url.<x>.insteadOf`, appliqué
  par `remote get-url`) ; comme l'URL n'est jamais affichée, ni le `prompt:` ni la sortie ne la
  montrent. Impact faible : le site publié est public de toute façon, et les identifiants envoyés
  sont ceux que l'assistant d'identification associe à l'hôte de l'attaquant ; le commit porte
  `user.name`/`user.email` lus dans ce même dépôt.
- **Vérification** : analyse (lecture de `git -C {{.TOPO}} remote get-url` ; le PoC local montre que
  la poussée va bien au remote du dépôt du topo).
- **Correctif** : afficher l'hôte et le chemin de l'URL sans identifiants (`sed -E 's#//[^@/]*@#//#'`)
  dans le `prompt:` ; ou demander `PAGES_URL` explicitement.

### N06 — Redirection ouverte après dépôt du jeton ; cookie non lié au port (Info)
- **Où** : `internal/editor/server.go:347-351`.
- **PoC (reproduit, espace de noms isolé)** : `GET //evil.com/x?token=<valide>` →
  `303 Location: //evil.com/x` (URL relative au protocole, donc vers evil.com). Il faut connaître
  le jeton, donc pas exploitable par un tiers. Le cookie `topo_token` (sans `Max-Age`, sans
  préfixe `__Host-`) est envoyé à tout autre service HTTP du même hôte, quel que soit le port (les
  cookies ne sont pas isolés par port).
- **Correctif** : `path.Clean("/" + strings.TrimLeft(r.URL.Path, "/"))` avant la redirection ; nom
  de cookie incluant le port (`topo_token_8080`).

### N07 — Régressions fonctionnelles et documentation (Info)
- `internal/urlpolicy/urlpolicy.go:18-31` appliqué au site (`internal/render/site/links.go`) : les
  liens **relatifs** (`[x](secteurs/x.html)`), les ancres (`[x](#ancre)`), les liens `//hôte` et les
  adresses e-mail autolinkées (`contact@ex.com`) ne sont plus des liens (vérifié : rendus en texte).
  Proposition : accepter dans le site les URL sans schéma qui ne commencent ni par `//` ni par `\`.
- `internal/theme/theme.go:24` : `#fff` (3 chiffres) est maintenant refusé alors que `parseHex` le
  gère ; développer `#rgb` en `#rrggbb` dans `NormalizeHex`.
- Images Markdown externes (`![x](http://evil/t.png)`) conservées dans le HTML ; bloquées au rendu
  par `img-src 'self'` (pas de fuite), mais l'image apparaît cassée.
- Un envoi passe `DecodeConfig` mais peut ne pas se décoder (PNG à IHDR dupliqué accepté en 200) :
  ajouté comme photo, il fait échouer les générations suivantes (comportement antérieur inchangé).
- `README.md:44` dit encore « sans authentification (ne pas exposer sur un réseau) », alors que
  `README.md:127` décrit le jeton.
- Hors sécurité : le diff modifie aussi `examples/bouilland/sectors/*.yaml` (une illustration
  supprimée, une voie ajoutée) et un `serve.pid` traîne à la racine : à vérifier avant commit.

### N08 — Windows : noms de périphériques réservés acceptés par `Resolve`/`Join` (Info, non vérifié)
- **Où** : `internal/safefs/safefs.go:36-46` et `:82-86` (pas de `filepath.IsLocal`, contrairement à `local()`).
- **Description** : sous Windows, `intro: CON` ou `NUL.md` passerait le confinement ; lire `CON`
  bloquerait sur la console. Déni de service local, Windows seulement. Non testé (Linux uniquement).
- **Correctif** : ajouter `filepath.IsLocal(filepath.FromSlash(rel))` dans `Join` et `Resolve`.

## 3. Points vérifiés sans faille

- **Écritures hors safefs** (grep exhaustif de `os.WriteFile|Create|CreateTemp|RemoveAll|Remove|Rename|MkdirAll|Mkdir|OpenFile|Symlink|Link|Chmod|Chtimes` hors tests et hors `safefs`) : il ne reste que `cmd/topo/main.go:168`
  (`MkdirAll(outDir)` après `CheckOutputDir`), `internal/editor/server.go:127` (dossier de cache
  utilisateur) et `server.go:424/433` (`RemoveAll` de `site-N` dans le cache, chemin non dérivé du
  topo ; `os.RemoveAll` supprime un lien sans le suivre). Toutes les écritures dérivées du topo ou de
  la sortie passent par `os.Root` + temporaire + renommage. Les lectures (`os.ReadFile`, `os.Open`)
  portent sur des chemins validés par `safefs.Resolve`/`Join`.
- **Liens physiques** : impossibles à livrer vers l'extérieur par git, zip ou tar (GNU tar retire les
  `../` des cibles) ; en écriture, ils sont remplacés par renommage (vérifié, F01).
- **TOCTOU** `Resolve` → ouverture, `ProbeFile` → `Decode`, `SafeJoin` → `ServeFile` : fenêtre
  réelle mais exploitable seulement par un attaquant local actif pendant l'exécution (hors modèle). Les
  écritures, elles, sont confinées par `os.Root` au moment même de l'appel système.
- **Lexical contre réel** : `Clean` lexical (`lien/../x`) est appliqué au chemin vérifié comme au
  chemin utilisé : pas d'écart exploitable.
- **Casse** : `Within` compare des chemins réels ; sur un système insensible à la casse, un écart de
  casse ne peut que provoquer un refus (échec sûr). Analyse seulement.
- **`-o` et cache** : `-o` hors topo → seul le dernier composant est contrôlé, puis `.cache`,
  `.cache/img`, `site`, `pdf` sous `-o` (tous testés en lien → refusés). `-o` qui traverse un lien
  sous le topo → refusé.
- **`/media`, aperçu** : `..`, `%2f`, `%2e%2e`, `%00`, lien de fichier ou de dossier sortant → 403/404/307 ;
  extensions d'image seulement ; `nosniff`.
- **Host** : `evil`, `127.0.0.1.`, `LOCALHOST`, `localhost.`, `[0:0:0:0:0:0:0:1]`, `127.1`,
  `2130706433`, `[::ffff:127.0.0.1]`, sans port → 403 ; `[::1]:port` et `127.0.0.1:port` → 200.
- **CSP de l'éditeur** (en-tête HTTP) : `script-src 'self'; style-src 'self'`, sans `unsafe-*` ;
  `edit.html` sans script ni style en ligne (icône en `data:` autorisée par `img-src`) ;
  styles posés par CSSOM (`Object.assign(el.style…)`, autorisé par la CSP) ; SVG construit par
  `createElementNS`/`setAttribute`/`textContent` ; URL de couverture échappée (`urlEscape`).
- **Script de rechargement** : `/_reload.js` (EventSource vers `/_events`, `connect-src 'self'`),
  aucun script en ligne injecté ; page d'erreur de construction échappée.
- **Jeton** : 128 bits aléatoires, comparaison à temps constant, retiré de l'URL par redirection 303,
  `Referrer-Policy: no-referrer` sur toutes les réponses, aucune journalisation des requêtes ; cookie
  `HttpOnly; SameSite=Strict` ; exigé sur SSE, médias, PDF, script de rechargement.
- **Typst** : arguments sans shell ; `--root` = dossier de sortie ; paquets locaux et cache vides ;
  gabarits aplatis par `filepath.Base` (un thème ne peut pas peupler `.packages/`) ; délai respecté.
- **mdtypst** : aucune injection ni commentaire sur 36 000 entrées compilées ; `String()` échappe
  `\`, `"`, retours ligne.
- **Fonctionnel** : `topo check` et `topo build examples/bouilland` (copie) → PDF + site ; dans
  l'éditeur, enregistrement (`.bak` créé), envoi de photo (id `ma-photo` ajouté au YAML), envoi de
  référence puis enregistrement de la référence → 200 ; référence hors du topo → 400 ; `/edit`,
  `/edit/<slug>`, `/_edit/*.js|css`, pages de l'aperçu, `assets/theme.css` → 200. `go vet` et
  `go test ./...` passent.

## Verdict

Les constats d'intégrité sévères (F01–F06) sont corrigés et ont résisté à toutes les variantes
essayées (liens de fichier, de dossier, en chaîne, liens physiques, sorties). F08, F09, F11–F14, F16,
F17 et F19 sont corrigés ; F18 est atténué comme annoncé. Trois constats restent partiels : F07
(plafond en pixels, N02), F10 (même origine pour l'aperçu et l'API, N03) et F15 (gardes du Taskfile,
N04). Le seul nouveau problème à corriger avant commit est **N01** (`-o` efface tout `pdf/`), une
régression du correctif F02. Les autres nouveaux constats sont de niveau Info.

## Suivi des correctifs (N01–N08)

Tous les correctifs sont dans l'arbre de travail (aucun commit).

| ID | Statut | Correctif | Test |
|---|---|---|---|
| N01 | Corrigé | `safefs.ResetDir` ne vide plus qu'un dossier créé par topo : marqueur `.topo-output` posé à la création de `site/` et `pdf/` ; dossier non vide sans marqueur → refus (`ErrNotOwned`, message français : choisir un dossier neuf). `safefs.Adopt` marque les sorties d'une version antérieure : seulement pour `<topo>/build` (défaut ou donné par `-o`, comme le fait le Taskfile) et le cache de `serve`. Aide de `-o` mise à jour. Les fichiers de premier niveau et les autres dossiers de `-o` ne sont jamais touchés | `TestBuildOutputKeepsForeignFiles` (`pdf/thesis.pdf`, `site/other.html`, `notes.txt` survivent à 4 générations refusées), `TestBuildOutputKeepsTopLevelFiles` (2 générations, `site/` recréé), `TestBuildDefaultDirRebuilds` (cmd/topo) ; `TestSiteOutputDropsInnerSymlinks`, `TestPDFWritesDoNotFollowSymlinks` adaptés |
| N02 | Corrigé | `imgproc.CheckConfig` (point central : chargement, génération, envois photo et référence) borne aussi la mémoire décodée estimée (`EstimateDecodeBytes` : largeur × hauteur × octets par pixel d'après `ColorModel`, RGBA64/NRGBA64 = 8) à 512 Mo ; message français invitant à enregistrer en 8 bits ; envoi → 413 | `TestDecodeMemoryCap` (PNG 16 bits 8900×8000 refusé, même taille en 8 bits accepté, estimation par modèle), `TestUploadRefusesHugeMemoryImage` (editor) |
| N03 | Corrigé | Deux écouteurs : l'éditeur et son API sur `--addr`, l'aperçu (site, JS du thème, `/_events`, `/_reload.js`, `/topo.pdf`, lecture seule) sur le port suivant ou un port libre ; autre origine, donc l'`Origin` d'une requête d'écriture issue de l'aperçu est refusée. Liens « Aperçu » de l'éditeur (`previewPort` dans `/api/topo`) et lien « Éditer » du script de rechargement mis à jour ; `Host`, jeton et cookies gérés pour les deux écouteurs (`Options.Ready` reçoit les deux adresses) | `TestPreviewOriginCannotWrite`, `TestServeUsesTwoOrigins`, `TestNonLoopbackNeedsToken`, `TestSecurityHeaders` ; navigateur : voir ci-dessous |
| N04 | Corrigé | `publish:rsync` : refuse vide, `/`, `//`, tout chemin se normalisant à `/`, dossiers système de premier niveau (`/etc`, `/usr`, `/var`, `/home`, `/root`…), dossiers personnels (`/home/x`, `~`, `$HOME` après `realpath`), composants `.`/`..`, `-…`, `rsync://`, `::` ; variables via `env:` (`TK_*`) et `"$TK_…"` dans toutes les commandes et préconditions ; `PAGES_BRANCH` validé par `^[A-Za-z0-9._/-]+$` + `git check-ref-format`, jamais main/master/HEAD (casse ignorée), `refs/…` | Rejeu des PoC dans un Taskfile jetable (préconditions réelles, commandes remplacées) : 44 entrées dont `//`, `/home/x/.`, `h:..`, `$(touch …)` (traité comme nom littéral, rien exécuté) ; `PAGES_BRANCH='$(touch …)gh'` et `x" ]] \|\| [[ "` refusés |
| N05 | Corrigé | `publish:pages` : `PAGES_REMOTE` obligatoire (nom de remote, pas une URL), lu dans le dépôt du PROJET (`git -C {{.ROOT_DIR}}`), jamais celui du topo ; l'URL est affichée sans identifiants (`schéma://hôte/chemin`, `git@h:p` → `ssh://h/p`) dans le `prompt:` | Rejeu dans un dépôt jetable : `origin` (`https://user:…@`) → `https://example.com/org/site.git`, `pw` → `ssh://host.org:2222/x/y.git`, remote absent / URL / `PAGES_REMOTE` manquant refusés |
| N06 | Corrigé | Redirection après dépôt du jeton : `safeRedirectPath` (un seul `/` initial, ni `//`, ni `\`, ni contrôle, nettoyé, défaut `/`) ; cookie `topo_token_<port>` (HttpOnly, SameSite=Strict, Path=/), posé pour les ports éditeur et aperçu ; ancien nom et cookie d'un autre port refusés | `TestTokenRedirectIsSameOrigin`, `TestSafeRedirectPath`, `TestNonLoopbackNeedsToken` |
| N07 | Corrigé | Site : `urlpolicy.AllowedSite` accepte liens relatifs, `#ancres`, chemins nus et adresses e-mail autolinkées ; une URL à schéma doit être http/https/mailto ; refusés : `//hôte`, antislash, schémas dangereux, y compris entités (`&#106;`, `&colon;`, `&Tab;`), `%6A…:`, espaces et contrôles intérieurs. PDF (`mdtypst`) : inchangé, un lien relatif reste du texte (documenté dans le code et le README). `NormalizeHex` développe `#rgb`. README ligne 44 corrigée | `TestAllowedSite`, `TestAllowedAbsoluteOnly`, `TestMarkdownLinkSchemes` (site), `TestLinkSchemes` (mdtypst), `TestNormalizeHex`, `TestThemeValueValidation` |
| N08 | Corrigé | `safefs.Join` et `Resolve` refusent (toutes plateformes) CON, PRN, AUX, NUL, CONIN$, CONOUT$, COM1–9, LPT1–9 (et ¹²³), avec n'importe quelle extension, casse ignorée, et les composants terminés par un point ou une espace (`ErrReserved`) | `TestReservedNamesRefused` |
| Tests faibles | Corrigé | F12 : le test compile désormais réellement avec typst (`typst query`, ignoré si typst absent) : aucune entrée ne casse la compilation ni n'avale la suite de la ligne, aucune exécution | `TestNoTypstCommentsCompiled` ; `-o` : tests N01 |

Non traité, sans changement : images Markdown externes (cassées par `img-src 'self'`, Info), PNG à IHDR dupliqué accepté à l'envoi (Info, comportement antérieur). Un thème présent dans le topo reste chargé par défaut (l'isolation par origine limite sa portée, elle ne l'empêche pas de s'exécuter).

Vérifications : `go build ./... && go vet ./... && go test -race ./... && golangci-lint run ./...` propres ; `task ci` passe ; `topo build examples/bouilland` donne un PDF de 8 pages et le site (le dossier `build/` existant, sans marqueur, est adopté) ; `topo serve` sur une copie de `bouilland` (hors `examples/`), Chromium headless (CDP) : éditeur chargé, ajout de 2 points, enregistrement (`.bak` créé), lien « Aperçu » vers le port de l'aperçu, page ouverte sur son origine, lien « Éditer » vers le port de l'éditeur, `fetch` GET/POST de l'aperçu vers l'API de l'éditeur bloqués, rechargement automatique après modification d'un fichier, aucune erreur de console ni violation CSP hors celles provoquées volontairement par ces `fetch`.
