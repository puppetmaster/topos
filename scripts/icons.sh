#!/usr/bin/env bash
# Icônes de l'application, depuis le logo (desktop/build/appicon.svg) : application de bureau
# (appicon.png, aussi pour les paquets Linux et macOS et, via go-winres, pour Croquis.exe) et Android
# (ic_launcher.png). L'icône de notification Android (res/drawable/ic_notif.xml) est le même dessin en une
# couleur, à retoucher à la main.
# À relancer après une modification du logo ; demande rsvg-convert (librsvg).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
src=$root/desktop/build/appicon.svg
rsvg-convert -w 512 -h 512 "$src" -o "$root/desktop/build/appicon.png"
rsvg-convert -w 512 -h 512 "$src" -o "$root/android/app/src/main/res/mipmap-xxxhdpi/ic_launcher.png"
