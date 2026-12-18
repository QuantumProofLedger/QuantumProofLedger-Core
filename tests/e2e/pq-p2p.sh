#!/usr/bin/env bash
# Phase 2: post-quantum links between nodes (2a key exchange, 2b identities).
#
#   tests/e2e/pq-p2p.sh
#
# Checks every node initialised on this machine (network/nodeN/):
#   execution layer  every devp2p peer reports postQuantum=true in admin_peers,
#                    i.e. its RLPx session keys come from the hybrid
#                    secp256k1 + ML-KEM-768 handshake, and no node runs with
#                    --rlpx.allowclassical;
#                    every peer proved the ML-DSA-44 identity that
#                    configs/generated/p2p.json lists for it, every static peer
#                    is pinned, and no node runs with --rlpx.allowclassicalid;
#   consensus layer  every libp2p peer is connected over QUIC (TLS 1.3, hybrid
#                    X25519MLKEM768 key exchange), none over TCP (Noise, X25519),
#                    with the ML-DSA-44 peer ID that p2p.json lists for it, and no
#                    node runs with --p2p-pq-allow-classical.
# Needs a running network (scripts/net.sh start).
set -euo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
[[ -f "$KSR_SERVER_ENV" ]] && source "$KSR_SERVER_ENV"
export HOME="$KSR_TOOLCHAIN/home"   # geth attach must not create ~/Library/Ksarovar
cd "$KSR_ROOT"

pass=0; fail=0
expect() { # name got want
  if [[ "$2" == "$3" ]]; then pass=$((pass + 1)); echo "  PASS  $1 ($2)"; else fail=$((fail + 1)); echo "  FAIL  $1 (got $2, want $3)"; fi
}
port() { echo $(( $1 + ($2 - 1) * PORT_OFFSET )); }
# Run JS in node $1's EL console. The IPC path is given relative to el/: in a
# deep folder the absolute path is longer than a Unix socket path may be.
attach_exec() { (cd "$KSR_NETDIR/node$1/el" && "$KSR_ROOT/bin/ksarovar" attach --exec "$2" ../el/ksarovar.ipc); }

NODES=()
for d in "$KSR_NETDIR"/node*/el; do [[ -d "$d" ]] && NODES+=("$(basename "$(dirname "$d")" | sed 's/node//')"); done
[[ ${#NODES[@]} -gt 0 ]] || { echo "no initialised nodes in $KSR_NETDIR" >&2; exit 2; }
WANT=$(( ${#NODES[@]} - 1 ))
echo "==> ${#NODES[@]} nodes: ${NODES[*]}"

echo "==> execution layer (RLPx, hybrid secp256k1 + ML-KEM-768, ML-DSA-44 identities)"
for n in "${NODES[@]}"; do
  r=$(attach_exec "$n" \
    'JSON.stringify({n: admin.peers.length, pq: admin.peers.filter(function(p){return p.network.postQuantum}).length})' \
    2>/dev/null | python3 -c 'import json,sys; d=json.loads(json.loads(sys.stdin.read())); print(d["n"], d["pq"])' || echo "0 0")
  read -r total pq <<<"$r"
  expect "node$n EL peers" "$total" "$WANT"
  expect "node$n EL post-quantum peers" "$pq" "$total"
  # The peer table is the reference: enode public key -> pqid.
  ids=$(attach_exec "$n" \
    'JSON.stringify({self: admin.nodeInfo.enode, peers: admin.peers.map(function(p){return [p.enode, p.network.pqIdentity || ""]})})' \
    2>/dev/null | python3 -c '
import json, re, sys
key = lambda url: re.match(r"enode://([0-9a-f]{128})@", url).group(1)
pqid = lambda url: (re.search(r"[?&]pqid=([0-9a-f]{64})", url) or [None, ""])[1]
table = {key(p["enode"]): pqid(p["enode"]) for p in json.load(open(sys.argv[1])).values()}
d = json.loads(json.loads(sys.stdin.read()))
good = sum(1 for url, proved in d["peers"] if proved and table.get(key(url)) == proved)
own = pqid(d["self"])
print(good, "yes" if own and table.get(key(d["self"])) == own else "no")' "$KSR_GEN/p2p.json" || echo "0 no")
  read -r good own <<<"$ids"
  expect "node$n EL peers with the identity from p2p.json" "$good" "$total"
  expect "node$n publishes its identity from p2p.json" "$own" "yes"
  cfg="$KSR_NETDIR/node$n/el/ksarovar.toml"
  expect "node$n pins every static and trusted peer" "$(grep -o 'enode://[^"]*?pqid=[0-9a-f]\{64\}"' "$cfg" | wc -l | tr -d ' ')" "$(grep -o 'enode://' "$cfg" | wc -l | tr -d ' ')"
done
classical=$(ps -axo command | grep -c "[k]sarovar .*--rlpx.allowclassical" || true)
expect "no node runs with --rlpx.allowclassical or --rlpx.allowclassicalid" "$classical" "0"

echo "==> consensus layer (libp2p over QUIC, TLS 1.3 X25519MLKEM768, ML-DSA-44 identities)"
for n in "${NODES[@]}"; do
  api="http://127.0.0.1:$(port "$CL_GRPC_GATEWAY_PORT_BASE" "$n")"
  r=$(curl -s "$api/eth/v1/node/peers?state=connected" | python3 -c '
import json,sys
d=json.load(sys.stdin)["data"]
table=json.load(open(sys.argv[1]))
ids={v.get("cl_pq_peer_id") for k,v in table.items() if k != "node"+sys.argv[2]}
print(len(d), sum("/quic-v1" in p["last_seen_p2p_address"] for p in d), sum(p["peer_id"] in ids for p in d))' "$KSR_GEN/p2p.json" "$n" || echo "0 0 0")
  read -r total quic known <<<"$r"
  # A peer may be listed on one side only for a moment after a restart.
  expect "node$n CL has peers" "$( [[ "$total" -ge 1 ]] && echo yes || echo no )" "yes"
  expect "node$n CL peers over QUIC" "$quic" "$total"
  expect "node$n CL peers with the ML-DSA-44 peer ID from p2p.json" "$known" "$total"
done
# Our own beacon nodes only: an ML-DSA key each, and no classical peers allowed.
beacons=$(ps -axo command | grep "[b]eacon.* --datadir $KSR_NETDIR/node" || true)
expect "every beacon node has an ML-DSA-44 key" "$(grep -c -- '--p2p-pq-priv-key' <<<"$beacons" || true)" "$(grep -c . <<<"$beacons" || true)"
expect "no beacon node allows classical peers" "$(grep -c -- '--p2p-pq-allow-classical' <<<"$beacons" || true)" "0"

echo
echo "$pass passed, $fail failed"
[[ $fail -eq 0 ]]
