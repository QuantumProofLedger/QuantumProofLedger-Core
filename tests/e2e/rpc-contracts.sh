#!/usr/bin/env bash
# End-to-end test against the running local Ksarovar network (post-quantum):
#   * every required JSON-RPC method over HTTP, plus WebSocket and IPC
#   * an ML-DSA-44 signed KSR transfer (type 0x10), its propagation to all
#     nodes, receipt, gas (92,712 for a plain transfer) and balances
#   * the network REFUSES secp256k1 (ECDSA) transactions and tampered
#     post-quantum transactions
#   * Solidity contract deployment and a payable call signed with ML-DSA-44,
#     eth_call, eth_estimateGas, event logs and receipts
#   * the VERIFY_MLDSA44 precompile (0x12) verifies a signature on chain
# Requires: scripts/net.sh start (network running), bin/ksr-wallet, bin/cast,
# bin/forge (cast/forge are used only for read-only calls, ABI encoding and
# compiling; they cannot sign Ksarovar transactions).
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
KEYS="$KSR_SECRETS/devnet-private-keys.env"
source "$KEYS"
export HOME="$KSR_TOOLCHAIN/home" FOUNDRY_DISABLE_NIGHTLY_WARNING=1

RPC="http://127.0.0.1:${EL_HTTP_PORT_BASE}"
WS="ws://127.0.0.1:${EL_WS_PORT_BASE}"
# Relative to el/ (the test runs there for the IPC check): in a deep folder the
# absolute socket path is longer than a Unix socket path may be.
IPC="../el/ksarovar.ipc"
NODES=$(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))))' "$KSR_GEN/p2p.json" 2>/dev/null || echo 4)
PASS=0; FAIL=0
ok()   { PASS=$((PASS+1)); echo "  PASS  $1"; }
bad()  { FAIL=$((FAIL+1)); echo "  FAIL  $1"; }
expect() { if [[ "$2" == "$3" ]]; then ok "$1 ($2)"; else bad "$1: got '$2', want '$3'"; fi; }
raw() { curl -s -m 5 -H 'content-type: application/json' --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$2\",\"params\":${3:-[]}}" "$1"; }
field() { python3 -c 'import json,sys; r=json.load(sys.stdin); print(r.get("result") if "result" in r else "ERROR:"+json.dumps(r.get("error")))'; }
jget() { python3 -c 'import json,sys; v=json.load(sys.stdin)
for k in sys.argv[1:]: v=v[int(k)] if isinstance(v,list) else v[k]
print(v)' "$@"; }
# JSON-RPC over node 1's IPC socket. cast turns the socket into its absolute path,
# which in a deep folder is longer than a Unix socket path may be (104 bytes on
# macOS), so the request is sent with Python from el/ through the short relative path.
ipc() { (cd "$KSR_NETDIR/node1/el" && python3 - "$IPC" "$1" "${2:-[]}" <<'PYIPC'
import json, socket, sys
path, method, params = sys.argv[1], sys.argv[2], json.loads(sys.argv[3])
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s.settimeout(5)
s.connect(path)
s.sendall(json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).encode())
buf, r = b"", None
while r is None:
    chunk = s.recv(65536)
    if not chunk:
        break
    buf += chunk
    try:
        r = json.loads(buf)
    except ValueError:
        pass
if r is None:
    print("ERROR:no reply")
elif "result" in r:
    v = r["result"]
    print(int(v, 16) if isinstance(v, str) and v.startswith("0x") and len(v) <= 18 else v)
else:
    print("ERROR:" + json.dumps(r.get("error")))
PYIPC
); }
nodeport() { echo $(( EL_HTTP_PORT_BASE + ($1 - 1) * PORT_OFFSET )); }
wallet() { ksr-wallet "$@" --dev dev --keys-file "$KEYS" --rpc "$RPC"; }
receipt() { # wait for and print a receipt (raw JSON-RPC result)
  local r
  for _ in $(seq 1 60); do
    r="$(raw "$RPC" eth_getTransactionReceipt "[\"$1\"]")"
    [[ "$(echo "$r" | field)" != None ]] && { echo "$r" | python3 -c 'import json,sys; print(json.dumps(json.load(sys.stdin)["result"]))'; return; }
    /bin/sleep 1
  done
  echo '{}'
}

