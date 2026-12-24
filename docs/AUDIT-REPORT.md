# Ksarovar (QuantumProofLedger): end-to-end audit report

| | |
|---|---|
| Date | 2026-12-24 |
| Scope | Every project in this folder: `QuantumProofLedger-Core-main` (execution client fork, consensus patches, tools, contracts, scripts, Docker deployment), `QuantumProofLedger-Explorer-main`, `QuantumProofLedger-Wallet-main`, `QuantumProofLedger-website-main` (website, developer docs, faucet, whitepaper, future scope, social kit), `validator-deployment` (validator kit). The four public GitHub repositories were checked read-only (mirror clones; nothing was pushed or created). |
| Method | Code and configuration review, secret scanning of the working tree and of the full git history (every blob of every branch), dependency vulnerability scans (`govulncheck` on sources and on the built binaries, `npm audit`), static analysis (`go vet`, `forge lint`, `bash -n`), unit and end-to-end tests against the running 4-node Docker network, and browser checks of every web app. |
| Performed by | An AI assistant (Claude) working in the owner's local environment. This is a thorough internal audit, **not** a substitute for an independent third-party audit by a security firm; section 9 lists what still needs one. |
| Rule for this report | A result is listed as verified only when a command in this audit produced it. Everything else is marked as needing external validation. |

Severity scale: **Critical** (exploitable now, loss of funds or keys), **High** (likely exploitable, or a
remotely reachable denial of service), **Medium** (exploitable under conditions, or a safety gap),
**Low** (hardening, correctness of tooling), **Info** (observation, design decision).

## 1. Summary

