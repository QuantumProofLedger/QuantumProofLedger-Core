---
id: provider-api
title: Provider API (EIP-1193)
sidebar_label: Provider API
description: The Ksarovar Wallet's injected EIP-1193 provider - discovery, methods, Ksarovar-specific methods, events and error codes.
---

# Provider API (EIP-1193)

Ksarovar Wallet injects a standard [EIP-1193](https://eips.ethereum.org/EIPS/eip-1193)
provider into every `http(s)` page. Dapps written for Ethereum wallets work
with it unchanged, as long as they send transactions with
`eth_sendTransaction` and do not ask for ECDSA signatures.

## Discovering the provider

The provider is available in three ways:

| Where | Notes |
|---|---|
| `window.ksarovar` | Always set by Ksarovar Wallet. |
| `window.ethereum` | Set only if no other wallet has taken it. |
| [EIP-6963](https://eips.ethereum.org/EIPS/eip-6963) | Announced with `name: "Ksarovar Wallet"`, `rdns: "local.ksarovar.wallet"`. Recommended when users may have several wallets. |

```js
// Recommended: EIP-6963, works next to MetaMask and other wallets.
function findKsarovarWallet(timeoutMs = 500) {
  return new Promise((resolve) => {
    const onAnnounce = (event) => {
      if (event.detail.info.rdns === 'local.ksarovar.wallet') {
        window.removeEventListener('eip6963:announceProvider', onAnnounce);
        resolve(event.detail.provider);
      }
    };
    window.addEventListener('eip6963:announceProvider', onAnnounce);
    window.dispatchEvent(new Event('eip6963:requestProvider'));
    setTimeout(() => resolve(window.ksarovar ?? null), timeoutMs);
  });
}

const provider = await findKsarovarWallet();
if (!provider) alert('Please install Ksarovar Wallet');
```

The provider also has `provider.isKsarovar === true`.

## Connecting

```js
const [account] = await provider.request({ method: 'eth_requestAccounts' });
// The wallet opens an approval window (and asks the user to unlock first if needed).
```

Addresses are returned in lower case.

## Sending a transaction

```js
const hash = await provider.request({
  method: 'eth_sendTransaction',
  params: [{
    from: account,
    to: '0xRecipient…',
    value: '0xde0b6b3a7640000',   // 1 KSR in wei, hex
    data: '0x',                   // optional call data
  }],
});
```

The wallet fills in the nonce, gas (via `eth_estimateGas`) and fees, shows an
approval window, signs a type `0x10` transaction with ML-DSA-44, sends it and
returns the transaction hash. You can pass `gas`/`gasLimit`, `maxFeePerGas`,
`maxPriorityFeePerGas` or `gasPrice` to override the defaults. `type` may be
omitted, `0x2` or `0x10`: the result is always a type `0x10` transaction. A
`nonce` from the dapp is ignored.

## Methods

### Accounts and chain

| Method | Behaviour |
|---|---|
| `eth_requestAccounts` | Approval window (unlock first if locked). Returns `[address]`. |
| `wallet_requestPermissions` | Same approval. Returns `[{ parentCapability: "eth_accounts", invoker: origin, caveats: [] }]` (EIP-2255). |
| `eth_accounts` | `[address]` if this site is connected and the wallet is unlocked, else `[]`. |
| `eth_coinbase` | The address, or `null`. |
| `eth_chainId` | `"0x22c1"` (the configured chain). |
| `net_version` | `"8897"`. |
| `wallet_getPermissions` | Standard EIP-2255 result. |
| `wallet_revokePermissions` | Disconnects the site. |
| `wallet_switchEthereumChain`, `wallet_addEthereumChain` | `null` for chain `0x22c1`; error `4902` for any other chain. |

### Transactions

| Method | Behaviour |
|---|---|
| `eth_sendTransaction` | Site must be connected. Accepts `from`, `to`, `value`, `data` or `input`, `gas` or `gasLimit`, `maxFeePerGas`, `maxPriorityFeePerGas` or `gasPrice`, `type` (`0x2`/`0x10`). Approval window, then the transaction hash. |

### Ksarovar message signatures

| Method | Behaviour |
|---|---|
| `ksr_signPersonalMessage` `[message, address?]` | Site must be connected. `message` is a UTF-8 string, or `0x`-prefixed hex for raw bytes. Max 64 KiB. Approval window. Returns a [signed message object](#signed-message-object). |
| `ksr_verifyPersonalMessage` `[address, message, publicKey, signature]` | Verifies off-chain, without a key and without an approval. Returns `true` or `false`. |
| `ksr_walletInfo` | Returns information about the wallet (below). |

:::note Text that looks like hex
A `message` string that is valid `0x…` hex is signed as those **bytes**, not as
text. To sign text that starts with `0x`, encode it as hex yourself.
:::

#### Signed message object

```js
{
  "address": "0xb69ab018…",
  "publicKey": "0x…",        // 1,312 bytes
  "signature": "0x…",        // 2,420 bytes
  "message": "0x19…",        // the exact bytes signed, prefix included
  "precompileInput": "0x…"   // publicKey ‖ signature ‖ message, ready for precompile 0x12
}
```

The signed bytes are `"\x19Ksarovar Signed Message:\n" + decimal byte length +
message`, signed with ML-DSA-44 and an empty FIPS 204 context. See
[Sign-in with Ksarovar](sign-in.md) for verification on a server or in a
contract.

#### `ksr_walletInfo`

```json
{
  "name": "Ksarovar Wallet",
  "version": "0.1.0",
  "signatureAlgorithm": "ML-DSA-44 (FIPS 204)",
  "transactionType": "0x10",
  "messagePrefix": "\u0019Ksarovar Signed Message:\n",
  "verifyPrecompile": "0x0000000000000000000000000000000000000012"
}
```

### Read methods

These are passed straight to the configured node: `eth_blockNumber`,
`eth_call`, `eth_estimateGas`, `eth_feeHistory`, `eth_gasPrice`,
`eth_maxPriorityFeePerGas`, `eth_getBalance`, `eth_getCode`,
`eth_getStorageAt`, `eth_getProof`, `eth_getLogs`, `eth_getTransactionCount`,
`eth_getTransactionByHash`, `eth_getTransactionReceipt`,
`eth_getBlockByNumber`, `eth_getBlockByHash`, `eth_getBlockReceipts`,
`eth_getBlockTransactionCountByHash`, `eth_getBlockTransactionCountByNumber`,
`eth_getTransactionByBlockHashAndIndex`,
`eth_getTransactionByBlockNumberAndIndex`, `eth_syncing`, `eth_blobBaseFee`,
`eth_protocolVersion`, `web3_clientVersion`.

For heavy reading (log scans, polling), use your own `JsonRpcProvider`
connected directly to a node instead of the wallet.

### Not supported

| Method | Result |
|---|---|
| `personal_sign`, `eth_sign`, `eth_signTypedData`, `eth_signTypedData_v1/_v3/_v4`, `eth_signTransaction` | Error `4200`: Ksarovar accounts cannot make ECDSA signatures. Use `ksr_signPersonalMessage`. |
| Any other method | Error `4200`. |

## Events

```js
provider.on('accountsChanged', (accounts) => { /* [] when locked or disconnected */ });
provider.on('chainChanged', (chainId) => { /* the user changed the chain ID in Settings */ });
provider.on('connect', ({ chainId }) => {});
```

| Event | When |
|---|---|
| `connect` | The provider is ready: `{ chainId }`. |
| `accountsChanged` | Connect, lock (`[]`), unlock, disconnect (`[]`), wallet removal (`[]`). |
| `chainChanged` | The chain ID in the wallet's Settings changes. |

`on`, `once` and `removeListener` are supported. The legacy `enable()`,
`send()` and `sendAsync()` methods exist for old libraries.

## Errors

Errors follow EIP-1193 and EIP-1474. Each error has `code` and `message`;
node errors also keep the node's `data`.

| Code | Meaning |
|---|---|
| `4001` | The user rejected the request (or closed the approval window). |
| `4100` | Not authorised: site not connected, wrong `from`, or the wallet is locked. |
| `4200` | Method not supported (including all ECDSA signing methods). |
| `4902` | Unknown chain: only chain `0x22c1` is available. |
| `-32002` | Too many waiting requests from this site (maximum 3). |
| `-32602` | Invalid parameters. |
| `-32603` | Internal error, or the node could not be reached. |
| other | Errors from the node, passed through: for example `-32000` `insufficient funds…`, or a revert during gas estimation (`3`, with the revert data). |

```js
try {
  await provider.request({ method: 'eth_sendTransaction', params: [tx] });
} catch (err) {
  if (err.code === 4001) console.log('User rejected');
  else throw err;
}
```

Libraries may wrap these errors. ethers v6, for example, puts the original
error in `err.error` (`err.error.code === 4200`).
