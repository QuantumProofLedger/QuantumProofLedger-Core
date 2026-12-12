#!/usr/bin/env bash
# Follow post-genesis validators from deposit to active duty.
#
#   tests/e2e/new-validators.sh <set-name>... [--timeout-min M]
#
# Passes when every validator of the given sets (configs/validators/deposits/<set>.json):
#   1. appears in the beacon state (deposit processed),
#   2. reaches active_ongoing,
#   3. then is not penalised for its votes (it attests, so its validator client runs
#      and the network accepts its duties). Rewards come from the beacon API
#      (/eth/v1/beacon/rewards/attestations), not from balances: with 0x01
#      credentials the excess above 32 KSR is swept to the execution layer
#      within minutes on a small network, so the balance stays at 32 KSR,
# and when every running node agrees on the finalized checkpoint.
set -uo pipefail
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
SETS=(); TIMEOUT_MIN=150
while [[ $# -gt 0 ]]; do case "$1" in --timeout-min) TIMEOUT_MIN="$2"; shift 2 ;; *) SETS+=("$1"); shift ;; esac; done
[[ ${#SETS[@]} -gt 0 ]] || { sed -n '2,11p' "$0"; exit 1; }
API="http://127.0.0.1:$CL_GRPC_GATEWAY_PORT_BASE"
EPOCH_SECS=$(( 32 * SLOT_DURATION_MS / 1000 ))
PASS=0; FAIL=0
log() { echo "[$(date +%H:%M:%S)] $*"; }
ok()  { PASS=$((PASS+1)); log "PASS  $*"; }
bad() { FAIL=$((FAIL+1)); log "FAIL  $*"; }

KEYS=$(python3 -c '
import json,sys
for s in sys.argv[2:]:
    for d in json.load(open(f"{sys.argv[1]}/configs/validators/deposits/{s}.json")): print(s, "0x"+d["pubkey"].removeprefix("0x"))' "$KSR_ROOT" "${SETS[@]}")
log "following $(echo "$KEYS" | wc -l | tr -d ' ') validator(s) from sets: ${SETS[*]}"

vstate() { curl -s -m 5 "$API/eth/v1/beacon/states/head/validators/$1" | python3 -c '
import json,sys
try: d=json.load(sys.stdin)["data"]; print(d["index"], d["status"], d["balance"], d["validator"]["activation_epoch"])
except Exception: print("- unknown 0 -")'; }
head_epoch() { curl -s -m 5 "$API/eth/v1/beacon/headers/head" | python3 -c 'import json,sys; print(int(json.load(sys.stdin)["data"]["header"]["message"]["slot"])//32)' 2>/dev/null || echo -1; }
fin_epoch()  { curl -s -m 5 "$API/eth/v1/beacon/states/head/finality_checkpoints" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["finalized"]["epoch"])' 2>/dev/null || echo -1; }

declare_seen=""; declare_active=""
end=$(( $(date +%s) + TIMEOUT_MIN * 60 ))
last=""
while (( $(date +%s) < end )); do
  all_active=1; line=""
  while read -r set pk; do
    read -r idx st bal ae <<< "$(vstate "$pk")"
    line+=" ${pk:0:10}=$st"
    if [[ "$idx" != "-" && "$declare_seen" != *"$pk"* ]]; then declare_seen+=" $pk"; ok "$set ${pk:0:18}.. deposit processed: validator index $idx, status $st (head epoch $(head_epoch))"; fi
    if [[ "$st" == active_ongoing && "$declare_active" != *"$pk"* ]]; then declare_active+=" $pk"; ok "$set ${pk:0:18}.. active at epoch $(head_epoch) (activation epoch $ae)"; fi
    [[ "$st" == active_ongoing ]] || all_active=0
  done <<< "$KEYS"
  cur="epoch $(head_epoch) finalized $(fin_epoch):$line"
  [[ "$cur" != "$last" ]] && log "$cur"; last="$cur"
  (( all_active )) && break
  /bin/sleep 30
done
if (( ! all_active )); then bad "not all validators active within $TIMEOUT_MIN min"; log "$PASS passed, $FAIL failed"; exit 1; fi

log "all active; waiting two epochs, then reading attestation rewards"
att_reward() { # validator-index epoch -> head+target+source+inactivity (gwei), or "?"
  curl -s -m 5 -X POST -H 'content-type: application/json' --data "[\"$1\"]" "$API/eth/v1/beacon/rewards/attestations/$2" |
    python3 -c 'import json,sys
try: r=json.load(sys.stdin)["data"]["total_rewards"][0]; print(sum(int(r[k]) for k in ("head","target","source","inactivity")))
except Exception: print("?")'; }
/bin/sleep $(( 2 * EPOCH_SECS + 30 ))
E=$(( $(head_epoch) - 2 ))
while read -r set pk; do
  read -r idx _ _ _ <<< "$(vstate "$pk")"
  r=$(att_reward "$idx" "$E")
  # A validator that misses its votes gets a negative reward. During an inactivity
  # leak (no finality for 4+ epochs) correct votes earn exactly 0, so 0 also passes.
  if [[ "$r" =~ ^[0-9]+$ ]] && (( r > 0 )); then ok "$set validator $idx attests and earns (+$r gwei of attestation rewards in epoch $E)"
  elif [[ "$r" == 0 ]]; then ok "$set validator $idx attests (0 gwei in epoch $E: inactivity leak, correct votes earn nothing)"
  else bad "$set validator $idx was penalised or not found in epoch $E ($r)"; fi
done <<< "$KEYS"

roots=$(for d in "$KSR_NETDIR"/node*/; do n=$(basename "$d" | sed 's/node//')
  curl -s -m 5 "http://127.0.0.1:$(( CL_GRPC_GATEWAY_PORT_BASE + (n - 1) * PORT_OFFSET ))/eth/v1/beacon/states/head/finality_checkpoints" \
    | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["finalized"]["root"])' 2>/dev/null; done | sort -u)
[[ $(echo "$roots" | wc -l | tr -d ' ') == 1 && -n "$roots" ]] && ok "all running nodes agree on the finalized checkpoint ${roots:0:18}.." || bad "nodes disagree on finality: $roots"
log "$PASS passed, $FAIL failed"
"$KSR_ROOT/scripts/net.sh" status
[[ $FAIL -eq 0 ]]
