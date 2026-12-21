# Ksarovar architecture

## 1. Components

```
                 ┌────────────────────────── node N ──────────────────────────┐
  devp2p (EL) ◄──┤ ksarovar (customised geth v1.17.11)                        │
  127.0.0.1:303x3│   JSON-RPC  HTTP :85x5  (WS :8546 on node1)  IPC           │
                 │   Engine API :85x1, JWT secrets/jwt/nodeN.hex, localhost    │
                 │        ▲ forkchoiceUpdated / newPayload / getPayload        │
                 │ ksarovar-beacon (Prysm v7.3.2 + patches/prysm)              │
  libp2p (CL) ◄──┤   gossip/req-resp QUIC :131x0 (post-quantum)                │
  127.0.0.1      │   gRPC :40x0 (validator)  Beacon API :35x0 (localhost)      │
                 │        ▲                                                    │
                 │ validator (Prysm) with 16 keys + slashing-protection DB     │
                 └─────────────────────────────────────────────────────────────┘
```

* The **execution layer (EL)** runs the EVM, holds state and the transaction pool, serves JSON-RPC, and builds payloads on request.
* **Links between nodes** use a hybrid post-quantum key exchange (Phase 2a): RLPx with secp256k1 + ML-KEM-768 on the EL, libp2p over QUIC with TLS 1.3 X25519 + ML-KEM-768 on the CL. On both layers nodes prove an ML-DSA-44 identity (Phase 2b), and peers without one are refused. See [POST-QUANTUM.md](POST-QUANTUM.md) §12 and §13.
* The **consensus layer (CL)** runs proof of stake: proposer selection, attestations, LMD-GHOST fork choice, Casper FFG justification and finality, rewards, penalties, slashing, the inactivity leak, deposits, exits and withdrawals. It tells the EL which head to follow and asks it for blocks.
* The **validator client** signs blocks and attestations with ML-DSA-44 keys on a Phase 3b network (BLS keys on a network created before it; [POST-QUANTUM.md](POST-QUANTUM.md) §14). A local slashing-protection database prevents double signing.

### Why Prysm, not Lighthouse

The approved plan named Lighthouse. During setup, the development machine was
misidentified as an Intel Mac, because the shell reported `x86_64` under
Rosetta 2. Lighthouse v8.3.3 publishes no Intel-macOS binary, so Prysm v7.3.2
was chosen instead. Prysm ships signed macOS/Linux binaries, is written in Go
like the rest of the stack, and has built-in custom-network support
(`prysmctl testnet generate-genesis`).

**Correction (2026-12-04):** the machine is an Apple M2 (arm64), and Lighthouse
v8.3.3 does publish `aarch64-apple-darwin` (and Linux x86-64/arm64) binaries. So
the stated reason for switching did not hold. Everything was built and tested
with Prysm, so Prysm remains the consensus client of record. The consensus
configuration (`config.yaml`, `genesis.ssz`) is client-agnostic: Lighthouse
(or Teku/Lodestar) can be added later as a second client for client diversity,
which is recommended before production (§7).

## 2. Network identity

| Item | Value | Where it is defined |
|---|---|---|
| Chain ID / network ID | 8897 | `execution/geth/params/chainspecs/ksarovar.json` (compiled in), `configs/network/values.env` |
| Fork versions | `0x{10..90}0022c1` (fork byte + chain ID) | `values.env` → `configs/generated/cl/config.yaml` |
| Genesis validators root | in `configs/generated/genesis-info.env` | derived from the genesis validator set |
| Deposit contract | `0x00000000219ab540356cBB839Cbe05303d7705Fa` | chainspec + CL config; runtime code byte-identical to Ethereum's (codehash `0x6c02…a666`) |
| Client identifier | `ksarovar/v1.17.11-stable-ksr0.2.0/...` (beacon and validator: `Prysm/v7.3.2-ksr0.2.0`) | `version/ksarovar.go` (one constant for both; `scripts/build-prysm.sh` stamps the Prysm binaries with it), `internal/version/ksarovar.go` |
| Transaction signatures | ML-DSA-44 (FIPS 204), type `0x10` only, from genesis (`postQuantumTime: 0`); blob type `0x11` from `pqBlobTime` on networks that set it | chainspec, network genesis; [POST-QUANTUM.md](POST-QUANTUM.md) |

