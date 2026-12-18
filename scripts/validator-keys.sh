#!/usr/bin/env bash
# Create keys for NEW validators that join after genesis.
#
#   scripts/validator-keys.sh <set-name> <count> [withdrawal-address]
#
#   set-name            folder name under secrets/validators/. Use "nodeN" to make
#                       these the validators of node N (net.sh then starts a
#                       validator client for node N automatically). Use any other
#                       name (e.g. "batch2") to import them into a node that
#                       already runs validators (scripts/import-validators.sh).
#   count               how many validators (each needs a 32 KSR deposit)
#   withdrawal-address  where rewards and the stake go when the validator exits.
#                       Default: the address named <set-name> in accounts.json.
#
# Creates (never overwrites):
#   secrets/validators/<set>/mnemonic.txt          NEW 24-word mnemonic: back it up offline
#   secrets/validators/<set>/assigned/prysm/       Prysm wallet with the keys
#   secrets/validators/<set>/wallet-password.txt   its password
#   secrets/validators/<set>/assigned/keys|secrets EIP-2335 keystores + passwords (for import),
#                                                  one folder per key, named by validator ID
#   configs/validators/deposits/<set>.json         deposit data (public; used by deposit.sh)
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"

SET="${1:-}"; COUNT="${2:-}"; WADDR="${3:-}"
[[ -n "$SET" && "$COUNT" =~ ^[1-9][0-9]*$ ]] || { sed -n '2,22p' "$0"; exit 1; }
[[ "$SET" =~ ^[A-Za-z0-9_-]+$ ]] || { echo "set-name may contain only letters, digits, - and _" >&2; exit 1; }
OUT="$KSR_SECRETS/validators/$SET"
PUB="$KSR_VALIDATORS/deposits/$SET.json"
[[ -e "$OUT" ]] && { echo "$OUT already exists; choose another set name (keys are never overwritten)" >&2; exit 1; }

if [[ -z "$WADDR" ]]; then
  WADDR=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2],""))' "$KSR_VALIDATORS/accounts.json" "$SET")
  [[ -n "$WADDR" ]] || { echo "No address named '$SET' in configs/validators/accounts.json; pass a withdrawal address" >&2; exit 1; }
fi
[[ "$WADDR" =~ ^0x[0-9a-fA-F]{40}$ ]] || { echo "withdrawal address must be 0x + 40 hex characters" >&2; exit 1; }

VK() { HOME="$KSR_TOOLCHAIN/home" ksarovar-valkeys "$@"; }
command -v ksarovar-valkeys >/dev/null || { echo "Missing bin/ksarovar-valkeys (run scripts/build-prysm.sh)" >&2; exit 1; }
umask 077
mkdir -p "$OUT" "$(dirname "$PUB")"
chmod 700 "$KSR_SECRETS" "$KSR_SECRETS/validators" 2>/dev/null || true

echo "==> New mnemonic for set '$SET' -> $OUT/mnemonic.txt"
VK mnemonic > "$OUT/mnemonic.txt"
WALLET_PW="$(openssl rand -hex 32)"
printf '%s\n' "$WALLET_PW" > "$OUT/wallet-password.txt"

# ML-DSA-44 keys (post-quantum Phase 3b): key i has seed
# HMAC-SHA256(BIP-39 seed, "ksarovar/ml-dsa-44/validator/" || i).
echo "==> $COUNT ML-DSA-44 validator key(s), deposit data: $VALIDATOR_DEPOSIT_GWEI gwei each, withdrawal address $WADDR, fork version $GENESIS_FORK_VERSION"
VK generate -mnemonic-file "$OUT/mnemonic.txt" -min 0 -max "$COUNT" \
  -wallet-dir "$OUT/assigned/prysm" -wallet-password-file "$OUT/wallet-password.txt" \
  -keystores-dir "$OUT/assigned" -fork-version "$GENESIS_FORK_VERSION" \
  -amount "$VALIDATOR_DEPOSIT_GWEI" -withdrawal-type "$WITHDRAWAL_CREDENTIALS_TYPE" \
  -withdrawal-address "$WADDR" -network-name "$NETWORK_NAME" -deposit-out "$PUB" 2>/dev/null
python3 -c 'import json,sys; [print("    validator ID " + d["ksarovar_validator_id"]) for d in json.load(open(sys.argv[1]))]' "$PUB"
chmod 644 "$PUB"

cat <<EOF
Done.
  Keys (secret):      $OUT
  Deposit data:       $PUB
Next:
  1. Back up $OUT/mnemonic.txt offline. It can recreate these keys.
  2. Send the deposits:   scripts/deposit.sh $PUB
  3. Run the keys on ONE node only:
       - set named nodeN: they are node N's validators (scripts/net.sh start N)
       - other names:     scripts/import-validators.sh $SET <node-number>
EOF
