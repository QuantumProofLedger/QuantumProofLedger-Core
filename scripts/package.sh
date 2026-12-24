#!/usr/bin/env bash
# Make tarballs for moving Ksarovar between machines (written to dist/).
#
#   scripts/package.sh source      source code + scripts + docs. No keys, no chain
#                                  data, no generated genesis, no binaries.
#   scripts/package.sh network     the PUBLIC files a server needs to join this
#                                  network: configs/ (genesis, peer table, accounts,
#                                  deposit data). No secrets.
#   scripts/package.sh node N      node N's SECRET files: P2P keys and validator
#                                  wallet (never the mnemonic). Copy it to node N's server only (scp),
#                                  unpack it in the project folder, then delete the
#                                  tarball on both sides.
set -euo pipefail
source "$(dirname "$0")/env.sh"
cd "$KSR_ROOT"
mkdir -p dist
STAMP=$(date +%Y%m%d-%H%M%S)
export COPYFILE_DISABLE=1   # no macOS ._ metadata files in the tarball

case "${1:-}" in
  source)
    out="dist/ksarovar-source-$STAMP.tar.gz"
    tar -czf "$out" \
      --exclude './secrets' --exclude './network' --exclude './bin' --exclude './.toolchain' \
      --exclude './.tmp' --exclude './dist' --exclude './configs/generated' \
      --exclude './configs/validators' --exclude './configs/network/server.env' \
      --exclude './contracts/node_modules' --exclude './contracts/out' --exclude './contracts/cache' \
      --exclude './contracts/artifacts' --exclude '*.log.tmp' .
    ;;
  network)
    [[ -f configs/generated/genesis-info.env ]] || { echo "No generated network in configs/generated" >&2; exit 1; }
    gh=$(sed -n 's/^EL_GENESIS_HASH=0x//p' configs/generated/genesis-info.env | cut -c1-8)
    out="dist/ksarovar-network-$gh-$STAMP.tar.gz"
    tar -czf "$out" --exclude './configs/network/server.env' ./configs
    ;;
  node)
    n="${2:-}"; [[ "$n" =~ ^[0-9]+$ ]] || { echo "usage: package.sh node N" >&2; exit 1; }
    [[ -d "secrets/p2p/node$n" ]] || { echo "no secrets/p2p/node$n" >&2; exit 1; }
    files=("secrets/p2p/node$n")
    [[ -d "secrets/validators/node$n" ]] && files+=("secrets/validators/node$n")
    out="dist/ksarovar-node$n-SECRET-$STAMP.tar.gz"
    # The mnemonic never goes to a server: it stays in offline backup.
    (umask 077; tar -czf "$out" --exclude 'mnemonic.txt' "${files[@]}")
    echo "SECRET: contains ${files[*]} (without mnemonic.txt). Transfer with scp, then delete it."
    ;;
  *) sed -n '2,12p' "$KSR_ROOT/scripts/package.sh"; exit 1 ;;
esac
echo "$out ($(du -h "$out" | cut -f1))"
# Show the contents so you can check nothing unexpected is inside.
tar -tzf "$out" | grep -v '/$' | sed 's/^/  /' | head -40
[[ $(tar -tzf "$out" | grep -v '/$' | wc -l) -gt 40 ]] && echo "  ... ($(tar -tzf "$out" | grep -v '/$' | wc -l | tr -d ' ') files)"
exit 0