Unique fork versions give Ksarovar its own validator signing domains and libp2p fork
digest. Signatures and gossip can therefore never be replayed between Ksarovar and
any Ethereum network. For transactions, the chain ID is part of the signed
data, so a Ksarovar transaction is never valid on another chain. In any case,
Ethereum networks do not accept type `0x10` transactions, and Ksarovar does not
accept Ethereum's ECDSA transactions.

## 3. Execution ↔ consensus genesis correspondence

Changing the chain ID alone does not create a network. The two genesis files
must describe the same chain. `ksr-check` enforces all of the following;
`gen-genesis.sh` fails unless every check passes.

| Execution (`configs/generated/el/genesis.json`) | Consensus (`config.yaml`, `genesis.ssz`) |
|---|---|
| genesis block hash | `eth1_data.block_hash` and `latest_execution_payload_header.block_hash` |
| `timestamp` | `genesis_time` (= `MIN_GENESIS_TIME`, `GENESIS_DELAY: 0`) |
| `gasLimit` | payload header `gas_limit` |
| `chainId` | `DEPOSIT_CHAIN_ID`, `DEPOSIT_NETWORK_ID` |
| `depositContractAddress` + contract code/storage in `alloc` | `DEPOSIT_CONTRACT_ADDRESS` |
| `terminalTotalDifficulty: 0` | `TERMINAL_TOTAL_DIFFICULTY: 0` |
| Shanghai, Cancun, Prague, Osaka at genesis | Capella, Deneb, Electra, Fulu at epoch 0 |
| no `amsterdamTime` | `GLOAS_FORK_EPOCH` / `HEZE_FORK_EPOCH` = far future |
| `blobSchedule.prague.max = 9`, no BPO forks | `MAX_BLOBS_PER_BLOCK_ELECTRA: 9`, `BLOB_SCHEDULE: []` |
| system contracts EIP-4788/2935/7002/7251 in `alloc` | required by Electra (beacon roots, history, withdrawal and consolidation requests) |
| deposit contract balance = total genesis stake | sum of genesis validator balances |
| `postQuantumTime: 0` (execution-only rule, compiled into the chainspec) | no counterpart: validator signatures are ML-DSA-44 by genesis choice (the ML-DSA deposit contract and 1,312-byte keys, Phase 3b) or BLS on an older network |

Generation flow (`scripts/gen-genesis.sh`):

```
values.env + allocations.json + accounts.json + deposit_data.json
        │
        ├─ ksr-genesis ──► el/genesis.json  (chain rules taken from the ksarovar binary itself)
        ├─ config.yaml (Prysm overrides on top of the mainnet preset)
        ├─ prysmctl testnet generate-genesis --fork fulu ──► cl/genesis.ssz, cl/genesis.json
        └─ ksr-check (23 checks) ──► genesis-info.env
```

## 4. Geth modifications

All changes are in `execution/geth`. The complete diff against the verified
upstream tarball is in `patches/ksarovar-geth-v1.17.11.patch` (65 files, about +4,850/−90
lines, most of it new files and tests; the −90 are mostly a regenerated, re-aligned `p2p/config_toml.go`). Regenerate it with `scripts/make-patch.sh`.
Rows 1–10 are the original network fork; rows 11–20 are the post-quantum
transaction change (2026-12-05), described in detail in [POST-QUANTUM.md](POST-QUANTUM.md);
rows 21–23 are the post-quantum key exchange between nodes (Phase 2a, 2026-12-12), POST-QUANTUM.md §12;
rows 24–26 are the post-quantum node identities (Phase 2b, 2026-12-16), POST-QUANTUM.md §13.
Row 27 fixes a sync problem in upstream that was found while testing Phase 2b.
Rows 28–34 are Phase 4 (post-quantum blobs).
The beacon node is patched too: [`patches/prysm`](../patches/prysm/README.md).

