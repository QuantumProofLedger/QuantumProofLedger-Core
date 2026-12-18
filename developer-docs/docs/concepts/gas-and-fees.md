---
id: gas-and-fees
title: Gas and fees
description: The 71,712-gas post-quantum surcharge, how it is derived, and how to estimate fees on Ksarovar.
---

# Gas and fees

Ksarovar uses Ethereum's EIP-1559 fee market unchanged: a base fee that is
burned and adjusts with demand, plus a priority fee (tip) for the block
proposer. Opcode costs are unchanged too.

The one difference: every transaction pays a fixed **post-quantum surcharge**.

## The surcharge: 71,712 gas

```text
PQTxAuthGas = verification + bytes kept forever
            = 12,000       + 16 × (1,312 + 2,420)
            = 71,712 gas
```

* **Verification, 12,000 gas.** Every node verifies one ML-DSA-44 signature
  per transaction. This is priced the same as the
  [`0x12` precompile](../reference/precompiles.md).
* **Bytes, 16 gas each.** The public key and signature stay in block history
  forever, so they cost the same as non-zero calldata (EIP-2028).

The surcharge is added to the normal intrinsic gas, and also on top of the
EIP-7623 calldata floor.

| Transaction | Gas |
|---|---|
| Plain KSR transfer | 21,000 + 71,712 = **92,712** |
| Contract call | normal execution cost + 71,712 |
| Contract deployment | normal deployment cost + 71,712 |
| Plain transfers per 60M-gas block | about 647 (about 2.5 MB of keys and signatures) |

The surcharge also limits how much block space signatures can take up. It
keeps the network safe from blocks stuffed with expensive-to-verify data.

## Estimating gas

`eth_estimateGas` includes the surcharge. For a plain transfer it returns
exactly `92,712` (`0x16a28`):

```bash
curl -s -H 'content-type: application/json' --data '{"jsonrpc":"2.0","id":1,
  "method":"eth_estimateGas","params":[{"from":"0xYourAddress","to":"0xRecipient","value":"0x1"}]}' \
  http://127.0.0.1:8545
# {"jsonrpc":"2.0","id":1,"result":"0x16a28"}
```

:::tip Hard-coded gas limits
Code that hard-codes `gasLimit: 21000` for transfers fails on Ksarovar with
`intrinsic gas too low: have 21000, want 92712`. Let the wallet or `eth_estimateGas` choose the limit,
or use at least `92712`.
:::

## Transactions that carry signatures as data

Contracts that verify ML-DSA signatures (sign-in, meta-transactions,
multisigs) receive a 1,312-byte public key and a 2,420-byte signature as
calldata. Such data-heavy transactions usually pay Ethereum's
[EIP-7623](https://eips.ethereum.org/EIPS/eip-7623) calldata floor (about 40
gas per non-zero byte). Measured: a transaction that submits one signature to
a contract uses about **245,000 gas**. See
[Verify signatures in contracts](../contracts/verify-signatures.md#gas-cost-of-a-verification).

## Fee parameters

| | Value |
|---|---|
| Base fee | EIP-1559, burned; 1 gwei at genesis, falling to a floor of 7 wei per gas on a quiet chain |
| Minimum tip accepted by nodes | 1 wei per gas |
| Wallet default fee cap | `2 × baseFee + tip` |
| Wallet default tip | the node's `eth_maxPriorityFeePerGas`, at least 1 wei |

The cost of a transaction is `gasUsed × (baseFee + tip)`, capped at
`gasUsed × maxFeePerGas`.

## Precompile pricing

| Precompile | Gas |
|---|---|
| `0x12` ML-DSA-44 verify | 12,000 + 6 per 32-byte word of message |
| `0x13` ML-DSA-65 verify | 18,000 + 6 per word |
| `0x14` ML-DSA-87 verify | 27,000 + 6 per word |
| `0x01` ecrecover (for comparison) | 3,000 |

These numbers come from benchmarks, priced at the same throughput as
`ecrecover`, taking the slower of two CPU architectures and rounding up. The
Ethereum draft EIP-8355 proposes lower numbers (6,500 / 9,000 / 13,500), which
assume optimised implementations. Ksarovar's prices will be re-measured on
production hardware before a public launch and may change.
