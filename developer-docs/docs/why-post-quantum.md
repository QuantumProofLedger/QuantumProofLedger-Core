---
id: why-post-quantum
title: Why post-quantum
description: The quantum threat to ECDSA accounts, why ML-DSA-44 was chosen, and what Ksarovar protects today.
---

# Why post-quantum

## The threat to ECDSA accounts

On Ethereum and every standard EVM chain, an account's security rests on
**ECDSA over secp256k1**. A large enough quantum computer running
**Shor's algorithm** can compute an ECDSA private key from its public key.

Every account that has ever sent a transaction has revealed its public key: it
can be recovered from any signature. Once such machines exist, those accounts
can be emptied with forged transactions. A signature scheme cannot be swapped
in after the fact for funds that are already exposed: the fix has to be in
place *before* the attack is possible.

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

**What quantum computers do not break (much).** Hash functions such as
Keccak-256 and SHA-256, and symmetric ciphers such as AES, lose at most about
half of their security bits to Grover's algorithm. Keccak-256 and AES-256 keep
a comfortable margin, so addresses, the state trie and Ksarovar's keystores
(AES-256-GCM) stay strong.

## Why a new chain is the right place

Migrating a live chain is hard: every existing account has to move to new
keys, and accounts whose owners never move stay exposed forever. Ethereum has
several drafts for post-quantum transactions, but none was scheduled for a
fork at the time of writing.

Ksarovar is post-quantum **from genesis**. It has no ECDSA accounts, so there
is nothing to migrate, ever.

## Why ML-DSA-44

| Option | Public key + signature | Verdict |
|---|---|---|
| **ML-DSA-44** (FIPS 204, NIST level 2) | 1,312 + 2,420 = 3,732 bytes | **Chosen.** Final NIST standard, in the Go standard library (`crypto/mldsa`), fast verification, no fragile floating-point sampling, matches the Ethereum precompile draft EIP-8355. |
| ML-DSA-65 / ML-DSA-87 (levels 3 / 5) | 1,952 + 3,309 / 2,592 + 4,627 | Larger and slower. Available to contracts as precompiles `0x13` and `0x14`. |
| Falcon-512 (FN-DSA) | 897 + ~666 | Much smaller, but not yet a final standard, and constant-time signing is notoriously hard. |
| SLH-DSA (FIPS 205) | 32 + 7,856 (smallest) | Very conservative (hash-based only), but signatures are 2–4× larger and signing is slow. |
| XMSS / hash-based one-time schemes | small key, ~2–3 KB | Stateful: reusing a one-time key breaks security, which is dangerous for wallets restored from backups. |

Ksarovar uses the implementation in **Go's standard library**. There is no
third-party or home-made cryptography in the signing path.

## What is protected today

Ksarovar's first phase protects what holds the value: **accounts and
transactions**. Validator and network-layer cryptography follow Ethereum's own
post-quantum roadmap.

```mermaid
flowchart TB
    subgraph NOW["✅ Post-quantum today"]
        direction LR
        T["Account keys and<br/>transaction signatures"]
        P["On-chain signature<br/>verification (0x12–0x14)"]
        K["Keystores<br/>(AES-256-GCM)"]
        M["Wallet message<br/>signatures"]
        L["Links between nodes: key exchange<br/>and identities (phase 2)"]
        V["Validator signatures<br/>ML-DSA-44 (phase 3b,<br/>new network)"]
        B["Blob data: hash-based<br/>commitments (phase 4)"]
        T ~~~ P ~~~ K ~~~ M ~~~ L ~~~ V ~~~ B
    end
    subgraph NEXT["🛠️ Roadmap"]
        direction LR
        R1b["Phase 1b: audit,<br/>public testnet"]
        R3["Phase 3c: aggregation for<br/>large validator sets<br/>(prototype)"]
    end
    NOW --> NEXT
    R1b --> R3
    style NOW fill:#dcf5e3,stroke:#1a7f37,color:#000
    style NEXT fill:#fff6e5,stroke:#b7791f,color:#000
```

| Still classical | Algorithm | Risk |
|---|---|---|
| Validator signatures (networks created before Phase 3b) | BLS12-381 | A quantum attacker could forge validator votes. Phase 3b replaces BLS with ML-DSA-44 in a new network; ML-DSA does not aggregate, so it is sized for thousands of validators (aggregation: Phase 3c, prototype). |
| Node discovery (execution layer) | secp256k1 | Switched off on Ksarovar nodes, which use a fixed peer list. With it on, a quantum attacker could forge node addresses, but not impersonate a configured peer. No funds at risk. |
| Engine API (between the two clients) | HMAC-SHA256 | Symmetric with a 256-bit secret: already quantum-safe. |

Details are on the [Roadmap](roadmap.md).

## Trade-offs, stated plainly

* **Bigger transactions.** A transfer is about 3.8 KB instead of about 110
  bytes. A 60M-gas block holds about 647 plain transfers.
* **More gas per transaction:** 92,712 for a transfer instead of 21,000. See
  [Gas and fees](concepts/gas-and-fees.md).
* **ECDSA wallets cannot sign.** MetaMask, hardware wallets, `cast send`,
  `forge create` and Hardhat deployments are replaced by the
  [Ksarovar Wallet](wallet/install-and-use.md) and
  [`ksr-wallet`](reference/ksr-wallet-cli.md). All of them can still read the chain.
* **No Ethereum blob (type 3) or EIP-7702 (type 4) transactions**, because both
  are ECDSA-signed formats. Blobs come as the post-quantum type `0x11`, on
  networks that turn them on.

## Further reading

* NIST FIPS 204 (ML-DSA): <https://csrc.nist.gov/pubs/fips/204/final>
* EIP-8355, ML-DSA verification precompiles: <https://eips.ethereum.org/EIPS/eip-8355>
* EIP-7932, secondary signature algorithms: <https://eips.ethereum.org/EIPS/eip-7932>
* EIP-8197, cryptographically agile transactions: <https://eips.ethereum.org/EIPS/eip-8197>
* Ethereum's post-quantum overview: <https://pq.ethereum.org/>