| # | File(s) | Change | Why |
|---|---|---|---|
| 1 | `params/chainspecs/ksarovar.json` (new) | Embedded chain rules: chain ID 8897, all forks through Osaka at genesis, TTD 0, blob schedule, deposit contract | Chain rules are part of the binary and cannot drift between nodes |
| 2 | `params/config_ksarovar.go` (new) | `KsarovarChainConfig`, bootnode lists, `ValidateKsarovarChainConfig` (every fork field, TTD, no Clique/Ethash, blob schedule, deposit address) | A genesis that claims chain ID 8897 but has different rules is rejected |
| 3 | `core/genesis_ksarovar.go` (new) | Deposit contract bytecode (verified against mainnet), computed empty-tree storage, `ValidateKsarovarGenesis`, `RequireExplicitGenesis` | The genesis must include the system contracts and deposit contract; never fall back to mainnet |
| 4 | `core/genesis.go` (2 hunks) | Empty database without a genesis → error, not the Ethereum mainnet genesis | Upstream silently writes the mainnet genesis, so a misconfigured node would join Ethereum |
| 5 | `cmd/utils/flags.go` | discv4 bootnodes default to Ksarovar's; discv5 bootnodes default to Ksarovar's (upstream **always** used Ethereum mainnet's discv5 nodes) | Prevents contacting Ethereum's discovery network. Explicit `--mainnet`, `--sepolia` and `--hoodi` still work as upstream. |
| 6 | `cmd/geth/chaincmd.go` | `init` validates Ksarovar genesis files | Fail early on a bad or tampered genesis |
| 7 | `cmd/geth/main.go`, `internal/version/ksarovar.go`, `version/ksarovar.go`, `cmd/geth/misccmd.go`, `cmd/geth/config.go` | Client name `ksarovar`; version `1.17.11-stable-ksr0.2.0`; `version` prints chain ID | Ksarovar-specific client identification (devp2p hello, `web3_clientVersion`) |
| 8 | `node/defaults.go` | Default data directory `~/Library/Ksarovar`, `~/.ksarovar` or `%APPDATA%\Ksarovar` | Never shares a data directory with an Ethereum Geth install |
| 9 | `params/config.go` | Banner shows "Beacon (proof-of-stake from genesis)" | Upstream printed "unknown" for chains without a PoW/PoA history |
| 10 | tests | New `*_ksarovar_test.go`; upstream tests adjusted where they assumed the mainnet fallback or the `Geth` name | Keeps the upstream suites green (57 packages pass) |
| 11 | `crypto/pqsig/` (new) | ML-DSA-44 keys, signing with a FIPS 204 context, verification with length checks, `PubkeyToAddress` (wraps Go's `crypto/mldsa`) | One small API for the node and the tools; no third-party cryptography |
| 12 | `core/types/tx_pq.go` (new), `transaction.go`, `receipt.go`, `transaction_marshalling.go` | Transaction type `0x10` (`PQTx`): EIP-1559 fields + `PublicKey` + `Signature`; signing hash covers the public key; JSON fields `pqPublicKey`, `pqSignature` | The post-quantum transaction format. The `pq` prefix keeps Ethereum libraries (ethers) from parsing the field as an ECDSA signature. |
| 13 | `core/types/transaction_signing.go` | `NewPostQuantumSigner` (only `0x10`), `NewPostQuantumTransitionSigner` (Prague types + `0x10`); `MakeSigner`/`LatestSigner` choose them from the fork | Strict after the fork: ECDSA senders cannot be derived at all |
| 14 | `params/config.go`, `config_ksarovar.go`, `chainspecs/ksarovar.json` | `postQuantumTime` fork, `Rules.IsPostQuantum` (requires the merge), compatibility check, banner line, validation | A time-based fork like the upstream ones; Ksarovar sets 0 |
| 15 | `params/protocol_params_ksarovar.go` (new), `core/state_transition.go` | `PQTxAuthGas` = 12,000 + 16 × 3,732 = 71,712 added to intrinsic gas and the EIP-7623 floor | Pays for verification and for the 3.7 KB kept in history; bounds block size |
| 16 | `core/vm/contracts_ksarovar.go` (new), `contracts.go` | Precompiles `VERIFY_MLDSA44/65/87` at 0x12–0x14 (EIP-8355 interface), gas from benchmarks | Contracts can verify post-quantum signatures |
| 17 | `core/txpool/validation.go`, `legacypool/legacypool.go` | After the fork the pool accepts only type `0x10`; before it, rejects `0x10` | Invalid transactions never enter the pool |
| 18 | `internal/ethapi/api.go` | RPC transactions show `pqPublicKey` and `pqSignature` | Explorers and wallets can read the new type |
| 19 | `eth/gasestimator/gasestimator.go` | The plain-transfer shortcut tries 21,000 + 71,712 after the fork | `eth_estimateGas` returns the exact 92,712 instead of an over-estimate |
| 20 | `go.mod` | `go 1.27` | `crypto/mldsa` needs Go 1.27 (the pinned toolchain is 1.27.4) |
| 21 | `p2p/rlpx/rlpx_ksarovar.go` (new), `p2p/rlpx/rlpx.go` | Hybrid RLPx handshake: ML-KEM-768 encapsulation key in auth, ciphertext in auth-ack (EIP-8 extra field, version 5), both mixed into the session secret; a peer that does not complete it is refused | Node traffic recorded today stays secret against a future quantum computer (Go's `crypto/mlkem`, no new dependency) |
| 22 | `p2p/config.go`, `p2p/config_toml.go`, `p2p/server.go`, `cmd/utils/flags.go`, `cmd/geth/main.go` | `AllowClassicalHandshake` / `--rlpx.allowclassical`, off by default | Only for upgrading a running network (POST-QUANTUM.md §12.4) |
| 23 | `p2p/peer.go` | `admin_peers` shows `network.postQuantum` | Operators and `tests/e2e/pq-p2p.sh` can check every link |
| 24 | `p2p/pqnode/` (new), `p2p/enode/pqid_ksarovar.go` (new), `p2p/enode/urlv4.go`, `node/config.go`, `node/node.go`, `cmd/utils/flags.go`, `cmd/geth/main.go` | ML-DSA-44 node key (`--nodekeypq`), its 32-byte ID `pqid` in enode URLs and node records | A node identity that a quantum computer cannot forge. The secp256k1 key stays for the enode ID, records and discovery |
| 25 | `p2p/rlpx/identity_ksarovar.go` (new), `rlpx_ksarovar.go`, `rlpx.go` | Both sides sign the RLPx handshake with their ML-DSA-44 key, in the first encrypted frame | Proves the identity for this one session; no extra round trip |
| 26 | `p2p/identity_ksarovar.go` (new), `p2p/server.go`, `transport.go`, `peer.go`, `config.go`, `cmd/devp2p` | Pins the identity of every static and trusted peer; refuses peers without one unless `--rlpx.allowclassicalid`; `admin_peers` shows `network.pqIdentity` | A configured peer cannot be impersonated, whatever the network says about it |
| 27 | `eth/backend.go` | Offers the sync protocol `snap/2` only if the node itself syncs with it (it needs the Amsterdam fork); upstream offers it in full sync too | A node that was down for more than about 128 blocks lost all its peers until its next restart (§7, item 12). Not related to post-quantum security |
| 28 | `crypto/pqblob/` (new) | Hash-based blob commitments (pqblob v2: SHA-256 Merkle tree over the 128 cells plus a fold), cell proofs, whole-blob and per-cell checks, fraud proofs, and a devnet-only test hook (`KSAROVAR_DEV_CORRUPT_PQBLOB_CELL`) | KZG rests on pairings, which a quantum computer breaks (POST-QUANTUM.md §15) |
| 29 | `core/types/tx_pqblob.go` (new), `transaction.go`, `transaction_signing.go`, `transaction_marshalling.go`, `receipt.go`, `tx_blob.go`, `tx_pq.go` | Transaction type `0x11` (`PQBlobTx`): EIP-4844 fields + ML-DSA-44 key and signature; network form with sidecar version `0x10` and no proofs | Blobs signed post-quantum |
| 30 | `params/config.go`, `params/config_ksarovar.go` | `pqBlobTime` fork, scheduled by the network's genesis, not before `postQuantumTime` and Osaka | A network opts in to blobs; the default network has none |
| 31 | `core/txpool/` (`blobpool`, `validation.go`, `subpool.go`, `locals`), `eth/handler.go`, `eth/handler_eth.go`, `eth/fetcher/tx_fetcher.go` | The blob pool admits `0x11` after the fork, recomputes every commitment from the blobs, refuses non-zero padding, and announces and fetches `0x11` between peers | Bad blobs never enter the pool; blob transactions spread to every node (TEST-REPORT.md §19) |
| 32 | `eth/catalyst/api.go`, `beacon/engine/types.go`, `miner/worker.go` | Blocks include `0x11`; the Engine API hands the consensus client pqblob cell proofs (2,272 bytes each) | The beacon node builds and checks data columns |
| 33 | `core/state_transition.go`, `core/state_processor.go`, `core/blockchain.go`, `cmd/evm/internal/t8ntool/execution.go`, `eth/api_debug_replay.go` | Blob gas, blob fee and blob-hash checks apply to `0x11` as to type 3 | Same fee rules as Ethereum's blobs |
| 34 | `internal/ethapi/api.go`, `graphql/graphql.go` | RPC and GraphQL show the fields of `0x11` (`maxFeePerBlobGas`, `blobVersionedHashes`, `pqPublicKey`, `pqSignature`) | Explorers and wallets can read the new type |

**Deliberately not changed:** the EVM (apart from the three new precompiles),
the fee market (EIP-1559; only the intrinsic gas grew), `consensus/beacon`,
`miner` (the post-merge payload builder), the RPC implementation apart from the
two new transaction fields, storage and sync. `ecrecover` stays, so contracts
that check ECDSA signatures keep working. The `ether`/`wei`
unit names in code stay as they are, because tooling depends on them; "KSR" is
presentation (wallet network config). The Go module path is unchanged, so
upstream releases can be re-applied with `patch`.

## 5. Post-quantum accounts and the browser wallet (summary)

* **Transactions.** Type `0x10`, ML-DSA-44 signature over a hash that includes
  the public key, FIPS 204 context `ksarovar/tx/v1`; sender =
  `keccak256(publicKey)[12:]`. Details, gas and roadmap: [POST-QUANTUM.md](POST-QUANTUM.md).
* **Keys.** `ksr-keygen`, `ksr-wallet new` and the browser wallet write the same
  `ksarovar-pq-keystore` v1 files (scrypt + AES-256-GCM, `tools/internal/pqkeystore`).
* **Tools.** `ksr-wallet` (CLI: send, deploy, sign transactions and messages) and
  `scripts/deposit.sh` sign post-quantum transactions. `cast`/`forge`/Hardhat
  are used only for compiling, testing, ABI encoding and read-only calls.
* **Browser wallet.** Ksarovar Wallet, its own `QuantumProofLedger-Wallet`
  repository (Manifest V3, ML-DSA-44 in JavaScript from `@noble/post-quantum`).
  It reads and writes the same keys and keystores as the tools above. How it
  fits the chain and its security model: [WALLET.md](WALLET.md).
* **Still classical:** the discovery protocol of the execution layer
  (switched off), and validator signatures on a network created before Phase 3b.
  Links between nodes are post-quantum since Phase 2, validator signatures since
  Phase 3b, blob commitments (hash-based, no KZG) since Phase 4. See
  POST-QUANTUM.md §8 and §12–§15.

## 6. Proof-of-stake behaviour (provided by Prysm, configured, not re-implemented)

| Requirement | Mechanism |
|---|---|
| Validator registration | Deposit to the deposit contract → EIP-6110 deposit request in the EL block → pending deposit in the CL |
| Activation / deactivation | Activation queue with churn limits; voluntary exit (signed message) or EIP-7002 exit request from the withdrawal address |
| Block proposal | RANDAO-based proposer selection; EIP-7917 proposer lookahead (Fulu) |
| Block validation | CL validates the beacon block; EL validates the payload (`engine_newPayload`) |
| Attestations and fork choice | Every validator attests once per epoch; LMD-GHOST with proposer boost |
| Finalization | Casper FFG: a checkpoint is justified with ≥ 2/3 of stake; two consecutive justified epochs finalize |
| Rewards / penalties | Altair reward formulas (mainnet preset); missed duties are penalised; slashing for equivocation |
| Downtime | Offline validators lose rewards. If finality stalls for more than 4 epochs, the inactivity leak drains offline validators until the online set reaches 2/3 again. Validators whose balance falls below the ejection balance are exited. |
| Synchronisation | CL range sync + EL payload import (full sync from genesis on this devnet) |

Finality threshold with the 4×16 layout: one node down (75% online) still
finalizes; two nodes down (50%) keeps producing blocks but stops finalizing.

## 7. Known issues and limitations

1. **Genesis proposer lookahead (prysmctl v7.3.2).** `prysmctl` leaves the Fulu
   `proposer_lookahead` all zeros. Validator 0 (node1) therefore proposes every
   slot of epochs 0–1. From epoch 2 onward the lookahead is computed correctly,
   and proposals were observed rotating across all nodes. Impact: if node1 is down
   at genesis, no blocks are produced for the first ~13 minutes. Fix before a
   public launch: generate the genesis state with a tool that initialises the
   lookahead per spec, or post-process `genesis.ssz`.
2. **Single client per layer.** A consensus bug in Geth or Prysm halts the chain.
   Add a second CL client and, ideally, a second EL client before production.
3. **Minimum tip.** The nodes run with `--miner.gasprice 1` (see OPERATIONS.md).
   Upstream's builder floor of 0.001 gwei is above what its own fee oracle
   suggests on a quiet chain, which left wallet transactions pending.
4. **One machine.** The devnet demonstrates the protocol, not decentralisation.
5. **Engine API rewind limit.** Geth v1.17 refuses forkchoice rewinds deeper than
   32 blocks (`--engine.maxreorgdepth`, default 32). A restarted beacon node that
   resumes from a justified checkpoint further back then stays "optimistic" and its
   validators stop signing (TEST-REPORT.md §6, §7). `scripts/net.sh` therefore runs
   every EL with `--engine.maxreorgdepth 0` (no limit). The beacon node never asks
   for a rewind past finality, and Geth separately skips updates to finalized ancestors.
6. **Hardware.** The development machine is an Apple M2 with 8 GB RAM. The devnet
   binaries are darwin-amd64 builds running under Rosetta 2 (`scripts/install-deps.sh`
   now installs native arm64 builds on such machines). Twelve to fifteen processes
   ran, but with heavy swapping. Use ≥ 16 GB for four nodes on one machine.
7. **Whole-network restart (fixed in `ksr0.2.0`).** Before Phase 1b, if every
   node was stopped, even briefly, the beacon nodes restarted behind the
   network's last block and each waited to sync from a peer that was ahead.
   No peer was, because nobody proposes while syncing, so the chain stalled; the
   only tested recovery was a new genesis (TEST-REPORT.md §7, §15, §16). Since
   Phase 3b `net.sh` starts beacon nodes with `--sync-from=head`, and since
   `ksr0.2.0` a beacon node leaves initial sync once no peer has been ahead for
   30 seconds. The network then resumes by itself; tested with outages of up to
   two epochs (§21). Rolling restarts are still preferred because they keep
   finality going. Not yet tried: a whole-network stop right after the
   justified checkpoint changed. The 2026-12-04 stall also showed new blocks
   with zero fork-choice weight; that did not happen in any of the 2026-12-20
   restarts.
8. **Ethereum wallets and deploy tools cannot sign.** MetaMask, `cast send`,
   `forge create`, `forge script --broadcast` and Hardhat deployments produce
   ECDSA transactions, which Ksarovar rejects. Use the browser wallet or
   `ksr-wallet` (POST-QUANTUM.md §9). `contracts/scripts/deploy.js` (Hardhat) no
   longer works on Ksarovar.
9. **Blobs only as type `0x11`, and only where a network turns them on.**
   Ethereum's blob (type 3) and EIP-7702 (type 4) transactions are ECDSA-signed
   formats and are refused. Post-quantum blob transactions (type `0x11`,
   hash-based commitments) are valid from `pqBlobTime`, which a network sets in
   its genesis (`PQ_BLOB_TIME`); the default network leaves it unset, so its
   PeerDAS carries no blobs. The Gloas fork is not adapted to them
   (POST-QUANTUM.md §15.7).
10. **Gas for ML-DSA was measured on the development machine** (Apple M2, native
    and Rosetta). Re-measure on production hardware before launch (POST-QUANTUM.md §5).
11. **Bigger transactions.** A transfer is ~3.8 KB instead of ~110 bytes, so
    block history and transaction-pool bandwidth grow accordingly (a full
    block of transfers ≈ 2.5 MB).
12. **A node far behind needs snap sync, even with `--syncmode full`.** While a
    beacon node catches up, it hands blocks to its execution client without moving
    the head. After about 128 such blocks geth no longer has the state of its old
    head and falls back to snap sync. Unmodified go-ethereum 1.17.11 then stays
    without peers until it is restarted: it offered `snap/2` at startup but needs a
    request that only `snap/1` has, so peers disconnect it (`invalid message code:
    6`). Ksarovar offers `snap/1` only (table above, row 27). The affected case
    is any node that was down for more than about 128 blocks (26 minutes) or that joins
    later.
13. **`--min-sync-peers 1`.** `scripts/net.sh` passes it so that a restarted beacon
    node fetches the missing blocks before its validators work; with 0, the former
    value, such a node could build its own chain. Stock Prysm would wait forever
    with 1 when no peer is ahead, for example when a whole network first starts more than one epoch
    after genesis. `ksarovar-beacon` stops waiting after 30 seconds.
