#!/usr/bin/env bash
# Vérifications d'une release : le commit à étiqueter a-t-il déjà passé la CI GitHub (workflow
# ci.yml, qui fait tout `task ci`) ? Oui : rien à relancer. En cours : on attend sa fin. Absente
# (commit pas poussé, CI pas lancée) : `task ci` en local. En échec : arrêt.
#   scripts/release-ci.sh          LOCAL_CI=1 force `task ci` en local
set -euo pipefail

sha=$(git rev-parse HEAD)
# gh hésite entre plusieurs remotes : celui d'origin (https://hôte/compte/dépôt ou git@hôte:compte/dépôt)
GH_REPO=${GH_REPO:-$(git remote get-url origin | sed -E 's#^[a-z+]+://([^@/]*@)?##; s#^[^@]*@##; s#:#/#; s#\.git$##')}
export GH_REPO
if [ "${LOCAL_CI:-}" = 1 ]; then exec task ci; fi
if ! git branch -r --contains "$sha" | grep -q .; then
  echo "release : $sha n'est sur aucune branche poussée, vérifications en local (task ci)"
  exec task ci
fi
# dernier run déclenché par un push de ce commit (ceux des PR testent un commit de fusion)
run=$(gh run list --workflow ci.yml --commit "$sha" --event push --limit 1 \
  --json databaseId,status,conclusion --jq '.[0] // empty | "\(.databaseId) \(.status) \(.conclusion)"')
if [ -z "$run" ]; then
  echo "release : pas de CI GitHub pour $sha, vérifications en local (task ci)"
  exec task ci
fi
read -r id status conclusion <<<"$run"
if [ "$status" != completed ]; then
  echo "release : CI GitHub de $sha en cours (run $id), on attend sa fin"
  gh run watch "$id" --exit-status --interval 20 >/dev/null || { echo "release : CI GitHub en échec (run $id)" >&2; exit 1; }
  conclusion=success
fi
if [ "$conclusion" != success ]; then
  echo "release : CI GitHub de $sha : $conclusion (run $id). Corrigez, ou LOCAL_CI=1 pour vérifier en local." >&2
  exit 1
fi
echo "release : CI GitHub verte pour $sha (run $id), vérifications locales inutiles"
