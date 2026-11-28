#!/usr/bin/env bash
# Publie un site généré sur une branche dédiée d'un dépôt (GitHub Pages) : le contenu de
# la branche est remplacé par le site, mais son historique est conservé (le commit distant
# en devient le parent) et ses fichiers que le site ne produit pas sont repris (CNAME :
# domaine personnalisé). La publication ajoute un commit (jamais un push en force) : si la
# branche bouge pendant l'opération, elle est refusée plutôt qu'écrasée.
# Appelé par `task publish:pages` ET par le workflow de publication.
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

# mask : sortie de git sans l'adresse du dépôt ni aucun identifiant d'URL.
mask() {
  local o=$1
  o=${o//"$url"/(url masquée)}
  o=${o//"${url#*://}"/(url masquée)}   # git peut afficher l'URL sans son schéma
  printf '%s\n' "$o" | sed -E 's#(://)[^/@[:space:]]*@#\1***@#g'
}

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

if [ -n "${PAGES_TOKEN:-}" ]; then
  auth=$(printf 'x-access-token:%s' "$PAGES_TOKEN" | base64 -w0)
  if [ -n "${GITHUB_ACTIONS:-}" ]; then echo "::add-mask::$auth"; fi
  export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=http.extraheader GIT_CONFIG_VALUE_0="Authorization: Basic $auth"
fi

# --- branche distante : l'historique est conservé, ses fichiers non générés repris.
# Branche absente : première publication, la branche naît ici. Dépôt injoignable :
# publication refusée (jamais un push « à l'aveugle » sur une branche non lue).
has_remote=
if out=$(git ls-remote --refs -- "$url" "refs/heads/$branch" 2>&1); then
  if [ -n "$out" ]; then has_remote=1; fi
else
  mask "$out" >&2
  die "dépôt injoignable : publication refusée (la branche $branch n'a pas pu être lue)"
fi

if [ -n "$has_remote" ]; then
  # Profondeur 1, sans les blobs si le serveur sait filtrer : seuls les objets utiles
  # (arbres, CNAME) sont téléchargés, pas le site précédent. Le filtre n'a d'effet que sur
  # le réseau : sur un chemin local git l'ignore et enregistre un remote promisor mal nommé.
  network=0
  case "$url" in
    *://*) network=1 ;;
    *) if [[ "$url" =~ ^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+: ]]; then network=1; fi ;;
  esac
  attempts="depth plain"
  if [ "$network" = 1 ]; then attempts="filter depth plain"; fi
  fetched= last_out=
  for a in $attempts; do
    case $a in
      filter) opts=(--depth=1 --filter=blob:none --no-tags) ;;
      depth)  opts=(--depth=1 --no-tags) ;;
      plain)  opts=(--no-tags) ;;
    esac
    if out=$(git fetch -q "${opts[@]}" -- "$url" "refs/heads/$branch" 2>&1); then fetched=1; break; fi
    last_out=$out
    # réseau ou identifiants : retenter ne sert à rien
    case $(printf '%s' "$out" | tr '[:upper:]' '[:lower:]') in
      *"could not resolve host"*|*"unable to access"*|*"permission denied"*|*"authentication failed"*|*"403"*|*"repository not found"*|*"does not appear to be"*) break ;;
    esac
  done
  if [ -z "$fetched" ]; then
    mask "$last_out" >&2
    die "branche $branch présente sur le dépôt mais injoignable : publication refusée (pour ne pas effacer son contenu)"
  fi
  # HEAD devient le commit distant : celui qui va suivre en sera l'enfant, et `git add -A`
  # alignera ensuite l'index sur le site.
  git reset -q --soft FETCH_HEAD
  # CNAME : domaine personnalisé (GitHub Pages le lit là) ; le site, s'il en fournit un, gagne.
  if git ls-tree --name-only FETCH_HEAD | grep -qx CNAME && [ ! -e CNAME ]; then
    git checkout -q FETCH_HEAD -- CNAME
  fi
fi

git add -A
# Publication déjà en place : rien à envoyer (pas de commit vide). L'index vient d'être
# aligné sur le site, il se compare donc au commit distant.
status=$(git status --porcelain)
if [ -z "$status" ]; then
  echo "Site déjà publié sur la branche $branch ($(git rev-parse --short FETCH_HEAD), aucun changement)"
  exit 0
fi
# Identité NEUTRE passée en option : jamais le user.name/user.email de la machine.
git -c user.name="$name" -c user.email="$email" -c commit.gpgsign=false commit -q -m "$message"

# Jamais de force : le commit est un enfant du head distant. Si la branche a bougé entre-
# temps, le refus de git vaut mieux qu'un contenu écrasé.
if ! out=$(git push -- "$url" "refs/heads/$branch:refs/heads/$branch" 2>&1); then
  mask "$out" >&2
  die "échec du push sur la branche $branch (relancez : la publication n'a rien écrasé)"
fi
echo "Site poussé sur la branche $branch ($(git rev-parse --short HEAD), $(find . -path ./.git -prune -o -type f -print | wc -l) fichiers)"
