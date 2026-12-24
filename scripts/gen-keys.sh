#!/usr/bin/env bash
# Generate all key material for a Ksarovar deployment. Run once per network.
#
#   secrets/                         (mode 0700, never share, never commit)
#     accounts.json                  account name -> address (public, copied to configs/validators)
#     el-keystore/*.json             encrypted ML-DSA-44 keystores (treasury, node1..4, dev;
#                                    scrypt + AES-256-GCM, see tools/internal/pqkeystore)
#     el-passwords/*.txt             their passwords
#     devnet-private-keys.env        plaintext ML-DSA-44 seeds of node1..4 + dev (devnet tooling only)
#     validator-mnemonic.txt         BIP-39 mnemonic of ALL validator keys: ML-DSA-44 key i has
#                                    seed HMAC-SHA256(BIP-39 seed, "ksarovar/ml-dsa-44/validator/"||i)
#                                    (post-quantum Phase 3b; there are no BLS keys)
#     validators/nodeN/              Prysm wallet for node N's validators + wallet password,
#                                    assigned/keys|secrets: EIP-2335 keystores named by validator ID
#     p2p/nodeN/                     node identities: secp256k1 + ML-DSA-44 keys of both layers
#     jwt/nodeN.hex                  Engine API secret shared by node N's EL and CL
#   configs/generated/p2p.json       (public) peer table for those identities (ksr-p2pkeys)
#   configs/validators/              (public)
#     deposit_data.json              genesis deposits (pubkeys, withdrawal creds, signatures)
#     accounts.json                  public addresses
#     assignments.txt                which validator indices run on which node
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"

SECRETS="$KSR_SECRETS"
PUBLIC="$KSR_VALIDATORS"
VK() { HOME="$KSR_TOOLCHAIN/home" ksarovar-valkeys "$@"; }
command -v ksarovar-valkeys >/dev/null || { echo "Missing bin/ksarovar-valkeys (run scripts/build-prysm.sh)" >&2; exit 1; }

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
VK mnemonic > "$SECRETS/validator-mnemonic.txt"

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
  VK generate -mnemonic-file "$SECRETS/validator-mnemonic.txt" -min "$MIN" -max "$MAX" \
    -wallet-dir "$OUT/assigned/prysm" -wallet-password-file "$OUT/wallet-password.txt" \
    -keystores-dir "$OUT/assigned" -fork-version "$GENESIS_FORK_VERSION" \
    -amount "$VALIDATOR_DEPOSIT_GWEI" -withdrawal-type "$WITHDRAWAL_CREDENTIALS_TYPE" \
    -withdrawal-address "$WADDR" -network-name "$NETWORK_NAME" -deposit-out "$OUT/deposit_data.json" 2>/dev/null
  DEPOSIT_PARTS+=("$OUT/deposit_data.json")
  echo "node$n validators $MIN..$((MAX - 1)) withdrawal=$WADDR" >> "$PUBLIC/assignments.txt"
done

python3 - "$PUBLIC/deposit_data.json" "${DEPOSIT_PARTS[@]}" <<'EOF'
import json, sys
out, parts = sys.argv[1], sys.argv[2:]
allv = [d for p in parts for d in json.load(open(p))]
keys = [d["pubkey"] for d in allv]
assert len(keys) == len(set(keys)), "duplicate validator pubkeys"
assert all(len(k) == 2 * 1312 for k in keys), "not ML-DSA-44 public keys"
json.dump(allv, open(out, "w"), indent=1)
print(f"==> {len(allv)} genesis deposits (ML-DSA-44) written to {out}")
EOF
chmod 644 "$PUBLIC/deposit_data.json" "$PUBLIC/assignments.txt"

# Node identities and the peer table. --force removed the old P2P keys above, so the
# old table must not survive: it would list identities whose keys no longer exist.
echo "==> P2P identities (secp256k1 + ML-DSA-44, both layers) and peer table"
mkdir -p "$KSR_GEN"
ksr-p2pkeys -env "$KSR_NET_ENV" -secrets "$SECRETS" -out "$KSR_GEN/p2p.json"
echo "==> Engine API (JWT) secrets"
mkdir -p "$SECRETS/jwt"; chmod 700 "$SECRETS/jwt"
for ((n = 1; n <= NODE_COUNT; n++)); do
  [[ -f "$SECRETS/jwt/node$n.hex" ]] || openssl rand -hex 32 > "$SECRETS/jwt/node$n.hex"
done
echo "Done. Secrets are in $SECRETS (mode 0700)."
