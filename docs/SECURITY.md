# Ksarovar security notes

## 1. Controls in place (devnet)

| Area | Control |
|---|---|
| Validator keys | Generated locally from a fresh mnemonic, never the public default. EIP-2335 keystores (scrypt) in Prysm wallets with random 256-bit passwords. `secrets/` is mode 0700 and its files 0600. Each node holds only its own 16 keys. |
| Slashing protection | Prysm's validator DB (`network/nodeN/vc`). The procedure for moving keys is in guides/05-operations-and-troubleshooting.md §4. |
| Execution keys | ML-DSA-44 accounts in `ksarovar-pq-keystore` v1 files (scrypt N=2¹⁸ + AES-256-GCM, header bound as additional data) with random 256-bit passwords. The treasury key is never written in plaintext. Plaintext 32-byte seeds exist only for node1..4 and dev, in `secrets/devnet-private-keys.env` (`NAME_PQ_SEED`), for devnet tooling. |
| Transaction signatures | Post-quantum ML-DSA-44 (FIPS 204) only; ECDSA transactions are rejected by the pool, block validation and RPC. The signature covers the public key and uses the context `ksarovar/tx/v1`, so message signatures can never be replayed as transactions. Details: [POST-QUANTUM.md](POST-QUANTUM.md). |
| Validator signatures | ML-DSA-44 on a Phase 3b network (POST-QUANTUM.md §14). Public keys whose `t1` part is zero, for which anyone could sign, are refused by the beacon node and the tools (consensus rule since `ksr0.2.0`). |
| Blob data | Post-quantum blob transactions (type `0x11`, only on networks that set `pqBlobTime`) are committed with SHA-256 Merkle trees and a fold check instead of KZG. Pools recompute every commitment; full nodes check whole blobs and gossip fraud proofs that sampling nodes act on; blocks proven invalid are kept in a file so a restart does not forget them (POST-QUANTUM.md §15). |
| Browser wallet (Ksarovar Wallet) | Keys encrypted at rest (scrypt + AES-256-GCM vault; exports in the keystore format above); while unlocked held only in `chrome.storage.session` (memory, extension-only); auto-lock after 15 minutes; per-site connection approval and per-request approval windows; the site's origin comes from Chrome, not the page; chain ID checked against the node before signing. Details: [WALLET.md](WALLET.md) §4. |
| Engine API | Per-node 256-bit JWT secret (0600), bound to 127.0.0.1, vhost `localhost`. |
| JSON-RPC | Bound to 127.0.0.1. HTTP exposes only `eth,net,web3,txpool`; WebSocket only on node1. `admin`/`debug`/`personal` are not exposed over HTTP/WS; admin is IPC-only (file permissions). No unlocked accounts. HTTP vhosts restricted to `localhost,127.0.0.1` (DNS-rebinding protection). CORS `*` on node1 only, for browser-based tools on localhost (the Ksarovar Wallet extension itself needs no CORS: it holds a host permission). |
| Beacon/validator APIs | gRPC and REST bound to 127.0.0.1. |
| P2P | All listeners on 127.0.0.1 (verified with `lsof`). EL discovery off with `--netrestrict 127.0.0.1/32` and static/trusted peers. CL `--no-discovery` with static peers. `maxpeers 25`. Node links use a hybrid post-quantum key exchange (Phase 2a, POST-QUANTUM.md §12) and ML-DSA-44 node identities (Phase 2b, §13). Execution peers that do not complete the secp256k1 + ML-KEM-768 handshake or do not prove their identity are refused, and every static and trusted peer is pinned to the identity in `p2p.json`. Beacon nodes have no TCP transport and refuse peers without an ML-DSA-44 peer ID or the X25519MLKEM768 key exchange. No Ethereum bootnodes are contacted: the fork replaced upstream's always-on discv5 mainnet bootnodes. |
| Network isolation | Chain ID 8897 (EIP-155 replay protection) and Ksarovar-only fork versions (signing-domain separation, distinct fork digest). The client refuses to start on an empty database instead of falling back to the Ethereum mainnet genesis. |
| Genesis integrity | `ksarovar init` validates any chain-8897 genesis against the compiled chain rules, system contracts and deposit-contract code. `ksr-check` cross-validates EL/CL genesis. The deposit contract code was verified against Ethereum mainnet (two independent RPCs, codehash pinned in tests). |
| Supply chain | Go toolchain, Prysm (binaries and source), Foundry and the upstream Geth tarball are pinned and SHA-256 verified. The Geth, Prysm and go-libp2p diffs are reviewable in `patches/`. |

