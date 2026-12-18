# Phase 3b devnet: ML-DSA-44 validators

A local network of 4 nodes and 64 validators whose validator signatures are
ML-DSA-44 ([docs/POST-QUANTUM.md](../../docs/POST-QUANTUM.md) §14). It lives
entirely in this folder and uses its own ports, so it runs next to the default
network (`configs/`) on the same machine.

| Path | What | In git |
|---|---|---|
| `values.env` | Network values; a copy of `configs/network/values.env` with its own ports | yes |
| `generated/` | Genesis files written by `scripts/gen-genesis.sh` | yes |
| `validators/` | Deposit data, validator accounts and assignments | yes |
| `secrets/` | Validator mnemonic, wallets, keystores, P2P keys, JWT secrets | **no** (`.gitignore`) |
| `network/` | Chain data and logs of each node | **no** (`.gitignore`) |

## Use

Every script takes the folder through `KSR_PROFILE`:

```bash
export KSR_PROFILE=devnets/phase3b
scripts/build.sh                 # once: ksarovar, ksarovar-beacon/-validator/-prysmctl/-valkeys, tools
scripts/gen-keys.sh              # once: ML-DSA validator keys, P2P keys, JWT secrets
scripts/gen-genesis.sh           # genesis now + GENESIS_DELAY_SECONDS (a NEW network each time)
scripts/net.sh init              # wipes network/ and initialises the 4 nodes
scripts/net.sh start
scripts/net.sh status
tests/e2e/pq-validators.sh       # ML-DSA signatures on chain, RANDAO rule, finality
tests/e2e/pq-p2p.sh              # Phase 2 node identities
scripts/net.sh stop
```

New validators after genesis (as on the default network):

```bash
scripts/validator-keys.sh batch1 2 0x…        # set name, count, withdrawal address; prints the validator IDs
scripts/import-validators.sh batch1 1
scripts/deposit.sh devnets/phase3b/validators/deposits/batch1.json
scripts/validator-status.sh devnets/phase3b/validators/deposits/batch1.json
tests/e2e/new-validators.sh batch1            # once active (~1-1.5 h)
```

## Ports (node N adds (N-1) × 10)

| Service | Port |
|---|---|
| EL P2P | 31303 |
| EL HTTP RPC / WS / Engine API | 18545 / 18546 / 18551 |
| CL P2P TCP / UDP / QUIC | 23000 / 22000 / 23100 |
| Beacon gRPC / REST | 14000 / 23500 |
| Beacon / validator metrics | 28080 / 28180 |
| Validator REST | 27500 |

The default network uses 8545, 4000, 13000, 30303, 3500, 8080 and 8180; the two
do not collide.
