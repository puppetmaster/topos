# Topo sur Android

L'éditeur de topos sur votre téléphone ou votre tablette, pour corriger un topo au pied de la falaise ou tracer les
voies au stylet. Tout est dans l'application, y compris Typst pour le PDF : pas besoin de Termux.

Il faut un appareil **arm64** (presque tous les téléphones et tablettes récents) avec **Android 11** ou plus.

## Installer

Téléchargez `topo-vX.Y.Z-android-arm64.apk` sur la [page des versions](https://github.com/puppetmaster/topos/releases),
ouvrez-le sur l'appareil et acceptez l'installation d'applications de cette source.

## Utiliser

1. Au premier lancement, Android demande l'**accès à tous les fichiers**. Topo range vos topos dans un dossier
   ordinaire du téléphone : les autres applications y ont accès aussi (sauvegarde, partage, git dans Termux).
2. Choisissez le **dossier de vos topos**, par exemple `Documents/topos` : un topo, une bibliothèque, ou un dossier vide,
   qui devient une bibliothèque.
3. Le bouton **Retour** défait d'abord ce qui est ouvert dans l'éditeur, une étape à la fois (menu, boîte de dialogue,
   panneau, tracé en cours, sélection, plein écran), puis revient à la page précédente. Tout en haut, il propose de
   changer de dossier ou de quitter. Quitter arrête l'éditeur proprement, sans rien perdre.
4. Sur une tablette avec stylet, ouvrez un secteur en **plein écran** (bouton, ou `E`) : le doigt déplace et zoome la
   photo, le stylet trace. Voir [Au doigt et au stylet](../docs/guide/editeur.md#au-doigt-et-au-stylet) dans le guide
   de l'éditeur.

Les PDF et autres fichiers téléchargés depuis l'éditeur arrivent dans **Téléchargements**.

Sur Android, on change de dossier par le bouton Retour, tout en haut de la navigation : le menu « Mes topos » et
l'accueil des autres versions n'y sont pas proposés.

## Pour les développeurs

### Comment ça marche

- Une application Android ne peut exécuter que ses bibliothèques natives : le programme `topo` (compilé pour
  `android/arm64`, sans cgo) est donc rangé dans l'APK sous le nom `lib/arm64-v8a/libtopo.so`, et Typst (sa version
  officielle `linux-arm64`, statique) sous `libtypst.so`.
- `MainActivity` lance `libtopo.so serve --app --addr 127.0.0.1:0 <dossier>` : un port libre, un **jeton d'accès
  exigé** (les autres applications du téléphone peuvent joindre 127.0.0.1), et une ligne `TOPO_READY <adresse>` que
  l'activité lit pour afficher l'éditeur dans une WebView. Arrêt : SIGTERM.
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

Il faut Go, un JDK 17, le SDK Android (plateforme 35) et Gradle 8.9 ou plus :

```sh
mkdir -p android/app/src/main/jniLibs/arm64-v8a
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -ldflags '-s -w' \
  -o android/app/src/main/jniLibs/arm64-v8a/libtopo.so ./cmd/topo
scripts/fetch-typst.sh linux-arm64 /tmp/typst && cp /tmp/typst/typst android/app/src/main/jniLibs/arm64-v8a/libtypst.so
gradle -p android assembleRelease    # android/app/build/outputs/apk/release/app-release.apk
```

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
