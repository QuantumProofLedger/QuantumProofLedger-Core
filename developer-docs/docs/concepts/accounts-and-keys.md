---
id: accounts-and-keys
title: Accounts and keys
description: How Ksarovar accounts are derived from ML-DSA-44 keys, what to back up, and how keys are stored.
---

# Accounts and keys

## The key

A Ksarovar account key is an **ML-DSA-44** key pair (NIST FIPS 204, security
level 2).

| | Size | Notes |
|---|---|---|
| **Seed** (private key) | 32 bytes | The FIPS 204 seed ξ. The full key pair is derived from it deterministically. **The seed is the private key**: back it up like one. |
| Public key | 1,312 bytes | Published in every transaction the account sends. |
| Signature | 2,420 bytes | Hedged (randomised) signing: signing the same data twice gives two different, equally valid signatures. |

Wallets show the seed as 64 hexadecimal characters, for example
`0x3f1c…` (32 bytes). There is no mnemonic (BIP-39) or HD derivation yet.

## The address

```text
address = keccak256(publicKey)[12:]        // the last 20 bytes of the hash
```

The address has the **same 20-byte format** as an Ethereum address, so
contracts, ABIs, `address` types, checksums (EIP-55) and every indexing tool
work unchanged.

Because the address is a hash of the public key, an address alone does not
reveal the key. A transaction must therefore **carry the public key**, and the
node checks that it hashes to the sender. There is no "recover the signer
from the signature" step as with ECDSA.

```mermaid
flowchart LR
    S["Seed<br/>32 bytes"] -->|"FIPS 204<br/>key generation"| PK["Public key<br/>1,312 bytes"]
    S --> SK["Signing key"]
    PK -->|"keccak256, last 20 bytes"| A["Address<br/>0x… (20 bytes)"]
    SK -->|"ML-DSA-44 sign"| SIG["Signature<br/>2,420 bytes"]
```

:::note Collision margin
Finding two keys with the same 20-byte address costs about 2⁸⁰ hash
operations classically, and about 2⁵³ with a quantum collision algorithm
that needs an impractical amount of memory. This is the same margin as
Ethereum's addresses.
:::

## Signing domains

The same key signs two kinds of data, kept apart by a FIPS 204 **context
string**, which is mixed into the signature itself:

| Use | FIPS 204 context | Signed bytes |
|---|---|---|
| Transactions | `"ksarovar/tx/v1"` | the transaction signing hash ([details](transactions.md)) |
| Messages for dapps (`ksr_signPersonalMessage`) | empty | `"\x19Ksarovar Signed Message:\n" + decimal length + message` |

A signature made in one domain never verifies in the other. A website cannot
trick a user into signing a transaction by presenting it as a "message", and
a signed message can never be submitted as a transaction. On Ethereum this
separation is only a prefix convention; on Ksarovar it is cryptographic.

## Storing keys

Keys are stored encrypted in the **`ksarovar-pq-keystore`** format (version 1):
scrypt (N = 2¹⁸) and **AES-256-GCM**, with the address bound into the
authenticated data. AES-256 keeps a 128-bit margin against Grover's algorithm;
the AES-128 of Ethereum's V3 keystores does not. See
[Keystore format](../reference/keystore-format.md).

The node tools (`ksr-keygen`), the CLI (`ksr-wallet new`) and the browser
wallet's *Download keystore* all write the same format and read each other's
files.

## Creating an account

| Tool | How |
|---|---|
| Browser | [Ksarovar Wallet](../wallet/install-and-use.md) → **Create a new account** |
| Command line | `bin/ksr-wallet new --keystore my-key.json --password-file pw.txt` |

## Good practice

* Write the seed down on paper and keep it offline. Anyone with the seed
  controls the account.
* Keep the keystore file *and* its password; either alone is useless.
* There is no hardware-wallet support yet: no hardware wallet implements
  ML-DSA today.
* Ethereum private keys and mnemonics **cannot** be imported: they are
  secp256k1 keys, and Ksarovar does not accept them.
