# Ksarovar operations reference

Step-by-step guides for setting up and running networks are in
[docs/guides/](guides/README.md). This document is the technical reference behind them.

All commands run from the `ksarovar/` directory. The scripts source
`scripts/env.sh`. It pins the Go toolchain in `.toolchain/` and keeps Go caches,
temp files and the home directory of Go, Prysm and Foundry inside the project.

## 1. Prerequisites

| Tool | Version | How it was obtained |
|---|---|---|
| Go | 1.27.5 (pinned in `scripts/install-deps.sh`: version and SHA-256 per platform) | go.dev tarball, SHA-256 verified, extracted to `.toolchain/go` |
| Prysm | v7.3.2 `beacon-chain`, `validator`, `prysmctl` (darwin-amd64) | GitHub release binaries, SHA-256 verified, in `bin/` |
| Prysm beacon node | v7.3.2 + `patches/prysm`, `bin/ksarovar-beacon` | built by `scripts/build-prysm.sh`; source tarball and modules verified against pinned hashes |
| eth2-val-tools | v0.2.3 | `go install` into `bin/` (BLS keys; not used since Phase 3b, which uses `bin/ksarovar-valkeys`) |
| Foundry | v1.10.1 `forge`, `cast` | GitHub release, SHA-256 verified, in `bin/` |
| Node.js | ≥ 20 (Hardhat 2 warns that Node 20 is end-of-life; use 22 LTS). Needed for the wallet tests. | system |
| Google Chrome (or Chromium/Brave/Edge) | 111+ | system; for the browser wallet and its tests (`KSR_CHROME` selects the binary) |
| python3, openssl, curl | system | |

`scripts/install-deps.sh` downloads all of these for linux-amd64, linux-arm64,
darwin-amd64 and darwin-arm64, and verifies each file against a pinned SHA-256
(`--no-foundry` skips Foundry on node servers). The devnet binaries were
darwin-amd64 builds running under Rosetta 2 on an Apple M2.

Temporary files go to `.tmp/` inside the project (override with `KSR_TMPDIR`).

## 2. Build

```bash
scripts/build.sh
# bin/ksarovar          customised geth (reports "ksarovar ... 1.17.11-stable-ksr0.2.0", chain ID 8897)
# bin/ksarovar-beacon   Prysm beacon node (scripts/build-prysm.sh), reports "Prysm/v7.3.2-ksr0.2.0/ksarovar-<patch id>"
# bin/ksarovar-validator, ksarovar-prysmctl, ksarovar-valkeys   validator client and tools for ML-DSA-44 validators
# bin/ksr-keygen, ksr-genesis, ksr-check, ksr-p2pkeys, ksr-wallet
```

The build uses `-trimpath -buildvcs=false` with the pinned toolchain, so the same
source produces the same binary. Check `shasum -a 256 bin/ksarovar bin/ksarovar-beacon`
across machines of the same platform.

Tests:

```bash
source scripts/env.sh
(cd execution/geth && ksr_go test ./params/ ./core/ -run 'Ksarovar|Genesis|PQ')   # fork-specific tests
(cd execution/geth && ksr_go test ./crypto/pqsig/ ./core/types/ ./core/vm/ ./core/txpool/... ./eth/gasestimator/ ./internal/ethapi/)  # post-quantum
(cd execution/geth && ksr_go test -run '^$' -bench 'MLDSAPrecompile|EcrecoverRun' ./core/vm/)   # gas benchmarks (precompile vs ecrecover)
(cd execution/geth && ksr_go test -run '^$' -bench . ./crypto/pqsig/)                            # ML-DSA-44 sign/verify
(cd execution/geth && ksr_go test ./cmd/geth/ ./cmd/utils/ ./node/ ./core/... ./eth/... ./miner/... ./p2p/... ./rpc/...)
(cd tools && ksr_go test ./...)
scripts/build-prysm.sh test           # consensus client: peer identities, ML-DSA-44 validator signatures, pqblob, fraud proofs, fork choice, sync
(cd contracts && HOME=$KSR_TOOLCHAIN/home ../bin/forge test)
# against a running network:
tests/e2e/rpc-contracts.sh            # RPC, propagation, post-quantum transactions, ECDSA rejection, contracts, precompile (43 checks)
tests/e2e/pq-verifier.sh              # Ksarovar Wallet message signatures verified on chain (9 checks; KSR_WALLET=wallet repo)
tests/e2e/pq-p2p.sh                   # every node link post-quantum: hybrid key exchange, ML-DSA-44 identities from p2p.json (35 checks on 4 nodes)
# browser wallet: npm test in the QuantumProofLedger-Wallet repository (see docs/WALLET.md §6)
python3 -I tests/e2e/accounting.py    # exact KSR accounting
tests/e2e/failure-scenarios.sh [1 2 3 4] # node failure, validator downtime, 50% outage, whole network stopped (FULL_RESTART_OUTAGE seconds)
tests/e2e/pq-blobs.sh                 # on a network with blobs (devnets/phase4b): type 0x11 transactions to finality, every stored cell checked
tests/e2e/pq-fraud.sh                 # on devnets/phase4b: a dishonest proposer, fraud proofs, the block removed
tests/e2e/new-validators.sh node5     # post-genesis validators: deposit -> active -> attestation rewards (~1.5 h)
```

