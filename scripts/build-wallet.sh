#!/usr/bin/env bash
# Build the Ksarovar browser wallet (Chrome / Brave / Edge, Manifest V3).
#
#   scripts/build-wallet.sh
#
# Compiles the signing core (tools/cmd/ksr-wallet-wasm) to WebAssembly with the
# pinned Go toolchain, copies Go's matching wasm_exec.js next to it, and packs
# the extension into bin/ksarovar-wallet.zip.
#
# Install: chrome://extensions -> Developer mode -> "Load unpacked" ->
#          select wallet/extension
set -euo pipefail
source "$(dirname "$0")/env.sh"

EXT="$KSR_ROOT/wallet/extension"
mkdir -p "$EXT/core"
echo "==> Go: $(ksr_go version)"
echo "==> Building the wallet core (WebAssembly)"
(cd "$KSR_ROOT/tools" && GOOS=js GOARCH=wasm ksr_go build -trimpath -buildvcs=false -ldflags="-s -w" \
  -o "$EXT/core/ksr.wasm" ./cmd/ksr-wallet-wasm)
# wasm_exec.js must come from the same Go release as the module.
WASM_EXEC="$GOROOT/lib/wasm/wasm_exec.js"
[[ -f "$WASM_EXEC" ]] || WASM_EXEC="$GOROOT/misc/wasm/wasm_exec.js"
cp "$WASM_EXEC" "$EXT/core/wasm_exec.js"

VERSION=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' "$EXT/manifest.json")
ZIP="$KSR_ROOT/bin/ksarovar-wallet.zip"
mkdir -p "$KSR_ROOT/bin"
rm -f "$ZIP"
(cd "$EXT" && zip -q -r -X "$ZIP" . -x '.*')
echo "==> Wallet $VERSION"
shasum -a 256 "$EXT/core/ksr.wasm" "$ZIP" | sed 's/^/    sha256 /'
echo "    Load unpacked: $EXT"
