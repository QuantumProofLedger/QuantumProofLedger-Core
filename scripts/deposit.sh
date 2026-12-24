#!/usr/bin/env bash
# Send validator deposits (32 KSR each) to the Ksarovar deposit contract.
#
#   scripts/deposit.sh <deposit-data.json> [options]
#
# Options:
#   --rpc URL                 execution RPC (default http://127.0.0.1:<EL_HTTP_PORT_BASE>)
#   --keystore FILE --password-file FILE
#                             pay from an encrypted ML-DSA-44 account (recommended)
#   (none)                    pay from $KSR_PQ_SEED if set, otherwise from the dev
#                             account in secrets/devnet-private-keys.env (devnet only)
#   --yes                     do not ask for confirmation
#
# Ksarovar accepts only post-quantum (ML-DSA-44) transactions, so the deposits
# are signed and sent with ksr-wallet; cast is used only for read-only calls and
# ABI encoding.
#
# Before sending, it checks: chain ID, deposit contract code, fork version of
# the deposit data, amounts, that no key already has a validator, and the
# payer's balance. Every deposit is one transaction; the contract re-checks the
# deposit_data_root and reverts if the data was altered.
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"
export HOME="$KSR_TOOLCHAIN/home"

FILE="${1:-}"; [[ -f "$FILE" ]] || { sed -n '2,18p' "$0"; exit 1; }
shift
RPC="http://127.0.0.1:$EL_HTTP_PORT_BASE"; KS=""; PWF=""; YES=0
BEACON="http://127.0.0.1:$CL_GRPC_GATEWAY_PORT_BASE"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --rpc) RPC="$2"; shift 2 ;;
    --beacon) BEACON="$2"; shift 2 ;;
    --keystore) KS="$2"; shift 2 ;;
    --password-file) PWF="$2"; shift 2 ;;
    --yes) YES=1; shift ;;
    *) echo "unknown option $1" >&2; exit 1 ;;
  esac
done

if [[ -n "$KS" ]]; then
  [[ -f "$KS" && -f "$PWF" ]] || { echo "--keystore needs an existing file and --password-file" >&2; exit 1; }
  SIGNER=(--keystore "$KS" --password-file "$PWF")
elif [[ -n "${KSR_PQ_SEED:-}" ]]; then
  SIGNER=()   # ksr-wallet reads KSR_PQ_SEED from the environment
else
  KEYS="$KSR_SECRETS/devnet-private-keys.env"
  [[ -f "$KEYS" ]] || { echo "No payer: use --keystore/--password-file or set KSR_PQ_SEED" >&2; exit 1; }
  SIGNER=(--dev dev --keys-file "$KEYS")
  echo "Payer: dev account from secrets/devnet-private-keys.env (devnet only)"
fi
FROM=$(ksr-wallet address ${SIGNER[@]+"${SIGNER[@]}"})

echo "==> Checks"
CID=$(cast chain-id --rpc-url "$RPC")
[[ "$CID" == "$CHAIN_ID" ]] || { echo "RPC $RPC is chain $CID, not Ksarovar ($CHAIN_ID). Stopping." >&2; exit 1; }
echo "    chain ID $CID"
CODEHASH=$(cast keccak "$(cast code "$DEPOSIT_CONTRACT_ADDRESS" --rpc-url "$RPC")")
# Ethereum's contract (BLS validators) or Ksarovar's ML-DSA-44 one (post-quantum
# Phase 3b, contracts/src/KsarovarDepositContract.sol). The deposits must match it.
case "$CODEHASH" in
  0x6c029a23*) PUBKEY_BYTES=48;   KIND="BLS" ;;
  0xbd025f60*) PUBKEY_BYTES=1312; KIND="ML-DSA-44" ;;
  *) echo "No Ksarovar deposit contract at $DEPOSIT_CONTRACT_ADDRESS (code hash $CODEHASH)" >&2; exit 1 ;;
esac
echo "    deposit contract $DEPOSIT_CONTRACT_ADDRESS ($KIND validators, code hash ${CODEHASH:0:10}..)"

