---
id: sign-transactions-js
title: Sign transactions in JavaScript
sidebar_label: Sign transactions (Node.js)
description: Build, sign and verify Ksarovar type 0x10 ML-DSA-44 transactions in Node.js with @noble/post-quantum and ethers, without a browser wallet.
---

# Sign transactions in JavaScript

In the browser, dapps let [Ksarovar Wallet](../wallet/install-and-use.md) sign.
Servers, bots and scripts (a faucet, a deployment script, a relayer) need to
sign by themselves. ethers' `Wallet` signs with ECDSA, which Ksarovar rejects,
so this page builds the post-quantum signer in about 40 lines with:

* [`@noble/post-quantum`](https://github.com/paulmillr/noble-post-quantum) for
  ML-DSA-44 (self-audited, not yet independently audited);
* [ethers v6](https://docs.ethers.org/v6/) for RLP, Keccak-256 and JSON-RPC.

The format is the one described in [Transactions](../concepts/transactions.md).
The [Ksarovar Faucet](../apps/faucet.md) uses the same code.

```bash
npm install @noble/post-quantum@0.7 ethers@6     # Node.js 20+, "type": "module"
```

## The signer

```js title="ksarovar-signer.js"
// ksarovar-signer.js: sign Ksarovar type 0x10 transactions with ML-DSA-44.
import { ml_dsa44 } from '@noble/post-quantum/ml-dsa.js';
import { concat, dataSlice, encodeRlp, getAddress, getBytes, hexlify, keccak256, toBeArray } from 'ethers';

const TX_TYPE = 0x10;
const TX_CONTEXT = new TextEncoder().encode('ksarovar/tx/v1');

export const addressOf = (publicKey) => getAddress(dataSlice(keccak256(publicKey), 12));

/** seedHex: the 32-byte ML-DSA-44 seed (64 hex characters), as used by ksr-keygen. */
export function keyFromSeed(seedHex) {
  const { publicKey, secretKey } = ml_dsa44.keygen(getBytes(seedHex));
  return { publicKey, secretKey, address: addressOf(publicKey) };
}

const int = (v) => toBeArray(BigInt(v)); // RLP integer: minimal big-endian bytes, 0 = empty

function fields(tx, publicKey) {
  return [
    int(tx.chainId), int(tx.nonce), int(tx.maxPriorityFeePerGas), int(tx.maxFeePerGas), int(tx.gas),
    tx.to ? getAddress(tx.to) : '0x', int(tx.value ?? 0), tx.data ?? '0x',
    [], // access list
    publicKey,
  ];
}

export function sigHash(tx, publicKey) {
  return getBytes(keccak256(concat([new Uint8Array([TX_TYPE]), encodeRlp(fields(tx, publicKey))])));
}

/** Returns the raw signed transaction (hex) and its hash. */
export function signTransaction(key, tx) {
  const f = fields(tx, key.publicKey);
  const signature = ml_dsa44.sign(sigHash(tx, key.publicKey), key.secretKey, { context: TX_CONTEXT });
  const raw = hexlify(concat([new Uint8Array([TX_TYPE]), encodeRlp([...f, signature])]));
  return { raw, hash: keccak256(raw) };
}
```

What it does:

1. **Key.** `ml_dsa44.keygen(seed)` turns the 32-byte seed into the key pair.
   The seed is the private key format of `ksr-keygen`, `ksr-wallet` and
   Ksarovar Wallet's **Show private key**. The address is
   `keccak256(publicKey)[12:]`.
2. **Signing hash.** `keccak256(0x10 || rlp([chainId, nonce, maxPriorityFeePerGas,
   maxFeePerGas, gas, to, value, data, accessList, publicKey]))`. The public
   key is part of the signed data.
3. **Signature.** ML-DSA-44 with the FIPS 204 context `ksarovar/tx/v1`. Without
   the context the node rejects the signature.
4. **Raw transaction.** `0x10 || rlp([...the same ten fields, signature])`.
   The transaction hash is `keccak256` of the raw bytes.

:::warning Keep the seed secret
Load it from an environment variable or a secret store, never from source
code. Anyone with the seed controls the account.
:::

## Send a transaction

```js title="send.js"
// send.js: send 0.01 KSR. Usage: RPC_URL=… SEED=0x… TO=0x… node send.js
import { JsonRpcProvider, parseEther } from 'ethers';
import { keyFromSeed, signTransaction } from './ksarovar-signer.js';

const provider = new JsonRpcProvider(process.env.RPC_URL ?? 'http://127.0.0.1:8545');
const key = keyFromSeed(process.env.SEED);
const to = process.env.TO;
const value = parseEther('0.01');

const [{ chainId }, nonce, block, tipHex] = await Promise.all([
  provider.getNetwork(),
  provider.getTransactionCount(key.address, 'pending'),
  provider.getBlock('latest'),
  provider.send('eth_maxPriorityFeePerGas', []),
]);
const tip = BigInt(tipHex) > 0n ? BigInt(tipHex) : 1n;   // nodes require a tip of at least 1 wei
const maxFeePerGas = 2n * block.baseFeePerGas + tip;
const gas = await provider.estimateGas({ from: key.address, to, value });

const tx = { chainId, nonce, maxPriorityFeePerGas: tip, maxFeePerGas, gas, to, value, data: '0x' };
const { raw, hash } = signTransaction(key, tx);
console.log('from', key.address, '\ntx  ', hash);

const sent = await provider.send('eth_sendRawTransaction', [raw]);
console.log(sent === hash ? 'accepted' : `unexpected hash ${sent}`);
const receipt = await provider.waitForTransaction(hash);
console.log('mined in block', receipt.blockNumber, 'gas used', receipt.gasUsed.toString());
```

```bash
RPC_URL=http://127.0.0.1:8545 SEED=0x… TO=0x… node send.js
```

```text
from 0x…
tx   0x…
accepted
mined in block 1234 gas used 92712
```

Notes:

* The nonce comes from `eth_getTransactionCount(address, "pending")`. If a
  process sends several transactions at once, queue them so that nonces do not
  collide (the faucet signs one at a time).
* Ksarovar nodes require a tip of at least 1 wei. `2 × baseFee + tip` leaves
  room for the base fee to rise; you only pay the actual base fee.
* A plain transfer uses 92,712 gas. For contract calls use `eth_estimateGas`
  plus a margin; unused gas is not charged. See [Gas and fees](../concepts/gas-and-fees.md).
* To call a contract, set `data` to the ABI-encoded call, for example
  `new Interface(abi).encodeFunctionData('claim')`. To deploy, leave `to` empty
  and put the init code in `data`.
* The signer skips access lists (always `[]`), as Ksarovar Wallet does.

## Verify a transaction signature

Anyone can check a transaction's signature without trusting the node.
`eth_getTransactionByHash` returns the public key and the signature of a type
`0x10` transaction as `pqPublicKey` and `pqSignature`, and the call data as
`input`:

```js title="verify.js"
// verify.js: check a transaction's ML-DSA-44 signature. Usage: RPC_URL=… node verify.js 0xTxHash
import { ml_dsa44 } from '@noble/post-quantum/ml-dsa.js';
import { JsonRpcProvider, getAddress, getBytes } from 'ethers';
import { addressOf, sigHash } from './ksarovar-signer.js';

const provider = new JsonRpcProvider(process.env.RPC_URL ?? 'http://127.0.0.1:8545');
const t = await provider.send('eth_getTransactionByHash', [process.argv[2]]);
if (!t) throw new Error('transaction not found');
if (t.type !== '0x10') throw new Error(`not a post-quantum transaction (type ${t.type})`);
if (t.accessList?.length) throw new Error('this example does not encode access lists');

const publicKey = getBytes(t.pqPublicKey);
const hash = sigHash({ ...t, data: t.input }, publicKey);
const signatureValid = ml_dsa44.verify(getBytes(t.pqSignature), hash, publicKey,
  { context: new TextEncoder().encode('ksarovar/tx/v1') });
const senderMatches = addressOf(publicKey) === getAddress(t.from);
console.log({ signatureValid, senderMatches });
```

```text
{ signatureValid: true, senderMatches: true }
```

[Ksarovar Explorer](../apps/explorer.md) runs the same check in the browser on
every transaction page.

## Errors from the node

| Error | Meaning |
|---|---|
| `invalid sender: … pqsig: invalid ML-DSA-44 signature` | Wrong signing hash or context, or a corrupted signature. Check the field order and the `ksarovar/tx/v1` context. |
| `insufficient funds for gas * price + value` | The account cannot pay `gas × maxFeePerGas + value`. The signature itself was accepted. |
| `nonce too low` | That nonce was already used. Read it again with `"pending"`. |
| `transaction type not supported` | The transaction is not type `0x10`, for example one signed by ethers' `Wallet`. |

## Messages

To sign messages that contracts can check with the `0x12` precompile, use the
prefix `"\x19Ksarovar Signed Message:\n" + length` and the **empty** context:
see [Sign-in with Ksarovar](sign-in.md) and
[Verify signatures in contracts](../contracts/verify-signatures.md).
