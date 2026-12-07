#!/usr/bin/env bash
# Download the exact third-party tools Ksarovar uses, verify their SHA-256, and
# put them inside the project (Go -> .toolchain/go, binaries -> bin/).
# Nothing is installed system-wide and no sudo is needed.
#
#   scripts/install-deps.sh            Go, Prysm, eth2-val-tools, Foundry
#   scripts/install-deps.sh --no-foundry   skip Foundry (not needed on a pure node server)
#
# Supported: linux-amd64, linux-arm64, darwin-amd64 (Intel Mac), darwin-arm64 (Apple Silicon).
# Checksums are pinned below. They were taken from the official sources
# (Go: go-ethereum build/checksums.txt; Prysm: the release's .sha256 files;
# Foundry: GitHub release asset digests) and the darwin-amd64 ones were
# checked against the binaries used for the Ksarovar devnet tests.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FOUNDRY=1; [[ "${1:-}" == "--no-foundry" ]] && FOUNDRY=0

GO_VERSION=1.27.4
PRYSM_VERSION=v7.3.2
FOUNDRY_VERSION=v1.10.1
ETH2_VAL_TOOLS_VERSION=v0.2.3

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)  PLAT=linux-amd64 ;;
  Linux-aarch64|Linux-arm64) PLAT=linux-arm64 ;;
  Darwin-x86_64) PLAT=darwin-amd64 ;;
  Darwin-arm64)  PLAT=darwin-arm64 ;;
  *) echo "Unsupported platform $(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac

sha() {  # name platform -> pinned sha256
  case "$1:$2" in
    go:linux-amd64)  echo 7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840 ;;
    go:linux-arm64)  echo 3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92 ;;
    go:darwin-amd64) echo 2b799377704ef12db39bd254995d5c348c9cc8d86562ca817724390e56c38f43 ;;
    go:darwin-arm64) echo 91a44a2b8a716600ad94a4f143e156116620db8828086a6e3602291be9bd0bb4 ;;
    beacon-chain:linux-amd64)  echo 6aa73b8718370c295cb1c30b86bb80f6680e962f89b53dd438cde31a5301f0ab ;;
    beacon-chain:linux-arm64)  echo da9020748fb596d82c6b27d102b3b1386ed99f39fe62a391421a1511c1ca5648 ;;
    beacon-chain:darwin-amd64) echo 8129d475d0b2496b47d942dd5a9aa37ef4c803b350573ebb16d79ab9c400d640 ;;
    beacon-chain:darwin-arm64) echo 7a7baa676547b11e5a3f99e7cbafdec482f3c8d0d95b6dc218c8563fa009bc98 ;;
    validator:linux-amd64)  echo 147d11477e2023bd99236715d6bb638dadfca6e35986e1b6a7fa6ca62e56ac75 ;;
    validator:linux-arm64)  echo a0869b6f3e266a86fc170413ed0c0f2e8e1141e5e3f9bd89bf948513253fb87f ;;
    validator:darwin-amd64) echo dfb1255aafff8a18a3d199040d46f976155ff6f29fbfb211d4b6ab893eee8ee2 ;;
    validator:darwin-arm64) echo 96756145936d30fa5b66cc43eb977aaafaf339808c2590848eb9726e2ce4305b ;;
    prysmctl:linux-amd64)  echo 1137bc3b31c81058f4e23e00a1433e19be44fe8b3916b226ff1f9ccf67849103 ;;
    prysmctl:linux-arm64)  echo 22cbc431c8ee380e07ba46e088f78eda4b193de095ffe45586a06ec66406b3d6 ;;
    prysmctl:darwin-amd64) echo 0d38b849a20d6ec23e609f4b4ccfda547fe774346d95693078b7c254f2f69de4 ;;
    prysmctl:darwin-arm64) echo 58aeb6c8a06be0156d907eb7cefb96657d4e7f523adef6b5a9a9eda8aa4d34bd ;;
    foundry:linux-amd64)  echo 577ba5548f74748c7e75bd324a98084b8812b1a34001b5c9527c832975ad06bc ;;
    foundry:linux-arm64)  echo a040ac0f6ec0953ede57a7a130d46b43f185a5167feb69856e37ef03710b230d ;;
    foundry:darwin-amd64) echo 5d03bb4789491171a6ad67db8283cc613cbff5710dceb1a973c2fc62a82422b7 ;;
    foundry:darwin-arm64) echo c9b7a341c64bc707d61b020f22370060640a904c6e84324881b3f9fb434b9f88 ;;
    *) echo "no pinned checksum for $1 on $2" >&2; exit 1 ;;
  esac
}

