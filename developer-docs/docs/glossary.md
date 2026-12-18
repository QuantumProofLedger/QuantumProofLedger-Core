---
id: glossary
title: Glossary
description: Terms used in the Ksarovar documentation.
---

# Glossary

### Context string (FIPS 204)

A short byte string mixed into an ML-DSA signature. A signature made with one context does not verify with another. Ksarovar uses `ksarovar/tx/v1` for transactions and the empty context for messages.

### ECDSA / secp256k1

The elliptic-curve signature scheme used by Ethereum accounts. Breakable by a large quantum computer running Shor's algorithm. Not accepted for Ksarovar transactions.

### EIP-1193

The standard JavaScript interface between a web page and a wallet (`provider.request({ method, params })`).

### EIP-6963

A standard that lets several wallets announce themselves to a page at the same time, instead of competing for `window.ethereum`.

### EIP-7623

An Ethereum rule (active on Ksarovar) that sets a minimum gas price per calldata byte for data-heavy transactions.

### EIP-8355

An Ethereum draft that defines ML-DSA verification precompiles. Ksarovar's `0x12`–`0x14` precompiles use its interface.

### FIPS 204

The NIST standard that defines ML-DSA, published in 2024.

### Grover's algorithm

A quantum search algorithm that roughly halves the security level of hash functions and symmetric ciphers. Keccak-256 and AES-256 keep a large margin.

### Hedged signing

ML-DSA signing that mixes in fresh randomness. Signing the same data twice gives different valid signatures.

### KSR

Ksarovar's native currency, 18 decimals.

### ML-DSA (Module-Lattice-Based Digital Signature Algorithm)

The post-quantum signature scheme standardised in FIPS 204, derived from CRYSTALS-Dilithium. Comes in three sizes: ML-DSA-44, -65 and -87 (NIST security levels 2, 3 and 5). Ksarovar accounts use ML-DSA-44.

### Post-quantum surcharge (`PQTxAuthGas`)

The 71,712 gas every Ksarovar transaction pays on top of Ethereum's intrinsic gas: 12,000 for verification plus 16 per byte of public key and signature.

### Precompile

A built-in contract at a fixed low address, implemented natively by the node. Ksarovar adds ML-DSA verification at `0x12`, `0x13` and `0x14`.

### Recovery phrase

24 words (BIP-39 English word list, 256 bits of entropy) from which Ksarovar Wallet derives all its accounts. Ksarovar-specific: the same words give different accounts in Ethereum wallets. See [Recovery phrases](concepts/accounts-and-keys.md#recovery-phrases).

### Seed

The 32-byte secret from which an ML-DSA-44 key pair is derived. It is the private key of a Ksarovar account.

### Shor's algorithm

A quantum algorithm that breaks RSA and elliptic-curve cryptography, including ECDSA and BLS, given a large enough quantum computer.

### Type `0x10` transaction

Ksarovar's only valid transaction type: an EIP-1559-style transaction carrying an ML-DSA-44 public key and signature instead of `v, r, s`.
