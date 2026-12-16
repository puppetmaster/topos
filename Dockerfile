# syntax=docker/dockerfile:1
# Images de croquis (deux cibles) :
#   docker build --target croquis      -t croquis .        croquis autonome (check, build, serve) ; Typst inclus
#   docker build --target croquis-host -t croquis-host .   service hébergé (docs/hebergement.md) ; Typst inclus
# Multi-architecture (linux/amd64, linux/arm64) avec docker buildx ; voir aussi `task docker:*`
# et .github/workflows/docker.yml (publication sur ghcr.io à chaque version).

ARG GO_IMAGE=golang:1.27.5-alpine3.24
ARG BASE_IMAGE=alpine:3.24

# ---- compilation (sur la machine de construction, pour l'architecture visée) ----
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ ./cmd/croquis ./cmd/croquis-host

# ---- Typst : binaire officiel, somme SHA-256 vérifiée (scripts/typst-release.env) ----
FROM --platform=$BUILDPLATFORM ${BASE_IMAGE} AS typst
RUN apk add --no-cache bash curl xz
COPY scripts/fetch-typst.sh scripts/typst-release.env /fetch/
ARG TARGETARCH
RUN case "$TARGETARCH" in \
      amd64) t=linux-x86_64 ;; \
      arm64) t=linux-arm64 ;; \
      *) echo "architecture non prise en charge : $TARGETARCH" >&2; exit 1 ;; \
    esac && bash /fetch/fetch-typst.sh "$t" /typst

# ---- socle commun : utilisateur sans privilèges, Typst et sa licence ----
FROM ${BASE_IMAGE} AS base
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -u 10001 -s /sbin/nologin topo
COPY --from=typst /typst/typst /usr/local/bin/typst
COPY --from=typst /typst/typst-LICENSE.txt /typst/typst-NOTICE.txt /usr/share/doc/typst/
COPY LICENSE /usr/share/doc/croquis/LICENSE
# utilisateur sans dossier personnel : HOME en /tmp (git, caches), caches précisés par image
ENV TOPO_TYPST=/usr/local/bin/typst HOME=/tmp
LABEL org.opencontainers.image.source="https://github.com/puppetmaster/topos" \
      org.opencontainers.image.licenses="AGPL-3.0-or-later"

# ---- croquis autonome : le topo est monté sur /topo ----
FROM base AS croquis
# git : publication du site sur GitHub Pages (croquis serve, menu Publier)
RUN apk add --no-cache git
COPY --from=build /out/croquis /usr/local/bin/croquis
# ancien nom, pour les commandes déjà écrites (docker run … topo build)
RUN ln -s croquis /usr/local/bin/topo
USER topo
WORKDIR /topo
ENV XDG_CACHE_HOME=/tmp/cache
EXPOSE 8080 8081
ENTRYPOINT ["croquis"]
# écoute réseau : un jeton d'accès est exigé (affiché au démarrage)
CMD ["serve", "/topo", "--addr", "0.0.0.0:8080"]
LABEL org.opencontainers.image.title="croquis" \
      org.opencontainers.image.description="croquis : topos d'escalade en données (PDF, site web, éditeur)"

# ---- service hébergé : configuration par variables TOPO_HOST_* (croquis-host help) ----
FROM base AS croquis-host
COPY --from=build /out/croquis-host /usr/local/bin/croquis-host
RUN mkdir -p /cache && chown topo:topo /cache
USER topo
WORKDIR /cache
# caches de l'éditeur (aperçus, images) sur le volume, avec les miroirs des espaces
ENV XDG_CACHE_HOME=/cache/xdg
VOLUME /cache
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s CMD wget -q -O /dev/null http://127.0.0.1:8080/sante || exit 1
ENTRYPOINT ["croquis-host"]
CMD ["serve", "--addr", "0.0.0.0:8080", "--cache", "/cache"]
LABEL org.opencontainers.image.title="croquis-host" \
      org.opencontainers.image.description="croquis-host : topos d'escalade en service hébergé (PostgreSQL, S3)"