| Severity | Found | Fixed and verified | Mitigated locally, owner action needed | Open (design decision or external work) |
|---|---|---|---|---|
| Critical | 1 | 0 | 1 (C-01) | 0 |
| High | 3 | 3 (H-01, H-02, H-03; H-01's history cleanup is C-01) | 0 | 0 |
| Medium | 6 | 3 (M-02, M-03, M-04) | 2 (M-01, M-05) | 1 (M-06) |
| Low | 8 | 4 (L-01, L-03, L-04, L-05) | 1 (L-02) | 3 (L-06, L-07 open; L-08 by design) |
| Info | 9 | 0 | 0 | 9 |

The protocol code itself (post-quantum transaction type `0x10`, its signer, the ML-DSA precompiles, the
deposit contract, the consensus patches) showed no defect in this review, and every test of it passed
(section 7). The serious findings are operational: **secrets in the public git history** and **a
key reused from it**, plus outdated dependencies with known vulnerabilities in every node binary.

## 2. System overview

Architecture, setup and deployment are documented in the projects; this report does not repeat them.

| Topic | Document |
|---|---|
| Architecture (EL fork, CL patches, genesis, tools) | `QuantumProofLedger-Core-main/docs/ARCHITECTURE.md`, `docs/POST-QUANTUM.md` |
| Local setup and a 4-node network | `QuantumProofLedger-Core-main/docs/guides/01-local-setup.md`, `README.md` |
| Docker deployment | `QuantumProofLedger-Core-main/deploy/docker/README.md` |
| Production operations | `QuantumProofLedger-Core-main/docs/OPERATIONS.md`, `deploy/nginx`, `deploy/systemd` |
| Security controls and production checklist | `QuantumProofLedger-Core-main/docs/SECURITY.md` |
| Outside validators (kit) | `validator-deployment/README.md`, `validator-deployment/docs/` |
| Wallet design | `QuantumProofLedger-Core-main/docs/WALLET.md`, `QuantumProofLedger-Wallet-main/README.md` |
| Test evidence | `QuantumProofLedger-Core-main/docs/TEST-REPORT.md` (§24 is this audit) |

Components: execution client `ksarovar` (go-ethereum v1.17.11 fork, `ksr0.2.0`); beacon node and
validator client `ksarovar-beacon` / `ksarovar-validator` (Prysm v7.3.2 plus `patches/prysm`); ML-DSA-44
for transactions (type `0x10`, context `ksarovar/tx/v1`), for validators (Phase 3b) and for node
identities; hash-based blob commitments (type `0x11`); precompiles `0x12`–`0x14` (ML-DSA-44/65/87);
chain ID and fork versions private to Ksarovar.

## 3. Findings

### Critical

**C-01. Validator mnemonics, account keys, keystores and passwords are in the public Core repository.**
Commit `7840ff9` (2026-12-07, "restore secrets/ to git tracking") added `secrets/`: 438 files, among them
`validator-mnemonic.txt`, `devnet-private-keys.env`, execution keystores with their passwords, JWT
secrets, P2P node keys and validator wallets. They are on all five branches (`main`, `qpl-phase-2a`,
`-2b`, `-3`, `-4`). Anyone can take over every validator and account of that network.
*Status: mitigated locally, owner action needed.*
- That network was retired on 2026-12-23; the current network was generated from new keys. Verified:
  none of the 175 current secret files is identical to any blob in the repository's history
  (hash comparison of every object).
- `.gitignore` covers `secrets/`, `devnets/*/secrets/`, `network/`, `/dist/` (package tarballs) and every
  `.env` (verified with `git check-ignore` against every file the secret scanner flags: all ignored).
- The one live key that came from that leak was rotated (H-01).
- **Owner action (not done, by instruction: nothing is pushed):** make the repository private or rewrite
  its history (section 5), and treat every key of the old network as public forever.

### High

**H-01. The faucet ran with a key that is public in the Core repository.** The faucet contract owner and
payout account was the old devnet dev account, whose seed is in the leaked `devnet-private-keys.env`.
Anyone could have drained the payout account and, as owner, emptied or reconfigured the faucet contract.
*Status: fixed and verified; history cleanup is C-01.* A new ML-DSA-44 key was generated locally (never
printed), `transferOwnership` moved the contract to the new account (owner read back on chain), the
payout balance moved with it, `.env` updated (mode 600), explorer labels updated, faucet tests 10/10.

**H-02. Known vulnerabilities in the Go standard library in every node binary.** The pinned Go 1.27.4 has
seven fixed advisories in `net/http`, HTTP/2, `mime/multipart` and `encoding/json` (GO-2026-7052, -7051,
-7049, -7039, -7038, -7037, and GO-2026-6859 in the stock Prysm binaries), reachable through the JSON-RPC,
Engine API, beacon REST and metrics servers: remote denial of service.
*Status: fixed and verified.* Go pinned to 1.27.5 in `scripts/install-deps.sh` with the official SHA-256 of
all four platforms (the Docker image reads the same pin), all binaries rebuilt, `govulncheck` on the
rebuilt binaries: see section 6.

**H-03. Vulnerable Go modules in the node binaries.** `golang.org/x/net` v0.57/0.58 (6 advisories, HTTP/2
and HTML parsing), `google.golang.org/grpc` v1.81.1/v1.83.1 (3), OpenTelemetry v1.41–1.46 (5, memory
amplification in baggage parsing, exporter issues), `github.com/pion/dtls/v3` v3.1.2 (7, including a
client-authentication bypass) and `pion/stun/v3` v3.1.2 (1), compiled into `ksarovar`,
`ksarovar-beacon` and `ksarovar-validator`.
*Status: fixed and verified.* Raised to x/net v0.64.0, grpc v1.83.2, OpenTelemetry v1.47.0, pion/dtls v3.1.14,
pion/stun v3.1.7 in the execution client (`execution/geth/go.mod`, `tools/go.mod`) and in the patched Prysm
(`patches/prysm/prysm.patch` regenerated; the only new file in the patch is `go.sum`). `go mod verify`
passes. `x/crypto` v0.60 moved `openpgp` into its own deprecated module; only geth's release-signing
tool `internal/build` imports it (same code as before, not in any node binary).

### Medium

**M-01. Wallet repository publishes a test wallet's recovery phrase and private key.** `wallet-shots/03-phrase.png`
(all 24 words), `04-confirm.png` (9 of them) and `25-private-key.png` (the ML-DSA-44 seed) are on every
branch of the public Wallet repository. The wallet was created by the automated test.
*Status: fixed in the working tree, history cleanup needed.* The three images were redacted (pixelated,
blurred and labelled; checked visually); no copy of the originals exists anywhere else in the tree
(hash search). Never fund or reuse that wallet; rewrite the Wallet history (section 5).

**M-02. Faucet per-IP limit is wrong behind a reverse proxy.** Behind nginx every request comes from the
proxy's address, so the per-IP limit either blocks every visitor after the first claim or, with a
naive `X-Forwarded-For` reader, can be bypassed by sending a forged header.
*Status: fixed and verified.* New opt-in `TRUST_PROXY` setting: when set, the client address is the
right-most `X-Forwarded-For` entry (the one the trusted proxy appends); when unset (default), the
header is ignored. Verified live: with `TRUST_PROXY=1` a forged `9.9.9.9, 5.5.5.5` was limited as
`5.5.5.5` and `7.7.7.7, 8.8.8.8` was keyed on `8.8.8.8`; without it a forged `4.4.4.4` was keyed on the
real peer address. Documented in the faucet README and `.env.example`.

**M-03. `scripts/deposit.sh` shows a wrong total and checks the payer balance against it.** It summed
deposit amounts with `awk printf "%d"`; mawk (Debian, Ubuntu and the node image) caps that at
2³¹−1, i.e. about 2 KSR in gwei, so the confirmation prompt showed a wrong total and the balance check
could pass for a payer who cannot pay all deposits. *Status: fixed and verified* (exact sum in Python;
70 deposits give 2,240 KSR; reproduced the old result 2147483647 in the node image).

**M-04. JavaScript dependency advisories.** Developer docs: 43 `npm audit` findings (Docusaurus
transitive dependencies). Faucet: `ws` (GHSA-37g9-w4hg-h9qr, through `ethers`) and `tmp` (through `solc`).
*Status: fixed and verified.* Overrides to patched versions, `ethers` 6.18.0; `npm audit`: 0 in both;
docs build and faucet tests pass.

**M-05. Docker deployment can run with too little memory, and nodes then die silently.** On this machine
Docker Desktop's VM has 3.9 GB for four nodes (documented need: about 5 GB). The kernel killed beacon
nodes VM-wide (`Out of memory: Killed process … ksarovar-beacon` in the VM's kernel log, while
`docker inspect` shows `OOMKilled=false`), they restarted 3–4 times, block production stalled for up to
17 minutes and finality fell 140 blocks behind. *Status: fixed (detection) and verified:*
`ksarovar-docker.sh check` (also run by `up`) now compares Docker's memory with the nodes' need and
warns; the troubleshooting table documents the signature and the check command.
**Owner action:** raise Docker Desktop's memory to at least 5 GB (Settings → Resources) for the 4-node
network; production nodes need dedicated hosts (`validator-deployment/docs/HARDWARE.md`).

**M-06. The execution layer accepts ML-DSA public keys with `t1` = 0.** For such a key anyone can produce
valid signatures. Consensus refuses them for validators (since `ksr0.2.0`); transactions and the ML-DSA
precompiles still accept them. Honest key generation never produces one, so only an account or a
contract-registered key that is itself such a key is affected. *Status: open, design decision.*
Changing it is an execution-layer fork (already listed in `docs/SECURITY.md` §3).

### Low

| ID | Finding | Status |
|---|---|---|
| L-01 | `.gitignore` gaps: Wallet had none; the website ignored neither `.env` nor `dist/`; the faucet did not ignore `node_modules/` or `build/`; docs, whitepaper, future scope and social had none; Core's `network/` rule also matched the tracked `configs/network/`; Core did not ignore `/dist/`, where `package.sh node N` writes that node's secret keys | **Fixed, verified** (rules added; tracked files checked against the new rules: nothing tracked became ignored except OS files) |
| L-02 | macOS AppleDouble files (`._*`) committed to the Wallet history | Working tree clean; `._*` ignored everywhere; history cleanup with C-01 |
| L-03 | The Prysm patch workflow (`build-prysm.sh patch`) picked up spec-test data that the validator tests download into `third_party/testdata` (found while regenerating the patch) | **Fixed, verified**: excluded; regenerated patch is byte-identical with the test data present |
| L-04 | Usage texts printed script lines: `./ksv help` (2 lines of code), `net.sh`, `package.sh`, `validator-keys.sh`; `package.sh` could not print its usage when called from `scripts/` | **Fixed, verified**; new kit test `./ksv help prints the usage and no script lines` (kit static tests 53/53) |
| L-05 | Docs stated the old Go version and that it is pinned by `build/checksums.txt` | **Fixed** (README, OPERATIONS, ARCHITECTURE, POST-QUANTUM, guide 01, both developer-docs copies) |
| L-06 | Stock upstream `bin/beacon-chain`, `bin/validator`, `bin/prysmctl` (Go 1.26.10, 6 standard-library advisories) are still installed by `install-deps.sh` | Open: not used by the current (Phase 3b) network; remove them or update when the Phase 2 layout is retired |
| L-07 | A fresh node can stay at head slot 0 when the network started long after genesis (empty first slots) | Open, documented with the checkpoint-sync workaround (TEST-REPORT §22, Docker README) |
| L-08 | Faucet tests fail when run twice within `IP_COOLDOWN_SECONDS` (60 s) of any claim from the same address | By design, documented in the test header; noted here because it looks like a failure |

### Info

| ID | Observation |
|---|---|
| I-01 | Faucet contract uses one-step `transferOwnership`; a two-step transfer (`Ownable2Step`) would prevent a mistyped owner. Needs a redeploy; low value for a test-token faucet |
| I-02 | The wallet accepts `http://` origins for dapp connections (needed for localhost dapps). For production restrict to `https://` plus `http://localhost` |
| I-03 | Public RPC through nginx has TLS, rate limits, POST only and a body limit, but no method allow-list (already in SECURITY.md §3). HTTP RPC exposes `txpool`; `admin`/`debug`/`personal` are not exposed |
| I-04 | `@noble/post-quantum` 0.7.1 is used by wallet, explorer and faucet; 0.8.1 exists. No advisory against 0.7.1. Upgrading changes the signing code of three apps and needs its own review and test cycle |
| I-05 | solc 0.8.39 is pinned for the faucet; 0.9.0 exists (breaking release). No advisory |
| I-06 | `forge lint`: 5 warnings, all in the deposit contract and all stylistic (it is the audited mainnet contract adapted to ML-DSA sizes and is in genesis; it must not be changed) |
| I-07 | The explorer builds every element with `textContent` (no `innerHTML`), has a strict CSP (scripts and styles from itself only) and its static server refuses paths outside its folder |
| I-08 | The wallet's background script checks the sender extension ID, extension-page URLs and the top-frame origin; its manifest CSP is strict |
| I-09 | Heavy builds and tests on the same 8-core machine as the 4-node network delayed blocks (90 s inclusion) and made two time-bound upstream tests time out; production nodes should not share hosts with build or test work |

## 4. Fixes applied (files)

| Area | Files |
|---|---|
| Go toolchain | `Core/scripts/install-deps.sh` (Go 1.27.5 + four SHA-256) |
| Go modules | `Core/execution/geth/go.mod`, `go.sum`; `Core/tools/go.mod`, `go.sum`; `Core/patches/ksarovar-geth-v1.17.11.patch` (regenerated, adds `go.sum`); `Core/patches/prysm/prysm.patch` (regenerated, adds `go.sum`) |
| Patch workflow | `Core/scripts/build-prysm.sh` (spec-test data excluded) |
| Scripts | `Core/scripts/deposit.sh`, `net.sh`, `package.sh`, `validator-keys.sh`; `Core/deploy/docker/ksarovar-docker.sh` (memory check); `validator-deployment/ksv`, `tests/static.sh` |
| Faucet | `src/config.js`, `server.js` (`TRUST_PROXY`), `.env.example`, `README.md`, `package.json`/lock (`ethers` 6.18.0, `tmp` override); key rotation (on chain and `.env`, never printed) |
| Explorer | `js/config.js` (labels for the rotated faucet account) |
| Developer docs | `package.json`/lock in both copies (overrides) |
| Wallet | `wallet-shots/03-phrase.png`, `04-confirm.png`, `25-private-key.png` (redacted) |
| Ignore rules | `.gitignore` in Core, Explorer, Wallet (new), website-main (new), ksarovar-website, developer-docs (both), faucet, future scope (new), social (new), whitepaper (new) |
| Docs | Docker README (memory row), Go version references, `docs/SECURITY.md` §4–5, `docs/TEST-REPORT.md` §24, this report, `shots/README.md` in each project |

## 5. Secrets and git history

| Repository | History scan (all branches, every blob) | Exposed | Current tree |
|---|---|---|---|
| QuantumProofLedger-Core | 391 sensitive file names, 45 content hits | Old network: validator mnemonic, account seeds, keystores + passwords, JWT, P2P keys, validator wallets (438 files, 5 branches) | Secrets ignored; current network's secrets not in history (verified) |
| QuantumProofLedger-Wallet | 4 names, 2 hits (test passwords) | Test wallet phrase and seed in screenshots; `._*` files | Screenshots redacted; `.gitignore` added |
| QuantumProofLedger-Explorer | 0 | none | clean |
| QuantumProofLedger-SmartContracts | empty repository | none | n/a |

Remaining hits in the current tree are not secrets: go-ethereum's own published test vectors
(`accounts/keystore/testdata`, `cmd/geth/testdata`), the wallet test's throwaway passwords, a planted
sample in the kit's own leak test, and the faucet `.env` (ignored).

**Rotation (done):** the faucet account (H-01). **Rotation (needed, owner):** none on the current network
(its keys were never pushed), but never reuse any key, mnemonic or password of the old network or the
test wallet, anywhere.

**History cleanup (owner action; not performed, because nothing may be pushed from here):**

1. Make `QuantumProofLedger-Core` and `QuantumProofLedger-Wallet` private now (stops new copies; does
   not undo existing clones or caches).
2. Rewrite history in a fresh mirror clone, for example with
   [git filter-repo](https://github.com/newren/git-filter-repo):
   `git filter-repo --invert-paths --path secrets/ --path devnets/phase3b/secrets/` (Core) and
   `git filter-repo --invert-paths --path wallet-shots/03-phrase.png --path wallet-shots/04-confirm.png --path wallet-shots/25-private-key.png --path-glob '*._*'`
   (Wallet), then re-add the redacted screenshots, force-push every branch and tag, and ask GitHub
   support to purge cached views and pull-request references.
3. Everyone with a clone deletes it and clones again.
4. Keep treating the old keys as public after the rewrite.

## 6. Dependencies

| Component | Before | After | Scan after |
|---|---|---|---|
| Go toolchain | 1.27.4 | 1.27.5 | (see binaries) |
| `ksarovar` (EL) | x/net 0.58, grpc 1.83.1, otel 1.46 | x/net 0.64, grpc 1.83.2, otel 1.47 | `govulncheck -mode=binary`: **No vulnerabilities found** |
| `ksarovar-beacon`, `-validator`, `-prysmctl`, `-valkeys` | 26 advisories (8 modules + stdlib) | x/net 0.64, grpc 1.83.2, otel 1.47, pion/dtls 3.1.14, pion/stun 3.1.7 | `govulncheck -mode=binary`: **No vulnerabilities found** (all four) |
| Tools (`ksr-check`, `-genesis`, `-keygen`, `-p2pkeys`, `-wallet`, `-attsim`) | stdlib advisories | Go 1.27.5 | **No vulnerabilities found** (each) |
| Faucet (npm) | 2 advisories | 0 | `npm audit`: 0 |
| Developer docs (npm) | 43 | 0 | `npm audit`: 0 |
| Wallet, explorer | vendored `@noble/post-quantum` 0.7.1, `@noble/hashes` 2.4.0, `@scure/bip39` 2.4.0 | unchanged | no advisory; see I-04 |
| Contracts | Solidity, Foundry v1.10.1 | unchanged | `forge test` 14/14 |

## 7. Tests, builds and checks run in this audit

Every row is a command run during this audit on 2026-12-24, after the fixes unless the row says otherwise.
Logs are on the audit machine; nothing in this table was copied from an earlier report.

| Area | Command or check | Result |
|---|---|---|
| Execution client build | `scripts/build.sh` (Go 1.27.5) | builds; `ksarovar version`: `1.17.11-stable-ksr0.2.0`, Go 1.27.5 |
| Execution client static analysis | `go vet` on the changed packages | clean |
| Execution client tests | `go test` on 24 packages: `core/types`, `core/vm`, `crypto/pqsig`, `crypto/pqblob`, `p2p/rlpx`, `p2p/pqnode`, `p2p/enode`, `params`, `internal/ethapi` (+override), `eth/gasestimator`, `beacon/engine`, `core/txpool/legacypool`, `locals`, `rpc`, `node`, `ethclient` (+gethclient, simulated), `internal/build`, `metrics` (+influxdb, internal, prometheus) | **all ok** after the module bump |
| Blob pool | `go test ./core/txpool/blobpool` | ok (653 s; run before the module bump, the bump does not touch it) |
| Tools | `go build`, `go vet`, `go test ./...` in `tools/` | ok |
| Consensus client | `go test -timeout 60m` on the patched Prysm: 15 package groups, 50 packages | **50 ok**. `beacon-chain/p2p` failed once ("Failed to receive initial genesis data: context deadline exceeded") while the machine was overloaded, passed on the re-run under normal load (29 s) and in the first full run; `initial-sync` ok (1,216 s) |
| Consensus build | `scripts/build-prysm.sh` | `Prysm/v7.3.2-ksr0.2.0/ksarovar-81c5da0c65fd`; patch regenerated byte-identical with downloaded spec-test data present |
| Module integrity | `go mod verify` (geth, tools, Prysm) | all modules verified |
| Vulnerability scan | `govulncheck -mode=binary` on `ksarovar`, `ksarovar-beacon`, `ksarovar-validator`, `ksarovar-prysmctl`, `ksarovar-valkeys`, `ksr-check`, `ksr-genesis`, `ksr-keygen`, `ksr-p2pkeys`, `ksr-wallet`, `ksr-attsim` | **No vulnerabilities found** (each). Stock `bin/beacon-chain`, `bin/validator` (Go 1.26.10): 6 stdlib advisories, unused (L-06) |
| Contracts | `forge test` | **14/14** |
| Contracts lint | `forge lint` | 5 stylistic warnings in the deposit contract (I-06) |
| Genesis and chain rules | `bin/ksr-check` | **25/25** |
| Shell scripts | `bash -n` on all 47 scripts | all parse |
| `deposit.sh` total | old code in the node image / new code | old: `2147483647` (bug reproduced); new: 70 × 32 KSR = `2240000000000` gwei |
| Docker image | `ksarovar-docker.sh build` from source | `ksarovar-node:0.2.0` rebuilt; binaries inside report Go 1.27.5 and `ksr0.2.0`; previous image kept as `ksarovar-node:0.2.0-pre-audit` for rollback |
| Docker memory check | `ksarovar-docker.sh check` | warns on this machine (3.9 GB available, 5 GB needed), as intended (M-05) |
| Network on the new image | `ksarovar-docker.sh up`, then `status` | all 16 containers healthy; blocks resumed after the pre-restart stall at block 1,417; justified epoch 66 → 90 and finalized epoch 52 → 89 within 45 minutes; slots were still being missed while the machine was under heavy CPU load (I-09); 4/4 nodes synced, 3 peers each, no container restarts |
| RPC and contracts end to end | `tests/e2e/rpc-contracts.sh` against the containers | **42/43**. The failure is the IPC check, which looks for the socket on the host; IPC inside the container and WebSocket work (same as TEST-REPORT §22) |
| Faucet end to end | `npm test` (faucet running the rotated key) | **10/10**, payout is a type `0x10` transaction |
| Faucet proxy handling | live requests with forged `X-Forwarded-For`, `TRUST_PROXY` on and off | as specified (M-02) |
| Wallet end to end | `node test/e2e.mjs` (real Chrome, extension loaded, live network) | **43/43** |
| Kit | `tests/static.sh` | **53/53** |
| npm advisories | `npm audit` (faucet, developer docs) | 0 and 0 |
| Developer docs | `npm run build` | success |
| Website | `node build.mjs` | builds |
| Explorer in a browser | every captured page waited for live data; the transaction page re-verified the ML-DSA-44 signature in the browser | "Signature verified in your browser" |
| Secret scan, current tree | scanner over every file, then `git check-ignore` on every hit | 760 hits; 726 ignored; the 34 not ignored are all non-secrets (section 5) |
| Current secrets versus history | blob hash of each of the 175 current secret files against every object in the Core history | 0 identical |

## 8. Verified versus needs external validation

**Verified in this audit** (a command produced the result; section 7): every fix in section 4; the
secret and history scans; dependency scans; unit, integration and end-to-end tests; builds; the
redactions; the faucet key rotation on chain.

**Needs independent external validation** (not something this audit can establish):

- Cryptographic review of the post-quantum code: `crypto/pqsig`, `core/types/tx_pq.go`, the signer
  and pool rules, precompiles `0x12`–`0x14`, `tools/internal/pqkeystore`, `crypto/pqvalidator` and the
  Phase 3b wiring in the Prysm patch, `crypto/pqblob` and its fraud proofs (soundness bound), the
  RLPx hybrid key exchange and identity proofs.
- Consensus safety of the Prysm changes under adversarial conditions (long-range, network partitions,
  many validators); Phase 3c aggregation is a prototype.
- Gas pricing of ML-DSA verification on production hardware.
- The deposit contract adaptation and the execution layer's deposit parser.
- Wallet security (phrase derivation, storage, approval UI, extension isolation) before it holds value.
- Long-run, load and chaos testing on multi-machine infrastructure; the local network is one machine.
- Whether the old keys were used anywhere outside this project (only the owner can know).
- Legal: GPL-3.0 obligations for distributing binaries.

## 9. Security assumptions

- ML-DSA-44 (FIPS 204) is secure, and Go's `crypto/mldsa` and `@noble/post-quantum` implement it correctly.
- Node operators keep `secrets/` on the node host (mode 0700), never commit it, and back up the
  validator mnemonic offline.
- Engine API, beacon gRPC/REST, metrics and admin RPC are never exposed to the internet; public RPC
  goes through the nginx configuration on non-validator nodes.
- More than two thirds of validator stake is honest and online (finality).
- The machine building the binaries is trusted; the toolchain and upstream sources are pinned by
  SHA-256, Go modules by `go.sum`.
- Browser users install the wallet from a trusted source and keep the device itself uncompromised.

## 10. Known limitations

- One consensus and one execution client: no client diversity.
- No post-quantum remote signer or HSM support for validator keys yet.
- Execution-layer discovery is off; peers are static (by design for this network size).
- The Gloas fork is not adapted to post-quantum blobs; do not schedule it on a network with blobs.
- ML-DSA signatures make transactions about 3.8 KB and blocks larger; throughput limits were not measured here.
- The public network is not hosted yet; website network details stay blank until it is.
- Weak-key rule only in consensus (M-06).

## 11. Screenshot library

Every main project folder has a `shots/` folder with real screenshots in `1x1/`, `4x5/`, `9x16/`, `16x9/`
and `3x2/`, and a `README.md` describing what each one shows, how it was made and what was blurred.
Network identifiers (chain ID, fork version, IP addresses, local endpoints) are blurred in the page
before capture; a capture is never saved while the page is still loading or if a blur failed to apply.
| Folder | Subjects | Images | Ratio folders | Subjects |
|---|---|---|---|---|
| `QuantumProofLedger-Core-main/shots/` | 4 | 20 | 5/5 | `core-contract-tests`, `core-genesis-check`, `core-go-tests`, `core-network-status` |
| `QuantumProofLedger-Explorer-main/shots/` | 6 | 30 | 5/5 | `explorer-block`, `explorer-dashboard`, `explorer-faucet-contract`, `explorer-quantum-security`, `explorer-tx-mldsa-verified`, `explorer-tx-overview` |
| `QuantumProofLedger-Wallet-main/shots/` | 4 | 20 | 5/5 | `wallet-account`, `wallet-approvals`, `wallet-onboarding`, `wallet-send` |
| `QuantumProofLedger-website-main/ksarovar-website/shots/` | 5 | 25 | 5/5 | `website-developers`, `website-ecosystem`, `website-home`, `website-roadmap`, `website-technology` |
| `QuantumProofLedger-website-main/developer-docs/shots/` | 4 | 20 | 5/5 | `docs-docker-deployment`, `docs-intro`, `docs-join-as-validator`, `docs-why-post-quantum` |
| `QuantumProofLedger-website-main/ksarovar-faucet/shots/` | 1 | 5 | 5/5 | `faucet-home` |
| `QuantumProofLedger-website-main/ksarovar-whitepaper/shots/` | 1 | 5 | 5/5 | `whitepaper-cover` |
| `QuantumProofLedger-website-main/ksarovar-future-scope/shots/` | 1 | 5 | 5/5 | `future-scope-roadmap` |
| `validator-deployment/shots/` | 2 | 10 | 5/5 | `kit-commands`, `kit-release-checks` |

140 images in total, every subject in all five ratios (16:9 3840×2160, 3:2 3600×2400, 1:1 2400×2400,
4:5 2160×2700, 9:16 1296×2304). `QuantumProofLedger-website-main` holds five separate apps, so each
app has its own `shots/`. The social kit has its own post images (made earlier) and no `shots/`.

How each kind was made, and what is not a plain screenshot:

- **Web apps** (website, developer docs, faucet, whitepaper, future scope, explorer): headless Chrome on
  the running app, viewport screenshots. A shot is saved only after the page shows live data (the
  capture waits for a readiness check and skips the shot otherwise); every blur is checked to have
  applied, or the capture fails.
- **Wallet**: the extension's own screens, taken by its end-to-end test (43/43) on the live network,
  placed side by side on a background with a title and captions. The recovery phrase, the local test
  page addresses and the network name with chain ID are pixelated in the screen images and labelled.
- **Core and validator kit** (command-line software): the real output of commands run on 2026-12-24,
  shown in a terminal-style frame; text unchanged except network identifiers, which are blurred.
- Not shown as finished: nothing in these folders depicts a feature that does not work today. The
  public network is not hosted yet, so no shot shows public endpoints.
