# syntax=docker/dockerfile:1
# Images de topo (deux cibles) :
#   docker build --target topo      -t topo .        topo autonome (check, build, serve) ; Typst inclus
#   docker build --target topo-host -t topo-host .   service hébergé (docs/hebergement.md) ; Typst inclus
# Multi-architecture (linux/amd64, linux/arm64) avec docker buildx ; voir aussi `task docker:*`
# et .github/workflows/docker.yml (publication sur ghcr.io à chaque version).

ARG GO_IMAGE=golang:1.27.4-alpine3.24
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
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ ./cmd/topo ./cmd/topo-host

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
COPY LICENSE /usr/share/doc/topo/LICENSE
# utilisateur sans dossier personnel : HOME en /tmp (git, caches), caches précisés par image
ENV TOPO_TYPST=/usr/local/bin/typst HOME=/tmp
LABEL org.opencontainers.image.source="https://github.com/puppetmaster/topos" \
      org.opencontainers.image.licenses="AGPL-3.0-or-later"

# ---- topo autonome : le topo est monté sur /topo ----
FROM base AS topo
# git : publication du site sur GitHub Pages (topo serve, menu Publier)
RUN apk add --no-cache git
COPY --from=build /out/topo /usr/local/bin/topo
USER topo
WORKDIR /topo
ENV XDG_CACHE_HOME=/tmp/cache
EXPOSE 8080 8081
ENTRYPOINT ["topo"]
# écoute réseau : un jeton d'accès est exigé (affiché au démarrage)
CMD ["serve", "/topo", "--addr", "0.0.0.0:8080"]
LABEL org.opencontainers.image.title="topo" \
      org.opencontainers.image.description="topo : topos d'escalade en données (PDF, site web, éditeur)"

# ---- service hébergé : configuration par variables TOPO_HOST_* (topo-host help) ----
FROM base AS topo-host
COPY --from=build /out/topo-host /usr/local/bin/topo-host
RUN mkdir -p /cache && chown topo:topo /cache
USER topo
WORKDIR /cache
# caches de l'éditeur (aperçus, images) sur le volume, avec les miroirs des espaces
ENV XDG_CACHE_HOME=/cache/xdg
VOLUME /cache
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s CMD wget -q -O /dev/null http://127.0.0.1:8080/sante || exit 1
ENTRYPOINT ["topo-host"]
CMD ["serve", "--addr", "0.0.0.0:8080", "--cache", "/cache"]
LABEL org.opencontainers.image.title="topo-host" \
      org.opencontainers.image.description="topo-host : topos d'escalade en service hébergé (PostgreSQL, S3)"
