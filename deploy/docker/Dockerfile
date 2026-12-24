# syntax=docker/dockerfile:1.7
#
# Ksarovar node image: the post-quantum execution client (ksarovar, customised geth),
# the patched Prysm beacon node and validator client (ML-DSA-44), and the project tools.
#
# Built from source with the project's own scripts (scripts/build.sh), the pinned Go
# toolchain of scripts/install-deps.sh (SHA-256 checked) and the pinned Prysm source of
# scripts/build-prysm.sh. Nothing here changes how the chain works: the containers run
# the same command lines as the systemd units (scripts/net.sh run el|cl|vc N).
#
#   docker build -f deploy/docker/Dockerfile -t ksarovar-node:0.2.0 .     (from the repo root)
#
# No key, password, chain data or genesis file is ever copied into the image
# (deploy/docker/Dockerfile.dockerignore); they are mounted at run time.

ARG DEBIAN_IMAGE=debian:bookworm-slim

# ------------------------------------------------------------------ build
FROM ${DEBIAN_IMAGE} AS build
# Optional CPU cap for the Go build (e.g. --build-arg BUILD_JOBS=4 next to a running network).
ARG BUILD_JOBS=
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl tar patch python3 perl build-essential \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /build
# Only what the build needs (see Dockerfile.dockerignore).
COPY scripts ./scripts
COPY execution ./execution
COPY patches ./patches
COPY tools ./tools

# Go toolchain: version and SHA-256 come from scripts/install-deps.sh (one source of truth).
RUN set -eu; \
    case "$(uname -m)" in x86_64) plat=linux-amd64 ;; aarch64|arm64) plat=linux-arm64 ;; *) echo "unsupported $(uname -m)"; exit 1 ;; esac; \
    ver=$(sed -n 's/^GO_VERSION=//p' scripts/install-deps.sh); \
    want=$(bash -c "source <(sed -n '/^sha() {/,/^}/p' scripts/install-deps.sh); sha go $plat"); \
    mkdir -p .toolchain; \
    curl -fsSL --retry 3 -o /tmp/go.tgz "https://go.dev/dl/go$ver.$plat.tar.gz"; \
    echo "$want  /tmp/go.tgz" | sha256sum -c -; \
    tar -C .toolchain -xzf /tmp/go.tgz; rm /tmp/go.tgz; \
    .toolchain/go/bin/go version

# The project's build: ksarovar + tools, then Prysm + patches/prysm. Module and build
# caches are BuildKit cache mounts, so rebuilds are fast and the image stays small.
RUN --mount=type=cache,id=ksr-gomod,target=/build/.toolchain/gopath \
    --mount=type=cache,id=ksr-gocache,target=/build/.toolchain/gocache \
    --mount=type=cache,id=ksr-prysm-src,target=/build/.toolchain/src \
    --mount=type=cache,id=ksr-downloads,target=/build/.toolchain/downloads \
    set -eu; \
    if [ -n "$BUILD_JOBS" ]; then export GOMAXPROCS="$BUILD_JOBS"; fi; \
    scripts/build.sh; \
    mkdir -p /out/bin; \
    cp bin/ksarovar bin/ksarovar-beacon bin/ksarovar-validator bin/ksarovar-prysmctl bin/ksarovar-valkeys bin/ksr-* /out/bin/; \
    cd /out/bin && sha256sum * > /out/SHA256SUMS

# ------------------------------------------------------------------ runtime
FROM ${DEBIAN_IMAGE} AS runtime
ARG KSR_UID=10001
ARG KSR_GID=10001
# python3: JSON helpers in scripts/net.sh; openssl: net.sh init; curl: health checks;
# util-linux (setpriv): drop root after preparing secrets; tini: PID 1, signals, reaping.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates python3 openssl curl tini util-linux \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --system --gid ${KSR_GID} ksarovar \
 && useradd --system --uid ${KSR_UID} --gid ksarovar --home-dir /nonexistent --shell /usr/sbin/nologin ksarovar

COPY --from=build /out/bin/ /opt/ksarovar/bin/
COPY --from=build /out/SHA256SUMS /opt/ksarovar/SHA256SUMS
COPY scripts/ /opt/ksarovar/scripts/
COPY deploy/docker/entrypoint.sh deploy/docker/node.sh deploy/docker/healthcheck.sh /opt/ksarovar/deploy/docker/

# KSR_PROFILE layout (scripts/env.sh) inside the container. Every entry is a link to
# where the container mounts it, so the image itself stays read-only:
#   values.env  -> /config/values.env           network values (read-only mount)
#   generated   -> /run/ksarovar/generated      genesis (read-only mount) + the Docker peer table
#   validators  -> /config/validators           public deposit data, accounts (read-only mount)
#   secrets     -> /run/ksarovar/secrets        THIS node's keys, copied to tmpfs at start
#   server.env  -> /run/ksarovar/server.env     per-node settings, written from the environment
#   network     -> /data/network                chain data (named volume)
RUN set -eu; \
    mkdir -p /ksr /config /data /run/ksarovar /opt/ksarovar/.toolchain/home; \
    ln -s /config/values.env /ksr/values.env; \
    ln -s /run/ksarovar/generated /ksr/generated; \
    ln -s /config/validators /ksr/validators; \
    ln -s /run/ksarovar/secrets /ksr/secrets; \
    ln -s /run/ksarovar/server.env /ksr/server.env; \
    ln -s /data/network /ksr/network; \
    # The repository's files can be owner-only (mode 0700); the node user must read and run them.
    chmod -R u=rwX,go=rX /opt/ksarovar/scripts /opt/ksarovar/bin /opt/ksarovar/deploy; \
    chmod 755 /opt/ksarovar/scripts/*.sh /opt/ksarovar/bin/* /opt/ksarovar/deploy/docker/*.sh; \
    chown ksarovar:ksarovar /data /opt/ksarovar/.toolchain/home; \
    /opt/ksarovar/bin/ksarovar version | head -3; \
    /opt/ksarovar/bin/ksarovar-beacon --version | head -1

ENV KSR_PROFILE=/ksr \
    KSR_TMPDIR=/tmp \
    PATH=/opt/ksarovar/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

LABEL org.opencontainers.image.title="ksarovar-node" \
      org.opencontainers.image.description="Ksarovar post-quantum EVM node: execution client, beacon node, validator client (ML-DSA-44)" \
      org.opencontainers.image.licenses="GPL-3.0-or-later"

VOLUME ["/data"]
ENTRYPOINT ["/usr/bin/tini", "--", "/opt/ksarovar/deploy/docker/entrypoint.sh"]
CMD ["help"]
