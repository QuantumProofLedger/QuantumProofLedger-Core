# Ksarovar

### The EVM chain whose accounts are built to survive quantum computers

Ksarovar is an independent, EVM-compatible proof-of-stake blockchain where
**every account and every transaction uses post-quantum cryptography from
block 0**. Transactions are signed with **ML-DSA-44**, the NIST standard
(FIPS 204) lattice signature. Ethereum-style ECDSA transactions, the kind a
large quantum computer could forge, are not accepted at all.

Everything else a developer relies on stays the same: Solidity, the EVM
(through Osaka), JSON-RPC, EIP-1559 fees, and Ethereum's proof-of-stake with
finality.

| | |
|---|---|
| 🛡️ **Quantum-resistant accounts** | ML-DSA-44 (NIST FIPS 204) on every transaction, from genesis |
| 🚫 **No ECDSA attack surface** | secp256k1 transactions are rejected by the pool, the RPC and block validation |
| ⚙️ **Full EVM** | Solidity and existing contracts deploy unchanged; reading tools (`cast call`, explorers) just work |
| 🔌 **Dapp-ready wallet** | [Ksarovar Wallet](docs/WALLET.md) browser extension (its own `QuantumProofLedger-Wallet` repository) with a standard Ethereum provider (EIP-1193 / EIP-6963) |
| ✍️ **Post-quantum verification in contracts** | ML-DSA-44/65/87 precompiles plus a ready Solidity library |
| 🔐 **Post-quantum links between nodes** | Hybrid ML-KEM-768 key exchange (Phase 2a) and ML-DSA-44 node identities (Phase 2b) on both P2P layers; peers without them are refused |
| 🗳️ **Post-quantum validators** | Every validator signature is ML-DSA-44 (Phase 3b) |
| 📦 **Blobs without KZG** | Type `0x11` blob transactions with hash-based commitments, sampling nodes and fraud proofs (Phase 4), on networks that turn them on |
| ✅ **Tested end to end** | 43 node checks, 9 on-chain verifier checks, 35 node-link checks, 43 Ksarovar Wallet checks in real Chrome, finality confirmed |

---

## Why this matters

On Ethereum and every standard EVM chain, an account's security rests on
**ECDSA over secp256k1**. A large enough quantum computer running Shor's
algorithm derives an ECDSA private key from its public key, and every account
that has ever sent a transaction has revealed its public key on chain. Once
such machines exist, those accounts can be emptied, and a signature scheme
cannot be swapped in after the fact for funds already exposed.

Ksarovar removes that weakness at the root: its accounts never had ECDSA keys.

```mermaid
flowchart LR
    subgraph KSR["Ksarovar (ML-DSA-44)"]
        direction LR
        B1["Account sends<br/>a transaction"] --> B2["ML-DSA public key<br/>is on chain"]
        B2 --> B3["Shor's algorithm<br/>does not apply to lattices"]
        B3 --> B4["✅ No known quantum<br/>shortcut to the key"]
    end
    subgraph EVM["Standard EVM chain (ECDSA)"]
        direction LR
        A1["Account sends<br/>a transaction"] --> A2["Public key is<br/>revealed on chain"]
        A2 --> A3["Quantum computer<br/>runs Shor's algorithm"]
        A3 --> A4["Private key<br/>recovered"]
        A4 --> A5["❌ Funds can be stolen<br/>by forged transactions"]
    end
    style A5 fill:#fde2e1,stroke:#b42318,color:#000
    style B4 fill:#dcf5e3,stroke:#1a7f37,color:#000
```

Hash functions (Keccak-256) and AES-256 keep a large safety margin against
quantum attacks, so addresses, state and the new keystores stay strong too.

---

## Standard EVM vs. Ksarovar

