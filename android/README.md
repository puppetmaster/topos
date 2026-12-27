# Croquis sur Android

L'éditeur de topos sur votre téléphone ou votre tablette, pour corriger un topo au pied de la falaise ou tracer les
voies au stylet. Tout est dans l'application, y compris Typst pour le PDF et git pour la sauvegarde : pas besoin de
Termux.

Il faut un appareil **arm64** (presque tous les téléphones et tablettes récents) avec **Android 11** ou plus.

## Installer

Téléchargez `croquis-vX.Y.Z-android-arm64.apk` sur la [page des versions](https://github.com/puppetmaster/topos/releases),
ouvrez-le sur l'appareil et acceptez l'installation d'applications de cette source.

## Utiliser

1. Au premier lancement, Android demande l'**accès à tous les fichiers**. Croquis range vos topos dans un dossier
   ordinaire du téléphone : les autres applications y ont accès aussi (sauvegarde, partage, git dans Termux).
2. Choisissez le **dossier de vos topos**, par exemple `Documents/topos`. S'il est vide, Croquis y crée un premier topo.
   Le menu **Mes topos**, en haut à gauche de l'éditeur, liste les topos de ce dossier, passe de l'un à l'autre et en
   crée de nouveaux (« Nouveau topo », « Nouvelle bibliothèque »), rangés dedans d'après leur titre.
3. Le bouton **Retour** défait d'abord ce qui est ouvert dans l'éditeur, une étape à la fois (menu, boîte de dialogue,
   panneau, tracé en cours, sélection, plein écran), puis revient à la page précédente. Tout en haut, il propose de
   changer de dossier des topos ou de quitter. Quitter arrête l'éditeur proprement, sans rien perdre.
4. Sur un téléphone, au pied de la falaise, ouvrez un secteur et touchez **Terrain** : la photo se prend directement
   (l'original reste dans la galerie, dossier `Croquis`), et chaque voie se trace d'un glissement du doigt. Voir
   [Tracer sur le terrain](../docs/guide/editeur.md#tracer-sur-le-terrain).
5. Sur une tablette avec stylet, ouvrez un secteur en **plein écran** (bouton, ou `E`) : le doigt déplace et zoome la
   photo, le stylet trace. Voir [Au doigt et au stylet](../docs/guide/editeur.md#au-doigt-et-au-stylet) dans le guide
   de l'éditeur.

Les PDF et autres fichiers téléchargés depuis l'éditeur arrivent dans **Téléchargements**.

Tant que l'éditeur tourne, une notification **« Croquis est ouvert »** reste affichée : elle empêche Android de fermer
l'application quand elle passe en arrière-plan (connexion à GitHub ou Codeberg dans le navigateur, par exemple).
Retour › Quitter, ou fermer Croquis depuis les applications récentes, arrête l'éditeur proprement. Si Croquis s'est arrêté
sur une erreur, le détail s'affiche au lancement suivant, à copier pour le signaler.

Si vous aviez choisi un topo ou une bibliothèque avec une version précédente, il s'ouvre comme avant, et le dossier
qui le contient sert de dossier des topos.

« Mes topos › Ouvrir depuis un compte en ligne » récupère un topo sauvegardé dans le dossier des topos ; **Publier**,
l'historique et le travail à plusieurs marchent comme sur l'ordinateur (voir [Publier et
sauvegarder](../docs/guide/publier.md)).

Le site et le PDF ne se construisent pas sur le téléphone, trop juste pour cela : **Publier** envoie vos données, et
GitHub construit le tout en quelques minutes, même si vous fermez Croquis. L'aperçu PDF, le PDF complet et les fichiers
pour l'imprimerie se font sur un ordinateur. Avec un compte Codeberg, l'application sauvegarde vos données ; le site se
publie depuis un ordinateur. L'accueil des autres versions n'existe pas non plus sur Android : le menu « Mes topos » le
remplace.

## Pour les développeurs

### Comment ça marche

- Une application Android ne peut exécuter que ses bibliothèques natives : le programme `topo` (compilé pour
  `android/arm64`, sans cgo) est donc rangé dans l'APK sous le nom `lib/arm64-v8a/libtopo.so`, et Typst (sa version
  officielle `linux-arm64`, statique) sous `libtypst.so`.
- `MainActivity` lance `libtopo.so serve --app --addr 127.0.0.1:0 --root <dossier des topos>` : un port libre, un
  **jeton d'accès exigé** (les autres applications du téléphone peuvent joindre 127.0.0.1), et une ligne
  `TOPO_READY <adresse>` que l'activité lit pour afficher l'éditeur dans une WebView. Arrêt : SIGTERM.
- Changer de topo (menu « Mes topos ») relance l'éditeur dans le même processus, sur le même port et avec le même
  jeton : la page garde son accès. Pas d'accueil (il n'exige pas de jeton) ni de chemin tapé : seuls les dossiers du
  dossier des topos et les récents s'ouvrent.
- **git** (statique, compilé par `scripts/build-git-static.sh`) est rangé sous `libgit.so` et
  `libgit-remote-https.so`. git appelle ses programmes par leur nom : l'activité crée des liens `git` et
  `git-remote-https` dans `files/git-core` (`GIT_EXEC_PATH`, en tête du `PATH`), réunit les certificats du système
  dans `files/cacert.pem` (`GIT_SSL_CAINFO`) et accepte les dépôts du stockage partagé (`safe.directory`).
- **DNS** : topo (Go sans cgo) et git (statique) n'ont pas accès au résolveur d'Android. L'activité écrit les
  serveurs DNS du réseau actif dans `files/dns-servers` (`TOPO_DNS_FILE`) et les tient à jour ; topo s'en sert
  (`internal/sysdns`) et donne à git l'adresse de l'hôte du dépôt toute faite (`http.curloptResolve`).
- L'éditeur appartient au processus de l'application, pas à la fenêtre : Android peut détruire puis recréer
  l'activité sans l'arrêter. `TopoService`, service au premier plan (`specialUse`), garde le processus en vie tant
  que l'éditeur tourne et tient à jour les serveurs DNS. Un plantage est écrit dans `files/crash.txt` (`CrashLog`)
  et montré au lancement suivant.
- Connexion à GitHub ou Codeberg : la page « Autoriser » s'ouvre dans le navigateur, revient à
  <https://puppetmaster.github.io/topos/connexion/> (`vitrine/connexion`), qui rouvre l'application par
  `fr.topos.app://oauth?code=…&state=…`. `MainActivity` transmet cette réponse à `/oauth/callback` de l'éditeur. La
  connexion commencée est gardée dans `files/.config/topo/github-pending.json` : elle aboutit même si Android a fermé
  l'application entre-temps. Pourquoi Android l'a fermée est écrit au journal (Retour › Journal).
- `serve --app` ne construit rien (`Options.Remote`, `internal/editor/publish_remote.go`) : ni page web d'aperçu, ni PDF, ni
  mesure par Typst. « Publier » installe la publication automatique (`github_actions.go`), envoie les données et suit
  la construction par GitHub Actions.
- Le cache des images est dans le cache de l'application (`TOPO_CACHE_DIR`), qu'Android peut vider.
- En arrière-plan, la page est mise en pause et le serveur surveille le dossier moins souvent (toutes les 5 s au lieu
  de 500 ms) : sur le stockage partagé, chaque passage coûte cher.
- **Retour** appelle d'abord `topoBack()` dans la page (`internal/editor/web/common.js`) ; l'activité ne recule que
  s'il n'y a rien à défaire.

### Construire sur la tablette (Termux, arm64)

Sans Gradle ni SDK complet, en une trentaine de secondes :

```sh
pkg install golang openjdk-17 aapt2 aapt d8 apksigner
go-task android:install    # APK dans android/dist/, puis l'installateur d'Android
```

Au premier lancement, le script crée la clé de signature dans `~/.config/topo-android/` (`topo.jks` et son mot de
passe). **Sauvegardez-la** : une mise à jour ne s'installe par-dessus que si elle est signée par la même clé. Une fois
pour toutes : `termux-setup-storage` (l'APK est copié dans Téléchargements pour l'installateur), et autorisez Termux à
installer des applications quand Android le propose.

### Construire à la main

Il faut Go, un JDK 17, le SDK Android (plateforme 35) et Gradle 8.9 à 8.x (le greffon Android 8.7 ne suit pas
Gradle 9) :

```sh
android/native-libs.sh arm64-v8a     # topo, typst et git dans app/src/main/jniLibs/arm64-v8a/
gradle -p android assembleRelease    # android/app/build/outputs/apk/release/app-release.apk
```

### Vérifié sur chaque PR

Le workflow `android` tourne sur chaque PR (et chaque push sur `main`) qui touche `android/`, le code Go ou les
programmes embarqués :

- **apk** : l'APK arm64 construit comme la release (`assembleRelease`, même clé de signature si le dépôt l'a ; clé de débogage pour une PR venue d'un fork) et le lint Android
  (`lintRelease`, ses erreurs font échouer le job) ; l'APK est dans les artefacts du run (*android-arm64-essai*, 7
  jours), pour l'essayer avant la publication : il s'installe par-dessus la version publiée, réglages et compte
  gardés, et la version suivante par-dessus lui.
- **emulateur** : un APK de débogage x86_64 (construit par le job apk) lancé sur l'émulateur x86_64 d'Android 14
  (les runners Linux ont KVM ; pas l'émulateur arm64). Dans cet APK, topo est compilé pour linux/amd64 (statique, Go refuse android/amd64 sans
  cgo) et git est absent (statique en arm64 seulement). `android/test/test-emulator.sh` vérifie que l'éditeur
  démarre (ligne `TOPO_READY`, page de l'éditeur affichée dans la WebView) et que la page revient quand son moteur
  plante (`Page.crash` par DevTools : `onRenderProcessGone` recrée la WebView, sans redémarrer l'application ni
  l'éditeur). Il vérifie aussi que l'application tient en arrière-plan et reçoit le retour d'une connexion, ouverte ou
  fermée. Journal `adb logcat` et captures d'écran dans les artefacts (*android-emulateur*).

Les mêmes essais, sur un émulateur x86_64 local (ou un appareil, avec un APK de son ABI) :

```sh
android/native-libs.sh x86_64
TOPO_ABI=x86_64 gradle -p android assembleDebug
android/test/test-emulator.sh android/app/build/outputs/apk/debug/app-debug.apk /tmp/android-test
```

Le script réinstalle l'application (ses réglages sont effacés, pas les topos d'un autre dossier) et choisit pour elle
le dossier `Documents/croquis-essai-ci` de l'appareil, propre aux essais et vidé à chaque lancement. Le journal de
l'éditeur (Retour › Journal) est aussi dans `adb logcat -s croquis`.

### Versions publiées et signature

L'APK est construit par le workflow `android-release` : à chaque tag `vX.Y.Z`, il est joint à la version ; on peut
aussi le lancer à la main (onglet *Actions* › *android-release* › *Run workflow*) et récupérer l'APK dans les artefacts.

Sans clé de signature, l'APK est signé avec une clé de débogage qui change à chaque construction : il faut
désinstaller l'application avant d'en installer une nouvelle version (vos topos, dans leur dossier, ne sont pas
touchés). Pour des mises à jour directes, créez une fois une clé :

```sh
keytool -genkeypair -v -keystore topo.jks -alias topo -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 topo.jks    # valeur du secret ANDROID_KEYSTORE_B64
```

puis déclarez dans les secrets du dépôt `ANDROID_KEYSTORE_B64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`
(`topo`) et `ANDROID_KEY_PASSWORD`. Gardez `topo.jks` en lieu sûr, hors du dépôt.

### Connexion à GitHub sans code

À régler une fois, par le propriétaire de l'application OAuth « croquis » (GitHub, Settings › Developer settings ›
OAuth Apps) :

1. **Authorization callback URL** : `https://puppetmaster.github.io/topos/connexion/`. Garder « Enable Device Flow » coché
   et ne pas activer l'expiration des jetons : l'éditeur ne renouvelle pas ceux de GitHub.
2. **Generate a new client secret**, à déclarer dans les secrets du dépôt sous le nom `CROQUIS_GITHUB_CLIENT_SECRET`
   (Settings › Secrets and variables › Actions). Jamais dans le code.

Les workflows `android` et `android-release` le mettent dans l'APK. GitHub l'exige pour échanger le code ; il y est
lisible par qui ouvre l'APK, comme dans toute application installée, et n'ouvre aucun compte (PKCE et `state` lient
chaque réponse à l'appareil qui l'a demandée). Sans ce secret, l'application se connecte par code.

Avant de construire, `android/check-secret.sh` demande à GitHub si cette clé va avec l'identifiant de `github_api.go` ; une clé
refusée arrête la construction.

### git embarqué

git est compilé en statique (musl, arm64) par le workflow `git-static`, lancé à la main (ou au push d'un changement de `scripts/git-release.env`), qui le publie dans la
version `git-static-<version>` du dépôt ; `scripts/fetch-git.sh` le télécharge et vérifie son empreinte. Pour changer
de version de git : modifier `GIT_VERSION` et `GIT_SRC_SHA256` dans `scripts/git-release.env` et vider
`GIT_LINUX_ARM64_SHA256` ; le workflow se lance alors au push, compile, essaie git sans DNS ni git installé, publie ;
reporter alors l'empreinte qu'il affiche dans `GIT_LINUX_ARM64_SHA256`. Une archive publiée n'est jamais remplacée. git est sous licence GPL v2 : sa licence est
dans l'APK (`git-COPYING.txt`) et la version publiée indique ses sources.
