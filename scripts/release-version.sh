#!/usr/bin/env bash
# Version à publier par le workflow release.yml, d'après CHANGELOG.md : écrite (« v1.2.3 ») dans la sortie
# « version » de l'étape, vide s'il n'y a rien à publier.
#   - à une poussée sur main : la première version du CHANGELOG, si cette poussée vient de l'ajouter ;
#   - au lancement manuel : la première version du CHANGELOG ; erreur si elle est déjà étiquetée.
# « Non publié » doit être vide : sinon la version contiendrait des changements que son journal ne dit pas.
# Variables : GITHUB_EVENT_NAME, GITHUB_OUTPUT, BEFORE (commit d'avant la poussée).
set -euo pipefail

first() { sed -nE 's/^## \[([0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?)\].*/\1/p' | sed -n 1p; }
finish() { # version (vide : rien à publier), explication
  echo "version=$1" >> "${GITHUB_OUTPUT:?}"
  echo "release : $2"
  exit 0
}

v=$(first < CHANGELOG.md)
[ -n "$v" ] || { echo "::error::aucune version dans CHANGELOG.md"; exit 1; }
if [ "${GITHUB_EVENT_NAME:?}" = push ]; then
  # un commit d'avant illisible est une erreur, pas « aucune version avant »
  before=$(git show "${BEFORE:?}:CHANGELOG.md" | first)
  [ "$v" != "$before" ] || finish "" "pas de nouvelle version (v$v)"
fi
if [ -n "$(git ls-remote --tags origin "refs/tags/v$v")" ]; then
  [ "$GITHUB_EVENT_NAME" = push ] && finish "" "v$v est déjà étiquetée"
  echo "::error::v$v est déjà étiquetée : ajoutez d'abord la nouvelle version à CHANGELOG.md"
  exit 1
fi
pending=$(sed -n '/^## \[Non publié\]/,/^## \[[0-9]/p' CHANGELOG.md | sed '/^## /d;/^[[:space:]]*$/d')
if [ -n "$pending" ]; then
  echo "::error::« Non publié » n'est pas vide : ces lignes doivent passer sous v$v, ou sous une nouvelle version"
  exit 1
fi
finish "v$v" "v$v à publier"
