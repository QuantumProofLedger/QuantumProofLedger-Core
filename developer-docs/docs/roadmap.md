---
id: roadmap
title: Roadmap
description: What is done, what comes next for Ksarovar's post-quantum security, and how it relates to Ethereum's plans.
---

# Roadmap

```mermaid
flowchart LR
    P1["✅ Phase 1<br/>Post-quantum accounts<br/>and transactions"] --> P1b["Phase 1b<br/>Audit, gas re-benchmark,<br/>multi-server testing"]
    P1b --> P2["Phase 2<br/>Hybrid post-quantum<br/>P2P handshakes"]
    P2 --> P3["Phase 3<br/>Post-quantum<br/>validator signatures"]
    P3 --> P4["Phase 4<br/>Data availability<br/>without KZG"]
    style P1 fill:#dcf5e3,stroke:#1a7f37,color:#000
```

| Phase | Content | Status |
|---|---|---|
| **1** | ML-DSA-44 transactions and addresses; ECDSA rejected; ML-DSA-44/65/87 precompiles; post-quantum keystores; CLI and browser wallets (Ksarovar Wallet 1.0: recovery phrase, several accounts); client-only block explorer; contract-based test faucet | **Done** |
| **1b** | External audit of the node changes and the wallet; re-benchmark gas on production hardware; multi-server, long-running and failure testing; client version bump | Open |
| **2** | Hybrid post-quantum P2P: X25519 + ML-KEM-768 key exchange, ML-DSA node identities, for both the execution (devp2p) and consensus (libp2p) layers | Open |
| **3** | Post-quantum validator signatures replacing BLS12-381, following Ethereum's "Lean consensus" work (hash-based signatures with aggregation) or a dedicated consensus-client fork | Open, large |
| **4** | Data availability without KZG commitments (hash-based), then re-enable blob transactions in a post-quantum form | Open |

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
