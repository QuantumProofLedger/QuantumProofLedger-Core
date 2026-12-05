#!/usr/bin/env bash
# Build the Ksarovar execution client and the project tools into bin/.
# Reproducible: pinned Go toolchain (.toolchain/go), -trimpath, no VCS stamping.
set -euo pipefail
source "$(dirname "$0")/env.sh"

echo "==> Go: $(ksr_go version)"
echo "==> Building ksarovar (customised geth) from $KSR_GETH_SRC"
(cd "$KSR_GETH_SRC" && ksr_go build -trimpath -buildvcs=false -o "$KSR_ROOT/bin/ksarovar" ./cmd/geth)
echo "==> Building tools"
(cd "$KSR_ROOT/tools" && GOBIN="$KSR_ROOT/bin" ksr_go install -trimpath -buildvcs=false ./cmd/...)
"$KSR_ROOT/bin/ksarovar" version | sed 's/^/    /'
shasum -a 256 "$KSR_ROOT/bin/ksarovar" | sed 's/^/    sha256 /'
