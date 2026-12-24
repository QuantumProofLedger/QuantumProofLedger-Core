#!/usr/bin/env bash
# Runs as user ksarovar (after entrypoint.sh). Uses the project's own scripts/net.sh,
# so a container runs exactly what the systemd units run on a server.
#
#   el     first start only: scripts/net.sh init N (creates the node from the genesis);
#          execution data missing but beacon/validator data present: re-creates only the EL
#          (net.sh init would also delete the slashing-protection database);
#          every start: scripts/net.sh peers N (static peers from the peer table);
#          then scripts/net.sh run el N in the foreground
#   cl|vc  scripts/net.sh run cl|vc N (waits until the EL has initialised the node)
set -euo pipefail
NET=/ksr/network
N="${KSR_NODE:-}"
NETSH=/opt/ksarovar/scripts/net.sh

need() { [[ -e "/ksr/secrets/$1" ]] || { echo "node$N: missing secret $1. Mount it (see deploy/docker/README.md)." >&2; exit 1; }; }

case "${1:-}" in
  el)
    need "p2p/node$N/el-nodekey"; need "p2p/node$N/el-nodekey-pq"; need "jwt/node$N.hex"
    d="$NET/node$N"
    if [[ ! -d "$d/el/ksarovar/chaindata" ]]; then
      if [[ -d "$d/cl/beaconchaindata" || -n "$(ls -A "$d/vc" 2>/dev/null)" ]]; then
        # Only the execution data is missing (deleted to resync it, or lost). scripts/net.sh
        # init would delete the whole node directory, the validator's slashing-protection
        # database included, so re-create just the EL from the genesis and keep the rest.
        echo "node$N: no execution data; re-creating the EL from the genesis (beacon and validator data kept)"
        mkdir -p "$d/el" "$d/logs"
        ksarovar --datadir "$d/el" --state.scheme path init "${KSR_PROFILE:-/ksr}/generated/el/genesis.json" \
          > "$d/logs/init.log" 2>&1 || { cat "$d/logs/init.log" >&2; exit 1; }
      else
        echo "node$N: first start, initialising from the genesis (scripts/net.sh init $N)"
        "$NETSH" init "$N"
      fi
    fi
    "$NETSH" peers "$N" >/dev/null
    exec "$NETSH" run el "$N"
    ;;
  cl)
    need "p2p/node$N/cl-p2p-key"; need "p2p/node$N/cl-p2p-key-pq"; need "jwt/node$N.hex"
    for _ in $(seq 1 120); do [[ -d "$NET/node$N/el/ksarovar/chaindata" ]] && break; sleep 1; done
    exec "$NETSH" run cl "$N"
    ;;
  vc)
    need "validators/node$N/wallet-password.txt"; need "validators/node$N/assigned/prysm"
    exec "$NETSH" run vc "$N"
    ;;
  status)
    # One line for this node, from its own RPC endpoints (inside the node's namespace).
    source /ksr/values.env; [[ -f /ksr/server.env ]] && source /ksr/server.env
    port() { echo $(( $1 + (N - 1) * PORT_OFFSET )); }
    el() { curl -s -m 3 -H 'content-type: application/json' --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$1\",\"params\":[]}" \
             "http://127.0.0.1:$(port "$EL_HTTP_PORT_BASE")" | python3 -c 'import json,sys; print(int(json.load(sys.stdin)["result"],16))' 2>/dev/null || echo -; }
    cl() { curl -s -m 3 "http://127.0.0.1:$(port "$CL_GRPC_GATEWAY_PORT_BASE")$1" | python3 -c "import json,sys; d=json.load(sys.stdin)['data']; print($2)" 2>/dev/null || echo -; }
    printf "%-6s %-6s %-9s %-6s %-9s %-9s %-9s %s\n" "node$N" "$(el net_peerCount)" "$(el eth_blockNumber)" \
      "$(cl /eth/v1/node/peer_count "d['connected']")" "$(cl /eth/v1/beacon/headers/head "d['header']['message']['slot']")" \
      "$(cl /eth/v1/beacon/states/head/finality_checkpoints "d['current_justified']['epoch']")" \
      "$(cl /eth/v1/beacon/states/head/finality_checkpoints "d['finalized']['epoch']")" \
      "$(cl /eth/v1/node/syncing "'syncing' if d['is_syncing'] else 'synced'")"
    ;;
  tool)
    shift; [[ $# -gt 0 ]] || { echo "usage: tool CMD [ARGS...]" >&2; exit 1; }
    exec "$@"
    ;;
  *)
    echo "usage: el | cl | vc | status | tool CMD..." >&2; exit 1 ;;
esac