## 2. Never

* Expose ports 8551 (Engine API), 4000 (Prysm gRPC), 3500 (beacon API), metrics ports, or admin/debug RPC to the internet.
* Run the same validator key on two nodes at the same time (slashing).
* Copy `secrets/` off the machine. Back up the validator mnemonic offline: it controls all 64 validators.
* Reuse devnet keys, mnemonic or accounts on a public network. This includes the devnet seeds in `secrets/devnet-private-keys.env` and wallets that imported them. (During the post-quantum work the devnet seeds were printed once into a debugging transcript, so treat them as public.)
* Import a Ksarovar seed into any tool you have not reviewed. The seed is the whole private key.
* Set `KSAROVAR_DEV_CORRUPT_PQBLOB_CELL` (or `DEV_PQBLOB_CORRUPT` in `net.sh`) outside a test network. It makes the node propose invalid blob data on purpose, for fraud-proof tests, and it is compiled into the normal binaries.
* Schedule the Gloas fork on a network with blobs: it is not adapted to post-quantum blobs (POST-QUANTUM.md §15.7).
* Mix `ksr0.2.0` nodes with older ones on one network: the weak-key rule (POST-QUANTUM.md §14.2) is a consensus rule. Upgrade every node together.

## 3. Production checklist (not done yet)

