#!/usr/bin/env bash
# Build, configure and operate the Ksarovar validator network in Docker.
#
#   deploy/docker/ksarovar-docker.sh build              build the node image (from source)
#   deploy/docker/ksarovar-docker.sh peers              write generated/p2p.json: the peer table with
#                                                        the container addresses (same node keys)
#   deploy/docker/ksarovar-docker.sh check              check genesis, keys and peer table are in place
#   deploy/docker/ksarovar-docker.sh up                 check + start every node (first start: init)
#   deploy/docker/ksarovar-docker.sh status             peers, head, finality of every node
#   deploy/docker/ksarovar-docker.sh ps                 containers and their health
#   deploy/docker/ksarovar-docker.sh logs [N|SERVICE]   follow logs (all, one node, or one service)
#   deploy/docker/ksarovar-docker.sh stop [N...]        stop nodes (validator, beacon, execution)
#   deploy/docker/ksarovar-docker.sh start [N...]       start stopped nodes again
#   deploy/docker/ksarovar-docker.sh restart [N...]     stop + start (chain data is kept)
#   deploy/docker/ksarovar-docker.sh resync-el N...     delete only the execution data of nodes N and
#                                                        sync it again (beacon + slashing DB kept)
#   deploy/docker/ksarovar-docker.sh down               remove containers and network (data is KEPT)
#   deploy/docker/ksarovar-docker.sh wipe               remove containers AND chain data (asks first)
#
# Settings: deploy/docker/.env (copy .env.example). Without it, the repository's default
# network (configs/, secrets/) is used.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../.." && pwd)"
cd "$HERE"
if [[ -f .env ]]; then set -a; source ./.env; set +a; fi

