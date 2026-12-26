#!/usr/bin/env bash
# Programmes embarqués dans l'APK (construction par Gradle : CI, release) : topo (croquis serve), typst
# et git, rangés dans app/src/main/jniLibs/<abi>/ sous un nom « lib….so » (seuls fichiers exécutables
# d'une application Android), avec leurs licences dans app/src/main/assets/.
#   android/native-libs.sh arm64-v8a [version]   APK publié : topo, typst, git
#   android/native-libs.sh x86_64 [version]      APK d'essai pour l'émulateur x86_64 (CI) : topo, typst
#
# x86_64 : topo est compilé pour linux/amd64 (Go refuse android/amd64 sans cgo) ; statique, il s'exécute
# sous Android comme typst (musl). git statique n'existe qu'en arm64 : l'application s'en passe (sans
# libgit.so, l'éditeur n'offre pas l'historique git).
# Gradle ne garde que l'ABI demandée par TOPO_ABI (défaut arm64-v8a, voir app/build.gradle.kts).
set -euo pipefail

abi=${1:?usage : native-libs.sh arm64-v8a|x86_64 [version]}
version=${2:-dev}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
root=$(cd "$here/.." && pwd)
case "$abi" in
  arm64-v8a) goos=android goarch=arm64 typst=linux-arm64 ;;
  x86_64)    goos=linux goarch=amd64 typst=linux-x86_64 ;;
  *) echo "native-libs.sh : ABI inconnue : $abi" >&2; exit 1 ;;
esac

libs=$here/app/src/main/jniLibs/$abi
assets=$here/app/src/main/assets
rm -rf "$here/app/src/main/jniLibs" "$assets"
mkdir -p "$libs" "$assets"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# secret de l'application OAuth de GitHub (Actions : CROQUIS_GITHUB_CLIENT_SECRET) : retour direct dans l'application
# après « Authorize » ; absent : connexion par code
secret=${CROQUIS_GITHUB_CLIENT_SECRET:-}
[ -n "$secret" ] || echo "native-libs.sh : CROQUIS_GITHUB_CLIENT_SECRET absent, connexion à GitHub par code" >&2
echo "· topo ($goos/$goarch)"
(cd "$root" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath \
  -ldflags "-s -w -X main.version=$version${secret:+ -X github.com/puppetmaster/topos/internal/editor.GitHubClientSecret=$secret}" -o "$libs/libtopo.so" ./cmd/croquis)

echo "· typst ($typst)"
"$root/scripts/fetch-typst.sh" "$typst" "$tmp/typst" >/dev/null
cp "$tmp/typst/typst" "$libs/libtypst.so"
cp "$tmp/typst/typst-LICENSE.txt" "$tmp/typst/typst-NOTICE.txt" "$assets/"

if [ "$abi" = arm64-v8a ]; then
  echo "· git"
  "$root/scripts/fetch-git.sh" "$tmp/git" >/dev/null
  cp "$tmp/git/git" "$libs/libgit.so"
  cp "$tmp/git/git-remote-https" "$libs/libgit-remote-https.so"
  cp "$tmp/git/git-COPYING.txt" "$assets/"
fi
ls -l "$libs"
