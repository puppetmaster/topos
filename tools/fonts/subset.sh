#!/usr/bin/env bash
# Génère les polices WOFF2 du site (sous-ensemble latin) à partir des TTF du thème.
#
#   tools/fonts/subset.sh
#
# Les TTF complets de themes/default/fonts/ restent la source (Typst/PDF, éditeur) ;
# le site ne publie que les WOFF2 de themes/default/web/assets/fonts/, versionnés.
# Seules les 6 graisses déclarées par style.css sont produites. Le sous-ensemble
# couvre le français complet (Latin de base, Latin-1, Œ/œ, Ÿ), la ponctuation
# typographique (U+2000–206F : guillemets « », espaces fines, tirets, …), €, ™, −,
# flèches ←→↑↓. Pour un autre alphabet, ajouter sa plage ici ET dans la ligne
# unicode-range des @font-face de style.css (les deux doivent rester identiques).
# Nécessite uv (https://docs.astral.sh/uv/) : fonttools et brotli sont installés à la volée.
set -euo pipefail
cd "$(dirname "$0")/../.."
src=themes/default/fonts
dst=themes/default/web/assets/fonts
UNICODES='U+0020-007E,U+00A0-00FF,U+0131,U+0152-0153,U+02C6,U+02DA,U+02DC,U+2000-206F,U+20AC,U+2122,U+2190-2193,U+2212,U+2215'
mkdir -p "$dst"
for f in Kalam-Regular Kalam-Bold OpenSans-Regular OpenSans-Italic OpenSans-Bold OpenSans-BoldItalic; do
  uvx --from 'fonttools[woff]' pyftsubset "$src/$f.ttf" \
    --unicodes="$UNICODES" --flavor=woff2 --layout-features='kern,liga,calt,ccmp,locl,mark,mkmk' \
    --no-hinting --desubroutinize --name-IDs='*' --output-file="$dst/$f.woff2"
done
ls -l "$dst"
