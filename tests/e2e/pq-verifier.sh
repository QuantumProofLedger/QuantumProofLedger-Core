#!/usr/bin/env bash
# On-chain verification of Ksarovar Wallet message signatures.
#
#   tests/e2e/pq-verifier.sh [rpc-url]
#
# Deploys contracts/src/KsarovarSignatures.sol:KsarovarSignatureVerifier with
# ksr-wallet, signs messages with the browser wallet's WebAssembly core
# (wallet/extension/core/ksr.wasm, the same code as ksr_signPersonalMessage),
# and checks the contract's verdicts through eth_call. Needs a running network,
# a built wallet (scripts/build-wallet.sh) and node.
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
export HOME="$KSR_TOOLCHAIN/home"
cd "$KSR_ROOT"
RPC="${1:-http://127.0.0.1:8545}"
KEYS="$KSR_ROOT/secrets/devnet-private-keys.env"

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

echo "==> sign with the wallet core"
SIGS=$(node - "$KEYS" <<'EOF'
const fs = require('fs'), path = require('path');
const ext = path.resolve('wallet/extension/core');
require(path.join(ext, 'wasm_exec.js'));
const env = Object.fromEntries(fs.readFileSync(process.argv[2], 'utf8').split('\n')
  .map((l) => /^([A-Z0-9_]+)=(.*)$/.exec(l.trim())).filter(Boolean).map((m) => [m[1], m[2]]));
(async () => {
  const go = new Go();
  const ready = new Promise((r) => (globalThis.__ksrCoreReady = r));
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(path.join(ext, 'ksr.wasm')), go.importObject);
  go.run(instance); await ready;
  const msg = '0x' + Buffer.from('Login to example.ksr at block 1234').toString('hex');
  const r = JSON.parse(ksrCore.signPersonalMessage(env.DEV_PQ_SEED, msg));
  if (!r.ok) throw new Error(r.error);
  const other = JSON.parse(ksrCore.signPersonalMessage(env.NODE1_PQ_SEED, msg)).result;
  console.log(JSON.stringify({ msg, address: r.result.address, pk: r.result.publicKey, sig: r.result.signature,
    otherAddress: other.address, otherPk: other.publicKey, otherSig: other.signature }));
  process.exit(0);
})().catch((e) => { console.error(e.message); process.exit(1); });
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
