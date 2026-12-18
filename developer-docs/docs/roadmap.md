---
id: roadmap
title: Roadmap
description: What is done, what comes next for Ksarovar's post-quantum security, and how it relates to Ethereum's plans.
---

# Roadmap

```mermaid
flowchart LR
    P1["✅ Phase 1<br/>Post-quantum accounts<br/>and transactions"] --> P1b["Phase 1b<br/>Audit, hardening,<br/>public testnet"]
    P1 --> P2["✅ Phase 2<br/>Post-quantum<br/>networking"]
    P1b --> P3["✅ Phase 3a/3b<br/>Post-quantum<br/>validator signatures<br/>3c prototype"]
    P3 --> P4["Phase 4<br/>Data availability<br/>without KZG"]
    style P1 fill:#dcf5e3,stroke:#1a7f37,color:#000
    style P2 fill:#dcf5e3,stroke:#1a7f37,color:#000
    style P3 fill:#dcf5e3,stroke:#1a7f37,color:#000
```

| Phase | Content | Status |
|---|---|---|
| **1** | ML-DSA-44 transactions and addresses; ECDSA rejected; ML-DSA-44/65/87 precompiles; post-quantum keystores; CLI and browser wallets (Ksarovar Wallet 1.0: recovery phrase, several accounts); client-only block explorer; contract-based test faucet; developer documentation; whitepaper | **Done** |
| **1b** | Hardening and public testnet: external audit of the node changes, wallet and contracts, then a bug bounty; re-benchmark gas on production hardware; multi-server, long-running and failure testing; public testnet with RPC, explorer and faucet; client version bump (go-ethereum, Prysm, `ksr0.2.0`); final token economics | Next |
| **2** | Post-quantum networking. **2a, hybrid key exchange:** the execution layer's RLPx handshake combines secp256k1 with ML-KEM-768 and refuses peers without it; beacon nodes connect over QUIC, whose TLS 1.3 key exchange is X25519 + ML-KEM-768. **2b, node identities:** nodes prove an ML-DSA-44 key on both layers, configured peers are pinned to theirs, and beacon nodes refuse classical connections | **Done** (not yet audited) |
| **3** | Post-quantum validator signatures replacing BLS12-381. **3a, design and code:** ML-DSA-44 validator keys derived from the validator mnemonic, signatures under their own context (`ksarovar/cl/v1`), code in the tools and the consensus client, and a bandwidth model showing that ML-DSA (which does not aggregate) fits networks up to about 10,000 validators. **3b:** every validator signature is ML-DSA-44 in the beacon node and validator client (each signature carries the validator's ID; aggregates are lists of them), a new deposit contract, new validator keys and keystores, and a new network (`devnets/phase3b`). **3c:** aggregation for large validator sets, following Ethereum's "Lean consensus" work: research prototypes of a hash-based signature, hash-onion RANDAO and a cost model | **3a, 3b done** (re-genesis; not yet audited); **3c prototype** |
| **4** | Data availability without KZG commitments (hash-based), then re-enable blob transactions in a post-quantum form | Research |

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
