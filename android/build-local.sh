#!/usr/bin/env bash
# Construit l'APK de l'application Android directement sur un appareil arm64 (Termux), sans Gradle
# ni SDK complet : go, javac, aapt2, d8, zipalign, apksigner.
#   pkg install golang openjdk-17 aapt2 aapt d8 apksigner
#   android/build-local.sh            -> android/dist/croquis-<version>-android-arm64.apk
#   android/build-local.sh --install  -> idem, puis ouvre l'installateur d'Android
#
# Clé de signature : créée au premier lancement dans ~/.config/topo-android/ (topo.jks et son mot de
# passe). Les mises à jour ne s'installent par-dessus que signées par la même clé : SAUVEGARDEZ ce dossier.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/.." && pwd)
cache=${XDG_CACHE_HOME:-$HOME/.cache}/topo-android
keys=${XDG_CONFIG_HOME:-$HOME/.config}/topo-android
min_sdk=30 target_sdk=35
pkg=fr.topos.app

for t in go javac aapt2 aapt d8 zipalign apksigner keytool curl unzip; do
  command -v "$t" >/dev/null || { echo "build-local.sh : $t manquant (pkg install golang openjdk-17 aapt2 aapt d8 apksigner)" >&2; exit 1; }
done

# API Android de compilation (android.jar de la plateforme 35, depuis le dépôt de Google, empreinte vérifiée)
jar=$cache/android.jar
if [ ! -f "$jar" ]; then
  mkdir -p "$cache"
  tmp=$(mktemp -d)
  curl --fail --silent --show-error --location --retry 3 -o "$tmp/p.zip" https://dl.google.com/android/repository/platform-35_r02.zip
  echo "0bb560a90a7a2cbd0dd8348224d518b638fe7949  $tmp/p.zip" | sha1sum -c --quiet -
  unzip -q -j "$tmp/p.zip" android-35/android.jar -d "$cache"
  rm -rf "$tmp"
fi

version=$(git -C "$root" describe --tags --match 'v[0-9]*' --always --dirty 2>/dev/null || echo dev)
code=$(date +%s) # croissant : chaque construction peut remplacer la précédente

w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
mkdir -p "$w/apk/lib/arm64-v8a" "$w/assets" "$w/res" "$w/gen" "$w/classes" "$w/dex"

echo "· topo (android/arm64)"
(cd "$root" && CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath \
  -ldflags "-s -w -X main.version=$version" -o "$w/apk/lib/arm64-v8a/libtopo.so" ./cmd/croquis)

echo "· typst"
# dossier du cache nommé d'après la version : changer TYPST_VERSION ne réutilise jamais un Typst périmé
# shellcheck source=../scripts/typst-release.env
. "$root/scripts/typst-release.env"
typst_dir=$cache/typst-$TYPST_VERSION
if [ ! -x "$typst_dir/typst" ]; then "$root/scripts/fetch-typst.sh" linux-arm64 "$typst_dir" >/dev/null; fi
cp "$typst_dir/typst" "$w/apk/lib/arm64-v8a/libtypst.so"
cp "$typst_dir/typst-LICENSE.txt" "$typst_dir/typst-NOTICE.txt" "$w/assets/"

echo "· git"
# shellcheck source=../scripts/git-release.env
. "$root/scripts/git-release.env"
if [ ! -x "$cache/git-$GIT_VERSION/git" ]; then "$root/scripts/fetch-git.sh" "$cache/git-$GIT_VERSION" >/dev/null; fi
cp "$cache/git-$GIT_VERSION/git" "$w/apk/lib/arm64-v8a/libgit.so"
cp "$cache/git-$GIT_VERSION/git-remote-https" "$w/apk/lib/arm64-v8a/libgit-remote-https.so"
cp "$cache/git-$GIT_VERSION/git-COPYING.txt" "$w/assets/"

echo "· ressources"
# manifeste : paquet explicite (Gradle le tire de namespace), attributs tools: (lint) retirés
sed -e "s|<manifest |<manifest package=\"$pkg\" |" -e 's| *xmlns:tools="[^"]*"||' -e 's| *tools:ignore="[^"]*"||' \
  "$here/app/src/main/AndroidManifest.xml" > "$w/AndroidManifest.xml"
aapt2 compile --dir "$here/app/src/main/res" -o "$w/res/res.zip"
aapt2 link -o "$w/base.apk" -I "$jar" --manifest "$w/AndroidManifest.xml" -A "$w/assets" \
  --min-sdk-version $min_sdk --target-sdk-version $target_sdk \
  --version-code "$code" --version-name "$version" --java "$w/gen" "$w/res/res.zip"

echo "· java"
javac -nowarn -Xlint:-options -source 17 -target 17 -encoding UTF-8 -classpath "$jar" -d "$w/classes" \
  $(find "$here/app/src/main/java" "$w/gen" -name '*.java')
d8 --release --min-api $min_sdk --lib "$jar" --output "$w/dex" $(find "$w/classes" -name '*.class')

echo "· apk"
cp "$w/dex/classes.dex" "$w/apk/"
(cd "$w/apk" && aapt add -v "$w/base.apk" classes.dex lib/arm64-v8a/libtopo.so lib/arm64-v8a/libtypst.so \
  lib/arm64-v8a/libgit.so lib/arm64-v8a/libgit-remote-https.so >/dev/null)
zipalign -f -p 4 "$w/base.apk" "$w/aligned.apk"

if [ ! -f "$keys/topo.jks" ]; then
  echo "· nouvelle clé de signature : $keys/topo.jks (à sauvegarder)"
  mkdir -p "$keys" && chmod 700 "$keys"
  (umask 077 && head -c 24 /dev/urandom | base64 | tr -d '/+=' > "$keys/password")
  keytool -genkeypair -keystore "$keys/topo.jks" -alias topo -keyalg RSA -keysize 4096 -validity 10000 \
    -dname "CN=topo" -storepass:file "$keys/password" -keypass:file "$keys/password" >/dev/null 2>&1
fi
mkdir -p "$here/dist"
out=$here/dist/croquis-$version-android-arm64.apk
apksigner sign --v1-signing-enabled true --v2-signing-enabled true --v3-signing-enabled true --ks "$keys/topo.jks" --ks-key-alias topo --ks-pass "file:$keys/password" \
  --out "$out" "$w/aligned.apk"
rm -f "$out.idsig"
apksigner verify "$out"
echo "APK : $out ($(du -h "$out" | cut -f1))"

if [ "${1:-}" = --install ]; then
  # l'installateur d'Android lit mal les fichiers privés de Termux (« problème d'analyse du paquet ») :
  # l'APK est copié dans Téléchargements (accès donné une fois par termux-setup-storage) et ouvert de là
  dl=/storage/emulated/0/Download
  if [ ! -w "$dl" ]; then
    echo "Termux n'a pas accès au stockage partagé : lancez termux-setup-storage (une fois), puis relancez." >&2
    exit 1
  fi
  # nom propre à chaque construction : ni le sélecteur de fichiers ni l'installateur ne gardent une copie périmée
  rm -f "$dl"/croquis-android*.apk "$dl"/topo-android*.apk
  name=croquis-android-$(date +%Y%m%d-%H%M%S).apk
  cp "$out" "$dl/$name"
  echo "copié dans Téléchargements : $name"
  termux-open --content-type application/vnd.android.package-archive "$dl/$name"
fi