# Right after genesis there are no blocks yet, and a node ignores gossiped
# transactions until it has synced its first blocks. Wait until every node has
# imported block 2 (at most 3 minutes) so the checks below measure the network,
# not its start-up.
for _ in $(seq 1 90); do
  ready=1
  for n in $(seq 1 "$NODES"); do
    bn=$(raw "http://127.0.0.1:$(nodeport "$n")" eth_blockNumber | python3 -c 'import json,sys
try: print(int(json.load(sys.stdin)["result"], 16))
except Exception: print(0)')
    [[ $bn -ge 2 ]] || { ready=0; break; }
  done
  [[ $ready -eq 1 ]] && break
  /bin/sleep 2
done
[[ $ready -eq 1 ]] || echo "  (warning: not every node reached block 2 within 3 minutes)"

echo "RPC identity and basics (node1, HTTP)"
expect "eth_chainId"        "$(raw "$RPC" eth_chainId | field)" "0x22c1"
expect "net_version"        "$(raw "$RPC" net_version | field)" "$CHAIN_ID"
cv="$(raw "$RPC" web3_clientVersion | field)"
[[ "$cv" == ksarovar/v*-ksr* ]] && ok "web3_clientVersion ($cv)" || bad "web3_clientVersion: $cv"
peers=$(( $(raw "$RPC" net_peerCount | field) ))
[[ $peers -ge $((NODES - 1)) ]] && ok "net_peerCount ($peers)" || bad "net_peerCount: $peers"
bn=$(( $(raw "$RPC" eth_blockNumber | field) ))
[[ $bn -gt 0 ]] && ok "eth_blockNumber ($bn)" || bad "eth_blockNumber: $bn"
miner="$(raw "$RPC" eth_getBlockByNumber '["latest",false]' | jget result miner)"
[[ "$miner" =~ ^0x[0-9a-fA-F]{40}$ ]] && ok "eth_getBlockByNumber (fee recipient $miner)" || bad "eth_getBlockByNumber"
dev_bal="$(cast balance "$DEV_ADDRESS" --rpc-url "$RPC" --ether)"
ok "eth_getBalance dev = $dev_bal KSR"
expect "dev address is derived from its ML-DSA-44 key" "$(ksr-wallet address --dev dev --keys-file "$KEYS")" "$DEV_ADDRESS"
expect "WebSocket eth_chainId" "$(cast chain-id --rpc-url "$WS")" "$CHAIN_ID"
expect "IPC eth_chainId"       "$(ipc eth_chainId)" "$CHAIN_ID"

echo "Post-quantum KSR transfer + propagation"
# A fresh address: an operator address would also receive validator withdrawals
# and fees, which can land between the two balance reads.
to="0x$(openssl rand -hex 20)"
before_to="$(cast balance "$to" --rpc-url "$RPC")"
ecall="[{\"from\":\"$DEV_ADDRESS\",\"to\":\"$to\",\"value\":\"0xde0b6b3a7640000\"}]"
gas=$(( $(raw "$RPC" eth_estimateGas "$ecall" | field) ))
expect "eth_estimateGas (plain transfer: 21000 + 71712 ML-DSA-44 authentication)" "$gas" "92712"
rawtx="$(wallet sign-tx --to "$to" --value 1.5ether)"
expect "raw transaction envelope type" "${rawtx:0:4}" "0x10"
ok "raw transaction size $(( (${#rawtx} - 2) / 2 )) bytes"
txh="$(raw "$RPC" eth_sendRawTransaction "[\"$rawtx\"]" | field)"
[[ "$txh" =~ ^0x[0-9a-f]{64}$ ]] && ok "eth_sendRawTransaction ($txh)" || bad "eth_sendRawTransaction: $txh"
# The transaction was submitted to node1 only; every node must learn about it.
for n in $(seq 2 "$NODES"); do
  seen=no
  for _ in $(seq 1 30); do
    r="$(raw "http://127.0.0.1:$(nodeport "$n")" eth_getTransactionByHash "[\"$txh\"]" | field)"
    [[ "$r" != "None" && "$r" != ERROR* ]] && { seen=yes; break; }
    /bin/sleep 1
  done
  expect "transaction propagated to node$n" "$seen" "yes"
done
rcpt="$(receipt "$txh")"
expect "receipt status" "$(echo "$rcpt" | jget status)" "0x1"
expect "receipt type" "$(echo "$rcpt" | jget type)" "0x10"
expect "receipt gasUsed" "$(( $(echo "$rcpt" | jget gasUsed) ))" "92712"
txj="$(raw "$RPC" eth_getTransactionByHash "[\"$txh\"]")"
expect "eth_getTransactionByHash from" "$(echo "$txj" | jget result from | tr A-F a-f)" "$(echo "$DEV_ADDRESS" | tr A-F a-f)"
expect "transaction carries the 1312-byte public key" "$(( ($(echo "$txj" | jget result pqPublicKey | wc -c) - 3) / 2 ))" "1312"
expect "transaction carries the 2420-byte signature" "$(( ($(echo "$txj" | jget result pqSignature | wc -c) - 3) / 2 ))" "2420"
blk="$(( $(echo "$rcpt" | jget blockNumber) ))"
blkhex="$(printf '0x%x' "$blk")"
# The block that included it must be identical on all nodes (block propagation).
h1="$(raw "$RPC" eth_getBlockByNumber "[\"$blkhex\",false]" | jget result hash)"
for n in $(seq 2 "$NODES"); do
  hn=""
  for _ in $(seq 1 15); do hn="$(raw "http://127.0.0.1:$(nodeport "$n")" eth_getBlockByNumber "[\"$blkhex\",false]" | jget result hash 2>/dev/null || true)"; [[ -n "$hn" ]] && break; /bin/sleep 1; done
  expect "block $blk identical on node$n" "$hn" "$h1"
done
after_to="$(cast balance "$to" --rpc-url "http://127.0.0.1:$(nodeport 3)")"
expect "recipient balance +1.5 KSR (read from node3)" "$(python3 -c "print(int('$after_to') - int('$before_to'))")" "1500000000000000000"
eff="$(echo "$rcpt" | python3 -c 'import json,sys; r=json.load(sys.stdin); print(int(r["gasUsed"],16)*int(r["effectiveGasPrice"],16))')"
ok "fee paid in KSR: $eff wei (base fee burned, tip to fee recipient)"

echo "The network refuses secp256k1 and tampered transactions"
eckey="0x$(openssl rand -hex 32)"
ecraw="$(cast mktx --private-key "$eckey" --chain "$CHAIN_ID" --nonce 0 --gas-limit 21000 --gas-price 2gwei --priority-gas-price 1 "$to" --value 1 2>/dev/null)"
r="$(raw "$RPC" eth_sendRawTransaction "[\"$ecraw\"]" | field)"
[[ "$r" == ERROR*"transaction type not supported"* ]] && ok "EIP-1559 (secp256k1) transaction rejected" || bad "EIP-1559 transaction: $r"
eclegacy="$(cast mktx --legacy --private-key "$eckey" --chain "$CHAIN_ID" --nonce 0 --gas-limit 21000 --gas-price 2gwei "$to" --value 1 2>/dev/null)"
r="$(raw "$RPC" eth_sendRawTransaction "[\"$eclegacy\"]" | field)"
[[ "$r" == ERROR*"transaction type not supported"* ]] && ok "legacy (secp256k1) transaction rejected" || bad "legacy transaction: $r"
good="$(wallet sign-tx --to "$to" --value 1)"
tampered="$(python3 -c 'import sys; h=sys.argv[1]; i=len(h)-40; print(h[:i] + format(int(h[i:i+2],16)^1,"02x") + h[i+2:])' "$good")"
r="$(raw "$RPC" eth_sendRawTransaction "[\"$tampered\"]" | field)"
[[ "$r" == ERROR*"invalid sender"* ]] && ok "tampered ML-DSA-44 signature rejected" || bad "tampered transaction: $r"

echo "Solidity contract (compiled with Foundry, deployed with ML-DSA-44)"
cd "$KSR_ROOT/contracts"
forge build --quiet >/dev/null
art="out/KsarovarGuestbook.sol/KsarovarGuestbook.json"
deploy="$(wallet deploy --artifact "$art" --json)"
addr="$(echo "$deploy" | jget contractAddress)"
[[ "$addr" =~ ^0x[0-9a-fA-F]{40}$ ]] && ok "contract deployed at $addr" || bad "deploy: $deploy"
code="$(raw "$RPC" eth_getCode "[\"$addr\",\"latest\"]" | field)"
[[ ${#code} -gt 100 ]] && ok "eth_getCode returns runtime code (${#code} hex chars)" || bad "eth_getCode"
calldata="$(cast calldata "sign(string)" "hello from post-quantum ksarovar")"
g=$(cast estimate --rpc-url "$RPC" --from "$DEV_ADDRESS" "$addr" "sign(string)" "hello from post-quantum ksarovar" --value 0.25ether)
[[ $g -gt 92712 ]] && ok "eth_estimateGas contract call ($g)" || bad "estimate contract call: $g"
stx="$(wallet send --to "$addr" --data "$calldata" --value 0.25ether --json)"
expect "sign() receipt status" "$(echo "$stx" | jget status)" "0x1"
expect "receipt contains the Signed event" "$(echo "$stx" | jget logs)" "1"
expect "eth_call count() on node4" "$(cast call "$addr" "count()(uint256)" --rpc-url "http://127.0.0.1:$(nodeport 4)")" "1"
expect "contract balance holds the KSR tip" "$(cast balance "$addr" --rpc-url "$RPC" --ether)" "0.250000000000000000"
logs="$(cast logs --rpc-url "$RPC" --from-block 0 --address "$addr" "Signed(uint256,address,string,uint256)" --json | python3 -c 'import json,sys; print(len(json.load(sys.stdin)))')"
expect "eth_getLogs finds the Signed event" "$logs" "1"
author="$(cast call "$addr" "entry(uint256)((address,string,uint256,uint256))" 0 --rpc-url "$RPC" | python3 -c 'import sys; print(sys.stdin.read().split(",")[0].strip("( "))')"
expect "stored entry author (msg.sender = ML-DSA-44 address)" "$(echo "$author" | tr A-F a-f)" "$(echo "$DEV_ADDRESS" | tr A-F a-f)"
echo "$addr" > "$KSR_ROOT/contracts/.deployed-guestbook"

echo "VERIFY_MLDSA44 precompile (0x12, EIP-8355 interface)"
msg="0x$(printf 'ksarovar e2e %s' "$(date +%s)" | xxd -p | tr -d '\n')"
pin="$(ksr-wallet sign-message --dev dev --keys-file "$KEYS" --msg "$msg" | jget precompileInput)"
# JSON parameters are built in variables first: bash 3.2 (macOS /bin/bash)
# mis-parses escaped quotes and braces inside "$( ... )".
P0x12="0x0000000000000000000000000000000000000012"
pcall="[{\"to\":\"$P0x12\",\"input\":\"$pin\"},\"latest\"]"
res="$(raw "$RPC" eth_call "$pcall" | field)"
expect "eth_call 0x12 with a valid signature" "$res" "0x0000000000000000000000000000000000000000000000000000000000000001"
badpin="${pin:0:${#pin}-2}$(printf '%02x' $(( 0x${pin: -2} ^ 1 )))"
pcall="[{\"to\":\"$P0x12\",\"input\":\"$badpin\"},\"latest\"]"
res="$(raw "$RPC" eth_call "$pcall" | field)"
expect "eth_call 0x12 with a tampered message" "$res" "0x0000000000000000000000000000000000000000000000000000000000000000"
pcall="[{\"from\":\"$DEV_ADDRESS\",\"to\":\"$P0x12\",\"input\":\"$pin\"}]"
pg=$(( $(raw "$RPC" eth_estimateGas "$pcall" | field) ))
[[ $pg -gt 92712 ]] && ok "eth_estimateGas precompile call ($pg)" || bad "precompile estimate: $pg"

echo
echo "$PASS passed, $FAIL failed"
[[ $FAIL -eq 0 ]]
