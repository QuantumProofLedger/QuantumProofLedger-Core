#!/usr/bin/env bash
# Ksarovar node manager (native processes, no Docker).
#
#   scripts/net.sh init  [N...]      initialise node(s) from configs/generated (WIPES their chain data)
#   scripts/net.sh start [N...]      start node(s) in the background: EL, then beacon, then validator
#   scripts/net.sh stop  [N...]      stop node(s) gracefully
#   scripts/net.sh restart [N...]    stop + start
#   scripts/net.sh status            processes, peers, heads, finality of every initialised node
#   scripts/net.sh logs N el|cl|vc   follow a log
#   scripts/net.sh peers [N...]      rewrite static-peer lists from p2p.json (no data wiped; restart to apply)
#   scripts/net.sh stop-vc N | start-vc N | stop-el N | start-el N | stop-cl N | start-cl N
#   scripts/net.sh run el|cl|vc N    run ONE process in the foreground (used by systemd units)
#   scripts/net.sh show el|cl|vc N   print that command line without running it
#
# Node numbers: without N, init uses every node in configs/generated/p2p.json
# whose P2P keys are present in secrets/p2p/; the other commands use every node
# initialised on this machine (network/nodeN/).
#
# Ports of node N: BASE + (N-1)*PORT_OFFSET (values.env). Production servers
# that run one node each set PORT_OFFSET=0 in configs/network/server.env.
#
# Isolation: EL discovery is off and peers are limited to NETRESTRICT; the CL
# runs --no-discovery with static peers only. No node ever contacts Ethereum
# bootnodes. Only the Engine API (JWT) connects the EL and CL of one node.
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"
# Optional per-machine overrides (production): BIND_ADDRESS, P2P_HOST,
# NETRESTRICT, RPC_ADDRESS, PORT_OFFSET, DEV_RPC_NODE, P2P_IDENTITY, CL_PEER_TRANSPORT, ...
SERVER_ENV="$KSR_SERVER_ENV"
[[ -f "$SERVER_ENV" ]] && source "$SERVER_ENV"

P2P_HOST="${P2P_HOST:-$BIND_ADDRESS}"              # address other nodes use to reach this one
NETRESTRICT="${NETRESTRICT:-$BIND_ADDRESS/32}"     # CIDR list of allowed EL peers
RPC_ADDRESS="${RPC_ADDRESS:-127.0.0.1}"            # JSON-RPC bind address (keep local; use a proxy)
DEV_RPC_NODE="${DEV_RPC_NODE-1}"                   # node with WebSocket + CORS "*" ("" = none)
EXTRA_EL_FLAGS="${EXTRA_EL_FLAGS:-}"               # appended to the EL command line
EXTRA_CL_FLAGS="${EXTRA_CL_FLAGS:-}"
CL_PEER_TRANSPORT="${CL_PEER_TRANSPORT:-quic}"     # quic | tcp (only while P2P_IDENTITY is not strict)
EXTRA_VC_FLAGS="${EXTRA_VC_FLAGS:-}"
# Post-quantum (ML-DSA-44) node identities, both layers (docs/POST-QUANTUM.md §13):
#   strict      every peer must prove the identity that p2p.json lists for it
#   prepare, transition   the two steps of upgrading a running network to it
#               (§13.5); classical peers are still accepted
P2P_IDENTITY="${P2P_IDENTITY:-strict}"
case "$P2P_IDENTITY" in strict|transition|prepare) ;; *) echo "P2P_IDENTITY must be strict, transition or prepare, not '$P2P_IDENTITY'" >&2; exit 1 ;; esac

GEN="$KSR_GEN"; SECRETS="$KSR_SECRETS"; NET="$KSR_NETDIR"
P2P_JSON="$GEN/p2p.json"
export HOME="$KSR_TOOLCHAIN/home"   # Prysm/geth defaults never touch the real home dir