| | Standard EVM chain (Ethereum rules) | **Ksarovar** |
|---|---|---|
| Account signature | ECDSA / secp256k1 | **ML-DSA-44 (NIST FIPS 204)** |
| Breakable by a large quantum computer? | **Yes** (Shor's algorithm) | **No known attack** |
| Valid transaction types | legacy, 0x01, 0x02, 0x03, 0x04 | **only `0x10`** (post-quantum) |
| ECDSA transactions | accepted | **rejected** |
| Address | `keccak256(secp256k1 key)[12:]`, 20 bytes | `keccak256(ML-DSA key)[12:]`, 20 bytes (same format) |
| What a transaction carries | 65-byte signature (v, r, s) | 2,420-byte signature + 1,312-byte public key |
| Sender | recovered from the signature | public key in the transaction, verified directly |
| Message vs. transaction signatures | separated by a prefix convention | **separated cryptographically** (FIPS 204 context strings): a signed message can never be replayed as a transaction |
| Keystore encryption | scrypt + AES-128-CTR (V3) | scrypt + **AES-256-GCM** (quantum-safe margin, tamper-evident) |
| Signature-verify precompiles | `ecrecover` | `ecrecover` + **ML-DSA-44/65/87** at `0x12`–`0x14` |
| Migration to post-quantum later | hard fork + migrating every existing account | **not needed: post-quantum since genesis** |
| Plain transfer | 21,000 gas, ~110 bytes | 92,712 gas, ~3.8 KB |
| Smart contracts, Solidity, EVM opcodes | ✔ | ✔ **identical** |
| JSON-RPC, EIP-1559, proof of stake and finality | ✔ | ✔ **identical** |
| Wallets | MetaMask, Rabby, hardware wallets | **Ksarovar Wallet** (browser), `ksr-wallet` (CLI) |

---

## Advantages

1. **Secure from genesis, with no migration ever.** Chains that switch later
   must move every existing account to new keys, and accounts whose owners
   never move stay exposed. Ksarovar has no ECDSA accounts to migrate.
2. **A standard, not an experiment.** ML-DSA is NIST's final post-quantum
   signature standard (FIPS 204, 2024), from Go's standard library
   (`crypto/mldsa`). No third-party or home-made cryptography.
3. **Ethereum developers feel at home.** The same Solidity, the same EVM, the
   same RPC methods, the same fee market. Dapps send transactions with
   `eth_sendTransaction` exactly as before; the wallet signs them post-quantum.
4. **Post-quantum signatures inside contracts.** Precompiles at `0x12`–`0x14`
   (EIP-8355 interface) and the
   [`KsarovarSignatures`](contracts/src/KsarovarSignatures.sol) library let
   contracts verify ML-DSA signatures, e.g. for post-quantum sign-in,
   permits, multisigs or bridges.
5. **Stronger key handling everywhere.** AES-256-GCM keystores bound to their
   address, separate signing domains for transactions and messages, and a
   wallet that keeps the unlocked key in memory only and auto-locks.
6. **Honest, DoS-safe gas.** The extra 71,712 gas per transaction pays for the
   verification work and for the bytes kept forever. Precompile prices come
   from benchmarks, not guesses.
7. **Proven consensus.** Ethereum's Gasper proof of stake (Prysm) with
   finality, slashing and the inactivity leak, unchanged.
8. **Auditable and reproducible.** One reviewable patch against upstream geth
   (`patches/`), a pinned toolchain, and SHA-256-verified dependencies.

---

## How a Ksarovar transaction works

```mermaid
sequenceDiagram
    autonumber
    participant D as Dapp (ethers / web3)
    participant W as Ksarovar Wallet
    participant N as Ksarovar node
    participant C as Validators (PoS)
    D->>W: eth_sendTransaction {to, value, data}
    W->>N: chain ID, nonce, fees, gas estimate
    W->>W: user approves in the wallet window
    W->>W: ML-DSA-44 sign (context "ksarovar/tx/v1")<br/>over all fields incl. the public key
    W->>N: eth_sendRawTransaction (type 0x10)
    N->>N: verify ML-DSA signature<br/>sender = keccak256(publicKey)[12:]
    N->>C: transaction included in a block
    C-->>N: block finalized (Casper FFG)
    N-->>D: receipt (status 1)
```

Under the hood, a type `0x10` transaction is an EIP-1559 transaction whose
`v, r, s` are replaced by the signer's ML-DSA public key and signature:

```
0x10 ‖ rlp([chainId, nonce, maxPriorityFeePerGas, maxFeePerGas, gas, to, value, data,
            accessList, publicKey(1,312 B), signature(2,420 B)])
```

The full specification, gas rationale and sources are in
[docs/POST-QUANTUM.md](docs/POST-QUANTUM.md).

---

## Architecture

```mermaid
flowchart LR
    DAPP["Dapps<br/>(ethers, web3, viem)"] -- "EIP-1193 provider" --> WAL["Ksarovar Wallet<br/>browser extension"]
    WAL -- "signed type 0x10 tx<br/>(JSON-RPC)" --> EL
    CLI["ksr-wallet CLI"] -- "signed type 0x10 tx<br/>(JSON-RPC)" --> EL
    subgraph NODE["Ksarovar node"]
        direction TB
        EL["Execution: ksarovar<br/>(geth v1.17.11 fork)<br/>• type 0x10 transactions only<br/>• ML-DSA precompiles 0x12–0x14<br/>• EVM through Osaka"]
        CL["Consensus: Prysm v7.3.2<br/>Gasper proof of stake"]
        VC["Validator client"]
        EL <-->|"Engine API (JWT)"| CL
        CL --- VC
    end
    style WAL fill:#dcf5e3,stroke:#1a7f37,color:#000
    style CLI fill:#dcf5e3,stroke:#1a7f37,color:#000
    style EL fill:#dcf5e3,stroke:#1a7f37,color:#000
```

The CLI uses **the same Go cryptography code** as the node. The browser wallet
implements the same transaction format in JavaScript (`@noble/post-quantum`),
checks every signature before sending, and its end-to-end tests send real
transactions to the devnet and verify its message signatures on chain.

---

## What is protected today, and what comes next

Ksarovar's first phase protects what holds the value: **accounts and
transactions**. Validator and network-layer cryptography follow Ethereum's own
post-quantum roadmap.

```mermaid
flowchart LR
    subgraph NOW["✅ Post-quantum today"]
        T["Account keys and<br/>transaction signatures"]
        P["On-chain signature<br/>verification (0x12–0x14)"]
        K["Keystores<br/>(AES-256-GCM)"]
        M["Wallet message<br/>signatures"]
        L["Links between nodes: key exchange<br/>and identities (phase 2)"]
        V["Validator signatures<br/>ML-DSA-44 (phase 3b,<br/>new network)"]
        B["Blob data: hash-based<br/>commitments, fraud proofs<br/>(phase 4)"]
    end
    subgraph NEXT["🛠️ Roadmap"]
        R1b["Phase 1b: audit, public<br/>testnet (hardening done)"]
        R3["Phase 3c: aggregation for<br/>large validator sets<br/>(prototype)"]
    end
    NOW --> R1b --> R3
    style NOW fill:#dcf5e3,stroke:#1a7f37,color:#000
    style NEXT fill:#fff6e5,stroke:#b7791f,color:#000
```

Details and the risk of each still-classical part: [docs/POST-QUANTUM.md](docs/POST-QUANTUM.md) §8 and §11; the node links (Phase 2): §12 and §13; blobs (Phase 4): §15.

**Phase 3: validator signatures are post-quantum**
([§14](docs/POST-QUANTUM.md#14-post-quantum-validator-signatures-phase-3)).
Since 3b every validator signature (blocks, attestations, RANDAO, sync committee,
deposits, exits) is ML-DSA-44, with a new deposit contract and new validator keys
(`bin/ksarovar-valkeys`). It needs a new network: `devnets/phase3b` runs 4 nodes
and 64 ML-DSA validators (`KSR_PROFILE=devnets/phase3b`, §14.5). ML-DSA
signatures do not aggregate, so this fits networks up to about 10,000 validators
(`bin/ksr-attsim`); 3c, aggregation for larger sets, is a research prototype.
A network created before 3b keeps BLS and runs with the Phase 2 binaries.

**Phase 4: blobs without KZG**
([§15](docs/POST-QUANTUM.md#15-post-quantum-blobs-data-availability-without-kzg-phase-4)).
Blob transactions come back as type `0x11`, signed with ML-DSA-44. Their data is
committed with SHA-256 Merkle trees and a fold check instead of KZG, so a node
that keeps only some columns can check its cells, and full nodes send fraud
proofs for data that is close to valid. A network turns blobs on in its genesis
(`PQ_BLOB_TIME`); `devnets/phase4b` runs 2 full and 2 sampling nodes. The
default network has no blobs.

**Phase 1b: hardening** (in progress). Done: the network recovers by itself
after every node was stopped, the consensus client's test suite runs on
ML-DSA sizes again (bugs it found are fixed), weak validator keys are refused,
and both clients report version `ksr0.2.0`. The nodes also run in Docker
(`deploy/docker`), and a separate validator kit (`validator-deployment`) lets
outside operators join with their own server and keys (tested on one machine,
[TEST-REPORT.md](docs/TEST-REPORT.md) §22–§23). Open: external audit, public
testnet, multi-server and long-running tests.

### Trade-offs, stated plainly

* **Bigger transactions.** Post-quantum keys and signatures are large: ~3.8 KB
  per transfer, about 647 transfers per 60M-gas block.
* **Higher gas per transaction:** 92,712 for a transfer instead of 21,000.
  The fee is still tiny on a quiet chain (the base fee starts at 1 gwei and falls to 7 wei).
* **ECDSA wallets can't sign.** MetaMask, hardware wallets, `cast send`,
  `forge create` and Hardhat deployments are replaced by the Ksarovar Wallet
  and `ksr-wallet`. All of them can still *read* the chain.
* **Ethereum's blob (type 3) and EIP-7702 (type 4) transactions are
  unavailable**, because both are ECDSA formats. Blobs exist as the
  post-quantum type `0x11` on networks that turn them on; EIP-7702 has no
  post-quantum form yet.

---

## Network parameters

| Parameter | Value |
|---|---|
| Chain ID / network ID | **8897** (`0x22c1`). The proposed 8899 is already registered to JIBCHAIN L1. |
| Native currency | Ksarovar (**KSR**), 18 decimals |
| Genesis supply | 100,000,000 KSR (proposal, configurable) |
| Account signatures | **ML-DSA-44** (FIPS 204); transaction type `0x10` only; address = `keccak256(publicKey)[12:]` |
| Plain transfer | 92,712 gas (21,000 + 71,712 for the post-quantum signature) |
| Consensus | Proof of stake (Ethereum Gasper: LMD-GHOST + Casper FFG), mainnet preset |
| Forks active at genesis | Execution: up to Osaka, plus the Ksarovar post-quantum fork. Consensus: up to Fulu. (Amsterdam/Gloas are not scheduled.) |
| Slot time | 12 s; 32 slots per epoch |
| Clients | customised go-ethereum v1.17.11 (`ksarovar`) + Prysm v7.3.2 (beacon node with post-quantum peer identities, `ksarovar-beacon`), connected over the Engine API with JWT |
| Local devnet | 4 nodes × (execution + beacon + validator), 64 validators (16 per node) |

---

## Quick start (local 4-node network)

Full step-by-step guides (local, production, adding validators and nodes,
the wallet, troubleshooting) are in **[docs/guides/](docs/guides/README.md)**.

```bash
cd ksarovar
scripts/install-deps.sh      # once: Go, Prysm sources, Foundry (+ eth2-val-tools, unused since 3b) (SHA-256 pinned, project-local)
scripts/build.sh             # pinned Go 1.27.5 toolchain → bin/ksarovar, bin/ksarovar-beacon + tools
scripts/gen-keys.sh          # once: ML-DSA-44 accounts, validator mnemonic + keystores, deposit data
scripts/gen-genesis.sh       # EL + CL genesis (genesis = now + 90 s), cross-checked (24 checks)
scripts/net.sh init          # initialise node1..node4 data directories
scripts/net.sh start         # start 12 processes (EL, beacon, validator per node)
scripts/net.sh status        # peers, head, justified/finalized epochs
tests/e2e/rpc-contracts.sh   # RPC, propagation, post-quantum transactions, ECDSA rejection, contracts
tests/e2e/pq-verifier.sh     # wallet message signatures verified on chain (needs the wallet repo)
tests/e2e/pq-p2p.sh          # every node link: hybrid post-quantum key exchange, ML-DSA-44 identities (Phase 2)
# Browser wallet: load the QuantumProofLedger-Wallet folder in chrome://extensions
scripts/net.sh stop
```

Developer endpoint (node1, localhost only): HTTP `http://127.0.0.1:8545`,
WebSocket `ws://127.0.0.1:8546`, IPC `network/node1/el/ksarovar.ipc`.

### Send your first post-quantum transaction

```bash
bin/ksr-wallet send --dev dev --to 0xRecipientAddress --value 1.5ksr
```

### From a dapp (ethers v6 + Ksarovar Wallet)

```js
const provider = new ethers.BrowserProvider(window.ksarovar);   // or window.ethereum / EIP-6963
const signer = await provider.getSigner();                        // approval window in the wallet
const tx = await signer.sendTransaction({ to, value: ethers.parseEther('1') });
await tx.wait();                                                  // a type 0x10, ML-DSA-44 signed transaction
```

### Deploy a contract

```bash
(cd contracts && HOME=../.toolchain/home ../bin/forge build)
bin/ksr-wallet deploy --dev dev --artifact contracts/out/KsarovarGuestbook.sol/KsarovarGuestbook.json
```

---

## Repository layout

```
ksarovar/
├── execution/geth/        Ksarovar fork of go-ethereum v1.17.11 (plain source copy, no git)
├── patches/               the complete Ksarovar diff against upstream (scripts/make-patch.sh)
├── bin/                   ksarovar, Prysm (beacon-chain, validator, prysmctl), ksarovar-beacon/-validator/
│                          -prysmctl/-valkeys (ML-DSA validators, Phase 3b), forge/cast, tools
├── tools/                 Go tools: ksr-keygen, ksr-genesis, ksr-check, ksr-p2pkeys, ksr-wallet (CLI),
│                          (send, deploy, send-blob), ksr-attsim (Phase 3 cost model), internal/pqkeystore, internal/netcfg,
│                          internal/pqvalidator (Phase 3 validator signatures),
│                          internal/hbsig, internal/hashonion (Phase 3c prototypes) (+ tests)
├── configs/network/       values.env (single source of truth), allocations.json
├── configs/validators/    public validator data: deposit_data.json, accounts.json, assignments,
│                          deposits/<set>.json (validators added after genesis)
├── configs/generated/     generated EL genesis, CL config + genesis state, p2p peer table
├── secrets/               private keys, mnemonics, passwords, JWT (mode 0700, never share)
├── network/nodeN/         runtime data and logs (el/, cl/, vc/, logs/)
├── devnets/phase3b/       a whole second network (KSR_PROFILE): ML-DSA validators, own ports
├── devnets/phase4b/       a network with post-quantum blobs (2 full, 2 sampling nodes), own ports
├── contracts/             Solidity: guestbook example, KsarovarSignatures (ML-DSA verify library),
│                          KsarovarDepositContract (ML-DSA validators, Phase 3b), Foundry tests
├── tests/e2e/             end-to-end scripts against the running network
├── deploy/                systemd units, Docker (deploy/docker), nginx RPC proxy, per-server settings example
├── docs/guides/           step-by-step guides
├── docs/                  post-quantum design, wallet, architecture, operations, tokenomics, security, test report
└── .toolchain/            pinned Go toolchain, module/build caches (project-local)
```

---

## Documentation

**Guides** (simple, step by step):

* [01 – Local setup](docs/guides/01-local-setup.md): the whole network on one computer
* [02 – Production setup](docs/guides/02-production-setup.md): several servers, systemd, firewall, public RPC (not yet tested on real servers)
* [Docker](deploy/docker/README.md): the node image, 4 validator nodes on one machine (`compose.yml`), or one node per server (`compose.node.yml`)
* Validator kit (`validator-deployment`, a separate package): outside operators verify the network, make keys locally, join and stake with the official node image
* [03 – Add a validator](docs/guides/03-add-validator.md): stake 32 KSR and add validators to a running network
* [04 – Add a node](docs/guides/04-add-node.md): add a node to a running network
* [05 – Operations and troubleshooting](docs/guides/05-operations-and-troubleshooting.md): daily checks, restart rules, backups, common problems
* [06 – Wallet](docs/guides/06-wallet.md): install Ksarovar Wallet, create or import a wallet, send KSR, use dapps

**Reference:**

* [POST-QUANTUM.md](docs/POST-QUANTUM.md): why and how Ksarovar uses ML-DSA-44: research and sources, transaction format, fork rules, gas, precompiles, what is still classical, roadmap
* [WALLET.md](docs/WALLET.md): Ksarovar Wallet (separate repository) from the chain's side: formats, security model, dapp provider API, tests
* [ARCHITECTURE.md](docs/ARCHITECTURE.md): components, the execution/consensus genesis correspondence, every Geth modification and why
* [OPERATIONS.md](docs/OPERATIONS.md): every script and flag: build, keys, genesis, running nodes, validator management, multi-server building blocks, wallets and tooling
* [TOKENOMICS.md](docs/TOKENOMICS.md): supply accounting, fees, staking, rewards and penalties, and the open decisions
* [SECURITY.md](docs/SECURITY.md): key management, RPC exposure, isolation, and the production checklist
* [TEST-REPORT.md](docs/TEST-REPORT.md): what was tested, how, and the results
* [AUDIT-REPORT.md](docs/AUDIT-REPORT.md): end-to-end audit of 2026-12-24: findings, fixes, open items and owner actions

---

## Status

Ksarovar is a **working local devnet**: post-quantum transactions, contracts,
the browser wallet, validator deposits and finality have all been tested end
to end ([TEST-REPORT.md](docs/TEST-REPORT.md)). **It is not production-ready
yet.** Before a public launch, the items in [SECURITY.md](docs/SECURITY.md)
must be completed: an external audit of the node changes and the wallet, gas
re-benchmarks on production hardware, multi-machine deployment, and economic
approval. Validator signatures are ML-DSA-44 on a Phase 3b network, and
blobs use hash-based commitments on networks that turn them on (Phase 4);
neither is audited yet. See the roadmap above.
