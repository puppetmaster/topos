#!/usr/bin/env bash
# Ajoute un paquet au dépôt pacman « topos » : signe le paquet, l'ajoute à la base topos.db
# (signée elle aussi) et retire de la base l'ancienne version et tout autre paquet.
#   scripts/arch-repo.sh <paquet.pkg.tar.zst> <dossier-du-dépôt> <empreinte-de-la-clé>
# Le dossier contient la base telle que pacman la télécharge (topos.db, topos.files et leurs
# .sig, de vrais fichiers) ou rien pour un premier paquet. La clé secrète doit être dans le
# trousseau de gpg. Lancé par le workflow desktop-release à la pose d'un tag ; le dépôt est
# servi par la release GitHub « arch ».
set -euo pipefail

pkg=${1:?usage : arch-repo.sh <paquet> <dépôt> <empreinte>}
repo=${2:?usage : arch-repo.sh <paquet> <dépôt> <empreinte>}
key=${3:?usage : arch-repo.sh <paquet> <dépôt> <empreinte>}
mkdir -p "$repo"
cp "$pkg" "$repo/"
cd "$repo"
name=$(basename "$pkg")
gpg --batch --yes --local-user "$key" --detach-sign --no-armor "$name"

# repo-add travaille sur topos.db.tar.gz (topos.db en est un lien) : on remet les noms
for b in db files; do
  if [ -f "topos.$b" ] && [ ! -L "topos.$b" ]; then
    mv "topos.$b" "topos.$b.tar.gz"
    [ -f "topos.$b.sig" ] && mv "topos.$b.sig" "topos.$b.tar.gz.sig"
  fi
done
verify=()
[ -f topos.db.tar.gz.sig ] && verify=(--verify)
repo-add --sign --key "$key" "${verify[@]}" --remove topos.db.tar.gz "$name"
# un seul paquet dans le dépôt : les autres noms (topos, ancien nom de croquis) en sortent,
# leurs fichiers quittent la release avec les anciennes versions
pkgname=$(pacman -Qqp "$name")
for e in $(tar -tzf topos.db.tar.gz | sed -n 's#^\([^/]*\)/$#\1#p'); do
  n=${e%-*-*} # nom-version-révision
  [ "$n" = "$pkgname" ] || repo-remove --sign --key "$key" topos.db.tar.gz "$n"
done

# une release GitHub ne sert pas de liens : des copies sous les noms que pacman demande
for b in db files; do
  rm -f "topos.$b" "topos.$b.sig"
  cp "topos.$b.tar.gz" "topos.$b"
  cp "topos.$b.tar.gz.sig" "topos.$b.sig"
done
ls -l
