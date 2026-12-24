#!/usr/bin/env bash
# Docker health check for one process of a Ksarovar node. Ports are read the same way
# scripts/net.sh computes them (values.env, then server.env; BASE + (N-1)*PORT_OFFSET).
#
#   el  JSON-RPC answers eth_chainId with the network's CHAIN_ID
#   cl  beacon REST /eth/v1/node/health is 200 (synced) or 206 (syncing)
#   vc  validator client monitoring /healthz answers
set -uo pipefail
source /ksr/values.env
[[ -f /ksr/server.env ]] && source /ksr/server.env
N="${KSR_NODE:?}"
port() { echo $(( $1 + (N - 1) * PORT_OFFSET )); }

case "${1:-}" in
  el)
    r=$(curl -s -m 4 -H 'content-type: application/json' \
          --data '{"jsonrpc":"2.0","id":1,"method":"eth_chainId","params":[]}' \
          "http://127.0.0.1:$(port "$EL_HTTP_PORT_BASE")") || exit 1
    id=$(python3 -c 'import json,sys; print(int(json.load(sys.stdin)["result"],16))' <<<"$r" 2>/dev/null) || exit 1
    [[ "$id" == "$CHAIN_ID" ]] ;;
  cl)
    code=$(curl -s -m 4 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$(port "$CL_GRPC_GATEWAY_PORT_BASE")/eth/v1/node/health") || exit 1
    [[ "$code" == 200 || "$code" == 206 ]] ;;
  vc)
    curl -sf -m 4 -o /dev/null "http://127.0.0.1:$(port "$VC_MONITORING_PORT_BASE")/healthz" ;;
  *) exit 1 ;;
esac
