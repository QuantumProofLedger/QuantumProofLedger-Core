#!/usr/bin/env bash
# Generate all key material for a Ksarovar deployment. Run once per network.
#
#   secrets/                         (mode 0700, never share, never commit)
#     accounts.json                  account name -> address (public, copied to configs/validators)
#     el-keystore/*.json             encrypted ML-DSA-44 keystores (treasury, node1..4, dev;
#                                    scrypt + AES-256-GCM, see tools/internal/pqkeystore)
#     el-passwords/*.txt             their passwords
#     devnet-private-keys.env        plaintext ML-DSA-44 seeds of node1..4 + dev (devnet tooling only)
#     validator-mnemonic.txt         BIP-39 mnemonic of ALL validator keys (EIP-2334 paths)
#     validators/nodeN/              Prysm wallet for node N's validators + wallet password
#   configs/validators/              (public)
#     deposit_data.json              genesis deposits (pubkeys, withdrawal creds, signatures)
#     accounts.json                  public addresses
#     assignments.txt                which validator indices run on which node
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"

SECRETS="$KSR_ROOT/secrets"
PUBLIC="$KSR_ROOT/configs/validators"
VT() { HOME="$KSR_TOOLCHAIN/home" eth2-val-tools "$@"; }

if [[ -e "$SECRETS/accounts.json" && "${1:-}" != "--force" ]]; then
  echo "Keys already exist in $SECRETS. Re-run with --force to destroy and regenerate them." >&2
  exit 1
fi
if [[ "${1:-}" == "--force" ]]; then
  rm -rf "$SECRETS"
fi
umask 077
mkdir -p "$SECRETS" "$PUBLIC"
chmod 700 "$SECRETS"

echo "==> Execution-layer accounts"
ksr-keygen -out "$SECRETS" -force
cp "$SECRETS/accounts.json" "$PUBLIC/accounts.json"
chmod 644 "$PUBLIC/accounts.json"

echo "==> Validator mnemonic (fresh, never the public default)"
VT mnemonic > "$SECRETS/validator-mnemonic.txt"
MNEMONIC="$(cat "$SECRETS/validator-mnemonic.txt")"

addr_of() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$SECRETS/accounts.json" "$1"; }

: > "$PUBLIC/assignments.txt"
DEPOSIT_PARTS=()
for ((n = 1; n <= NODE_COUNT; n++)); do
  MIN=$(( (n - 1) * VALIDATORS_PER_NODE ))
  MAX=$(( n * VALIDATORS_PER_NODE ))
  WADDR="$(addr_of "node$n")"
  OUT="$SECRETS/validators/node$n"
  mkdir -p "$OUT"
  echo "==> node$n: validators [$MIN, $MAX), withdrawal address $WADDR"
  WALLET_PW="$(openssl rand -hex 32)"
  printf '%s\n' "$WALLET_PW" > "$OUT/wallet-password.txt"
  VT keystores --source-mnemonic "$MNEMONIC" --source-min "$MIN" --source-max "$MAX" \
    --prysm-pass "$WALLET_PW" --out-loc "$OUT/assigned" >/dev/null
  VT deposit-data --validators-mnemonic "$MNEMONIC" --source-min "$MIN" --source-max "$MAX" \
    --amount "$VALIDATOR_DEPOSIT_GWEI" --fork-version "$GENESIS_FORK_VERSION" \
    --withdrawal-credentials-type "$WITHDRAWAL_CREDENTIALS_TYPE" --withdrawal-address "$WADDR" \
    --as-json-list > "$OUT/deposit_data.json"
  DEPOSIT_PARTS+=("$OUT/deposit_data.json")
  echo "node$n validators $MIN..$((MAX - 1)) withdrawal=$WADDR" >> "$PUBLIC/assignments.txt"
done

python3 - "$PUBLIC/deposit_data.json" "$GENESIS_FORK_VERSION" "${DEPOSIT_PARTS[@]}" <<'EOF'
import json, sys
out, fork, parts = sys.argv[1], sys.argv[2], sys.argv[3:]
allv = []
for p in parts:
    for d in json.load(open(p)):
        # Normalise eth2-val-tools output ("value") to the staking-deposit-cli
        # schema ("amount", ...) that prysmctl and ksr-check read.
        allv.append({
            "pubkey": d["pubkey"],
            "withdrawal_credentials": d["withdrawal_credentials"],
            "amount": int(d["value"]),
            "signature": d["signature"],
            "deposit_data_root": d["deposit_data_root"],
            "fork_version": fork.removeprefix("0x"),
            "network_name": "ksarovar",
            "derivation_path": d["account"],
        })
keys = [d["pubkey"] for d in allv]
assert len(keys) == len(set(keys)), "duplicate validator pubkeys"
json.dump(allv, open(out, "w"), indent=1)
print(f"==> {len(allv)} genesis deposits written to {out}")
EOF
chmod 644 "$PUBLIC/deposit_data.json" "$PUBLIC/assignments.txt"
echo "Done. Secrets are in $SECRETS (mode 0700)."
