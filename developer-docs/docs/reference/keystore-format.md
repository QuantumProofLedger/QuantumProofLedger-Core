---
id: keystore-format
title: Keystore format
description: The ksarovar-pq-keystore v1 file format - scrypt and AES-256-GCM with the address bound into the authenticated data.
---

# Keystore format (`ksarovar-pq-keystore` v1)

Ksarovar keys are stored in an encrypted JSON file. The format is similar in
spirit to Ethereum's V3 keystore, with three changes: it holds an **ML-DSA-44
seed**, it uses **AES-256-GCM** (authenticated encryption, 128-bit margin
against Grover's algorithm), and the header is **bound to the ciphertext**,
so editing it makes decryption fail.

Written and read by `ksr-keygen`, `ksr-wallet new` and the Ksarovar Wallet
(*Download keystore* / *Import → Keystore file*).

## Example

```json
{
  "version": 1,
  "kind": "ksarovar-pq-keystore",
  "algorithm": "ML-DSA-44",
  "address": "0xb69ab0183b8b8f78d4766bdf2dfab33b88e1664d",
  "id": "5b0e8f43-1c39-4d2e-9a8f-0c4a2d6e7b11",
  "crypto": {
    "kdf": "scrypt",
    "kdfparams": {
      "n": 262144,
      "r": 8,
      "p": 1,
      "dklen": 32,
      "salt": "<64 hex characters>"
    },
    "cipher": "aes-256-gcm",
    "cipherparams": { "nonce": "<24 hex characters>" },
    "ciphertext": "<96 hex characters>"
  }
}
```

## Fields

| Field | Value |
|---|---|
| `version` | `1` |
| `kind` | `"ksarovar-pq-keystore"` |
| `algorithm` | `"ML-DSA-44"` |
| `address` | the account address, `keccak256(publicKey)[12:]` |
| `id` | random UUID (informational) |
| `crypto.kdf` | `"scrypt"` |
| `crypto.kdfparams` | `n` = 2¹⁸ (262,144) by default, `r` = 8, `p` = 1, `dklen` = 32, `salt` = 32 random bytes (hex) |
| `crypto.cipher` | `"aes-256-gcm"` |
| `crypto.cipherparams.nonce` | 12 random bytes (hex) |
| `crypto.ciphertext` | AES-256-GCM encryption of the 32-byte seed, followed by the 16-byte tag (hex, 48 bytes) |

## Encryption

```text
key        = scrypt(password, salt, N, r = 8, p, dkLen = 32)
aad        = "ksarovar-pq-keystore/1|ML-DSA-44|" + lowercase(address with 0x)
ciphertext = AES-256-GCM.Seal(key, nonce, plaintext = seed, additionalData = aad)
```

## Decryption

A reader must:

1. check `kind`, `version`, `algorithm`, `kdf = scrypt`, `cipher = aes-256-gcm`,
   `dklen = 32` and `r = 8`;
2. derive the key with scrypt and open the ciphertext with the same `aad`;
   any change to the address or the ciphertext makes this fail;
3. derive the key pair from the seed and check that its address equals
   `address`.

## Notes

* The file contains only the 32-byte seed. The public key is derived from it.
* Keep the file *and* the password. Either one alone cannot recover the key,
  but the file alone allows offline password guessing; scrypt with N = 2¹⁸
  makes each guess expensive. Use a long password.
* Ethereum V3 keystores (secp256k1) cannot be imported. They contain a
  different kind of key.
