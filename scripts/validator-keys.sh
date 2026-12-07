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
#   secrets/validators/<set>/assigned/keys|secrets EIP-2335 keystores + passwords (for import)
#   configs/validators/deposits/<set>.json         deposit data (public; used by deposit.sh)
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"

SET="${1:-}"; COUNT="${2:-}"; WADDR="${3:-}"
[[ -n "$SET" && "$COUNT" =~ ^[1-9][0-9]*$ ]] || { sed -n '2,22p' "$0"; exit 1; }
[[ "$SET" =~ ^[A-Za-z0-9_-]+$ ]] || { echo "set-name may contain only letters, digits, - and _" >&2; exit 1; }
OUT="$KSR_ROOT/secrets/validators/$SET"
PUB="$KSR_ROOT/configs/validators/deposits/$SET.json"
[[ -e "$OUT" ]] && { echo "$OUT already exists; choose another set name (keys are never overwritten)" >&2; exit 1; }

if [[ -z "$WADDR" ]]; then
  WADDR=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2],""))' "$KSR_ROOT/configs/validators/accounts.json" "$SET")
  [[ -n "$WADDR" ]] || { echo "No address named '$SET' in configs/validators/accounts.json; pass a withdrawal address" >&2; exit 1; }
fi
[[ "$WADDR" =~ ^0x[0-9a-fA-F]{40}$ ]] || { echo "withdrawal address must be 0x + 40 hex characters" >&2; exit 1; }

VT() { HOME="$KSR_TOOLCHAIN/home" eth2-val-tools "$@"; }
umask 077
mkdir -p "$OUT" "$(dirname "$PUB")"
chmod 700 "$KSR_ROOT/secrets" "$KSR_ROOT/secrets/validators" 2>/dev/null || true

echo "==> New mnemonic for set '$SET' -> $OUT/mnemonic.txt"
VT mnemonic > "$OUT/mnemonic.txt"
MNEMONIC="$(cat "$OUT/mnemonic.txt")"
WALLET_PW="$(openssl rand -hex 32)"
printf '%s\n' "$WALLET_PW" > "$OUT/wallet-password.txt"

echo "==> $COUNT validator key(s) (EIP-2334 paths m/12381/3600/0..$((COUNT - 1))/0/0)"
VT keystores --source-mnemonic "$MNEMONIC" --source-min 0 --source-max "$COUNT" \
  --prysm-pass "$WALLET_PW" --out-loc "$OUT/assigned" >/dev/null
# Only the Prysm wallet and the EIP-2335 keystores are used; drop other clients' copies.
rm -rf "$OUT/assigned/lodestar-secrets" "$OUT/assigned/nimbus-keys" "$OUT/assigned/teku-keys" "$OUT/assigned/teku-secrets"

echo "==> Deposit data: $VALIDATOR_DEPOSIT_GWEI gwei each, withdrawal address $WADDR, fork version $GENESIS_FORK_VERSION"
VT deposit-data --validators-mnemonic "$MNEMONIC" --source-min 0 --source-max "$COUNT" \
  --amount "$VALIDATOR_DEPOSIT_GWEI" --fork-version "$GENESIS_FORK_VERSION" \
  --withdrawal-credentials-type "$WITHDRAWAL_CREDENTIALS_TYPE" --withdrawal-address "$WADDR" \
  --as-json-list > "$OUT/deposit_data.raw.json"
python3 - "$OUT/deposit_data.raw.json" "$PUB" "$GENESIS_FORK_VERSION" <<'EOF'
import json, sys
raw, out, fork = sys.argv[1], sys.argv[2], sys.argv[3]
deps = [{
    "pubkey": d["pubkey"],
    "withdrawal_credentials": d["withdrawal_credentials"],
    "amount": int(d["value"]),
    "signature": d["signature"],
    "deposit_data_root": d["deposit_data_root"],
    "fork_version": fork.removeprefix("0x"),
    "network_name": "ksarovar",
    "derivation_path": d["account"],
} for d in json.load(open(raw))]
json.dump(deps, open(out, "w"), indent=1)
for d in deps:
    print("    0x" + d["pubkey"])
EOF
rm "$OUT/deposit_data.raw.json"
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