## 3. Keys (once per network)

Every script below works on `configs/` and `secrets/`. With
`KSR_PROFILE=devnets/NAME` it works on that folder instead (its own
`values.env`, `generated/`, `validators/`, `secrets/` and `network/`); the
Phase 3b devnet is `devnets/phase3b` ([its README](../devnets/phase3b/README.md)), and
`devnets/phase4b` is a devnet with post-quantum blobs (POST-QUANTUM.md §15.5).

```bash
scripts/gen-keys.sh            # refuses to overwrite; --force destroys and regenerates everything
```

The script creates:

* EL accounts `treasury`, `node1..4`, `dev`: ML-DSA-44 keys in encrypted `ksarovar-pq-keystore` files (`secrets/el-keystore/NAME.json`) plus random passwords (`secrets/el-passwords/NAME.txt`). Plaintext 32-byte seeds are written only for node1..4 and dev, as `NAME_ADDRESS` / `NAME_PQ_SEED` lines in `secrets/devnet-private-keys.env` (devnet tooling only). Ethereum secp256k1 keys are not created: they cannot send transactions on Ksarovar.
* A fresh BIP-39 validator mnemonic (`secrets/validator-mnemonic.txt`). Since Phase 3b, `bin/ksarovar-valkeys` derives ML-DSA-44 validator keys from it (`HMAC-SHA256(bip39Seed, "ksarovar/ml-dsa-44/validator/" || i)`, [POST-QUANTUM.md](POST-QUANTUM.md) §14.2): node N gets indices `[16(N−1), 16N)`. (Before Phase 3b these were BLS keys on EIP-2334 paths `m/12381/3600/i/0/0`.)
* One Prysm wallet per node, `secrets/validators/nodeN/assigned/prysm` with `wallet-password.txt`.
* `configs/validators/deposit_data.json`: 64 genesis deposits of 32 KSR each, with **0x01** withdrawal credentials pointing at each node's operator address (rewards and exits go there).

## 4. Genesis

```bash
scripts/gen-genesis.sh          # genesis time = now + GENESIS_DELAY_SECONDS (90 s)
```

The script writes `configs/generated/el/genesis.json`, `configs/generated/cl/{config.yaml,genesis.ssz,genesis.json}` and
`configs/generated/genesis-info.env`, then runs the 24 checks of `ksr-check` (Phase 3b added "deposit contract matches the validators' key type").
**Regenerating creates a new chain.** Every node must then be re-initialised
from the same files. To change chain parameters, edit `configs/network/values.env`
and `allocations.json`. Chain rules (chain ID, forks, blob schedule) live in
`execution/geth/params/chainspecs/ksarovar.json` and require a rebuild.

Genesis must be followed promptly by `net.sh init && net.sh start`, within the
90-second delay. Starting later is fine: the beacon nodes skip the missed slots.

## 5. Running nodes

