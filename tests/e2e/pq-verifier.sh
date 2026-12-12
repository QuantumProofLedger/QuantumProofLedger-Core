#!/usr/bin/env bash
# On-chain verification of Ksarovar Wallet message signatures.
#
#   KSR_WALLET=/path/to/QuantumProofLedger-Wallet tests/e2e/pq-verifier.sh [rpc-url]
#
# Deploys contracts/src/KsarovarSignatures.sol:KsarovarSignatureVerifier with
# ksr-wallet, signs messages with Ksarovar Wallet's own signing code
# (src/lib/pq.js in the wallet repository, the code behind ksr_signPersonalMessage),
# and checks the contract's verdicts through eth_call. Needs a running network,
# node 20+ and the wallet repository (KSR_WALLET; default: a sibling folder
# named QuantumProofLedger-Wallet or QuantumProofLedger-Wallet-main).
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
export HOME="$KSR_TOOLCHAIN/home"
cd "$KSR_ROOT"
RPC="${1:-http://127.0.0.1:8545}"
KEYS="$KSR_ROOT/secrets/devnet-private-keys.env"
if [[ -z "${KSR_WALLET:-}" ]]; then
  for d in "$KSR_ROOT/../QuantumProofLedger-Wallet" "$KSR_ROOT/../QuantumProofLedger-Wallet-main"; do
    [[ -f "$d/src/lib/pq.js" ]] && KSR_WALLET="$d" && break
  done
fi
[[ -f "${KSR_WALLET:-}/src/lib/pq.js" ]] || { echo "set KSR_WALLET to the QuantumProofLedger-Wallet folder" >&2; exit 2; }
KSR_WALLET="$(cd "$KSR_WALLET" && pwd)"

pass=0; fail=0
expect() { # name got want
  if [[ "$2" == "$3" ]]; then pass=$((pass + 1)); echo "  PASS  $1 ($2)"; else fail=$((fail + 1)); echo "  FAIL  $1 (got $2, want $3)"; fi
}

echo "==> build and deploy the verifier"
(cd contracts && "$KSR_ROOT/bin/forge" build --offline >/dev/null)
ART="contracts/out/KsarovarSignatures.sol/KsarovarSignatureVerifier.json"
VERIFIER=$(bin/ksr-wallet deploy --dev dev --keys-file "$KEYS" --rpc "$RPC" --artifact "$ART" --json |
  python3 -c 'import json,sys; print(json.load(sys.stdin)["contractAddress"])')
expect "verifier deployed" "$( [[ "$VERIFIER" =~ ^0x[0-9a-fA-F]{40}$ ]] && echo yes )" yes

echo "==> sign with the wallet's code ($KSR_WALLET/src/lib/pq.js)"
SIGS=$(node --input-type=module - "$KEYS" "$KSR_WALLET/src/lib/pq.js" <<'EOF'
import fs from 'node:fs';
import { pathToFileURL } from 'node:url';
const { keyFromSeed, signPersonalMessage } = await import(pathToFileURL(process.argv[3]).href);
const env = Object.fromEntries(fs.readFileSync(process.argv[2], 'utf8').split('\n')
  .map((l) => /^([A-Z0-9_]+)=(.*)$/.exec(l.trim())).filter(Boolean).map((m) => [m[1], m[2]]));
const seed = (s) => (s.startsWith('0x') ? s : '0x' + s);
const msg = '0x' + Buffer.from('Login to example.ksr at block 1234').toString('hex');
const r = signPersonalMessage(keyFromSeed(seed(env.DEV_PQ_SEED)), msg);
const other = signPersonalMessage(keyFromSeed(seed(env.NODE1_PQ_SEED)), msg);
console.log(JSON.stringify({ msg, address: r.address, pk: r.publicKey, sig: r.signature,
  otherAddress: other.address, otherPk: other.publicKey, otherSig: other.signature }));
EOF
)
j() { python3 -c 'import json,sys; print(json.loads(sys.argv[1])[sys.argv[2]])' "$SIGS" "$1"; }
MSG=$(j msg); ADDR=$(j address); PK=$(j pk); SIG=$(j sig)
OADDR=$(j otherAddress); OPK=$(j otherPk); OSIG=$(j otherSig)

TMPF="$TMPDIR/pq-verifier-$$"; mkdir -p "$TMPF"; trap 'rm -rf "$TMPF"' EXIT
call() { # signer pk sig msg -> bool
  local data
  data=$(bin/cast calldata "isValidPersonalSignature(address,bytes,bytes,bytes)" "$1" "$2" "$3" "$4")
  printf '{"jsonrpc":"2.0","id":1,"method":"eth_call","params":[{"to":"%s","data":"%s"},"latest"]}' "$VERIFIER" "$data" > "$TMPF/req.json"
  curl -s -H 'content-type: application/json' --data @"$TMPF/req.json" "$RPC" |
    python3 -c 'import json,sys; r=json.load(sys.stdin); print("error:"+r["error"]["message"] if "error" in r else ("true" if int(r["result"],16)==1 else "false"))'
}

echo "==> verify on chain"
expect "addressOf(publicKey) = signer" \
  "$(bin/cast call "$VERIFIER" "addressOf(bytes)(address)" "$PK" --rpc-url "$RPC")" "$ADDR"
expect "valid signature" "$(call "$ADDR" "$PK" "$SIG" "$MSG")" true
expect "another account's valid signature, checked for its own address" "$(call "$OADDR" "$OPK" "$OSIG" "$MSG")" true
expect "changed message" "$(call "$ADDR" "$PK" "$SIG" "${MSG}21")" false
expect "claimed for another address" "$(call "$OADDR" "$PK" "$SIG" "$MSG")" false
expect "signature of another key with this key" "$(call "$ADDR" "$PK" "$OSIG" "$MSG")" false
BAD="${SIG:0:100}$( [[ "${SIG:100:2}" == "00" ]] && echo 01 || echo 00 )${SIG:102}"
expect "tampered signature" "$(call "$ADDR" "$PK" "$BAD" "$MSG")" false
expect "truncated public key" "$(call "$ADDR" "${PK:0:${#PK}-2}" "$SIG" "$MSG")" false

echo "$pass passed, $fail failed"
[[ $fail -eq 0 ]]