- [ ] Independent security review of the Geth diff (`patches/`) and of the operational scripts.
- [ ] Independent review of the post-quantum code: `crypto/pqsig`, `core/types/tx_pq.go`, the signer and pool rules, the precompiles, `tools/internal/pqkeystore`.
- [ ] Security review of Ksarovar Wallet (`QuantumProofLedger-Wallet`), including its recovery-phrase derivation, message flow, storage and approval UI, before it holds real value.
- [ ] Re-benchmark ML-DSA verification on the production hardware and adjust `PQTxAuthGas` and the precompile gas (POST-QUANTUM.md §5).
- [ ] Independent review of the Phase 2 node links (POST-QUANTUM.md §12, §13): the RLPx key exchange and identity proof (`p2p/rlpx/rlpx_ksarovar.go`, `identity_ksarovar.go`), pinning (`p2p/identity_ksarovar.go`), and the Prysm and go-libp2p patches (`patches/prysm`).
- [x] Phase 3a/3b, post-quantum validator signatures (POST-QUANTUM.md §14): ML-DSA-44 keys, formats, beacon node and validator client, deposit contract, new devnet. Open: aggregation for large validator sets (3c, prototype only), and the upstream Prysm tests still skipped (patches/prysm/README.md; most were brought back in Phase 1b, TEST-REPORT.md §21). Decide the plan for execution-layer discovery if a public network needs it (§8, §11).
- [ ] Independent review of the Phase 3 code before it signs anything on a live network: `tools/internal/pqvalidator`, `crypto/pqvalidator` in `patches/prysm/prysm.patch` (key derivation, context string, entry format and ordering, parallel verification), the 3b wiring (SSZ sizes, RANDAO and aggregator selection rules, REST decoding, `ksarovar-valkeys`), the ML-DSA deposit contract (`contracts/src/KsarovarDepositContract.sol`) and the execution layer's deposit parser.
- [x] Bump the client version so post-quantum nodes are distinguishable: `ksr0.2.0` on the execution client and, for the first time, on the beacon and validator clients (2026-12-20).
- [ ] Independent review of Phase 4 (POST-QUANTUM.md §15): `crypto/pqblob` (commitment, fold check and its soundness bound, fraud proofs, the devnet test hook), the `0x11` transaction and pool rules, and in the Prysm patch `blockchain/kzg/pqblob.go`, `core/peerdas/pqcodeword.go` and `pqfraud.go`, the fraud-proof gossip and the removal of invalid blocks from fork choice.
- [ ] Decide whether the execution layer should also refuse ML-DSA public keys with `t1` = 0 in transactions and the ML-DSA precompiles. Today it accepts them; only an account or contract-registered key that is itself such a key can be forged, and honest key generation never produces one. Changing it is an execution-layer fork.
- [ ] Fix the genesis `proposer_lookahead` issue (ARCHITECTURE.md §7) or use a genesis tool that initialises it.
- [ ] Second consensus client (and ideally a second execution client) for client diversity.
- [ ] Validator keys in a remote signer or HSM, with slashing protection; no keystores on internet-facing hosts. Web3Signer and Prysm's remote-signer path do not support ML-DSA-44 validator keys, so this needs a post-quantum remote signer.
- [ ] Separate machines and operators per validator group; firewalls allowing only P2P ports (30303/tcp, 13100/udp); VPN or private network between operators.
- [ ] Public RPC behind a reverse proxy with TLS, rate limiting, method allow-listing (`eth_*`, `net_version`, `web3_clientVersion`), and request size and time limits, on non-validator nodes only.
- [ ] Monitoring and alerting (missed attestations, peer count, finality distance, disk, memory).
- [ ] Withdrawal addresses controlled by multisig/cold keys instead of hot node accounts.
- [ ] Load, long-run (days) and chaos testing on multi-machine infrastructure.
- [ ] Incident runbook: non-finality, client bug, key compromise, emergency fork.
- [ ] Track upstream Geth, Prysm and go-libp2p security releases and rebase promptly (`make-patch.sh` and `build-prysm.sh` workflows). The beacon node is our own build, so a Prysm release reaches it only through a rebase.
- [ ] License compliance: Geth binaries are GPL-3.0 (library LGPL-3.0) and Prysm is GPL-3.0. Distributing binaries requires providing the corresponding source.

## 4. Secrets and git history (audit 2026-12-24)

* The public repository's history contains the `secrets/` folder of the **previous** network (commit
  `7840ff9`, every branch): its validator mnemonic, account seeds, keystores with passwords, JWT and P2P
  keys. That network was retired on 2026-12-23. Treat every one of those keys as public, forever; never
  import them anywhere. The current network's secrets were never committed (checked by hash against
  every object in the repository).
* The faucet used that network's dev key; it was rotated to a new key (contract ownership and funds moved).
* Cleanup that only the owner can do: make the repository private and rewrite its history
  (`AUDIT-REPORT.md` §5 in this folder has the commands), then everyone clones again.
* What is ignored: `secrets/`, `devnets/*/secrets/`, `network/`, `/dist/` (`package.sh node N` puts a
  node's secret keys there), every `.env` except `.env.example`, `deploy/docker/generated/`.
  Before every commit: `git status --ignored` and the secret scan in the audit report.

## 5. Dependency hygiene

* Go is pinned in `scripts/install-deps.sh` (version and SHA-256 per platform; the Docker image reads
  the same pin). Raise it with every Go security release, then rebuild the binaries and the image.
* Check the built binaries, not only the sources: `govulncheck -mode=binary bin/ksarovar bin/ksarovar-beacon
  bin/ksarovar-validator` (2026-12-24: no vulnerabilities after Go 1.27.5 and the module updates).
* Module updates of the execution client go into `execution/geth/go.mod` (then `scripts/make-patch.sh`);
  those of the consensus binaries into `.toolchain/src/prysm-v7.3.2/b/prysm/go.mod` (then
  `scripts/build-prysm.sh patch`). Run `scripts/build-prysm.sh test` and the geth tests afterwards.