```bash
scripts/net.sh init [N...]          # wipes and initialises network/nodeN (default: every node in p2p.json with keys in secrets/p2p)
scripts/net.sh start [N...]         # EL first, then beacon, then validator (default: every initialised node)
scripts/net.sh status               # el/cl/vc up, EL peers + block, CL peers + head slot, justified/finalized, wall-clock slot
scripts/net.sh logs 2 cl            # tail node2 beacon log (el | cl | vc)
scripts/net.sh stop [N...]          # validator → beacon → EL, graceful (SIGTERM, 30 s)
scripts/net.sh restart 3            # restart a whole node (one at a time keeps finality going; a whole-network stop recovers by itself since ksr0.2.0)
scripts/net.sh stop-vc 3 / start-vc 3   # validator client only (also stop-el/start-el, stop-cl/start-cl)
scripts/net.sh peers [N...]         # rewrite EL static peers from p2p.json (no data wiped; applies on restart)
scripts/net.sh show el|cl|vc N      # print the exact command line
scripts/net.sh run el|cl|vc N       # run one process in the foreground (systemd units use this)
```

The node list comes from `configs/generated/p2p.json`, so nodes added later
(`scripts/add-node.sh`) are handled like the genesis nodes. A node without
`secrets/validators/nodeN` runs without a validator client (`vc` = `n/a`).

Per-machine overrides go in `configs/network/server.env` (see
`deploy/server.env.example`): `BIND_ADDRESS`, `P2P_HOST`, `NETRESTRICT`,
`RPC_ADDRESS`, `DEV_RPC_NODE`, `P2P_IDENTITY`, `CL_PEER_TRANSPORT`, `EXTRA_EL_FLAGS`, `EXTRA_CL_FLAGS`, `EXTRA_VC_FLAGS`.
Every node proves an ML-DSA-44 identity on both layers, and beacon nodes connect
over QUIC only. `P2P_IDENTITY=prepare` and `transition` are only for upgrading a
network that runs Phase 2a (POST-QUANTUM.md §13.5); `CL_PEER_TRANSPORT=tcp` works
only in those two modes.

Ports per node N (`BASE + (N−1)×10`, all on 127.0.0.1):

| Service | node1 | node2 | node3 | node4 |
|---|---|---|---|---|
| EL devp2p | 30303 | 30313 | 30323 | 30333 |
| EL HTTP RPC | 8545 | 8555 | 8565 | 8575 |
| EL WebSocket | 8546 | – | – | – |
| Engine API (JWT) | 8551 | 8561 | 8571 | 8581 |
| CL libp2p QUIC (TCP 13000 and UDP 12000 are not opened) | 13100 | +10 | +20 | +30 |
| Prysm gRPC (validator) | 4000 | 4010 | 4020 | 4030 |
| Beacon REST API | 3500 | 3510 | 3520 | 3530 |
| Metrics beacon / validator | 8080 / 8180 | +10 | +20 | +30 |

Important flags (see `scripts/net.sh`):

* EL: `--nodekeypq` (ML-DSA-44 node identity); `--nodiscover --netrestrict 127.0.0.1/32`, static/trusted peers and `ListenAddr` in `network/nodeN/el/ksarovar.toml`; `--http.api eth,net,web3,txpool` (no admin/debug over HTTP; admin is IPC-only); `--authrpc.addr 127.0.0.1` with a per-node JWT; `--miner.gasprice 1`; `--engine.maxreorgdepth 0` (ARCHITECTURE.md §7.5).
* CL: `--no-discovery` plus `--peer` multiaddrs of the other nodes; persistent `--p2p-pq-priv-key` (ML-DSA-44 peer ID; `--p2p-priv-key` is the older secp256k1 key); `--supernode` (custody of all PeerDAS columns, so blob data stays available with only 3 peers; with `SUPERNODES` in `values.env` only the listed nodes, the others sample their columns, POST-QUANTUM.md §15.3); `--subscribe-all-subnets`; `--min-sync-peers 1` (after a restart, fetch the missing blocks before validating; 0 in a network of one node); `--suggested-fee-recipient` = the node's operator address.
* VC: Prysm wallet + password file, slashing-protection DB in `network/nodeN/vc`.

### Post-quantum blobs

