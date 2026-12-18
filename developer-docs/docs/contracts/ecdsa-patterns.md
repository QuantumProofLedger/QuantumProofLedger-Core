---
id: ecdsa-patterns
title: ECDSA patterns and how to replace them
sidebar_label: Replacing ECDSA patterns
description: How permit, EIP-712, meta-transactions, multisigs and account abstraction translate to Ksarovar's post-quantum accounts.
---

# ECDSA patterns and how to replace them

Contracts that only use `msg.sender` work on Ksarovar unchanged, and that
covers most contracts. This page is about contracts that **authenticate an
off-chain signature**, which on Ethereum always means `ecrecover`.

On Ksarovar, `ecrecover` still exists and returns the same results, but **no
Ksarovar account can produce an ECDSA signature**. Code that expects one
compiles and deploys, and then nobody can use the signature path.

## Quick reference

| Ethereum pattern | Status on Ksarovar | Replacement |
|---|---|---|
| `msg.sender` checks, `Ownable`, `AccessControl` | ✔ unchanged | – |
| ERC-20, ERC-721, ERC-1155 (without `permit`) | ✔ unchanged | – |
| `ecrecover`, OpenZeppelin `ECDSA.recover` | ✘ unusable for Ksarovar accounts | [`KsarovarSignatures.isValidPersonalSignature`](verify-signatures.md) |
| ERC-2612 `permit` | ✘ | `approve` + action in two transactions, or a post-quantum permit (below) |
| EIP-712 typed data (`eth_signTypedData_v4`) | ✘ wallet returns `4200` | human-readable message with `ksr_signPersonalMessage` |
| Permit2, gasless approvals | ✘ | post-quantum permit, or plain `approve` |
| Meta-transactions (ERC-2771 forwarders) | ✘ forwarder uses `ecrecover` | a forwarder that verifies with `KsarovarSignatures` |
| Safe and other multisigs with EOA owner signatures | ✘ owners cannot sign | owners approve on chain (`approveHash`-style), or a multisig that verifies ML-DSA |
| ERC-1271 `isValidSignature` | ✔ the interface is algorithm-neutral | implement it with `KsarovarSignatures` |
| ERC-4337 accounts with an ECDSA validator | ✘ | a validator that calls `0x12`; ERC-4337 infrastructure is not deployed on Ksarovar yet |
| EIP-7702 delegation | ✘ type 4 is disabled | – |
| Merkle airdrops, commit-reveal, oracles reading `msg.sender` | ✔ unchanged | – |

## Approvals without `permit`

The simplest replacement is two ordinary transactions: the user calls
`approve`, then the action. Both are signed by the wallet with ML-DSA-44.

```js
await (await token.connect(signer).approve(spender, amount)).wait();
await (await vault.connect(signer).deposit(amount)).wait();
```

## A post-quantum permit

If you need single-transaction approvals, verify an ML-DSA signature instead
of an ECDSA one. Bind the message to the token, spender, amount, nonce,
deadline and chain. This snippet goes inside an ERC-20 contract that provides
`_approve` (OpenZeppelin's `ERC20` does) and a
`mapping(address => uint256) public nonces`:

```solidity
import {KsarovarSignatures} from "./KsarovarSignatures.sol";

function permitPQ(
    address owner, address spender, uint256 value, uint256 deadline,
    bytes calldata publicKey, bytes calldata signature
) external {
    require(block.timestamp <= deadline, "expired");
    bytes memory message = abi.encodePacked(
        "Permit ", _addr(spender), " to spend ", _u(value),
        " of ", _addr(address(this)),
        " nonce ", _u(nonces[owner]++),
        " deadline ", _u(deadline),
        " chain ", _u(block.chainid)
    );
    require(KsarovarSignatures.isValidPersonalSignature(owner, publicKey, signature, message), "bad signature");
    _approve(owner, spender, value);
}
```

The `_u` (decimal) and `_addr` (lower-case hex) helpers are shown in the
[`SignedVotes` example](verify-signatures.md#example-an-action-authorised-by-a-signature).
Keep in mind that submitting a signature costs about 150,000 gas of calldata
([details](verify-signatures.md#gas-cost-of-a-verification)), often more
than a separate `approve` transaction.

## ERC-1271 for contract accounts

ERC-1271 lets a contract say whether a signature is valid for it. The
interface does not assume ECDSA, so a contract account controlled by an
ML-DSA key can implement it. Because ML-DSA needs the public key, pack the key
and the signature into the `signature` argument:

```solidity
import {KsarovarSignatures} from "./KsarovarSignatures.sol";

contract PQAccount {
    address public immutable owner;          // a Ksarovar address
    bytes4 constant MAGIC = 0x1626ba7e;

    constructor(address owner_) { owner = owner_; }

    /// signature = publicKey (1,312 bytes) ‖ ML-DSA-44 signature (2,420 bytes)
    function isValidSignature(bytes32 hash, bytes calldata signature) external view returns (bytes4) {
        if (signature.length != 1312 + 2420) return 0xffffffff;
        bytes calldata pk = signature[:1312];
        bytes calldata sig = signature[1312:];
        bool ok = KsarovarSignatures.isValidPersonalSignature(owner, pk, sig, abi.encodePacked(hash));
        return ok ? MAGIC : bytes4(0xffffffff);
    }
}
```

Here the owner signs the 32 raw bytes of `hash` with
`ksr_signPersonalMessage` (pass the hash as `0x…` hex).

## What to look for in an audit

When porting a codebase, search for:

* `ecrecover`, `ECDSA.recover`, `ECDSA.tryRecover`, `SignatureChecker`;
* `permit(`, `DOMAIN_SEPARATOR`, `_hashTypedDataV4`, `EIP712`;
* `isValidSignature` implementations that assume 65-byte signatures;
* hard-coded `21000` gas limits and gas stipends computed from Ethereum
  transaction costs;
* off-chain code that calls `personal_sign`, `signMessage` or
  `signTypedData`.
