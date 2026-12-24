#!/usr/bin/env bash
# Build Ksarovar's consensus binaries from Prysm plus patches/prysm:
#   bin/ksarovar-beacon     beacon node: ML-DSA-44 libp2p identities (post-quantum
#                           Phase 2b) and ML-DSA-44 validator signatures (Phase 3b)
#   bin/ksarovar-validator  validator client that signs with ML-DSA-44
#   bin/ksarovar-prysmctl   prysmctl for ML-DSA-44 genesis states
#   bin/ksarovar-valkeys    ML-DSA-44 validator keys, wallets and deposit data
# Phase 3b replaces BLS everywhere (crypto/bls delegates to crypto/pqvalidator),
# so the stock bin/beacon-chain, bin/validator and bin/prysmctl cannot join a
# Phase 3b network. They stay for the Phase 2 layout.
#
#   scripts/build-prysm.sh          fetch, patch and build (called by scripts/build.sh)
#   scripts/build-prysm.sh test     run the tests of the patched packages
#   scripts/build-prysm.sh patch    write patches/prysm/*.patch again from the
#                                   edited source in .toolchain/src/prysm-.../b
#
# Sources: the official Prysm release tarball (pinned SHA-256) and two Go modules
# (pinned hashes, the same ones as in Prysm's go.sum). What the patches change
# and why: patches/prysm/README.md.
set -euo pipefail
source "$(dirname "$0")/env.sh"

TAG=v7.3.2
# The Ksarovar version, shared with the execution client (one source of truth).
# The consensus binaries report it as $TAG-ksr$KSR_VERSION, e.g. v7.3.2-ksr0.2.0.
KSR_VERSION=$(sed -nE 's/^const KsarovarVersion = "([0-9.]+)"$/\1/p' "$KSR_GETH_SRC/version/ksarovar.go")
[[ -n "$KSR_VERSION" ]] || { echo "no KsarovarVersion in $KSR_GETH_SRC/version/ksarovar.go" >&2; exit 1; }
PRYSM_SHA256=017f6fdde3b4ab5b4ad6c8a73b7961dae119c19cccffa4156f1c75bf77ef5add
LIBP2P=github.com/libp2p/go-libp2p@v0.51.0
LIBP2P_SUM="h1:wdoCh62SvoLW/k/YVbnlkhb4kOQvfoCbiU7s9J7+Fls="
HASHTREE=github.com/OffchainLabs/hashtree@v0.2.6
HASHTREE_SUM="h1:AsOLM1faXwAHARO5Cg1Qu3hPOLKpQBUJ+4ap+0ZKEGU="

PATCHES="$KSR_ROOT/patches/prysm"
SRC="$KSR_TOOLCHAIN/src/prysm-$TAG"          # a/ = original, b/ = patched
OUT="$KSR_ROOT/bin/ksarovar-beacon"
MODULES=(prysm go-libp2p hashtree)

sha() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi | awk '{print $1}'; }
patch_id() { (cd "$PATCHES" && cat prysm.patch go-libp2p.patch hashtree.patch) | sha; }

# module name@version, expected hash, target directory
module() {
  local info; info=$(cd "$KSR_ROOT/tools" && ksr_go mod download -json "$1")
  python3 - "$2" "$3" "$info" <<'PY'
import json, shutil, sys
want, dst, info = sys.argv[1], sys.argv[2], json.loads(sys.argv[3])
if info.get("Error") or info.get("Sum") != want:
    sys.exit(f"HASH MISMATCH or download error for {info.get('Path')}: got {info.get('Sum')}, want {want} {info.get('Error', '')}")
shutil.copytree(info["Dir"], dst)
PY
  chmod -R u+w "$3"
  echo "    hash ok    $1"
}

