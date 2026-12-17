#!/usr/bin/env bash
# Construit le paquet de l'application de bureau pour un système, Typst fourni.
#   scripts/package-desktop.sh <cible> <version> <dossier-de-sortie>
# cible : linux-x86_64 | darwin-arm64 | darwin-x86_64 | windows-x86_64
# À lancer sur le système visé (cgo : GTK 4 et WebKitGTK 6 sous Linux, Xcode sous
# macOS ; Windows sans cgo) ; macOS compile aussi l'autre architecture.
#
# Paquets :
#   linux   croquis-desktop-<v>-linux-x86_64.tar.gz : programme, typst, icône, raccourci
#           et install.sh (installation dans ~/.local, sans droits d'administration)
#   darwin  Croquis-<v>-macos-<arch>.zip : Croquis.app (typst dans Contents/Resources),
#           signature ad hoc (non notarisée)
#   windows Croquis-<v>-windows-x86_64.zip : Croquis.exe et typst.exe
set -euo pipefail

target=${1:?usage : package-desktop.sh <cible> <version> <sortie>}
version=${2:?usage : package-desktop.sh <cible> <version> <sortie>}
out=${3:?usage : package-desktop.sh <cible> <version> <sortie>}
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || { echo "version invalide : $version" >&2; exit 1; }

case "$target" in
  linux-x86_64)   goos=linux goarch=amd64 cgo=1 ;;
  darwin-arm64)   goos=darwin goarch=arm64 cgo=1 ;;
  darwin-x86_64)  goos=darwin goarch=amd64 cgo=1 ;;
  windows-x86_64) goos=windows goarch=amd64 cgo=0 ;;
  *) echo "package-desktop.sh : cible inconnue : $target" >&2; exit 1 ;;
esac

mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
ldflags="-s -w -X main.version=$version"
if [ "$goos" = windows ]; then
  ldflags="$ldflags -H windowsgui" # pas de console derrière la fenêtre
fi
build() { # build <fichier>
  if [ "$goos" = windows ]; then # icône et nom de Croquis.exe (ressource Windows, retirée après la compilation)
    (cd "$root/desktop" && go run github.com/tc-hib/go-winres@v0.3.3 simply --arch "$goarch" --out rsrc \
      --icon build/appicon.png --manifest none --product-name Croquis --file-description Croquis \
      --original-filename Croquis.exe)
  fi
  (cd "$root/desktop" && CGO_ENABLED=$cgo GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "$ldflags" -o "$1" .)
  rm -f "$root"/desktop/rsrc_windows_*.syso
}
docs() { # docs <dossier> : licences et mode d'emploi
  cp "$root/LICENSE" "$1/LICENSE.txt"
  cp "$work/typst/typst-LICENSE.txt" "$work/typst/typst-NOTICE.txt" "$1/"
  cat > "$1/LISEZMOI.txt" <<EOF
Croquis $version : topos d'escalade (édition, PDF et site web).

Logiciel libre sous licence AGPL v3 (LICENSE.txt) : https://github.com/puppetmaster/topos
Typst ${TYPST_VERSION} est fourni pour le PDF (licence Apache 2.0 : typst-LICENSE.txt, typst-NOTICE.txt).
Mode d'emploi : https://github.com/puppetmaster/topos/blob/main/desktop/README.md
EOF
}
# shellcheck source=typst-release.env
. "$root/scripts/typst-release.env"
"$root/scripts/fetch-typst.sh" "$target" "$work/typst"

case "$goos" in
linux)
  name=croquis-desktop-$version-$target
  d=$work/$name
  mkdir -p "$d"
  build "$d/croquis-desktop"
  install -m 0755 "$work/typst/typst" "$d/typst"
  cp "$root/desktop/build/appicon.png" "$d/croquis.png"
  cat > "$d/croquis.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Croquis
Comment=Topos d'escalade : édition, PDF et site web
Exec=croquis-desktop %f
Icon=croquis
Terminal=false
Categories=Graphics;Office;
EOF
  cat > "$d/install.sh" <<'EOF'