A network has blob transactions (type `0x11`) only if its `values.env` sets
`PQ_BLOB_TIME` (`genesis` or `genesis+<seconds>`) before `scripts/gen-genesis.sh`
runs; the default network does not. `SUPERNODES="1 2"` makes only those nodes
keep every column. Send a blob with `bin/ksr-wallet send-blob` and read it back
from a beacon node with `/eth/v1/beacon/blobs/{block_id}`. Details and the
devnet-only test switch `DEV_PQBLOB_CORRUPT`: POST-QUANTUM.md §15.

### Minimum priority fee

Upstream Geth's block builder ignores transactions whose tip is below
`--miner.gasprice` (default 0.001 gwei), while its own `eth_maxPriorityFeePerGas`
suggests 1 wei on a quiet chain. Wallet transactions then stay pending forever;
this was observed on the devnet. All Ksarovar nodes therefore run
`--miner.gasprice 1`. The EIP-1559 base fee (burned) remains the anti-spam price.

## 6. Validator management

| Task | How |
|---|---|
| Add validators after genesis | `scripts/validator-keys.sh` → `scripts/deposit.sh` → run on one node (`nodeN` set or `scripts/import-validators.sh`) → `scripts/validator-status.sh`. Step by step: [guides/03-add-validator.md](guides/03-add-validator.md). Deposit → pending → **active** observed on the post-quantum network (validator 64, TEST-REPORT.md §11.3). The deposit is a post-quantum transaction signed by `ksr-wallet`. |
| Add a node | `scripts/add-node.sh N [--host IP] [--no-init]`: [guides/04-add-node.md](guides/04-add-node.md) |
| List keys on a node | `HOME=.toolchain/home bin/ksarovar-validator accounts list --wallet-dir secrets/validators/nodeN/assigned/prysm --wallet-password-file secrets/validators/nodeN/wallet-password.txt --accept-terms-of-use` |
| Voluntary exit | `HOME=.toolchain/home bin/ksarovar-prysmctl validator exit --wallet-dir … --wallet-password-file … --beacon-rpc-provider 127.0.0.1:40x0 --accept-terms-of-use` (not exercised on the devnet yet), or an EIP-7002 exit request from the withdrawal address |
| Check balances / status | `scripts/validator-status.sh <set or 0xpubkey>`, or `curl 127.0.0.1:3500/eth/v1/beacon/states/head/validators/<index or pubkey>` |
| Move a validator to another node | [guides/05](guides/05-operations-and-troubleshooting.md) §4: stop, export slashing protection, wait 2 epochs, import, start. **Never run the same key twice.** |

## 7. Wallets and developer tools

Ksarovar accounts are post-quantum (ML-DSA-44). Anything that signs
transactions must support transaction type `0x10`
([POST-QUANTUM.md](POST-QUANTUM.md)). Tools that only *read* the chain work
unchanged.

| Tool | Reads (balances, calls, logs) | Sends transactions |
|---|---|---|
| **Ksarovar Wallet** (browser, `QuantumProofLedger-Wallet` repository) | yes | **yes**: [WALLET.md](WALLET.md), [guides/06-wallet.md](guides/06-wallet.md) |
| **`ksr-wallet`** (CLI) | – | **yes** (below) |
| dapps with ethers/web3/viem through the Ksarovar Wallet provider | yes | **yes** (`eth_sendTransaction`; ethers v6 tested) |
| MetaMask and other Ethereum wallets | yes, as a network | no (ECDSA only) |
| `cast call`, `cast balance`, `forge build`, `forge test` | yes | – |
| `cast send`, `forge create`, `forge script --broadcast`, Hardhat deploy | – | no (ECDSA only) |

**`ksr-wallet`** (built by `scripts/build.sh`). Key sources, in this order:
`--keystore FILE --password-file FILE`, `--dev NAME` (seed `NAME_PQ_SEED`
from `--keys-file`, default `secrets/devnet-private-keys.env`), or the
`KSR_PQ_SEED` environment variable. Every command checks the RPC's chain ID
(`--chain-id`, default 8897) and verifies its own signature before sending.

