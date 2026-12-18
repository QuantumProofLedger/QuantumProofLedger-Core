#!/usr/bin/env bash
# Add a set of validator keys to a node that already runs validators.
#
#   scripts/import-validators.sh <set-name> <node-number>
#
# Imports every keystore of secrets/validators/<set-name>/assigned/keys into
# node N's Prysm wallet (secrets/validators/nodeN/assigned/prysm), restarting
# node N's validator client around the import.
#
# SAFETY: a validator key must run on exactly ONE validator client. Running the
# same key twice gets it slashed. Do not import a set into two nodes, and do not
# import a set named nodeM into another node while node M is running.
set -euo pipefail
source "$(dirname "$0")/env.sh"
export HOME="$KSR_TOOLCHAIN/home"

SET="${1:-}"; N="${2:-}"
[[ -n "$SET" && "$N" =~ ^[0-9]+$ ]] || { sed -n '2,12p' "$0"; exit 1; }
SRC="$KSR_SECRETS/validators/$SET/assigned"
DST="$KSR_SECRETS/validators/node$N"
[[ -d "$SRC/keys" ]] || { echo "No keystores in $SRC/keys" >&2; exit 1; }
[[ -d "$DST/assigned/prysm" && -f "$DST/wallet-password.txt" ]] || { echo "node$N has no Prysm wallet in $DST" >&2; exit 1; }
[[ "$SET" != "node$N" ]] || { echo "Set node$N is already node $N's wallet" >&2; exit 1; }
MARK="$KSR_SECRETS/validators/$SET/IMPORTED_INTO"
[[ -f "$MARK" ]] && { echo "Set $SET was already imported into $(cat "$MARK"). Refusing (one key = one validator client)." >&2; exit 1; }

"$KSR_ROOT/scripts/net.sh" stop-vc "$N" || true
count=0
# Keystore folders are named by validator ID (keccak256 of the ML-DSA-44 key):
# a 1312-byte public key in hex is too long for a file name.
for k in "$SRC"/keys/0x*; do
  pk=$(basename "$k")
  ksarovar-validator accounts import --accept-terms-of-use \
    --wallet-dir "$DST/assigned/prysm" --wallet-password-file "$DST/wallet-password.txt" \
    --keys-dir "$k/voting-keystore.json" --account-password-file "$SRC/secrets/$pk" >/dev/null 2>&1 \
    || { echo "import of ${pk:0:18}.. failed; node$N's validator client is stopped (start it with net.sh start-vc $N)" >&2; exit 1; }
  echo "imported ${pk:0:18}.. into node$N"
  count=$((count + 1))
done
echo "node$N" > "$MARK"
echo "$SET: $count key(s) imported into node$N on $(date -u +%FT%TZ)" >> "$KSR_VALIDATORS/assignments.txt"
"$KSR_ROOT/scripts/net.sh" start-vc "$N"
ksarovar-validator accounts list --accept-terms-of-use --wallet-dir "$DST/assigned/prysm" \
  --wallet-password-file "$DST/wallet-password.txt" 2>/dev/null | grep -c "validating public key" \
  | sed "s/^/node$N wallet now holds this many keys: /"
