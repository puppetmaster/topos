#!/usr/bin/env bash
# La clé secrète de l'application OAuth (CROQUIS_GITHUB_CLIENT_SECRET) est-elle celle de l'identifiant public inscrit
# dans l'éditeur ? Demande à GitHub d'échanger un faux code : il refuse la clé (incorrect_client_credentials) ou, clé
# bonne, le code (bad_verification_code). Échoue sur une mauvaise clé, pour ne pas construire une application où la
# connexion ne peut pas aboutir. La clé n'est jamais affichée.
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
secret=${CROQUIS_GITHUB_CLIENT_SECRET:-}
[ -n "$secret" ] || { echo "clé GitHub absente : connexion par code"; exit 0; }
id=$(sed -n 's/^var GitHubClientID = "\(.*\)"$/\1/p' "$root/internal/editor/github_api.go")
[ -n "$id" ] || { echo "identifiant GitHub introuvable dans github_api.go" >&2; exit 1; }
secret=$(printf '%s' "$secret" | tr -d '[:space:]')
hint=""
if [ "$secret" = "$id" ]; then hint=" : c'est l'identifiant (Client ID), pas la clé secrète"
elif ! [[ $secret =~ ^[0-9a-f]{40}$ ]]; then hint=" : une clé compte 40 chiffres et lettres de a à f, celle-ci a ${#secret} caractères"; fi
# corps lu sur l'entrée standard : la clé ne paraît pas dans la liste des processus
r=$(printf 'client_id=%s&client_secret=%s&code=essai' "$id" "$secret" |
  curl --silent --show-error --max-time 20 --retry 3 -H 'Accept: application/json' --data-binary @- https://github.com/login/oauth/access_token) || r=""
case "$r" in
  *bad_verification_code*) echo "clé GitHub acceptée pour $id" ;;
  *incorrect_client_credentials*)
    echo "::error::GitHub refuse la clé CROQUIS_GITHUB_CLIENT_SECRET pour l'application $id$hint. Voir android/README.md."
    exit 1 ;;
  *) echo "::warning::clé GitHub non vérifiée : réponse inattendue" ;;
esac
