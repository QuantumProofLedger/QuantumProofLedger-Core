#!/usr/bin/env bash
# Produce patches/ksarovar-geth-v1.17.11.patch: every Ksarovar change to
# go-ethereum as a unified diff against the pristine upstream release tarball.
# No git is used. The upstream tarball is downloaded (if needed) and verified
# against the pinned SHA-256 before diffing.
#
# To rebase onto a new upstream release: extract the new tarball, apply this
# patch with `patch -p1`, resolve rejects, run the tests, regenerate.
set -euo pipefail
source "$(dirname "$0")/env.sh"

UPSTREAM_TAG=v1.17.11
UPSTREAM_SHA256=01e6eca1495911838b4af64ba99facfa0245206d5c4e61425c5189178ad53610
WORK="$TMPDIR/upstream-$UPSTREAM_TAG"
TARBALL="$TMPDIR/go-ethereum-$UPSTREAM_TAG.tar.gz"

if [[ ! -f "$TARBALL" ]]; then
  curl -sSL -o "$TARBALL" "https://codeload.github.com/ethereum/go-ethereum/tar.gz/refs/tags/$UPSTREAM_TAG"
fi
echo "$UPSTREAM_SHA256  $TARBALL" | shasum -a 256 -c -
rm -rf "$WORK"; mkdir -p "$WORK"
tar -xzf "$TARBALL" -C "$WORK"
mv "$WORK/go-ethereum-${UPSTREAM_TAG#v}" "$WORK/a"

mkdir -p "$KSR_ROOT/patches"
OUT="$KSR_ROOT/patches/ksarovar-geth-$UPSTREAM_TAG.patch"
# diff exits 1 when differences exist; that is the expected case.
(cd "$WORK" && ln -sfn "$KSR_GETH_SRC" b && diff -ruN a b/ > "$OUT") || [[ $? -eq 1 ]]
rm -f "$WORK/b"
echo "Patch: $OUT"
grep -E '^diff -ruN' "$OUT" | awk '{print "  " $4}' | sed 's#^  b/#  #'
echo "Lines added/removed: +$(grep -c '^+[^+]' "$OUT") / -$(grep -c '^-[^-]' "$OUT")"
