#!/usr/bin/env bash
# Version d'un build de GitHub Actions, écrite dans la sortie « version » de l'étape :
# le tag pour un tag (v1.2.3), sinon v0.0.0-dev.<numéro du run> (lancement manuel, essai).
# Variables fournies par le runner (aussi dans un conteneur) : GITHUB_REF_TYPE, GITHUB_REF_NAME,
# GITHUB_RUN_NUMBER, GITHUB_OUTPUT.
#   - name: Version
#     id: v
#     run: scripts/ci-version.sh
set -euo pipefail
if [ "${GITHUB_REF_TYPE:-}" = tag ]; then v=$GITHUB_REF_NAME; else v=v0.0.0-dev.${GITHUB_RUN_NUMBER:?}; fi
echo "version=$v" >> "${GITHUB_OUTPUT:?}"
echo "version : $v"