for t in curl tar shasum openssl python3; do
  command -v "$t" >/dev/null || { [[ "$t" == shasum ]] && command -v sha256sum >/dev/null; } \
    || { echo "Missing system tool: $t (install it with your package manager)" >&2; exit 1; }
done
sum256() { if command -v sha256sum >/dev/null; then sha256sum "$1" | awk '{print $1}'; else shasum -a 256 "$1" | awk '{print $1}'; fi; }

DL="$ROOT/.toolchain/downloads"
mkdir -p "$DL" "$ROOT/bin"
fetch() {  # url file expected-sha
  local url=$1 out=$2 want=$3
  if [[ ! -f "$out" || "$(sum256 "$out")" != "$want" ]]; then
    echo "    downloading $url"
    curl -fL --retry 3 -o "$out.part" "$url"
    mv "$out.part" "$out"
  fi
  local got; got=$(sum256 "$out")
  [[ "$got" == "$want" ]] || { echo "CHECKSUM MISMATCH for $out: got $got, want $want" >&2; rm -f "$out"; exit 1; }
  echo "    sha256 ok  $(basename "$out")"
}

echo "==> Go $GO_VERSION ($PLAT)"
if [[ -x "$ROOT/.toolchain/go/bin/go" ]] && "$ROOT/.toolchain/go/bin/go" version | grep -q "go$GO_VERSION "; then
  echo "    already installed"
else
  f="$DL/go$GO_VERSION.$PLAT.tar.gz"
  fetch "https://go.dev/dl/go$GO_VERSION.$PLAT.tar.gz" "$f" "$(sha go "$PLAT")"
  rm -rf "$ROOT/.toolchain/go"; tar -C "$ROOT/.toolchain" -xzf "$f"
fi

echo "==> Prysm $PRYSM_VERSION"
for b in beacon-chain validator prysmctl; do
  f="$DL/$b-$PRYSM_VERSION-$PLAT"
  fetch "https://github.com/OffchainLabs/prysm/releases/download/$PRYSM_VERSION/$b-$PRYSM_VERSION-$PLAT" "$f" "$(sha "$b" "$PLAT")"
  install -m 755 "$f" "$ROOT/bin/$b"
done

echo "==> eth2-val-tools $ETH2_VAL_TOOLS_VERSION (built from source; module hashes checked by Go's checksum database)"
# shellcheck source=env.sh
source "$ROOT/scripts/env.sh"
GOBIN="$ROOT/bin" ksr_go install "github.com/protolambda/eth2-val-tools@$ETH2_VAL_TOOLS_VERSION"

if (( FOUNDRY )); then
  echo "==> Foundry $FOUNDRY_VERSION (forge, cast)"
  p=${PLAT/-/_}
  f="$DL/foundry_${FOUNDRY_VERSION}_$p.tar.gz"
  fetch "https://github.com/foundry-rs/foundry/releases/download/$FOUNDRY_VERSION/foundry_${FOUNDRY_VERSION}_$p.tar.gz" "$f" "$(sha foundry "$PLAT")"
  tmp="$DL/foundry-x"; rm -rf "$tmp"; mkdir -p "$tmp"; tar -C "$tmp" -xzf "$f"
  install -m 755 "$tmp/forge" "$tmp/cast" "$ROOT/bin/"; rm -rf "$tmp"
fi

echo "==> Installed into $ROOT/bin:"
ls "$ROOT/bin"
echo "Next: scripts/build.sh"
