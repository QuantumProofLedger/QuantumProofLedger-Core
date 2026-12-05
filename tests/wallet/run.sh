#!/usr/bin/env bash
# Run every Ksarovar browser-wallet test against the running devnet.
#
#   tests/wallet/run.sh            all tests (Chrome runs headless)
#   tests/wallet/run.sh --headful  show the Chrome window
#
# 1. Go unit tests of the wallet core, natively and compiled to WebAssembly
#    (run under Node); they check every transaction against geth's core/types.
# 2. The built WebAssembly module in Node, including a live transaction.
# 3. The extension in real Google Chrome: create/import/lock/unlock/send in the
#    popup, and a test dapp using the EIP-1193 provider (connect, transfers,
#    contract deployment, message signing, rejections, locking, chain checks).
# Needs: the devnet running (scripts/net.sh start), node >= 18, Google Chrome
# (or KSR_CHROME=/path/to/chrome).
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
cd "$KSR_ROOT"

[[ -f wallet/extension/core/ksr.wasm ]] || scripts/build-wallet.sh

echo "==> 1/3 wallet core unit tests (native)"
(cd tools && ksr_go test -count=1 ./internal/walletcore/ ./internal/pqkeystore/)
echo "==> 1/3 wallet core unit tests (WebAssembly, in Node)"
WASM_EXEC="$GOROOT/lib/wasm/go_js_wasm_exec"
[[ -x "$WASM_EXEC" ]] || WASM_EXEC="$GOROOT/misc/wasm/go_js_wasm_exec"
(cd tools && GOOS=js GOARCH=wasm ksr_go test -count=1 -exec="$WASM_EXEC" ./internal/walletcore/ ./internal/pqkeystore/)

echo "==> 2/3 WebAssembly module in Node (live devnet)"
node tests/wallet/wasm-core.test.cjs

echo "==> 3/3 extension in Chrome (live devnet)"
node tests/wallet/browser.test.cjs --profile "$TMPDIR/wallet-browser" "$@"
