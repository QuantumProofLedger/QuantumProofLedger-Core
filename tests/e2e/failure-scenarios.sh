#!/usr/bin/env bash
# Failure, downtime and recovery scenarios against the running 4-node network.
# Takes roughly an hour (an epoch is 32 x 12 s = 6.4 min). Each scenario
# restores the network before the next one starts.
#
#   1. one whole node down (75% of stake online): finality must keep advancing;
#      after restart the node must resync to the canonical head.
#   2. validator-client downtime on one node: its validators lose balance while
#      the others gain; after restart they earn rewards again.
#   3. two nodes down (50% online): blocks continue but finality must stop;
#      after restart finality must resume.
set -uo pipefail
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
bal()  { api "$1" "/eth/v1/beacon/states/head/validator_balances?id=$2" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"][0]["balance"])' 2>/dev/null || echo -1; }
epoch_now() { echo $(( $(slot 1) / 32 )); }
wait_epoch_boundary() { local e; e=$(epoch_now); while [[ $(epoch_now) -le $e ]]; do /bin/sleep 6; done; /bin/sleep 24; }  # +2 slots for processing
wait_until() { local secs=$1; shift; local end=$(( $(date +%s) + secs )); while (( $(date +%s) < end )); do "$@" && return 0; /bin/sleep 10; done; return 1; }

log "baseline: head slot $(slot 1), finalized epoch $(fin 1)"
baseline_final() { [[ $(fin 1) -ge 1 ]]; }
wait_until $(( 6 * EPOCH_SECS )) baseline_final || { bad "network never finalized; aborting"; exit 1; }
ok "baseline finality reached (finalized epoch $(fin 1))"

# ---------------------------------------------------------------- scenario 1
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

# ---------------------------------------------------------------- scenario 2
log "SCENARIO 2: validator downtime: stopping node3's validator client (validators 32..47)"
wait_epoch_boundary
A0=$(bal 1 0); D0=$(bal 1 32)
"$NET" stop-vc 3 >/dev/null
wait_epoch_boundary; wait_epoch_boundary
A1=$(bal 1 0); D1=$(bal 1 32)
log "validator 0 (online):  $A0 -> $A1 gwei; validator 32 (offline): $D0 -> $D1 gwei"
[[ $D1 -lt $D0 ]] && ok "offline validator 32 was penalised ($(( D1 - D0 )) gwei)" || bad "offline validator not penalised ($D0 -> $D1)"
[[ $A1 -gt $A0 ]] && ok "online validator 0 earned rewards (+$(( A1 - A0 )) gwei)" || bad "online validator did not earn ($A0 -> $A1)"
"$NET" start-vc 3 >/dev/null
wait_epoch_boundary; D2=$(bal 1 32); wait_epoch_boundary; D3=$(bal 1 32)
[[ $D3 -gt $D2 ]] && ok "validator 32 earns again after restart ($D2 -> $D3)" || bad "validator 32 not earning after restart ($D2 -> $D3)"

# ---------------------------------------------------------------- scenario 3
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

log "$PASS passed, $FAIL failed"
"$NET" status
[[ $FAIL -eq 0 ]]