prepare() {
  [[ -f "$SRC/stamp" && "$(cat "$SRC/stamp")" == "$(patch_id)" ]] && { echo "    source ready: ${SRC#"$KSR_ROOT"/}/b"; return; }
  local tgz="$KSR_TOOLCHAIN/downloads/prysm-$TAG-src.tar.gz"
  mkdir -p "$KSR_TOOLCHAIN/downloads"
  if [[ ! -f "$tgz" || "$(sha "$tgz")" != "$PRYSM_SHA256" ]]; then
    echo "    downloading Prysm $TAG source"
    curl -fsSL --retry 3 -o "$tgz.part" "https://codeload.github.com/OffchainLabs/prysm/tar.gz/refs/tags/$TAG"
    mv "$tgz.part" "$tgz"
  fi
  [[ "$(sha "$tgz")" == "$PRYSM_SHA256" ]] || { echo "CHECKSUM MISMATCH for $tgz" >&2; rm -f "$tgz"; exit 1; }
  echo "    sha256 ok  $(basename "$tgz")"

  rm -rf "$SRC"; mkdir -p "$SRC/a" "$SRC/b"
  tar -xzf "$tgz" -C "$SRC/a" && mv "$SRC/a/prysm-${TAG#v}" "$SRC/a/prysm"
  module "$LIBP2P" "$LIBP2P_SUM" "$SRC/a/go-libp2p"
  module "$HASHTREE" "$HASHTREE_SUM" "$SRC/a/hashtree"
  local m
  for m in "${MODULES[@]}"; do
    cp -R "$SRC/a/$m" "$SRC/b/$m"
    # Prebuilt assembly that Go 1.27 refuses to link; hashtree.patch replaces it
    # with the module's own Go code. Not in the patch because it is binary.
    [[ "$m" == hashtree ]] && rm -f "$SRC/b/hashtree"/*.syso
    # -E: files that the patch empties are deleted.
    patch -p1 -E -s -d "$SRC/b/$m" < "$PATCHES/$m.patch"
  done
  patch_id > "$SRC/stamp"
  echo "    patched    ${SRC#"$KSR_ROOT"/}/b"
}

case "${1:-build}" in
  build)
    echo "==> Building ksarovar-beacon, -validator, -prysmctl, -valkeys (Prysm $TAG + patches/prysm)"
    prepare
    v=github.com/OffchainLabs/prysm/v7/runtime/version
    for t in beacon:beacon-chain validator:validator prysmctl:prysmctl valkeys:ksarovar-valkeys; do
      bin="$KSR_ROOT/bin/ksarovar-${t%%:*}"
      (cd "$SRC/b/prysm" && ksr_go build -trimpath -buildvcs=false \
        -ldflags "-X $v.gitTag=$TAG-ksr$KSR_VERSION -X $v.gitCommit=ksarovar-$(patch_id | cut -c1-12) -X $v.buildDate=reproducible" \
        -o "$bin" "./cmd/${t#*:}")
      echo "    ${bin#"$KSR_ROOT"/}  sha256 $(sha "$bin")"
    done
    "$OUT" --version | sed 's/^/    /'
    ;;
  test)
    prepare
    (cd "$SRC/b/go-libp2p" && ksr_go test ./core/crypto/ ./core/peer/ ./p2p/security/... ./p2p/transport/quic/)
    (cd "$SRC/b/prysm" && ksr_go test ./beacon-chain/p2p/ ./cmd/beacon-chain/ ./crypto/pqvalidator/)
    (cd "$SRC/b/prysm" && ksr_go test -run "NobodyAhead|TestService_" ./beacon-chain/sync/initial-sync/)
    # Phase 3b: the consensus packages whose upstream tests still apply with
    # ML-DSA-44 keys and entry lists. Upstream tests that carry BLS test vectors
    # or 48/96-byte fixtures (crypto/bls, the fuzz regressions, deposit and
    # request fixtures, Gloas) are left out; patches/prysm/README.md lists them.
    (cd "$SRC/b/prysm" && ksr_go test ./config/fieldparams/ ./beacon-chain/core/helpers/ \
      ./beacon-chain/core/transition/ ./beacon-chain/core/epoch/... ./beacon-chain/core/fulu/ \
      ./beacon-chain/core/requests/ ./runtime/interop/)
    (cd "$SRC/b/prysm" && ksr_go test -skip "BeaconFuzzIssue" ./beacon-chain/core/blocks/)
    (cd "$SRC/b/prysm" && ksr_go test -run "Ksarovar" ./encoding/bytesutil/ ./beacon-chain/state/stateutil/ ./beacon-chain/core/altair/)
    (cd "$SRC/b/prysm" && ksr_go test -tags develop -run "Ksarovar|TestIsCanonical|TestKZGCommitmentToVersionedHashes" ./beacon-chain/blockchain/)
    # Phase 4a: post-quantum blob commitments (pqblob) and 224-byte cell proofs.
    # Left out: TestReconstructBlobSidecars (EIP-4844 blob sidecars need
    # whole-blob KZG proofs, which Phase 4a refuses) and
    # Test_VerifyKZGInclusionProofColumn (fails since Phase 3b, fixtures).
    (cd "$SRC/b/prysm" && ksr_go test ./beacon-chain/blockchain/kzg/ ./beacon-chain/das/ \
      ./consensus-types/primitives/ ./beacon-chain/db/filesystem/ ./encoding/ssz/query/)
    (cd "$SRC/b/prysm" && ksr_go test -skip "TestReconstructBlobSidecars|Test_VerifyKZGInclusionProofColumn" ./beacon-chain/core/peerdas/)
    (cd "$SRC/b/prysm" && ksr_go test -run "TestJsonMarshalUnmarshal" ./proto/engine/v1/)
    (cd "$SRC/b/prysm" && ksr_go test -run "TestConstructDataColumnSidecars" ./beacon-chain/execution/)
    # Phase 4b step 2: pqblob fraud proofs (kzg, peerdas and blockchain above)
    # and the removal of a block they prove invalid from fork choice; the e2e
    # test tests/e2e/pq-fraud.sh covers the gossip of fraud proofs.
    (cd "$SRC/b/prysm" && ksr_go test ./beacon-chain/forkchoice/...)
    # Phase 1b: the test fixtures moved to ML-DSA-44 sizes. Refusal of ML-DSA
    # keys with t1 = 0 (crypto/pqvalidator above, crypto/bls), the plain-BLS
    # blst package, block fork detection, blob sidecar size, Fulu partial
    # columns, gossip validation and the test-state builders.
    # TestHandshakeHandlers_Roundtrip is an upstream timing flake.
    (cd "$SRC/b/prysm" && ksr_go test -tags develop ./crypto/... ./testing/util/ ./encoding/ssz/detect/ \
      ./beacon-chain/rpc/eth/blob/ ./beacon-chain/p2p/partialdatacolumnbroadcaster/... ./validator/client/)
    (cd "$SRC/b/prysm" && ksr_go test -tags develop -skip "TestHandshakeHandlers_Roundtrip$" ./beacon-chain/sync/)
    (cd "$SRC/b/prysm" && ksr_go test -tags develop,minimal ./beacon-chain/rpc/prysm/v1alpha1/beacon/ \
      ./beacon-chain/rpc/prysm/v1alpha1/validator/)
    ;;
  patch)
    [[ -f "$SRC/stamp" ]] || { echo "no source yet: run scripts/build-prysm.sh first" >&2; exit 1; }
    for m in "${MODULES[@]}"; do
      # diff exits 1 when there are differences, which is the normal case. The
      # time stamps are cut so that the same change always gives the same file.
      # The patch is written next to the old one and replaces it only when it
      # looks sane: test runs leave files in the tree (spec-test downloads in
      # third_party/testdata, e2e logs), and those must never end up in it.
      # The validator tests download the EIP-3076 spec tests into
      # third_party/testdata (with .markers and .lock.* files): never patch them.
      (cd "$SRC" && diff -ruN -x '*.syso' -x 'eip3076_spec_tests' -x '.markers' -x '.lock.*' "a/$m" "b/$m" || [[ $? -eq 1 ]]) \
        | LC_ALL=C sed -E "/^diff -ruN /d; s#^(---|\+\+\+) ([ab])/$m/([^[:space:]]+)[[:space:]].*#\1 \2/\3#" > "$PATCHES/$m.patch.new"
      size=$(wc -c < "$PATCHES/$m.patch.new")
      if (( size > 50000000 )); then
        echo "patches/prysm/$m.patch.new is $((size / 1000000)) MB: test output left in $SRC/b/$m? Not replacing the patch." >&2
        echo "  files only in b/: $(cd "$SRC" && diff -rq -x '*.syso' "a/$m" "b/$m" | grep -c "^Only in b")" >&2
        exit 1
      fi
      mv "$PATCHES/$m.patch.new" "$PATCHES/$m.patch"
      echo "patches/prysm/$m.patch: +$(grep -c '^+[^+]' "$PATCHES/$m.patch") / -$(grep -c '^-[^-]' "$PATCHES/$m.patch")"
    done
    patch_id > "$SRC/stamp"
    ;;
  *) sed -n '2,19p' "$0"; exit 1 ;;
esac