port()  { echo $(( $1 + ($2 - 1) * PORT_OFFSET )); }
json()  { python3 -c 'import json,sys
d=json.load(open(sys.argv[1]))
for k in sys.argv[2:]: d=d[k]
print(d)' "$@"; }
peerf() { json "$P2P_JSON" "node$1" "$2"; }
# The addresses the consensus layer dials node $1 at. strict: its ML-DSA-44 peer
# ID over QUIC (TLS 1.3, hybrid X25519MLKEM768 key exchange). prepare: its
# secp256k1 peer ID. transition: both, because the peer may have either. Only a
# node that is not strict can use TCP (CL_PEER_TRANSPORT=tcp): TCP runs Noise,
# which has no post-quantum key exchange.
cl_peers() {
  [[ "$P2P_IDENTITY" == strict ]] || cl_classical_peer "$1"
  [[ "$P2P_IDENTITY" == prepare ]] || peerf "$1" cl_multiaddr_pq
}
cl_classical_peer() {
  local a=""
  [[ "$CL_PEER_TRANSPORT" != tcp ]] && a="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["node"+sys.argv[2]].get("cl_multiaddr_quic",""))' "$P2P_JSON" "$1")"
  if [[ -n "$a" ]]; then echo "$a"; else peerf "$1" cl_multiaddr; fi
}
# All node numbers in the peer table, ascending.
table_nodes() { python3 -c 'import json,sys; print(" ".join(str(n) for n in sorted(int(k[4:]) for k in json.load(open(sys.argv[1])) if k.startswith("node"))))' "$P2P_JSON"; }
init_default() { local n; for n in $(table_nodes); do [[ -d "$SECRETS/p2p/node$n" ]] && echo "$n"; done; return 0; }
local_nodes()  { local n; for n in $(table_nodes); do [[ -d "$NET/node$n/el" ]] && echo "$n"; done; return 0; }
nodes() { if [[ $# -gt 0 ]]; then echo "$@"; else local_nodes; fi; }
others() { local m; for m in $(table_nodes); do [[ "$m" != "$1" ]] && echo "$m"; done; }
pidfile() { echo "$NET/node$1/$2.pid"; }
running() { local f; f="$(pidfile "$1" "$2")"; [[ -f "$f" ]] && kill -0 "$(cat "$f")" 2>/dev/null; }
wallet()  { echo "$SECRETS/validators/node$1/assigned/prysm"; }
has_validators() { [[ -d "$(wallet "$1")" && -f "$SECRETS/validators/node$1/wallet-password.txt" ]]; }
# Fee recipient: the node's operator address from accounts.json, or FEE_RECIPIENT.
addr() {
  json "$KSR_VALIDATORS/accounts.json" "node$1" 2>/dev/null \
    || { [[ -n "${FEE_RECIPIENT:-}" ]] && echo "$FEE_RECIPIENT"; } \
    || { echo "no address for node$1 in configs/validators/accounts.json and FEE_RECIPIENT not set" >&2; exit 1; }
}
# The node's ML-DSA-44 keys (Phase 2b). Nodes set up before Phase 2b have none yet.
need_pq_keys() {
  local k
  for k in el-nodekey-pq cl-p2p-key-pq; do
    [[ -f "$SECRETS/p2p/node$1/$k" ]] || { echo "node$1: missing secrets/p2p/node$1/$k (post-quantum node key). Create it with ksr-p2pkeys; see docs/POST-QUANTUM.md §13.5" >&2; exit 1; }
  done
}
# Every peer of node $1 must have its post-quantum identities in the peer table.
need_pq_peers() {
  python3 - "$P2P_JSON" "$1" <<'PY' || exit 1
import json, sys
bad = [n for n, p in json.load(open(sys.argv[1])).items()
       if n != "node" + sys.argv[2] and not ("pqid=" in p.get("enode", "") and p.get("cl_multiaddr_pq"))]
if bad:
    sys.exit(f"{sys.argv[1]}: no post-quantum identity for {', '.join(bad)}. Update the peer table; see docs/POST-QUANTUM.md §13.5")
PY
}
need_table() { [[ -f "$P2P_JSON" ]] || { echo "Missing $P2P_JSON (run ksr-p2pkeys or scripts/add-node.sh)" >&2; exit 1; }; }

write_el_config() {
  local n=$1 d="$NET/node$1" statics="" m enode
  [[ "$P2P_IDENTITY" == strict ]] && need_pq_peers "$n"
  for m in $(others "$n"); do
    enode="$(peerf "$m" enode)"
    # A peer that is still to be upgraded cannot prove an identity: do not pin it.
    [[ "$P2P_IDENTITY" == strict ]] || enode="${enode%%\?*}"
    statics+="\"$enode\", "
  done
  cat > "$d/el/ksarovar.toml" <<EOF
# Generated by scripts/net.sh (init / peers). Static peers = every other node in p2p.json.
# ?pqid= pins the peer's post-quantum (ML-DSA-44) identity: no other key is accepted for it.
[Node.P2P]
# Bind devp2p (TCP+UDP) to BIND_ADDRESS only; --port would bind every interface.
ListenAddr = "$BIND_ADDRESS:$(port "$EL_P2P_PORT_BASE" "$n")"
StaticNodes = [${statics%, }]
TrustedNodes = [${statics%, }]
EOF
}

cmd_init() {
  [[ -f "$GEN/el/genesis.json" && -f "$GEN/cl/genesis.ssz" ]] || { echo "Missing configs/generated/{el/genesis.json,cl/genesis.ssz} (scripts/gen-genesis.sh, or copy them from the network)" >&2; exit 1; }
  [[ -f "$P2P_JSON" ]] || ksr-p2pkeys -env "$KSR_NET_ENV" -secrets "$SECRETS" -out "$P2P_JSON"
  local list n
  if [[ $# -gt 0 ]]; then list="$*"; else list="$(init_default)"; fi
  [[ -n "$list" ]] || { echo "No node to initialise: no secrets/p2p/nodeN matches $P2P_JSON" >&2; exit 1; }
  for n in $list; do
    [[ -f "$SECRETS/p2p/node$n/el-nodekey" ]] || { echo "node$n: missing secrets/p2p/node$n (P2P keys)" >&2; exit 1; }
    need_pq_keys "$n"
    if running "$n" el || running "$n" cl || running "$n" vc; then echo "node$n is running; stop it first" >&2; exit 1; fi
  done
  mkdir -p "$SECRETS/jwt" && chmod 700 "$SECRETS/jwt"
  for n in $list; do
    local d="$NET/node$n"
    rm -rf "$d"; mkdir -p "$d/el" "$d/cl" "$d/vc" "$d/logs"
    # Engine API secret shared by this node's EL and CL only.
    [[ -f "$SECRETS/jwt/node$n.hex" ]] || (umask 077; openssl rand -hex 32 > "$SECRETS/jwt/node$n.hex")
    write_el_config "$n"
    ksarovar --datadir "$d/el" --state.scheme path init "$GEN/el/genesis.json" > "$d/logs/init.log" 2>&1 \
      || { cat "$d/logs/init.log"; exit 1; }
    echo "node$n initialised: $(grep -o 'hash=[0-9a-fx.]*' "$d/logs/init.log" | tail -1)"
  done
}

cmd_peers() {
  need_table
  local n
  for n in $(nodes "$@"); do write_el_config "$n"; echo "node$n: EL static peers -> $(others "$n" | sed 's/^/node/' | tr '\n' ' ')(applies on restart)"; done
}

# ---- command lines (one array per process; CMD is filled by el_cmd/cl_cmd/vc_cmd)
el_cmd() {
  # --miner.gasprice 1: minimum priority fee the payload builder accepts (1 wei).
  # Upstream defaults to 0.001 gwei while its own fee oracle suggests 1 wei on a
  # quiet chain, which leaves wallet transactions pending forever. Spam
  # protection comes from the EIP-1559 base fee (burned), not from this floor.
  #
  # --engine.maxreorgdepth 0: let the beacon node rewind the EL head as far as
  # it needs (never past finality: the beacon node does not ask for that and
  # Geth skips updates to finalized ancestors). With upstream's limit of 32,
  # a restarted beacon node that resumes from a justified checkpoint more than
  # 32 blocks back gets "Too deep reorg", its head stays "optimistic" and its
  # validators stop signing (seen on the devnet; docs/TEST-REPORT.md).
  local n=$1 d="$NET/node$1"
  need_pq_keys "$n"
  if [[ "$P2P_IDENTITY" == strict ]] && grep -q 'enode://[^"?]*"' "$d/el/ksarovar.toml"; then
    echo "node$n: el/ksarovar.toml has peers without a pinned identity; run scripts/net.sh peers $n" >&2; exit 1
  fi
  CMD=(ksarovar
    --datadir "$d/el" --config "$d/el/ksarovar.toml"
    --syncmode full --state.scheme path --cache 128
    --nat "extip:$P2P_HOST"
    --nodiscover --netrestrict "$NETRESTRICT" --maxpeers 25
    --nodekey "$SECRETS/p2p/node$n/el-nodekey"
    --nodekeypq "$SECRETS/p2p/node$n/el-nodekey-pq"
    --http --http.addr "$RPC_ADDRESS" --http.port "$(port "$EL_HTTP_PORT_BASE" "$n")"
    --http.api eth,net,web3,txpool --http.vhosts localhost,127.0.0.1
    --authrpc.addr 127.0.0.1 --authrpc.port "$(port "$EL_AUTH_PORT_BASE" "$n")"
    --authrpc.vhosts localhost --authrpc.jwtsecret "$SECRETS/jwt/node$n.hex"
    --miner.recommit 2s --miner.gasprice 1
    --engine.maxreorgdepth 0)
  if [[ "$n" == "$DEV_RPC_NODE" ]]; then
    # Developer-facing endpoint (MetaMask/Hardhat/Foundry): CORS + WebSocket.
    CMD+=(--http.corsdomain "*" --ws --ws.addr "$RPC_ADDRESS" --ws.port "$(port "$EL_WS_PORT_BASE" "$n")"
          --ws.api eth,net,web3,txpool --ws.origins "*")
  fi
  [[ "$P2P_IDENTITY" == strict ]] || CMD+=(--rlpx.allowclassicalid)
  # A Unix socket path may have at most 103 bytes (macOS). In a deep folder the
  # IPC socket is opened relative to el/ instead (the EL is started there), at
  # the same place: el/ksarovar.ipc.
  local ipc="$d/el/ksarovar.ipc"
  (( ${#ipc} > 100 )) && CMD+=(--ipcpath ../el/ksarovar.ipc)   # geth would turn "./x" into "x" inside --datadir
  # shellcheck disable=SC2206
  [[ -n "$EXTRA_EL_FLAGS" ]] && CMD+=($EXTRA_EL_FLAGS)
  return 0
}

cl_cmd() {
  local n=$1 d="$NET/node$1" m a fee sync
  fee="$(addr "$n")"
  command -v ksarovar-beacon >/dev/null || { echo "Missing bin/ksarovar-beacon (run scripts/build-prysm.sh)" >&2; exit 1; }
  need_pq_keys "$n"
  [[ "$P2P_IDENTITY" == prepare ]] || need_pq_peers "$n"
  if [[ "$P2P_IDENTITY" == strict && "$CL_PEER_TRANSPORT" == tcp ]]; then
    echo "CL_PEER_TRANSPORT=tcp is not possible with P2P_IDENTITY=strict: TCP is not post-quantum" >&2; exit 1
  fi
  CMD=(ksarovar-beacon
    --accept-terms-of-use
    --datadir "$d/cl"
    --chain-config-file "$GEN/cl/config.yaml" --genesis-state "$GEN/cl/genesis.ssz"
    --chain-id "$CHAIN_ID" --network-id "$CHAIN_ID"
    --contract-deployment-block 0 --deposit-contract "$DEPOSIT_CONTRACT_ADDRESS"
    --execution-endpoint "http://127.0.0.1:$(port "$EL_AUTH_PORT_BASE" "$n")"
    --jwt-secret "$SECRETS/jwt/node$n.hex"
    --no-discovery)
  for m in $(others "$n"); do for a in $(cl_peers "$m"); do CMD+=(--peer "$a"); done; done
  # By default a restarted beacon node goes back to its last justified checkpoint
  # and fetches the newer blocks again from its peers. --sync-from=head makes it
  # start from the head saved in its own database instead: in a small network the
  # only full copy of the recent chain may be in that database (every node
  # restarted, or the others are behind), and then no peer could serve it.
  # --min-sync-peers: with 0 a node would call itself synced at once, and its
  # validators would build on old blocks until the next periodic resync, which
  # can split the node off the network. With 1 it first fetches the missing
  # blocks, or goes on after 30 seconds if no peer has newer ones
  # (patches/prysm). 0 only for a network of one node.
  [[ -n "$(others "$n")" ]] && sync=1 || sync=0
  CMD+=(--sync-from=head)
  # The secp256k1 key is the identity in "prepare" only.
  [[ "$P2P_IDENTITY" == prepare ]] || CMD+=(--p2p-pq-priv-key "$SECRETS/p2p/node$n/cl-p2p-key-pq")
  [[ "$P2P_IDENTITY" == transition ]] && CMD+=(--p2p-pq-allow-classical)
  CMD+=(--p2p-priv-key "$SECRETS/p2p/node$n/cl-p2p-key"
    --p2p-host-ip "$P2P_HOST" --p2p-local-ip "$BIND_ADDRESS"
    --p2p-tcp-port "$(port "$CL_P2P_TCP_PORT_BASE" "$n")"
    --p2p-udp-port "$(port "$CL_P2P_UDP_PORT_BASE" "$n")"
    --p2p-quic-port "$(port "$CL_P2P_QUIC_PORT_BASE" "$n")"
    --p2p-max-peers 30 --min-sync-peers "$sync" --minimum-peers-per-subnet 0
    --subscribe-all-subnets
    --rpc-host 127.0.0.1 --rpc-port "$(port "$CL_RPC_PORT_BASE" "$n")"
    --http-host 127.0.0.1 --http-port "$(port "$CL_GRPC_GATEWAY_PORT_BASE" "$n")"
    --monitoring-host 127.0.0.1 --monitoring-port "$(port "$CL_MONITORING_PORT_BASE" "$n")"
    --suggested-fee-recipient "$fee"
    --log-file "$d/logs/cl.log")
  # --supernode: custody of all PeerDAS columns, and the full code word check of
  # post-quantum blobs. SUPERNODES (values.env) lists the nodes that run so,
  # default all; the others sample their columns (pqblob v2 checks, Phase 4b).
  if [[ -z "${SUPERNODES:-}" || " $SUPERNODES " == *" $n "* ]]; then CMD+=(--supernode); fi
  # shellcheck disable=SC2206
  [[ -n "$EXTRA_CL_FLAGS" ]] && CMD+=($EXTRA_CL_FLAGS)
  return 0
}

vc_cmd() {
  local n=$1 d="$NET/node$1" fee
  fee="$(addr "$n")"
  # Post-quantum Phase 3b: the validator client signs with ML-DSA-44; the stock
  # Prysm validator (BLS) cannot take part in a Phase 3b network.
  command -v ksarovar-validator >/dev/null || { echo "Missing bin/ksarovar-validator (run scripts/build-prysm.sh)" >&2; exit 1; }
  CMD=(ksarovar-validator
    --accept-terms-of-use
    --datadir "$d/vc"
    --chain-config-file "$GEN/cl/config.yaml"
    --wallet-dir "$(wallet "$n")"
    --wallet-password-file "$SECRETS/validators/node$n/wallet-password.txt"
    --beacon-rpc-provider "127.0.0.1:$(port "$CL_RPC_PORT_BASE" "$n")"
    --suggested-fee-recipient "$fee"
    --graffiti "ksarovar-node$n"
    --monitoring-host 127.0.0.1 --monitoring-port "$(port "$VC_MONITORING_PORT_BASE" "$n")"
    --log-file "$d/logs/vc.log")
  # shellcheck disable=SC2206
  [[ -n "$EXTRA_VC_FLAGS" ]] && CMD+=($EXTRA_VC_FLAGS)
  return 0
}

# The EL runs in its data dir (see the IPC note in el_cmd).
# Devnet test hook (Phase 4b fraud proofs, tests/e2e/pq-fraud.sh):
# DEV_PQBLOB_CORRUPT="N:CELL" makes node N's execution client produce invalid
# post-quantum blob commitments (KSAROVAR_DEV_CORRUPT_PQBLOB_CELL, see
# crypto/pqblob/dev.go). Every other execution client runs without it.
start_el() {
  el_cmd "$1"
  local hook=()
  [[ "${DEV_PQBLOB_CORRUPT:-}" == "$1:"* ]] && hook=("KSAROVAR_DEV_CORRUPT_PQBLOB_CELL=${DEV_PQBLOB_CORRUPT#*:}")
  (cd "$NET/node$1/el" && exec env -u KSAROVAR_DEV_CORRUPT_PQBLOB_CELL ${hook[@]+"${hook[@]}"} nohup "${CMD[@]}" >> "$NET/node$1/logs/el.log" 2>&1) &
  echo $! > "$(pidfile "$1" el)"
}
start_cl() { cl_cmd "$1"; nohup "${CMD[@]}" > "$NET/node$1/logs/cl.stdout" 2>&1 & echo $! > "$(pidfile "$1" cl)"; }
start_vc() {
  if ! has_validators "$1"; then echo "node$1: no validator wallet in secrets/validators/node$1, running without a validator client"; return 0; fi
  vc_cmd "$1"; nohup "${CMD[@]}" > "$NET/node$1/logs/vc.stdout" 2>&1 & echo $! > "$(pidfile "$1" vc)"
}

# Foreground (systemd): exec replaces the shell so signals reach the process.
cmd_run() {
  local what=$1 n=$2
  [[ -d "$NET/node$n/el" ]] || { echo "node$n not initialised (scripts/net.sh init $n)" >&2; exit 1; }
  case "$what" in
    el) el_cmd "$n"; cd "$NET/node$n/el" ;;
    cl) cl_cmd "$n" ;;
    vc) has_validators "$n" || { echo "node$n has no validator wallet" >&2; exit 1; }; vc_cmd "$n" ;;
    *) echo "run el|cl|vc N" >&2; exit 1 ;;
  esac
  exec "${CMD[@]}"
}

stop_proc() {
  local n=$1 what=$2 f; f="$(pidfile "$n" "$what")"
  if running "$n" "$what"; then
    local pid; pid="$(cat "$f")"
    kill -TERM "$pid"
    for _ in $(seq 1 60); do kill -0 "$pid" 2>/dev/null || break; sleep 0.5; done
    kill -0 "$pid" 2>/dev/null && { echo "node$n $what did not exit, killing"; kill -KILL "$pid"; }
    echo "node$n $what stopped"
  fi
  rm -f "$f"
}

showpid() { running "$1" "$2" && cat "$(pidfile "$1" "$2")" || echo -; }

cmd_start() {
  need_table
  local list n; list="$(nodes "$@")"
  [[ -n "$list" ]] || { echo "No initialised node (scripts/net.sh init)" >&2; exit 1; }
  for n in $list; do
    [[ -d "$NET/node$n/el" ]] || { echo "node$n not initialised (scripts/net.sh init $n)" >&2; exit 1; }
    running "$n" el || start_el "$n"
  done
  sleep 3
  for n in $list; do running "$n" cl || start_cl "$n"; done
  sleep 3
  for n in $list; do running "$n" vc || start_vc "$n"; done
  for n in $list; do
    echo "node$n started  (el pid $(showpid "$n" el), cl pid $(showpid "$n" cl), vc pid $(showpid "$n" vc))"
  done
}

cmd_stop() {
  local list n; list="$(nodes "$@")"
  for n in $list; do stop_proc "$n" vc; done
  for n in $list; do stop_proc "$n" cl; done
  for n in $list; do stop_proc "$n" el; done
}

rpc() { curl -s -m 3 -H 'content-type: application/json' --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$2\",\"params\":${3:-[]}}" "http://127.0.0.1:$1"; }

cmd_status() {
  printf "%-6s %-4s %-4s %-4s %-6s %-10s %-8s %-8s %-10s %-10s\n" node el cl vc elPeer elBlock clPeer headSlot justified finalized
  local n
  for n in $(local_nodes); do
    local hp cp el cl vc peers blk clp slot just fin
    hp=$(port "$EL_HTTP_PORT_BASE" "$n"); cp=$(port "$CL_GRPC_GATEWAY_PORT_BASE" "$n")
    running "$n" el && el=up || el=--; running "$n" cl && cl=up || cl=--
    if running "$n" vc; then vc=up; elif has_validators "$n"; then vc=--; else vc=n/a; fi
    peers=$(rpc "$hp" net_peerCount | python3 -c 'import json,sys; print(int(json.load(sys.stdin)["result"],16))' 2>/dev/null || echo -)
    blk=$(rpc "$hp" eth_blockNumber | python3 -c 'import json,sys; print(int(json.load(sys.stdin)["result"],16))' 2>/dev/null || echo -)
    clp=$(curl -s -m 3 "http://127.0.0.1:$cp/eth/v1/node/peer_count" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["connected"])' 2>/dev/null || echo -)
    slot=$(curl -s -m 3 "http://127.0.0.1:$cp/eth/v1/beacon/headers/head" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["header"]["message"]["slot"])' 2>/dev/null || echo -)
    read -r just fin < <(curl -s -m 3 "http://127.0.0.1:$cp/eth/v1/beacon/states/head/finality_checkpoints" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; print(d["current_justified"]["epoch"], d["finalized"]["epoch"])' 2>/dev/null || echo "- -")
    printf "%-6s %-4s %-4s %-4s %-6s %-10s %-8s %-8s %-10s %-10s\n" "node$n" "$el" "$cl" "$vc" "$peers" "$blk" "$clp" "$slot" "$just" "$fin"
  done
  if [[ -f "$GEN/genesis-info.env" ]]; then
    local gt; gt=$(sed -n 's/^GENESIS_TIME=//p' "$GEN/genesis-info.env")
    [[ -n "$gt" ]] && echo "wall-clock slot: $(( ($(date +%s) - gt) * 1000 / SLOT_DURATION_MS ))"
  fi
}

one() { [[ -n "${2:-}" ]] || { echo "usage: net.sh $1 N" >&2; exit 1; }; }

case "${1:-}" in
  init)     shift; cmd_init "$@" ;;
  start)    shift; cmd_start "$@" ;;
  stop)     shift; cmd_stop "$@" ;;
  restart)  shift; cmd_stop "$@"; cmd_start "$@" ;;
  status)   cmd_status ;;
  peers)    shift; cmd_peers "$@" ;;
  show)     [[ $# -eq 3 ]] || { echo "usage: net.sh show el|cl|vc N" >&2; exit 1; }
            case "$2" in el) el_cmd "$3" ;; cl) cl_cmd "$3" ;; vc) vc_cmd "$3" ;; *) exit 1 ;; esac
            printf '%q ' "${CMD[@]}"; echo ;;
  run)      [[ $# -eq 3 ]] || { echo "usage: net.sh run el|cl|vc N" >&2; exit 1; }; cmd_run "$2" "$3" ;;
  stop-vc)  one "$@"; stop_proc "$2" vc ;;
  stop-cl)  one "$@"; stop_proc "$2" cl ;;
  stop-el)  one "$@"; stop_proc "$2" el ;;
  start-el) one "$@"; running "$2" el || start_el "$2"; echo "node$2 el running (pid $(showpid "$2" el))" ;;
  start-cl) one "$@"; running "$2" cl || start_cl "$2"; echo "node$2 cl running (pid $(showpid "$2" cl))" ;;
  start-vc) one "$@"; running "$2" vc || start_vc "$2"; echo "node$2 vc: pid $(showpid "$2" vc)" ;;
  logs)     [[ $# -eq 3 ]] || { echo "usage: net.sh logs N el|cl|vc" >&2; exit 1; }; tail -f "$NET/node$2/logs/$3.log" ;;
  *) sed -n '2,24p' "$0"; exit 1 ;;
esac