IMAGE="${KSR_IMAGE:-ksarovar-node:0.2.0}"
PREFIX="${KSR_SUBNET_PREFIX:-172.31.88}"
abspath() { local p="$1"; [[ "$p" == /* ]] || p="$HERE/$p"; echo "$(cd "$(dirname "$p")" && pwd)/$(basename "$p")"; }
VALUES="$(abspath "${KSR_VALUES_ENV:-../../configs/network/values.env}")"
GEN="$(abspath "${KSR_GENERATED_DIR:-../../configs/generated}")"
VALIDATORS="$(abspath "${KSR_VALIDATORS_DIR:-../../configs/validators}")"
SECRETS="$(abspath "${KSR_SECRETS_DIR:-../../secrets}")"
NODES=(1 2 3 4)            # compose.yml defines four nodes
dc() { docker compose -f "$HERE/compose.yml" "$@"; }
services() {               # services of the given nodes (all without arguments), validator first
  local n list=("$@"); [[ ${#list[@]} -gt 0 ]] || list=("${NODES[@]}")
  for n in "${list[@]}"; do [[ "$n" =~ ^[1-4]$ ]] || { echo "node must be 1-4, not '$n'" >&2; exit 1; }; echo "node$n-vc node$n-cl node$n-el node$n-net"; done
}

cmd_build() {
  echo "==> Building $IMAGE from $ROOT (first build: about 15-30 minutes)"
  DOCKER_BUILDKIT=1 docker build -f "$HERE/Dockerfile" ${KSR_BUILD_JOBS:+--build-arg BUILD_JOBS="$KSR_BUILD_JOBS"} -t "$IMAGE" "$ROOT"
  docker run --rm "$IMAGE" tool cat /opt/ksarovar/SHA256SUMS | sed 's/^/    /'
}

cmd_peers() {
  [[ -f "$GEN/p2p.json" ]] || { echo "Missing $GEN/p2p.json (scripts/gen-keys.sh)" >&2; exit 1; }
  [[ -d "$SECRETS/p2p" ]] || { echo "Missing $SECRETS/p2p (scripts/gen-keys.sh)" >&2; exit 1; }
  mkdir -p "$HERE/generated"
  local hosts="" n
  for n in "${NODES[@]}"; do hosts+="$n:$PREFIX.1$n "; done
  # ksr-p2pkeys -node only changes a node's address: the identities (keys) stay the same.
  # It runs without network access and sees the P2P keys read-only (copied to tmpfs).
  docker run --rm --network none --read-only \
    --tmpfs /run/ksarovar:mode=0755 --tmpfs /tmp --tmpfs /opt/ksarovar/.toolchain/home:uid=10001 \
    -v "$VALUES:/config/values.env:ro" -v "$GEN:/config/generated:ro" -v "$SECRETS/p2p:/run/secrets-src/p2p:ro" \
    "$IMAGE" tool bash -c 'set -e; cp /config/generated/p2p.json /tmp/p2p.json
      for h in '"$hosts"'; do ksr-p2pkeys -env /ksr/values.env -secrets /ksr/secrets -out /tmp/p2p.json \
        -node "node${h%%:*}" -host "${h#*:}" -index 1 >/dev/null; done
      cat /tmp/p2p.json' > "$HERE/generated/p2p.json.tmp"
  mv "$HERE/generated/p2p.json.tmp" "$HERE/generated/p2p.json"
  echo "==> $HERE/generated/p2p.json (container addresses $PREFIX.11-.14, base ports)"
  python3 -c 'import json,sys
for k,v in json.load(open(sys.argv[1])).items(): print("    %s  %s" % (k, v["enode"].split("@")[1]))' "$HERE/generated/p2p.json"
}

cmd_check() {
  local ok=1 n f
  say() { echo "  $1"; }
  for f in "$VALUES" "$GEN/el/genesis.json" "$GEN/cl/genesis.ssz" "$GEN/cl/config.yaml" "$VALIDATORS/accounts.json" "$HERE/generated/p2p.json"; do
    [[ -f "$f" ]] && say "ok       $f" || { say "MISSING  $f"; ok=0; }
  done
  for n in "${NODES[@]}"; do
    for f in "p2p/node$n/el-nodekey" "p2p/node$n/el-nodekey-pq" "p2p/node$n/cl-p2p-key" "p2p/node$n/cl-p2p-key-pq" \
             "jwt/node$n.hex" "validators/node$n/wallet-password.txt" "validators/node$n/assigned/prysm"; do
      [[ -e "$SECRETS/$f" ]] || { say "MISSING  $SECRETS/$f"; ok=0; }
    done
  done
  (( ok )) && say "ok       secrets of nodes ${NODES[*]} in $SECRETS"
  if [[ -f "$HERE/generated/p2p.json" && -f "$GEN/p2p.json" ]]; then
    python3 - "$GEN/p2p.json" "$HERE/generated/p2p.json" <<'PY' || ok=0
import json, sys
a, b = (json.load(open(p)) for p in sys.argv[1:3])
ident = lambda e: e.split("@")[0] + "?" + e.split("?")[1] if "?" in e else e.split("@")[0]
bad = [k for k in a if k not in b or ident(a[k]["enode"]) != ident(b[k]["enode"]) or a[k].get("cl_peer_id") != b[k].get("cl_peer_id")]
if bad:
    sys.exit("  STALE    generated/p2p.json has other identities than %s for %s: run '%s peers'" % (sys.argv[1], ", ".join(bad), "ksarovar-docker.sh"))
print("  ok       Docker peer table matches the node identities")
PY
  fi
  # Memory: Docker's VM (Docker Desktop) or host must hold every node. When it is
  # smaller, the kernel kills beacon nodes VM-wide (OOMKilled stays false) and the
  # chain stalls. About 1.25 GB per node is the measured need (README: Requirements).
  local mem need
  mem=$(docker info --format '{{.MemTotal}}' 2>/dev/null || echo 0)
  need=$(( ${#NODES[@]} * 1250 * 1024 * 1024 ))
  if [[ "$mem" =~ ^[0-9]+$ ]] && (( mem > 0 )); then
    if (( mem < need )); then
      say "WARNING  Docker has $(( mem / 1048576 )) MB of memory; ${#NODES[@]} node(s) need about $(( need / 1048576 )) MB."
      say "         Raise it (Docker Desktop: Settings -> Resources) or run fewer nodes, or beacon nodes will be killed."
    else
      say "ok       Docker memory $(( mem / 1048576 )) MB for ${#NODES[@]} node(s)"
    fi
  fi
  if [[ -f "$GEN/genesis-info.env" ]]; then
    local gt; gt=$(sed -n 's/^GENESIS_TIME=//p' "$GEN/genesis-info.env")
    [[ -n "$gt" ]] && say "genesis  $(date -r "$gt" 2>/dev/null || date -d "@$gt") (slot $(( ($(date +%s) - gt) / 12 )) now)"
  fi
  (( ok )) || { echo "Fix the items above first (deploy/docker/README.md)." >&2; exit 1; }
}

cmd_status() {
  printf "%-6s %-6s %-9s %-6s %-9s %-9s %-9s %s\n" node elPeer elBlock clPeer headSlot justified finalized sync
  local n
  for n in "${NODES[@]}"; do
    if [[ -n "$(dc ps -q --status running "node$n-el" 2>/dev/null)" ]]; then
      dc exec -T -u ksarovar "node$n-el" /opt/ksarovar/deploy/docker/node.sh status || echo "node$n  (no answer)"
    else
      echo "node$n  (not running)"
    fi
  done
}

case "${1:-}" in
  build)   cmd_build ;;
  peers)   cmd_peers ;;
  check)   cmd_check ;;
  up)      cmd_check; dc up -d; dc ps ;;
  status)  cmd_status ;;
  ps)      dc ps ;;
  logs)    shift
           if [[ $# -eq 0 ]]; then dc logs -f --tail=100
           elif [[ "$1" =~ ^[1-4]$ ]]; then dc logs -f --tail=100 "node$1-el" "node$1-cl" "node$1-vc"
           else dc logs -f --tail=100 "$@"; fi ;;
  stop)    shift; # shellcheck disable=SC2046
           dc stop $(services "$@") ;;
  start)   shift; # shellcheck disable=SC2046
           dc up -d $(services "$@") ;;
  restart) shift; # shellcheck disable=SC2046
           dc stop $(services "$@"); dc up -d $(services "$@") ;;
  resync-el) shift; [[ $# -gt 0 ]] || { echo "usage: resync-el N [N...]" >&2; exit 1; }
           for n in "$@"; do
             [[ "$n" =~ ^[1-4]$ ]] || { echo "node must be 1-4, not '$n'" >&2; exit 1; }
             dc stop "node$n-el"
             docker run --rm --network none --user 0 --entrypoint sh -v "ksarovar-node$n-data:/data" "$IMAGE" \
               -c "rm -rf /data/network/node$n/el/ksarovar /data/network/node$n/el/ksarovar.ipc"
             dc up -d "node$n-el"     # re-creates the EL from the genesis; it syncs from its peers
             echo "node$n: execution data deleted, syncing again (beacon and validator data kept)"
           done ;;
  down)    dc down ;;
  wipe)    read -r -p "Delete ALL chain data of the Docker nodes (volumes ksarovar-node1..4-data)? Type 'wipe': " a
           [[ "$a" == wipe ]] || { echo "Nothing deleted."; exit 1; }
           dc down --volumes ;;
  *)       sed -n '2,19p' "$0"; exit 1 ;;
esac
