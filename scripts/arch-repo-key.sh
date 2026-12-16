#!/usr/bin/env bash
# Crée la clé GPG qui signe le dépôt pacman « topos » et la dépose dans les secrets du dépôt
# GitHub (ARCH_REPO_GPG_KEY, lu par le workflow desktop-release), sans rien afficher d'elle.
# La clé reste dans ~/.config/topo-arch/gnupg (à sauvegarder) ; la clé publique est écrite dans
# packaging/arch/topos.asc, à commiter. À lancer soi-même, une fois :
#   scripts/arch-repo-key.sh [compte/dépôt]
set -euo pipefail

repo=${1:-puppetmaster/topos}
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
home=${XDG_CONFIG_HOME:-$HOME/.config}/topo-arch/gnupg
command -v gh >/dev/null || { echo "arch-repo-key.sh : gh manquant" >&2; exit 1; }
command -v gpg >/dev/null || { echo "arch-repo-key.sh : gpg manquant" >&2; exit 1; }

export GNUPGHOME=$home
if [ ! -d "$home" ]; then
  mkdir -p "$home" && chmod 700 "$home"
  # sans phrase de passe : le workflow signe sans personne pour la taper
  gpg --batch --pinentry-mode loopback --passphrase '' \
    --quick-generate-key "Dépôt Arch Linux de topo" ed25519 sign never
fi
fpr=$(gpg --batch --with-colons --list-secret-keys | awk -F: '/^fpr:/ { print $10; exit }')
[ -n "$fpr" ] || { echo "arch-repo-key.sh : aucune clé dans $home" >&2; exit 1; }

gpg --batch --armor --export-secret-keys "$fpr" | gh secret set ARCH_REPO_GPG_KEY --repo "$repo"
gpg --batch --armor --export "$fpr" > "$root/packaging/arch/topos.asc"
echo "Clé du dépôt Arch déposée dans $repo (secret ARCH_REPO_GPG_KEY)."
echo "Empreinte : $fpr"
echo "Clé publique : packaging/arch/topos.asc (à commiter). Sauvegardez $home."
