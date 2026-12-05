#!/usr/bin/env bash
# Add a new node (full node, optionally with validators) to an existing network.
#
#   scripts/add-node.sh <N> [--host IP]
#
#   N          the new node's number (e.g. 5). Ports: BASE + (N-1)*PORT_OFFSET.
#   --host IP  address other nodes use to reach it (default BIND_ADDRESS)
#   --no-init  only create the identity and account (steps 1-2), e.g. on the
#              coordinator machine when the node will run on another server
#
# What it does:
#   1. P2P identities for nodeN (secrets/p2p/nodeN) and its entry in
#      configs/generated/p2p.json, the shared peer table
#   2. an operator account "nodeN" (fee recipient / withdrawal address) unless
#      configs/validators/accounts.json already has one
#   3. initialises nodeN's data directory from the EXISTING genesis
#      (configs/generated, never regenerated)
#   4. refreshes the static-peer lists of the other nodes on this machine
#
# It does not start anything. Validators are optional: create them with
# scripts/validator-keys.sh nodeN <count> before starting the node.
set -euo pipefail
source "$(dirname "$0")/env.sh"
source "$KSR_NET_ENV"
SERVER_ENV="$KSR_ROOT/configs/network/server.env"
[[ -f "$SERVER_ENV" ]] && source "$SERVER_ENV"

N="${1:-}"; [[ "$N" =~ ^[1-9][0-9]*$ ]] || { sed -n '2,21p' "$0"; exit 1; }
shift; HOST="${P2P_HOST:-$BIND_ADDRESS}"; INIT=1
while [[ $# -gt 0 ]]; do
  case "$1" in --host) HOST="$2"; shift 2 ;; --no-init) INIT=0; shift ;; *) echo "unknown option $1" >&2; exit 1 ;; esac
done
GEN="$KSR_GEN"; SECRETS="$KSR_ROOT/secrets"; NAME="node$N"
[[ -f "$GEN/el/genesis.json" && -f "$GEN/cl/genesis.ssz" ]] \
  || { echo "configs/generated/ must hold the network's genesis files (copy them from an existing node)" >&2; exit 1; }
[[ $INIT -eq 1 && -d "$KSR_NETDIR/$NAME" ]] && { echo "$KSR_NETDIR/$NAME already exists" >&2; exit 1; }

echo "==> 1. P2P identities for $NAME (reachable at $HOST)"
mkdir -p "$SECRETS/p2p" && chmod 700 "$SECRETS" "$SECRETS/p2p"
ksr-p2pkeys -env "$KSR_NET_ENV" -secrets "$SECRETS" -out "$GEN/p2p.json" -node "$NAME" -host "$HOST"

echo "==> 2. Operator account"
ACC="$KSR_ROOT/configs/validators/accounts.json"
if python3 -c 'import json,sys; sys.exit(0 if sys.argv[2] in json.load(open(sys.argv[1])) else 1)' "$ACC" "$NAME"; then
  echo "    $NAME already in accounts.json: $(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$ACC" "$NAME")"
else
  T="$TMPDIR/keygen-$NAME-$$"
  ksr-keygen -out "$T" -names "$NAME" -export-plain "$NAME" >/dev/null
  umask 077; mkdir -p "$SECRETS/el-keystore" "$SECRETS/el-passwords"
  [[ -e "$SECRETS/el-keystore/$NAME.json" ]] && { echo "$SECRETS/el-keystore/$NAME.json exists but $NAME is not in accounts.json; fix by hand" >&2; rm -rf "$T"; exit 1; }
  mv "$T/el-keystore/$NAME.json" "$SECRETS/el-keystore/"
  mv "$T/el-passwords/$NAME.txt" "$SECRETS/el-passwords/"
  # Plaintext key only on a devnet that already keeps one (devnet tooling).
  if [[ -f "$SECRETS/devnet-private-keys.env" ]]; then
    grep "^$(echo "$NAME" | tr '[:lower:]' '[:upper:]')_" "$T/devnet-private-keys.env" >> "$SECRETS/devnet-private-keys.env"
  fi
  python3 - "$T/accounts.json" "$ACC" "$SECRETS/accounts.json" <<'EOF'
import json, os, sys
new = json.load(open(sys.argv[1]))
for path in sys.argv[2:]:
    d = json.load(open(path)) if os.path.exists(path) else {}
    d.update(new)
    json.dump(dict(sorted(d.items())), open(path, "w"), indent=2)
    open(path, "a").write("\n")
EOF
  chmod 644 "$ACC"; rm -rf "$T"
  echo "    $NAME = $(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$ACC" "$NAME") (keystore in secrets/el-keystore/$NAME.json)"
fi

if [[ $INIT -eq 0 ]]; then
  echo "Done (--no-init). Distribute configs/generated/p2p.json and configs/validators/accounts.json;"
  echo "send secrets/p2p/$NAME to the new server (scripts/package.sh node $N)."
  exit 0
fi

echo "==> 3. Initialise $NAME from the existing genesis"
"$KSR_ROOT/scripts/net.sh" init "$N"

echo "==> 4. Static peers of the other nodes on this machine"
others=$(cd "$KSR_NETDIR" && ls -d node* 2>/dev/null | sed 's/node//' | grep -vx "$N" | sort -n | tr '\n' ' ')
[[ -n "$others" ]] && "$KSR_ROOT/scripts/net.sh" peers $others

cat <<EOF
Done. $NAME is initialised but not started.
  Optional validators:   scripts/validator-keys.sh $NAME <count>
                         scripts/deposit.sh configs/validators/deposits/$NAME.json
  Start:                 scripts/net.sh start $N
  The new node dials every node in p2p.json. Other nodes pick it up as a
  static peer at their next restart (restart them one at a time).
  On other servers: copy the updated configs/generated/p2p.json and run
  scripts/net.sh peers there.
EOF
