#!/bin/sh
# Compile git en binaire statique (musl), pour l'application Android : git et son assistant
# https (git-remote-https), sans dépendance ; à lancer dans l'image de GIT_BUILD_IMAGE (Alpine),
# sur la machine de l'architecture visée (arm64 pour Android) :
#   docker run --rm -v "$PWD:/src:ro" -v "$PWD/out:/out" alpine:3.22 sh /src/scripts/build-git-static.sh /out
# Résultat : /out/git-<version>-linux-<arch>.tar.gz (git, git-remote-https, COPYING).
# Sur Android : pas de /bin/sh (SHELL_PATH), pas de configuration système, pas de modèles
# (GIT_TEMPLATE_DIR) ; les certificats viennent de GIT_SSL_CAINFO (voir MainActivity).
set -eu

out=${1:?usage : build-git-static.sh <dossier>}
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=git-release.env
. "$here/git-release.env"

apk add --no-cache build-base linux-headers curl pkgconf perl \
  openssl-dev openssl-libs-static zlib-dev zlib-static >/dev/null

# le shell de git sur Android ; make s'en sert aussi pendant la construction
mkdir -p /system/bin
[ -e /system/bin/sh ] || ln -s /bin/sh /system/bin/sh

w=$(mktemp -d)
cd "$w"
curl --fail --silent --show-error --location --retry 3 -o git.tar.xz \
  "https://mirrors.edge.kernel.org/pub/software/scm/git/git-${GIT_VERSION}.tar.xz"
echo "${GIT_SRC_SHA256}  git.tar.xz" | sha256sum -c -s

# curl minimal (https seulement, OpenSSL, zlib) : celui d'Alpine tire des bibliothèques dont les
# symboles se heurtent à ceux de git (libidn2 : error)
curl --fail --silent --show-error --location --retry 3 -o curl.tar.xz \
  "https://curl.se/download/curl-${CURL_VERSION}.tar.xz"
echo "${CURL_SRC_SHA256}  curl.tar.xz" | sha256sum -c -s
tar -xJf curl.tar.xz
(cd "curl-${CURL_VERSION}" && ./configure --prefix="$w/curl" --disable-shared --enable-static \
  --with-openssl --with-zlib --without-libpsl --without-libidn2 --without-brotli --without-zstd \
  --without-nghttp2 --without-libssh2 --disable-ldap --disable-rtsp --disable-dict --disable-telnet \
  --disable-tftp --disable-pop3 --disable-imap --disable-smtp --disable-gopher --disable-mqtt \
  --disable-smb --disable-manual --disable-docs --without-ca-bundle --without-ca-path >/dev/null \
  && make -j"$(nproc)" >/dev/null && make install >/dev/null)

tar -xJf git.tar.xz
cd "git-${GIT_VERSION}"

make -j"$(nproc)" git git-remote-http \
  prefix=/nonexistent \
  SHELL_PATH=/system/bin/sh \
  NO_GETTEXT=1 NO_TCLTK=1 NO_PERL=1 NO_PYTHON=1 NO_EXPAT=1 NO_INSTALL_HARDLINKS=1 NO_REGEX=NeedsStartEnd NO_RUST=1 \
  CFLAGS="-O2" LDFLAGS="-static -s" \
  CURLDIR="$w/curl" CURL_LDFLAGS="$(PKG_CONFIG_PATH=$w/curl/lib/pkgconfig pkg-config --static --libs libcurl)" >/dev/null

arch=$(uname -m)
case "$arch" in aarch64) arch=arm64 ;; esac
pkg=$w/pkg
mkdir -p "$pkg"
cp git "$pkg/git"
cp git-remote-http "$pkg/git-remote-https"
cp COPYING "$pkg/COPYING"
file "$pkg/git" 2>/dev/null || true
mkdir -p "$out"
tar -czf "$out/git-${GIT_VERSION}-linux-${arch}.tar.gz" -C "$pkg" git git-remote-https COPYING
sha256sum "$out/git-${GIT_VERSION}-linux-${arch}.tar.gz"