# One line per deposit: pubkey wc signature root amount_gwei
LINES=$(python3 - "$FILE" "$GENESIS_FORK_VERSION" "$PUBKEY_BYTES" <<'EOF'
import json, sys
deps, fork, pkb = json.load(open(sys.argv[1])), sys.argv[2].removeprefix("0x").lower(), int(sys.argv[3])
for d in deps:
    if len(d["pubkey"].removeprefix("0x")) != 2 * pkb:
        sys.exit(f"deposit for {d['pubkey'][:16]}.. has a {len(d['pubkey'].removeprefix('0x')) // 2}-byte key; this network's deposit contract takes {pkb}-byte keys")
    fv = d.get("fork_version", fork).lower()
    if fv != fork:
        sys.exit(f"deposit for {d['pubkey'][:16]}.. has fork_version {fv}, Ksarovar needs {fork}")
    amt = int(d.get("amount", d.get("value", 0)))
    if amt < 1_000_000_000:
        sys.exit(f"deposit for {d['pubkey'][:16]}.. is below 1 KSR")
    h = lambda x: "0x" + x.removeprefix("0x")
    print(h(d["pubkey"]), h(d["withdrawal_credentials"]), h(d["signature"]), h(d["deposit_data_root"]), amt)
EOF
)
N=$(echo "$LINES" | wc -l | tr -d ' ')
# Exact integer sum in Python: mawk's printf "%d" stops at 2^31-1 (about 2 KSR in gwei).
TOTAL_GWEI=$(echo "$LINES" | python3 -c 'import sys; print(sum(int(l.split()[4]) for l in sys.stdin if l.strip()))')
echo "    fork version $GENESIS_FORK_VERSION, $N deposit(s), total $((TOTAL_GWEI / 1000000000)) KSR"
while read -r pk _ _ _ _; do
  code=$(curl -s -o /dev/null -w '%{http_code}' -m 5 "$BEACON/eth/v1/beacon/states/head/validators/$pk" || echo 000)
  if [[ "$code" == 200 ]]; then echo "    $pk already has a validator; a deposit would be a top-up. Stopping." >&2; exit 1; fi
done <<< "$LINES"
BAL=$(cast balance "$FROM" --rpc-url "$RPC")
NEED=$(python3 -c "print($TOTAL_GWEI * 10**9 + $N * 10**17)")   # + 0.1 KSR per tx for gas
python3 -c "import sys; sys.exit(0 if $BAL >= $NEED else 1)" \
  || { echo "    payer $FROM has $(cast from-wei "$BAL") KSR, needs about $(cast from-wei "$NEED")" >&2; exit 1; }
echo "    payer $FROM balance $(cast from-wei "$BAL") KSR"

if [[ $YES -ne 1 ]]; then
  read -r -p "Send $N deposit(s) totalling $((TOTAL_GWEI / 1000000000)) KSR from $FROM? [y/N] " a
  [[ "$a" == y || "$a" == Y ]] || { echo "Cancelled"; exit 1; }
fi

echo "==> Sending"
while read -r pk wc sig root amt; do
  data=$(cast calldata "deposit(bytes,bytes,bytes,bytes32)" "$pk" "$wc" "$sig" "$root")
  out=$(ksr-wallet send ${SIGNER[@]+"${SIGNER[@]}"} --rpc "$RPC" --chain-id "$CHAIN_ID" \
        --to "$DEPOSIT_CONTRACT_ADDRESS" --data "$data" --value "${amt}gwei" --json) \
    || { echo "    FAILED ${pk:0:18}..: $out" >&2; exit 1; }
  st=$(echo "$out" | python3 -c 'import json,sys; r=json.load(sys.stdin); print(r["status"], r["transactionHash"], r["blockNumber"])')
  read -r status tx blk <<< "$st"
  [[ "$status" == 0x1 || "$status" == 1 ]] || { echo "    FAILED ${pk:0:18}..: tx $tx status $status" >&2; exit 1; }
  echo "    ${pk:0:18}..  $((amt / 1000000000)) KSR  tx $tx  block $blk"
done <<< "$LINES"
cat <<EOF
Done. The beacon chain picks the deposits up from the execution blocks (EIP-6110).
Activation takes roughly 10-15 epochs (about 1-1.5 hours with 12 s slots): the
deposit block must be finalized, the validator becomes eligible, that must be
finalized too, then there is a 5-epoch delay. Follow it with:
  scripts/validator-status.sh $FILE
EOF
