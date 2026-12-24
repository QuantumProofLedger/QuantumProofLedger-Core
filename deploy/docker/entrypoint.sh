#!/usr/bin/env bash
# Container entrypoint (runs as root only for the steps below, then drops to user ksarovar).
#
#   entrypoint.sh el|cl|vc      run that process of node $KSR_NODE (scripts/net.sh run ...)
#   entrypoint.sh pause         hold the node's network namespace (el, cl and vc join it)
#   entrypoint.sh status        scripts/net.sh status for this node
#   entrypoint.sh tool CMD...   run a Ksarovar tool (ksr-p2pkeys, ksr-check, ksarovar ...)
#
# Steps before dropping root:
#   1. secrets: copy THIS node's files from the read-only mount /run/secrets-src to the
#      tmpfs /run/ksarovar/secrets (mode 0700/0600, owner ksarovar). The keys are never
#      written to the image or the data volume, and vanish when the container stops.
#   2. generated: link the read-only genesis files, and use the Docker peer table
#      (/config/p2p.json, container addresses) when it is mounted.
#   3. server.env: per-node settings from environment variables (see compose.yml).
#   4. data volume: make sure user ksarovar owns /data/network.
set -euo pipefail

role="${1:-help}"
[[ "$role" == help ]] && { sed -n '2,8p' "$0"; exit 0; }
# The namespace holder needs nothing: run it as nobody.
[[ "$role" == pause ]] && exec setpriv --reuid=65534 --regid=65534 --clear-groups --inh-caps=-all sleep infinity

KSR_NODE="${KSR_NODE:-}"
[[ "$role" == tool || "$KSR_NODE" =~ ^[0-9]+$ ]] || { echo "KSR_NODE must be the node number (e.g. 1)" >&2; exit 1; }
RUN_DIR=/run/ksarovar
umask 077
mkdir -p "$RUN_DIR"

# 1. secrets ----------------------------------------------------------------
rm -rf "$RUN_DIR/secrets"; mkdir -p "$RUN_DIR/secrets"
if [[ -d /run/secrets-src ]]; then
  cp -R /run/secrets-src/. "$RUN_DIR/secrets/"
fi
chown -R ksarovar:ksarovar "$RUN_DIR/secrets"
find "$RUN_DIR/secrets" -type d -exec chmod 700 {} + ; find "$RUN_DIR/secrets" -type f -exec chmod 600 {} +

# 2. generated (genesis read-only + peer table) -----------------------------
if [[ ! -f /config/generated/el/genesis.json || ! -f /config/generated/cl/genesis.ssz ]] && [[ "$role" != tool ]]; then
  echo "Missing genesis: mount the network's generated/ folder at /config/generated (read-only)" >&2; exit 1
fi
rm -rf "$RUN_DIR/generated"; mkdir -p "$RUN_DIR/generated"
for f in /config/generated/*; do [[ -e "$f" ]] && ln -s "$f" "$RUN_DIR/generated/$(basename "$f")"; done
if [[ -f /config/p2p.json ]]; then ln -sfn /config/p2p.json "$RUN_DIR/generated/p2p.json"; fi
chmod 755 "$RUN_DIR" "$RUN_DIR/generated"

# 3. server.env from the environment (scripts/net.sh reads it after values.env) ----
{
  echo "# Written by deploy/docker/entrypoint.sh from the container environment."
  if [[ -f /config/server.env ]]; then echo "# --- /config/server.env"; cat /config/server.env; echo; fi
  echo "# --- environment"
  for v in BIND_ADDRESS P2P_HOST NETRESTRICT RPC_ADDRESS PORT_OFFSET DEV_RPC_NODE P2P_IDENTITY \
           CL_PEER_TRANSPORT FEE_RECIPIENT EXTRA_EL_FLAGS EXTRA_CL_FLAGS EXTRA_VC_FLAGS; do
    if [[ -n "${!v+x}" ]]; then printf '%s=%q\n' "$v" "${!v}"; fi
  done
} > "$RUN_DIR/server.env"
chown ksarovar:ksarovar "$RUN_DIR/server.env"; chmod 644 "$RUN_DIR/server.env"

# 4. data volume -------------------------------------------------------------
mkdir -p /data/network
chown ksarovar:ksarovar /data /data/network
[[ -d "/data/network/node$KSR_NODE" ]] && chown ksarovar:ksarovar "/data/network/node$KSR_NODE"

# Drop root: no capabilities, no new privileges, user ksarovar.
exec setpriv --reuid=ksarovar --regid=ksarovar --init-groups --inh-caps=-all \
  env HOME=/opt/ksarovar/.toolchain/home /opt/ksarovar/deploy/docker/node.sh "$@"
