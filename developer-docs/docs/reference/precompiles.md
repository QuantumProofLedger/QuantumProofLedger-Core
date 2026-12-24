---
id: precompiles
title: Precompiles
description: Ksarovar's ML-DSA-44/65/87 verification precompiles at 0x12-0x14, their input format and gas cost.
---

# Precompiles

Ksarovar has every precompile of Ethereum's Osaka fork (including
`ecrecover` at `0x01`) plus three **ML-DSA signature verification**
precompiles. They follow the interface of the Ethereum draft
[EIP-8355](https://eips.ethereum.org/EIPS/eip-8355).

| Address | Name | Scheme | Public key | Signature | Gas |
|---|---|---|---|---|---|
| `0x0000…0012` | `VERIFY_MLDSA44` | ML-DSA-44 (NIST level 2) | 1,312 B | 2,420 B | 12,000 + 6 × ⌈len(msg) / 32⌉ |
| `0x0000…0013` | `VERIFY_MLDSA65` | ML-DSA-65 (NIST level 3) | 1,952 B | 3,309 B | 18,000 + 6 × ⌈len(msg) / 32⌉ |
| `0x0000…0014` | `VERIFY_MLDSA87` | ML-DSA-87 (NIST level 5) | 2,592 B | 4,627 B | 27,000 + 6 × ⌈len(msg) / 32⌉ |

Ksarovar account keys are ML-DSA-44, so `0x12` is the one that verifies
signatures from Ksarovar wallets. `0x13` and `0x14` are for applications that
manage their own keys at a higher security level.

## Interface

```text
input  = publicKey ‖ signature ‖ message
output = 32 bytes: 0x…0001 if valid, 0x…0000 otherwise
```

* The public key and signature have the fixed lengths in the table. The
  message is **all remaining bytes**, of any length (including zero).
* Verification is FIPS 204 ML-DSA (the "pure" variant, not HashML-DSA) with
  an **empty context string**.
* The precompile **never reverts** on bad input: a short input, a malformed
  key or a wrong signature all return zero. It fails only if the call runs out
  of gas.

## Calling it

From Solidity:

```solidity
(bool ok, bytes memory out) = address(0x12).staticcall(abi.encodePacked(publicKey, signature, message));
bool valid = ok && out.length == 32 && uint256(bytes32(out)) == 1;
```

Check the key lengths before the call (the `KsarovarSignatures` library
does), or a short key could shift bytes from the signature into the message.

Directly with JSON-RPC (no contract needed):

```bash
curl -s -H 'content-type: application/json' --data '{"jsonrpc":"2.0","id":1,"method":"eth_call",
  "params":[{"to":"0x0000000000000000000000000000000000000012","data":"0x<publicKey><signature><message>"},"latest"]}' \
  http://127.0.0.1:8545
# "result": "0x0000000000000000000000000000000000000000000000000000000000000001"
```

The Ksarovar Wallet returns `precompileInput` (key ‖ signature ‖ signed bytes)
from `ksr_signPersonalMessage`, ready to pass as `data`.

## Relation to transaction signatures

The precompiles verify with the **empty** context. Transaction signatures use
the context `ksarovar/tx/v1`, so a transaction signature does not verify in
the precompile, and a message signature can never authorise a transaction.
This separation is deliberate.

## Pricing

The gas prices were measured, not copied: verification benchmarks were
compared with `ecrecover` (3,000 gas) to give the same gas per unit of CPU
time, using the slower of two CPU architectures, and rounded up. EIP-8355
proposes lower prices (6,500 / 9,000 / 13,500) that assume optimised
implementations. Prices will be re-measured on production hardware before a
public launch.

## Not available

* `0x0a` point evaluation (KZG) exists, as in Osaka, but it has no practical
  use on Ksarovar: blobs are committed with hash-based commitments, not KZG,
  and Ethereum's KZG blob transactions cannot be sent.
* There is no ML-DSA *key recovery*: the scheme does not support it. The
  public key is always an input.