#!/bin/sh
# Installe Croquis pour l'utilisateur courant (~/.local), sans droits d'administration.
# Nécessite GTK 4 et WebKitGTK 6 (Debian/Ubuntu : libgtk-4-1 libwebkitgtk-6.0-4 ;
# Fedora : gtk4 webkitgtk6.0 ; Arch : gtk4 webkitgtk-6.0).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
lib="${XDG_DATA_HOME:-$HOME/.local/share}"
bin="$HOME/.local/bin"
mkdir -p "$lib/croquis" "$bin" "$lib/applications" "$lib/icons/hicolor/512x512/apps"
cp "$here/croquis-desktop" "$here/typst" "$here"/*.txt "$lib/croquis/"
ln -sf "$lib/croquis/croquis-desktop" "$bin/croquis-desktop"
cp "$here/croquis.png" "$lib/icons/hicolor/512x512/apps/croquis.png"
sed "s#^Exec=croquis-desktop#Exec=$lib/croquis/croquis-desktop#" "$here/croquis.desktop" > "$lib/applications/croquis.desktop"
echo "Croquis installé : menu des applications, ou $bin/croquis-desktop"
EOF
  chmod 0755 "$d/install.sh"
  docs "$d"
  tar -C "$work" -czf "$out/$name.tar.gz" "$name"
  echo "$out/$name.tar.gz"
  ;;
darwin)
  arch=${target#darwin-}
  app=$work/Croquis.app
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  build "$app/Contents/MacOS/croquis-desktop"
  install -m 0755 "$work/typst/typst" "$app/Contents/Resources/typst"
  docs "$app/Contents/Resources"
  # icône : appicon.png -> Croquis.icns (sips et iconutil de macOS)
  set_ico=$work/Croquis.iconset
  mkdir -p "$set_ico"
  for s in 16 32 128 256 512; do
    sips -z $s $s "$root/desktop/build/appicon.png" --out "$set_ico/icon_${s}x${s}.png" >/dev/null
    sips -z $((s * 2)) $((s * 2)) "$root/desktop/build/appicon.png" --out "$set_ico/icon_${s}x${s}@2x.png" >/dev/null
  done
  iconutil -c icns "$set_ico" -o "$app/Contents/Resources/Croquis.icns"
  short=${version#v}
  cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Croquis</string>
  <key>CFBundleDisplayName</key><string>Croquis</string>
  <key>CFBundleIdentifier</key><string>io.github.puppetmaster.topo</string>
  <key>CFBundleExecutable</key><string>croquis-desktop</string>
  <key>CFBundleIconFile</key><string>Croquis</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>${short%%-*}</string>
  <key>CFBundleVersion</key><string>${short}</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>LSApplicationCategoryType</key><string>public.app-category.productivity</string>
</dict>
</plist>
EOF
  codesign --force --deep --sign - "$app" # signature ad hoc : exigée sur Apple Silicon (pas de notarisation)
  name=Croquis-$version-macos-$arch.zip
  (cd "$work" && ditto -c -k --keepParent Croquis.app "$out/$name")
  echo "$out/$name"
  ;;
windows)
  name=Croquis-$version-$target
  d=$work/$name
  mkdir -p "$d"
  build "$d/Croquis.exe"
  cp "$work/typst/typst.exe" "$d/typst.exe"
  docs "$d"
  if command -v zip >/dev/null; then
    (cd "$work" && zip -qr "$out/$name.zip" "$name")
  elif command -v 7z >/dev/null; then # runner Windows : chemins en « / » (zip standard)
    (cd "$work" && 7z a -tzip -bso0 -bsp0 "$(cygpath -w "$out/$name.zip")" "$name")
  else
    powershell -NoProfile -Command "Compress-Archive -Path '$(cygpath -w "$d")' -DestinationPath '$(cygpath -w "$out/$name.zip")'"
  fi
  echo "$out/$name.zip"
  ;;
esac