```bash
bin/ksr-wallet new --keystore my-key.json --password-file pw.txt          # new account (keystore)
bin/ksr-wallet address --keystore my-key.json --password-file pw.txt
bin/ksr-wallet send   --dev dev --to 0x… --value 1.5ksr               # waits for the receipt
bin/ksr-wallet send   --dev dev --to <contract> --data $(bin/cast calldata "sign(string)" "hi") --value 0.25ksr
bin/ksr-wallet deploy --dev dev --artifact contracts/out/KsarovarGuestbook.sol/KsarovarGuestbook.json \
                      [--args $(bin/cast abi-encode "constructor(uint256)" 42)] --json
bin/ksr-wallet sign-tx --dev dev --to 0x… --value 1ksr                # prints the raw signed transaction
bin/ksr-wallet sign-message --dev dev --msg 0x68656c6c6f              # raw FIPS 204 signature (empty context) + precompile input
```

Values accept `wei`, `gwei`, `ether` or `ksr` suffixes (`32ksr`, `2gwei`).
Options: `--rpc URL`, `--gas N` (default: estimate), `--tip`, `--fee-cap`,
`--nonce`, `--wait=false`, `--timeout`, `--json`. `ksr-wallet new` writes the
same keystore format as `ksr-keygen` and the browser wallet, so keys move
freely between them.

**Browser wallet network** (Ksarovar Wallet's built-in "Ksarovar Devnet"; Settings → Networks to change):

| Field | Value |
|---|---|
| RPC URL | `http://127.0.0.1:8545` |
| Chain ID | `8897` |
| Currency | KSR |
| Explorer / faucet | `http://127.0.0.1:4321` / `http://127.0.0.1:3000` |

For a funded devnet account, import `secrets/el-keystore/dev.json` with the
password in `secrets/el-passwords/dev.txt`.

**Foundry** (`contracts/foundry.toml` defines the `ksarovar` RPC endpoint):

```bash
cd contracts
HOME=../.toolchain/home ../bin/forge build && HOME=../.toolchain/home ../bin/forge test
cd .. && bin/ksr-wallet deploy --dev dev --artifact contracts/out/KsarovarGuestbook.sol/KsarovarGuestbook.json
bin/cast call <addr> "count()(uint256)" --rpc-url http://127.0.0.1:8545
```

**Verifying wallet signatures in Solidity:** `contracts/src/KsarovarSignatures.sol`
(library + deployable `KsarovarSignatureVerifier`). See POST-QUANTUM.md §6.

**Hardhat 2:** `npx hardhat compile` works; deploy the compiled artifact with
`ksr-wallet deploy --bytecode 0x…` (Hardhat artifacts keep the bytecode in
`bytecode`). `scripts/deploy.js` no longer works on Ksarovar because Hardhat
signs with ECDSA.

Use `evmVersion: prague` (or older) in solc settings.

## 8. Deploying across multiple servers

Step by step: [guides/02-production-setup.md](guides/02-production-setup.md)
(not yet tested on real servers). Building blocks:

* `scripts/install-deps.sh --no-foundry` and `scripts/build.sh` on each server (compare `sha256sum bin/ksarovar bin/ksarovar-beacon`).
* `PORT_OFFSET=0` in `values.env`; `ksr-p2pkeys -node nodeN -host <ip>` per node to build `p2p.json` with real IPs.
* `scripts/package.sh source | network | node N`: code, public network files, and one node's secrets (never a mnemonic).
* `configs/network/server.env` per server (`deploy/server.env.example`).
* `deploy/systemd/ksarovar-{el,cl,vc}@.service` (run `net.sh run … N`), `deploy/nginx/ksarovar-rpc.conf` for a public RPC.
* Open only the P2P ports between servers (30303/tcp, 13100/udp). **Never expose 8551 (Engine API), 4000 (gRPC), 3500 (beacon API), 8545 or admin RPC directly to the internet.**
* For a public network later: dedicated bootnodes (`params.KsarovarBootnodes`, CL `--bootstrap-node`) and discovery.

The native scripts above keep everything inside the project folder. The same command lines also run in
containers: `deploy/docker` (4 nodes on one machine, or one node per server; see its README). Operators who
join a network they do not run use the separate validator kit (`validator-deployment`), built on the
official node image.
