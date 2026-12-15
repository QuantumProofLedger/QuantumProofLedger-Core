#!/usr/bin/env bash
# Phase 2a: post-quantum key exchange between nodes.
#
#   tests/e2e/pq-p2p.sh
#
# Checks every node initialised on this machine (network/nodeN/):
#   execution layer  every devp2p peer reports postQuantum=true in admin_peers,
#                    i.e. its RLPx session keys come from the hybrid
#                    secp256k1 + ML-KEM-768 handshake, and no node runs with
#                    --rlpx.allowclassical;
#   consensus layer  every libp2p peer is connected over QUIC (TLS 1.3, hybrid
#                    X25519MLKEM768 key exchange), none over TCP (Noise, X25519).
# Needs a running network (scripts/net.sh start).
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
[[ -f "$KSR_ROOT/configs/network/server.env" ]] && source "$KSR_ROOT/configs/network/server.env"
export HOME="$KSR_TOOLCHAIN/home"   # geth attach must not create ~/Library/Ksarovar
cd "$KSR_ROOT"

pass=0; fail=0
expect() { # name got want
  if [[ "$2" == "$3" ]]; then pass=$((pass + 1)); echo "  PASS  $1 ($2)"; else fail=$((fail + 1)); echo "  FAIL  $1 (got $2, want $3)"; fi
}
port() { echo $(( $1 + ($2 - 1) * PORT_OFFSET )); }

NODES=()
for d in "$KSR_NETDIR"/node*/el; do [[ -d "$d" ]] && NODES+=("$(basename "$(dirname "$d")" | sed 's/node//')"); done
[[ ${#NODES[@]} -gt 0 ]] || { echo "no initialised nodes in $KSR_NETDIR" >&2; exit 2; }
WANT=$(( ${#NODES[@]} - 1 ))
echo "==> ${#NODES[@]} nodes: ${NODES[*]}"

echo "==> execution layer (RLPx, hybrid secp256k1 + ML-KEM-768)"
for n in "${NODES[@]}"; do
  ipc="$KSR_NETDIR/node$n/el/ksarovar.ipc"
  r=$(bin/ksarovar attach --exec \
    'JSON.stringify({n: admin.peers.length, pq: admin.peers.filter(function(p){return p.network.postQuantum}).length})' \
    "$ipc" 2>/dev/null | python3 -c 'import json,sys; d=json.loads(json.loads(sys.stdin.read())); print(d["n"], d["pq"])' || echo "0 0")
  read -r total pq <<<"$r"
  expect "node$n EL peers" "$total" "$WANT"
  expect "node$n EL post-quantum peers" "$pq" "$total"
done
classical=$(ps -axo command | grep -c "[k]sarovar .*--rlpx.allowclassical" || true)
expect "no node accepts classical RLPx peers (--rlpx.allowclassical)" "$classical" "0"

echo "==> consensus layer (libp2p over QUIC, TLS 1.3 X25519MLKEM768)"
for n in "${NODES[@]}"; do
  api="http://127.0.0.1:$(port "$CL_GRPC_GATEWAY_PORT_BASE" "$n")"
  r=$(curl -s "$api/eth/v1/node/peers?state=connected" | python3 -c '
import json,sys
d=json.load(sys.stdin)["data"]
print(len(d), sum("/quic-v1" in p["last_seen_p2p_address"] for p in d))' || echo "0 0")
  read -r total quic <<<"$r"
  # A peer may be listed on one side only for a moment after a restart.
  expect "node$n CL has peers" "$( [[ "$total" -ge 1 ]] && echo yes || echo no )" "yes"
  expect "node$n CL peers over QUIC" "$quic" "$total"
done

echo
echo "$pass passed, $fail failed"
[[ $fail -eq 0 ]]
