#!/usr/bin/env bash
# Construit le paquet Arch Linux (packaging/arch/PKGBUILD) depuis cet arbre de sources.
#   scripts/package-arch.sh <version> <dossier-de-sortie> [options de makepkg, ex. --syncdeps]
# Sources : fichiers suivis par git et nouveaux fichiers non ignorés, archivés comme le ferait
# GitHub (dossier topos-<version sans v>) ; PKGBUILD renseigné (pkgver, _tag, somme SHA-256).
# Résultat : <sortie>/croquis-<pkgver>-1-x86_64.pkg.tar.zst et le PKGBUILD renseigné.
set -euo pipefail

version=${1:?usage : package-arch.sh <version> <sortie> [options de makepkg]}
out=${2:?usage : package-arch.sh <version> <sortie> [options de makepkg]}
shift 2
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || { echo "version invalide : $version" >&2; exit 1; }
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
ver=${version#v}
pkgver=${ver//-/_} # pas de « - » dans un pkgver Arch

mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

tarball=$work/croquis-$pkgver.tar.gz # nom de la source du PKGBUILD
# (un fichier suivi mais supprimé, pas encore commité, est laissé de côté)
(cd "$root" && git ls-files -z --cached --others --exclude-standard --deduplicate |
  while IFS= read -r -d '' f; do [ -e "$f" ] && printf '%s\0' "$f"; done |
  tar --null -T - --transform "s#^#topos-$ver/#" -czf "$tarball")
sum=$(sha256sum "$tarball" | cut -d' ' -f1)
sed -e "s/^pkgver=.*/pkgver=$pkgver/" -e "s/^_tag=.*/_tag=$version/" \
  -e "s/^sha256sums=.*/sha256sums=('$sum')/" "$root/packaging/arch/PKGBUILD" > "$work/PKGBUILD"

(cd "$work" && PKGDEST="$out" SRCDEST="$work" BUILDDIR="$work/build" makepkg --force --noconfirm --cleanbuild "$@")
cp "$work/PKGBUILD" "$out/PKGBUILD"
ls "$out"/croquis-"$pkgver"-*.pkg.tar.zst
