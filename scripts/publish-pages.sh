#!/usr/bin/env bash
# Publie un site généré en un commit unique, poussé en force sur une branche dédiée
# (GitHub Pages). Appelé par `task publish:pages` ET par le workflow de publication.
#
#   scripts/publish-pages.sh <dossier-du-site>
#
# Environnement :
#   PAGES_URL           URL du dépôt cible (obligatoire ; peut contenir des identifiants,
#                       elle n'est JAMAIS affichée)
#   PAGES_BRANCH        branche de publication (défaut gh-pages ; jamais main/master/HEAD)
#   PAGES_MESSAGE       message du commit (défaut « Publication du topo »)
#   PAGES_AUTHOR_NAME   identité neutre (défaut « topo »)
#   PAGES_AUTHOR_EMAIL  (défaut topo@users.noreply.github.com)
#   PAGES_TOKEN         jeton d'accès HTTPS (optionnel) : transmis à git par l'environnement
#                       (jamais dans la ligne de commande ni l'URL), masqué dans les logs
#                       GitHub Actions
set -euo pipefail

site=${1:?usage : publish-pages.sh <dossier-du-site>}
url=${PAGES_URL:?PAGES_URL est obligatoire}
branch=${PAGES_BRANCH:-gh-pages}
message=${PAGES_MESSAGE:-Publication du topo}
name=${PAGES_AUTHOR_NAME:-topo}
email=${PAGES_AUTHOR_EMAIL:-topo@users.noreply.github.com}

warn_bytes=$((50 * 1000 * 1000))    # GitHub avertit au-delà de 50 Mo par fichier
max_bytes=$((100 * 1000 * 1000))    # et refuse au-delà de 100 Mo
site_max=$((1000 * 1000 * 1000))    # 1 Go : taille recommandée maximale d'un site Pages

die() { echo "publish-pages.sh : $*" >&2; exit 1; }

# --- branche : dédiée au site, jamais la branche du code
lower=$(printf '%s' "$branch" | tr 'A-Z' 'a-z')
[[ "$branch" =~ ^[A-Za-z0-9._/-]+$ ]] || die "PAGES_BRANCH invalide"
case "$lower" in main|master|head|refs/*|heads/*) die "PAGES_BRANCH ne peut pas être « $branch » (branche dédiée au site)" ;; esac
git check-ref-format --branch "$branch" >/dev/null 2>&1 || die "PAGES_BRANCH invalide"

# --- contenu du site
[ -d "$site" ] || die "dossier du site introuvable : $site"
[ -f "$site/index.html" ] || die "$site/index.html absent : ce n'est pas un site généré"
hidden=$(find "$site" -name '.*' -not -path "$site" -not -name .nojekyll -print -quit)
[ -z "$hidden" ] || die "fichier ou dossier caché dans le site (refusé) : ${hidden#"$site"/}"
if find "$site" -type l -print -quit | grep -q .; then die "lien symbolique dans le site (refusé)"; fi
big=$(find "$site" -type f -size +"$((max_bytes - 1))"c -print -quit)
[ -z "$big" ] || die "fichier de plus de 100 Mo (refusé par GitHub) : ${big#"$site"/}"
while IFS= read -r f; do
  echo "Attention : ${f#"$site"/} dépasse 50 Mo (GitHub avertit au-delà de 50 Mo et refuse à 100 Mo)" >&2
done < <(find "$site" -type f -size +"$((warn_bytes - 1))"c -print)
total=$(du -sb "$site" | cut -f1)
if [ "$total" -gt "$site_max" ]; then
  echo "Attention : le site pèse $((total / 1000000)) Mo (GitHub Pages recommande moins de 1 Go)" >&2
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -R "$site"/. "$tmp"/
touch "$tmp/.nojekyll"

cd "$tmp"
git init -q -b "$branch"
git add -A
# Identité NEUTRE passée en option : jamais le user.name/user.email de la machine.
git -c user.name="$name" -c user.email="$email" -c commit.gpgsign=false commit -q -m "$message"

if [ -n "${PAGES_TOKEN:-}" ]; then
  auth=$(printf 'x-access-token:%s' "$PAGES_TOKEN" | base64 -w0)
  if [ -n "${GITHUB_ACTIONS:-}" ]; then echo "::add-mask::$auth"; fi
  export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=http.extraheader GIT_CONFIG_VALUE_0="Authorization: Basic $auth"
fi

# L'URL peut contenir des identifiants : la sortie de git est filtrée avant affichage.
if ! out=$(git push -f -- "$url" "refs/heads/$branch:refs/heads/$branch" 2>&1); then
  out=${out//"$url"/(url masquée)}
  out=${out//"${url#*://}"/(url masquée)}   # git peut afficher l'URL sans son schéma
  printf '%s\n' "$out" | sed -E 's#(://)[^/@[:space:]]*@#\1***@#g' >&2
  die "échec du push sur la branche $branch"
fi
echo "Site poussé sur la branche $branch ($(git rev-parse --short HEAD), $(find . -path ./.git -prune -o -type f -print | wc -l) fichiers)"
