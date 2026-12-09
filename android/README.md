# Application Android de topo

L'éditeur de topos (`topo serve`) dans une application Android, **sans Termux** : le serveur Go et Typst
(pour le PDF) sont installés avec l'application, l'éditeur s'affiche dans une WebView en plein écran.
Téléphones et tablettes **arm64**, **Android 11** ou plus récent.

## Installer

L'APK est construit par GitHub Actions (workflow `android-release`) :

- à chaque tag `vX.Y.Z`, il est joint à la release (`topo-vX.Y.Z-android-arm64.apk`) ;
- à la demande : onglet *Actions* → *android-release* → *Run workflow*, puis l'APK dans les artefacts du run.

Sur le téléphone : ouvrir l'APK, accepter l'installation d'applications de cette source.

## Utilisation

1. Au premier lancement, Android demande l'**accès à tous les fichiers** : Topo lit et écrit vos topos par
   chemin, dans un dossier ordinaire du téléphone, accessible aussi aux autres applications (sauvegarde,
   git dans Termux, partage).
2. Choisir le **dossier des topos** (par exemple `Documents/topos`) : un topo, une bibliothèque, ou un
   dossier vide, qui devient une bibliothèque.
3. **Retour** défait d'abord ce qui est ouvert dans l'éditeur, une étape à la fois (menu, boîte de dialogue,
   panneau Infos, tracé en cours, sélection, plein écran), puis revient à la page précédente. Tout en haut de la
   navigation : changer de dossier ou quitter. Quitter arrête l'éditeur proprement (dernière version automatique
   de l'historique comprise).
4. Sur une tablette avec stylet, ouvrir un secteur en **plein écran** (bouton ou `E`) : le doigt déplace et zoome
   la photo, le stylet trace (à main levée dans l'outil Tracer). Voir « Plein écran, écran tactile et stylet »
   dans le [README](../README.md) principal.

Les PDF et autres fichiers téléchargés depuis l'éditeur sont enregistrés dans **Téléchargements**.

## Fonctionnement

- Le binaire `topo` (compilé pour `android/arm64`, sans cgo) est rangé dans l'APK sous le nom
  `lib/arm64-v8a/libtopo.so` : seuls les fichiers des bibliothèques natives peuvent être exécutés par une
  application Android. Typst (build statique `linux-arm64` officiel) l'est de même sous `libtypst.so`.
- `MainActivity` lance `libtopo.so serve --app --addr 127.0.0.1:0 <dossier>` : port libre, **jeton d'accès
  exigé** (les autres applications du téléphone peuvent joindre 127.0.0.1), et ligne `TOPO_READY <adresse>`
  que l'activité lit pour ouvrir l'éditeur. Arrêt : SIGTERM.
- Le cache des images est dans le cache de l'application (`TOPO_CACHE_DIR`), qu'Android peut vider.
- En arrière-plan, la page est figée (`WebView.onPause`, minuteries arrêtées 2 s après, le temps de l'enregistrement
  de sortie) ; sans requête, le serveur ralentit sa surveillance du dossier (toutes les 5 s au lieu de 500 ms) : sur
  le stockage partagé, chaque passe coûte un `stat` par fichier à travers FUSE.
- **Retour** appelle d'abord `topoBack()` dans la page (voir `internal/editor/web/common.js`) ; seulement si elle
  n'a rien à défaire, l'activité recule ou propose de changer de dossier.

## Construire sur la tablette (Termux, arm64)

Sans Gradle ni SDK complet, en une trentaine de secondes :

```sh
pkg install golang openjdk-17 aapt2 aapt d8 apksigner
go-task android:install    # APK dans android/dist/, puis l'installateur d'Android (ou android/build-local.sh --install)
```

Au premier lancement, le script crée la clé de signature dans `~/.config/topo-android/` (`topo.jks` et son
mot de passe) : **la sauvegarder**, les mises à jour ne s'installent par-dessus que signées par la même clé.
Une fois pour toutes : `termux-setup-storage` (l'APK est copié dans Téléchargements pour l'installateur, qui lit
mal les fichiers privés de Termux), et autoriser Termux à installer des applications (proposé par Android).

## Construire à la main

Il faut Go, un JDK 17, le SDK Android (plateforme 35) et Gradle ≥ 8.9 :

```sh
mkdir -p android/app/src/main/jniLibs/arm64-v8a
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -ldflags '-s -w' \
  -o android/app/src/main/jniLibs/arm64-v8a/libtopo.so ./cmd/topo
scripts/fetch-typst.sh linux-arm64 /tmp/typst && cp /tmp/typst/typst android/app/src/main/jniLibs/arm64-v8a/libtypst.so
gradle -p android assembleRelease    # android/app/build/outputs/apk/release/app-release.apk
```

## Signature

Sans clé, l'APK est signé avec la clé de débogage du runner, qui change à chaque construction : il faut
désinstaller l'application avant d'en installer une nouvelle version (les topos, dans leur dossier, ne sont
pas touchés). Pour des mises à jour directes, créer une fois une clé :

```sh
keytool -genkeypair -v -keystore topo.jks -alias topo -keyalg RSA -keysize 4096 -validity 10000
base64 -w0 topo.jks    # -> secret ANDROID_KEYSTORE_B64
```

et déclarer dans les secrets du dépôt `ANDROID_KEYSTORE_B64`, `ANDROID_KEYSTORE_PASSWORD`,
`ANDROID_KEY_ALIAS` (`topo`) et `ANDROID_KEY_PASSWORD`. Garder `topo.jks` en lieu sûr, hors du dépôt.
