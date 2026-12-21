#!/usr/bin/env bash
# Failure, downtime and recovery scenarios against the running 4-node network.
# Takes roughly an hour (an epoch is 32 x 12 s = 6.4 min). Each scenario
# restores the network before the next one starts.
#
#   1. one whole node down (75% of stake online): finality must keep advancing;
#      after restart the node must resync to the canonical head.
#   2. validator-client downtime on one node: its validators are penalised while
#      the others earn; after restart they earn rewards again. Measured with the
#      beacon rewards API, not balances: with 0x01 credentials the excess above
#      32 KSR is swept to the execution layer every few minutes on a small network.
#   3. two nodes down (50% online): blocks continue but finality must stop;
#      after restart finality must resume.
#   4. the whole network stopped at once, for FULL_RESTART_OUTAGE seconds
#      (default two epochs), then started together: every node must leave
#      initial sync with no peer ahead of it ("No peer is ahead of this node"),
#      blocks must follow the old head, and finality must resume. Before Phase 1b
#      every node stayed in initial sync and the network needed a new genesis.
#
#   tests/e2e/failure-scenarios.sh [1] [2] [3] [4]     (default: all four)
set -uo pipefail
RUN="${*:-1 2 3 4}"
want() { [[ " $RUN " == *" $1 "* ]]; }
source "$(dirname "$0")/../../scripts/env.sh"
source "$KSR_NET_ENV"
NET="$KSR_ROOT/scripts/net.sh"
EPOCH_SECS=$(( 32 * SLOT_DURATION_MS / 1000 ))
PASS=0; FAIL=0
log()  { echo "[$(date +%H:%M:%S)] $*"; }
ok()   { PASS=$((PASS+1)); log "PASS  $*"; }
bad()  { FAIL=$((FAIL+1)); log "FAIL  $*"; }
api()  { curl -s -m 5 "http://127.0.0.1:$(( CL_GRPC_GATEWAY_PORT_BASE + ($1 - 1) * PORT_OFFSET ))$2"; }
fin()  { api "$1" /eth/v1/beacon/states/head/finality_checkpoints | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["finalized"]["epoch"])' 2>/dev/null || echo -1; }
slot() { api "$1" /eth/v1/beacon/headers/head | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["header"]["message"]["slot"])' 2>/dev/null || echo -1; }
elblock() { curl -s -m 5 -H 'content-type: application/json' --data '{"jsonrpc":"2.0","id":1,"method":"eth_blockNumber","params":[]}' "http://127.0.0.1:$(( EL_HTTP_PORT_BASE + ($1 - 1) * PORT_OFFSET ))" | python3 -c 'import json,sys; print(int(json.load(sys.stdin)["result"],16))' 2>/dev/null || echo -1; }
elhash() { curl -s -m 5 -H 'content-type: application/json' --data "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"eth_getBlockByNumber\",\"params\":[\"$(printf '0x%x' "$2")\",false]}" "http://127.0.0.1:$(( EL_HTTP_PORT_BASE + ($1 - 1) * PORT_OFFSET ))" | python3 -c 'import json,sys; print(json.load(sys.stdin)["result"]["hash"])' 2>/dev/null || echo none; }
rew()  { # node validator-index epoch -> attestation reward head+target+source+inactivity (gwei)
  curl -s -m 5 -X POST -H 'content-type: application/json' --data "[\"$2\"]" \
    "http://127.0.0.1:$(( CL_GRPC_GATEWAY_PORT_BASE + ($1 - 1) * PORT_OFFSET ))/eth/v1/beacon/rewards/attestations/$3" |
    python3 -c 'import json,sys
try: r=json.load(sys.stdin)["data"]["total_rewards"][0]; print(sum(int(r[k]) for k in ("head","target","source","inactivity")))
except Exception: print("x")'; }
num() { [[ "$1" =~ ^-?[0-9]+$ ]]; }
epoch_now() { echo $(( $(slot 1) / 32 )); }
wait_epoch_boundary() { local e; e=$(epoch_now); while [[ $(epoch_now) -le $e ]]; do /bin/sleep 6; done; /bin/sleep 24; }  # +2 slots for processing
wait_until() { local secs=$1; shift; local end=$(( $(date +%s) + secs )); while (( $(date +%s) < end )); do "$@" && return 0; /bin/sleep 10; done; return 1; }

log "baseline: head slot $(slot 1), finalized epoch $(fin 1)"
baseline_final() { [[ $(fin 1) -ge 1 ]]; }
wait_until $(( 6 * EPOCH_SECS )) baseline_final || { bad "network never finalized; aborting"; exit 1; }
ok "baseline finality reached (finalized epoch $(fin 1))"

# ---------------------------------------------------------------- scenario 1
if want 1; then
log "SCENARIO 1: stopping all of node4 (EL + CL + VC); 48/64 validators remain"
F0=$(fin 1); S0=$(slot 1)
"$NET" stop 4 >/dev/null
check_fin_advanced() { [[ $(fin 1) -ge $(( F0 + 2 )) ]]; }
if wait_until $(( 5 * EPOCH_SECS )) check_fin_advanced; then ok "finality advanced with node4 down ($F0 -> $(fin 1))"; else bad "finality did not advance with 75% online (still $(fin 1))"; fi
S1=$(slot 1); [[ $S1 -gt $S0 ]] && ok "chain kept producing blocks (slot $S0 -> $S1)" || bad "head did not advance"
log "restarting node4"
"$NET" start 4 >/dev/null
caught_up() { local b1 b4; b1=$(elblock 1); b4=$(elblock 4); [[ $b4 -ge 0 && $(( b1 - b4 )) -le 1 && $(slot 4) -ge $(( $(slot 1) - 1 )) ]]; }
if wait_until 600 caught_up; then
  b=$(( $(elblock 1) - 1 ))
  [[ "$(elhash 1 "$b")" == "$(elhash 4 "$b")" ]] && ok "node4 resynced: same block $b hash on node1 and node4" || bad "node4 on a different block hash at $b"
else bad "node4 did not catch up within 10 min (node1 $(elblock 1), node4 $(elblock 4))"; fi

fi

# ---------------------------------------------------------------- scenario 2
if want 2; then
log "SCENARIO 2: validator downtime: stopping node3's validator client (validators 32..47)"
wait_epoch_boundary
"$NET" stop-vc 3 >/dev/null
E=$(( $(epoch_now) + 1 ))       # first epoch with node3's validators offline from its start
wait_epoch_boundary; wait_epoch_boundary; wait_epoch_boundary
A=$(rew 1 0 "$E"); D=$(rew 1 32 "$E")
log "epoch $E attestation rewards: validator 0 (online) $A gwei, validator 32 (offline) $D gwei"
num "$D" && (( D < 0 )) && ok "offline validator 32 was penalised ($D gwei in epoch $E)" || bad "offline validator not penalised ($D)"
num "$A" && (( A > 0 )) && ok "online validator 0 earned rewards (+$A gwei in epoch $E)" || bad "online validator did not earn ($A)"
"$NET" start-vc 3 >/dev/null
E=$(( $(epoch_now) + 1 ))       # first full epoch after the restart
wait_epoch_boundary; wait_epoch_boundary; wait_epoch_boundary
D=$(rew 1 32 "$E")
num "$D" && (( D > 0 )) && ok "validator 32 earns again after restart (+$D gwei in epoch $E)" || bad "validator 32 not earning after restart ($D)"
fi

# ---------------------------------------------------------------- scenario 3
if want 3; then
log "SCENARIO 3: stopping node3 and node4 entirely (32/64 validators, 50% online)"
F0=$(fin 1); S0=$(slot 1)
"$NET" stop 3 4 >/dev/null
/bin/sleep $(( 3 * EPOCH_SECS ))
F1=$(fin 1); S1=$(slot 1)
[[ $F1 -le $(( F0 + 1 )) ]] && ok "finality stalled at 50% online (finalized $F0 -> $F1 over 3 epochs)" || bad "finality advanced without a 2/3 majority ($F0 -> $F1)"
[[ $S1 -gt $S0 ]] && ok "blocks still produced while not finalizing (slot $S0 -> $S1)" || bad "no blocks produced"
log "restarting node3 and node4"
"$NET" start 3 4 >/dev/null
check_resume() { [[ $(fin 1) -ge $(( F1 + 2 )) ]]; }
if wait_until $(( 6 * EPOCH_SECS )) check_resume; then ok "finality resumed after recovery ($F1 -> $(fin 1))"; else bad "finality did not resume (still $(fin 1))"; fi
for n in 2 3 4; do
  [[ "$(api 1 /eth/v1/beacon/states/head/finality_checkpoints | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["finalized"]["root"])')" == \
     "$(api "$n" /eth/v1/beacon/states/head/finality_checkpoints | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["finalized"]["root"])')" ]] \
    && ok "node$n agrees on the finalized checkpoint" || bad "node$n disagrees on the finalized checkpoint"
done
fi

# ---------------------------------------------------------------- scenario 4
if want 4; then
OUTAGE="${FULL_RESTART_OUTAGE:-$(( 2 * EPOCH_SECS ))}"
NODES=$(seq 1 "$NODE_COUNT")
sync_field() { api "$1" /eth/v1/node/syncing | python3 -c "import json,sys; print(str(json.load(sys.stdin)['data']['$2']).lower())" 2>/dev/null || echo x; }
head_root() { api "$1" /eth/v1/beacon/headers/head | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["root"])' 2>/dev/null || echo "none-$1"; }
check_fin_any() { [[ $(fin 1) -ge 1 ]]; }
wait_until $(( 4 * EPOCH_SECS )) check_fin_any || true
F0=$(fin 1); S0=$(slot 1)
MARK=()
for n in $NODES; do MARK[$n]=$(wc -l < "$KSR_NETDIR/node$n/logs/cl.log" 2>/dev/null || echo 0); done
log "SCENARIO 4: stopping the whole network at slot $S0 (finalized epoch $F0) for ${OUTAGE}s"
"$NET" stop >/dev/null
/bin/sleep "$OUTAGE"
log "starting all $NODE_COUNT nodes together"
"$NET" start >/dev/null
all_synced() { for n in $NODES; do [[ $(sync_field "$n" is_syncing) == false ]] || return 1; done; }
if wait_until 300 all_synced; then ok "every node left initial sync after the full restart"; else bad "nodes still in initial sync 5 minutes after the full restart"; fi
ESCAPED=0
for n in $NODES; do tail -n +$(( MARK[$n] + 1 )) "$KSR_NETDIR/node$n/logs/cl.log" | grep -q 'No peer is ahead of this node' && ESCAPED=$((ESCAPED+1)); done
(( ESCAPED > 0 )) && ok "$ESCAPED node(s) stopped syncing with no peer ahead, then the others followed" || bad "no node logged 'No peer is ahead of this node'"
at_head() { for n in $NODES; do [[ $(slot "$n") -gt $S0 ]] && [[ $(sync_field "$n" sync_distance) =~ ^[0-2]$ ]] || return 1; done; }
if wait_until $(( 2 * EPOCH_SECS )) at_head; then ok "blocks follow the old head again (slot $S0 -> $(slot 1)), every node within 2 slots of the wall clock"; else bad "the chain did not resume (head slot $(slot 1))"; fi
agree() { local r; r=$(head_root 1); for n in $NODES; do [[ $(head_root "$n") == "$r" ]] || return 1; done; }
wait_until 60 agree && ok "all nodes agree on the head" || bad "nodes disagree on the head"
OPT=0; for n in $NODES; do [[ $(sync_field "$n" is_optimistic) == false ]] || OPT=$((OPT+1)); done
(( OPT == 0 )) && ok "no node is optimistic (the execution clients follow)" || bad "$OPT node(s) still optimistic"
B=$(elblock 1); H=$(elhash 1 "$B"); SAME=1
for n in $NODES; do [[ $(elhash "$n" "$B") == "$H" ]] || SAME=0; done
(( SAME == 1 )) && ok "execution clients agree on block $B" || bad "execution clients disagree on block $B"
check_fin_resumed() { [[ $(fin 1) -ge $(( F0 + 2 )) ]]; }
if wait_until $(( 6 * EPOCH_SECS )) check_fin_resumed; then ok "finality resumed after the full restart ($F0 -> $(fin 1))"; else bad "finality did not resume after the full restart (still $(fin 1))"; fi
fi

log "$PASS passed, $FAIL failed"
"$NET" status
[[ $FAIL -eq 0 ]]
