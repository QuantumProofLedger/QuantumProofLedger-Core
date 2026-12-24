---
id: roadmap
title: Roadmap
description: What is done, what comes next for Ksarovar's post-quantum security, and how it relates to Ethereum's plans.
---

# Roadmap

```mermaid
flowchart LR
    P1["✅ Phase 1<br/>Post-quantum accounts<br/>and transactions"] --> P1b["Phase 1b<br/>Hardening done;<br/>audit, public testnet"]
    P1 --> P2["✅ Phase 2<br/>Post-quantum<br/>networking"]
    P1b --> P3["✅ Phase 3a/3b<br/>Post-quantum<br/>validator signatures<br/>3c prototype"]
    P3 --> P4["✅ Phase 4<br/>Blobs without KZG"]
    style P1 fill:#05241d,stroke:#00ffb0,color:#e8f6f3
    style P2 fill:#05241d,stroke:#00ffb0,color:#e8f6f3
    style P3 fill:#05241d,stroke:#00ffb0,color:#e8f6f3
    style P4 fill:#05241d,stroke:#00ffb0,color:#e8f6f3
    style P1b fill:#251d07,stroke:#ffc857,color:#fff3d6
```

| Phase | Content | Status |
|---|---|---|
| **1** | ML-DSA-44 transactions and addresses; ECDSA rejected; ML-DSA-44/65/87 precompiles; post-quantum keystores; CLI and browser wallets (Ksarovar Wallet 1.0: recovery phrase, several accounts); client-only block explorer; contract-based test faucet; developer documentation; whitepaper | **Done** |
| **1b** | Hardening and public testnet: external audit of the node changes, wallet and contracts, then a bug bounty; re-benchmark gas on production hardware; multi-server, long-running and failure testing; public testnet with RPC, explorer and faucet; client version bump (go-ethereum, Prysm, `ksr0.2.0`); final token economics | **In progress.** Done: recovery after the whole network was stopped, the consensus client's test suite on ML-DSA sizes (with the bugs it found fixed), refusal of weak validator keys, version `ksr0.2.0`, [Docker deployment](nodes/docker.md), and a [kit for outside validators](nodes/join-as-validator.md) (tested on one machine). Open: audit and bug bounty, gas benchmarks, multi-server and long-running tests, public testnet, token economics |
| **2** | Post-quantum networking. **2a, hybrid key exchange:** the execution layer's RLPx handshake combines secp256k1 with ML-KEM-768 and refuses peers without it; beacon nodes connect over QUIC, whose TLS 1.3 key exchange is X25519 + ML-KEM-768. **2b, node identities:** nodes prove an ML-DSA-44 key on both layers, configured peers are pinned to theirs, and beacon nodes refuse classical connections | **Done** (not yet audited) |
| **3** | Post-quantum validator signatures replacing BLS12-381. **3a, design and code:** ML-DSA-44 validator keys derived from the validator mnemonic, signatures under their own context (`ksarovar/cl/v1`), code in the tools and the consensus client, and a bandwidth model showing that ML-DSA (which does not aggregate) fits networks up to about 10,000 validators. **3b:** every validator signature is ML-DSA-44 in the beacon node and validator client (each signature carries the validator's ID; aggregates are lists of them), a new deposit contract, new validator keys and keystores, and a new network (`devnets/phase3b`). **3c:** aggregation for large validator sets, following Ethereum's "Lean consensus" work: research prototypes of a hash-based signature, hash-onion RANDAO and a cost model | **3a, 3b done** (re-genesis; not yet audited); **3c prototype** |
| **4** | Data availability without KZG. **4a:** post-quantum blob transactions (type `0x11`, signed with ML-DSA-44) whose data is committed with SHA-256 Merkle trees instead of KZG. **4b:** commitments that a node holding a single piece of the data can check, nodes that keep only part of the data, and fraud proofs from the nodes that keep all of it | **Done** (devnets `phase4a`, `phase4b`; not yet audited). A network turns blobs on in its genesis; the default network has none |

## Developer tooling

Possible improvements, not yet scheduled:

* typed structured-data signing (an EIP-712 equivalent) in the wallet;
* access lists in wallet-built transactions;
* packaged signing libraries for JavaScript and other languages (a minimal JavaScript signer is documented in [Sign transactions in JavaScript](dapps/sign-transactions-js.md));
* a cross-wallet standard for deriving ML-DSA keys from recovery phrases;
* Firefox support for the wallet.

## Relation to Ethereum

Ksarovar follows Ethereum's drafts where they exist:

* the precompile interface is [EIP-8355](https://eips.ethereum.org/EIPS/eip-8355);
* the "new transaction type per signature algorithm" approach matches what is
  discussed around [EIP-7932](https://eips.ethereum.org/EIPS/eip-7932).

If Ethereum standardises a different post-quantum transaction format,
Ksarovar can add it as another transaction type behind a new fork. The
versioned context string (`ksarovar/tx/v1`) keeps formats unambiguous.
