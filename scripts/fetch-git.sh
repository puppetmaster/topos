#!/usr/bin/env bash
# Télécharge git statique pour Android (arm64 ; version de scripts/git-release.env), compilé par
# le workflow git-static et publié dans la version « git-static-<version> » du dépôt ; somme
# SHA-256 vérifiée avant toute extraction.
#   scripts/fetch-git.sh <dossier>
# Résultat : <dossier>/git, <dossier>/git-remote-https et <dossier>/git-COPYING.txt (GPL v2,
# à redistribuer avec git).
set -euo pipefail

dest=${1:?usage : fetch-git.sh <dossier>}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=git-release.env
. "$here/git-release.env"

if [ -z "${GIT_LINUX_ARM64_SHA256:-}" ]; then
  echo "fetch-git.sh : GIT_LINUX_ARM64_SHA256 vide dans scripts/git-release.env (lancer le workflow git-static)" >&2
  exit 1
fi
name=git-${GIT_VERSION}-linux-arm64.tar.gz
url="https://github.com/puppetmaster/topos/releases/download/git-static-${GIT_VERSION}/${name}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl --fail --silent --show-error --location --retry 3 --output "$tmp/$name" "$url"
got=$(sha256sum "$tmp/$name" | cut -d' ' -f1)
if [ "$got" != "$GIT_LINUX_ARM64_SHA256" ]; then
  echo "fetch-git.sh : somme SHA-256 de $name incorrecte (attendue $GIT_LINUX_ARM64_SHA256, obtenue $got)" >&2
  exit 1
fi
tar -xzf "$tmp/$name" -C "$tmp" git git-remote-https COPYING
mkdir -p "$dest"
cp "$tmp/git" "$tmp/git-remote-https" "$dest/"
cp "$tmp/COPYING" "$dest/git-COPYING.txt"
chmod 0755 "$dest/git" "$dest/git-remote-https"
echo "git ${GIT_VERSION} (linux-arm64) -> $dest/git"
