#!/usr/bin/env bash
# Installe Typst (version de scripts/typst-release.env) depuis la release officielle,
# somme SHA-256 vérifiée avant toute extraction.
#   scripts/install-typst.sh <dossier-d-installation>
# Linux x86_64 uniquement (runner GitHub ubuntu-latest).
set -euo pipefail

dest=${1:?usage : install-typst.sh <dossier-d-installation>}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=typst-release.env
. "$here/typst-release.env"

if [ "$(uname -s)-$(uname -m)" != "Linux-x86_64" ]; then
  echo "install-typst.sh : seul Linux x86_64 est pris en charge" >&2
  exit 1
fi

name=typst-x86_64-unknown-linux-musl
url="https://github.com/typst/typst/releases/download/v${TYPST_VERSION}/${name}.tar.xz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

curl --fail --silent --show-error --location --retry 3 --output "$tmp/typst.tar.xz" "$url"
echo "${TYPST_LINUX_X86_64_SHA256}  $tmp/typst.tar.xz" | sha256sum --check --status || {
  echo "install-typst.sh : somme SHA-256 de ${name}.tar.xz incorrecte (attendue ${TYPST_LINUX_X86_64_SHA256})" >&2
  exit 1
}
tar -xJf "$tmp/typst.tar.xz" -C "$tmp" "$name/typst"
mkdir -p "$dest"
install -m 0755 "$tmp/$name/typst" "$dest/typst"

got=$("$dest/typst" --version)
case "$got" in
  "typst ${TYPST_VERSION} "*|"typst ${TYPST_VERSION}") echo "$got installé dans $dest" ;;
  *) echo "install-typst.sh : version inattendue : $got (attendue ${TYPST_VERSION})" >&2; exit 1 ;;
esac
