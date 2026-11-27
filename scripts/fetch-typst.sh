#!/usr/bin/env bash
# Télécharge le programme typst (version de scripts/typst-release.env) pour un système,
# depuis la release officielle ; somme SHA-256 vérifiée avant toute extraction.
#   scripts/fetch-typst.sh <cible> <dossier>
# cible : linux-x86_64 | linux-arm64 | darwin-arm64 | darwin-x86_64 | windows-x86_64
# Résultat : <dossier>/typst (ou typst.exe), avec sa licence (Apache 2.0) et sa notice,
# à redistribuer avec lui : <dossier>/typst-LICENSE.txt et typst-NOTICE.txt.
# Ne lance pas typst (il peut viser un autre système).
set -euo pipefail

target=${1:?usage : fetch-typst.sh <cible> <dossier>}
dest=${2:?usage : fetch-typst.sh <cible> <dossier>}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=typst-release.env
. "$here/typst-release.env"

exe=typst ext=tar.xz
case "$target" in
  linux-x86_64)   name=typst-x86_64-unknown-linux-musl; sum=$TYPST_LINUX_X86_64_SHA256 ;;
  linux-arm64)    name=typst-aarch64-unknown-linux-musl; sum=$TYPST_LINUX_ARM64_SHA256 ;;
  darwin-arm64)   name=typst-aarch64-apple-darwin; sum=$TYPST_MACOS_ARM64_SHA256 ;;
  darwin-x86_64)  name=typst-x86_64-apple-darwin; sum=$TYPST_MACOS_X86_64_SHA256 ;;
  windows-x86_64) name=typst-x86_64-pc-windows-msvc; sum=$TYPST_WINDOWS_X86_64_SHA256; exe=typst.exe ext=zip ;;
  *) echo "fetch-typst.sh : cible inconnue : $target" >&2; exit 1 ;;
esac

url="https://github.com/typst/typst/releases/download/v${TYPST_VERSION}/${name}.${ext}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl --fail --silent --show-error --location --retry 3 --output "$tmp/a.$ext" "$url"
if command -v sha256sum >/dev/null; then got=$(sha256sum "$tmp/a.$ext" | cut -d' ' -f1)
else got=$(shasum -a 256 "$tmp/a.$ext" | cut -d' ' -f1); fi
if [ "$got" != "$sum" ]; then
  echo "fetch-typst.sh : somme SHA-256 de ${name}.${ext} incorrecte (attendue $sum, obtenue $got)" >&2
  exit 1
fi
case "$ext" in
  tar.xz) tar -xJf "$tmp/a.$ext" -C "$tmp" "$name/$exe" "$name/LICENSE" "$name/NOTICE" ;;
  zip)
    if command -v unzip >/dev/null; then
      unzip -q "$tmp/a.$ext" "$name/$exe" "$name/LICENSE" "$name/NOTICE" -d "$tmp"
    else # Windows (Git Bash) sans unzip
      powershell -NoProfile -Command "Expand-Archive -Path '$(cygpath -w "$tmp/a.$ext")' -DestinationPath '$(cygpath -w "$tmp")'"
    fi ;;
esac
mkdir -p "$dest"
cp "$tmp/$name/$exe" "$dest/$exe"
cp "$tmp/$name/LICENSE" "$dest/typst-LICENSE.txt"
cp "$tmp/$name/NOTICE" "$dest/typst-NOTICE.txt"
chmod 0755 "$dest/$exe"
echo "typst ${TYPST_VERSION} ($target) -> $dest/$exe"
