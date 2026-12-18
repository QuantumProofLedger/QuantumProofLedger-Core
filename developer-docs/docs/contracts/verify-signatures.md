---
id: verify-signatures
title: Verify signatures in contracts
description: Verify ML-DSA-44 signatures from Ksarovar accounts on chain with the 0x12 precompile and the KsarovarSignatures library.
---

# Verify signatures in contracts

On Ethereum, contracts authenticate off-chain signatures with `ecrecover`.
Ksarovar accounts do not have ECDSA keys, so contracts verify their
**ML-DSA-44** signatures with the **`0x12` precompile** instead.

Two things differ from `ecrecover`:

1. **The public key is an input.** A Ksarovar address is
   `keccak256(publicKey)[12:]`, and ML-DSA has no key recovery, so the caller
   passes the public key (1,312 bytes) with the signature (2,420 bytes).
2. **The contract checks the key against the address.** The library below
   does both checks in one call.

## The `KsarovarSignatures` library

```solidity
// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

library KsarovarSignatures {
    address internal constant VERIFY_MLDSA44 = address(0x12);
    uint256 internal constant PUBLIC_KEY_BYTES = 1312;
    uint256 internal constant SIGNATURE_BYTES = 2420;

    /// The Ksarovar address controlled by an ML-DSA-44 public key.
    function addressOf(bytes memory publicKey) internal pure returns (address) {
        return address(uint160(uint256(keccak256(publicKey))));
    }

    /// Raw FIPS 204 verification with the empty context string.
    function verify(bytes memory publicKey, bytes memory signature, bytes memory message)
        internal view returns (bool)
    {
        if (publicKey.length != PUBLIC_KEY_BYTES || signature.length != SIGNATURE_BYTES) return false;
        (bool ok, bytes memory out) = VERIFY_MLDSA44.staticcall(abi.encodePacked(publicKey, signature, message));
        return ok && out.length == 32 && uint256(bytes32(out)) == 1;
    }

    /// The bytes the Ksarovar Wallet signs for ksr_signPersonalMessage(message).
    function personalMessage(bytes memory message) internal pure returns (bytes memory) {
        return abi.encodePacked("\x19Ksarovar Signed Message:\n", _decimal(message.length), message);
    }

    /// True if `signer` signed `message` with ksr_signPersonalMessage.
    function isValidPersonalSignature(
        address signer,
        bytes memory publicKey,
        bytes memory signature,
        bytes memory message
    ) internal view returns (bool) {
        return addressOf(publicKey) == signer && verify(publicKey, signature, personalMessage(message));
    }

    function _decimal(uint256 v) private pure returns (bytes memory) {
        if (v == 0) return "0";
        uint256 len = 0;
        for (uint256 t = v; t != 0; t /= 10) len++;
        bytes memory b = new bytes(len);
        while (v != 0) {
            b[--len] = bytes1(uint8(48 + (v % 10)));
            v /= 10;
        }
        return b;
    }
}
```

The Ksarovar source ships this library in `contracts/src/KsarovarSignatures.sol`,
with Foundry tests, plus a deployable `KsarovarSignatureVerifier` contract that
exposes the same functions for `eth_call`. It is also tested on a live network
with real wallet signatures.

## Example: an action authorised by a signature

A relayer submits an action on behalf of a user, who signed it in their
wallet. The message includes the contract address, the chain ID and a nonce,
so it cannot be replayed:

```solidity title="SignedVotes.sol"
// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {KsarovarSignatures} from "./KsarovarSignatures.sol";

/// A relayer submits votes that users signed in Ksarovar Wallet.
contract SignedVotes {
    mapping(address => uint256) public nonces;
    mapping(uint256 => uint256) public votes;

    function voteFor(address voter, uint256 proposal, bytes calldata publicKey, bytes calldata signature) external {
        bytes memory message = abi.encodePacked(
            "Vote for proposal ", _u(proposal),
            " on ", _addr(address(this)),
            " chain ", _u(block.chainid),
            " nonce ", _u(nonces[voter])
        );
        require(KsarovarSignatures.isValidPersonalSignature(voter, publicKey, signature, message), "bad signature");
        nonces[voter]++;
        votes[proposal]++;
    }

    /// Decimal text of a number.
    function _u(uint256 v) private pure returns (bytes memory b) {
        if (v == 0) return "0";
        uint256 len;
        for (uint256 t = v; t != 0; t /= 10) len++;
        b = new bytes(len);
        for (; v != 0; v /= 10) b[--len] = bytes1(uint8(48 + (v % 10)));
    }

    /// "0x" + 40 lower-case hex digits.
    function _addr(address a) private pure returns (bytes memory b) {
        bytes16 hexDigits = "0123456789abcdef";
        b = new bytes(42);
        b[0] = "0";
        b[1] = "x";
        uint160 x = uint160(a);
        for (uint256 i = 41; i > 1; i--) {
            b[i] = hexDigits[x & 0xf];
            x >>= 4;
        }
    }
}
```

In the dapp, the user signs the same text:

```js
const text = `Vote for proposal ${id} on ${contractAddress.toLowerCase()} chain 8897 nonce ${nonce}`;
const s = await provider.request({ method: 'ksr_signPersonalMessage', params: [text] });
await contract.voteFor(s.address, id, s.publicKey, s.signature);
```

:::tip Human-readable messages
The wallet shows the message text to the user before signing. Readable
messages let users see what they authorise. There is no EIP-712 typed-data
equivalent yet, so put the important fields in the text.
:::

## Using the precompile directly

```solidity
(bool ok, bytes memory out) = address(0x12).staticcall(abi.encodePacked(publicKey, signature, message));
bool valid = ok && out.length == 32 && uint256(bytes32(out)) == 1;
```

| | |
|---|---|
| Input | `publicKey (1,312 B) ‖ signature (2,420 B) ‖ message (any length)` |
| Output | 32 bytes: `…01` valid, `…00` invalid |
| Context | empty FIPS 204 context string |
| Reverts | never: malformed input returns zero |
| Gas | 12,000 + 6 per 32-byte word of message |

ML-DSA-65 (`0x13`) and ML-DSA-87 (`0x14`) are available with the same
interface for applications that want a higher security level, for example
keys held by a bridge or multisig. See [Precompiles](../reference/precompiles.md).

## Gas cost of a verification

Measured on a Ksarovar devnet: the `voteFor` transaction above, carrying one
signature, used **244,372 gas** in total. Where it goes:

| Part | Gas |
|---|---|
| Transaction base + [post-quantum surcharge](../concepts/gas-and-fees.md) of the *sender's* own signature | 21,000 + 71,712 |
| Calldata: the user's public key and signature (3,732 bytes) plus ABI encoding | ~150,000 |
| `0x12` precompile | 12,000 + 6 per message word |
| Hashing, memory, storage writes | the rest |

Calldata dominates. Transactions that carry a lot of data and do little
computation pay Ethereum's [EIP-7623](https://eips.ethereum.org/EIPS/eip-7623)
calldata floor of 10 gas per calldata token (about 40 gas per non-zero byte).
Budget about **250,000 gas** for a transaction that submits one ML-DSA-44
signature. Each additional signature in the same transaction adds a similar
calldata cost.

## Testing in Foundry

The precompile does not exist in Foundry's local EVM. Stub it with
`vm.etch` or `vm.mockCall` in unit tests, and test real signatures against a
Ksarovar node (for example with `eth_call` to a deployed
`KsarovarSignatureVerifier`):

```solidity
vm.mockCall(address(0x12), bytes(""), abi.encode(uint256(1)));   // every verification succeeds
```
