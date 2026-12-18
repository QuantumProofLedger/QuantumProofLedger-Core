---
id: ethers
title: ethers, viem and web3.js
description: Use ethers v6, viem and web3.js with Ksarovar - reading from a node and sending through the Ksarovar Wallet.
---

# ethers, viem and web3.js

The pattern is the same for every library:

* **Reading** (balances, calls, logs, blocks): connect the library directly to
  a Ksarovar node over HTTP or WebSocket. Nothing changes.
* **Sending**: use the library's *browser wallet* integration with the
  [Ksarovar Wallet provider](provider-api.md). The library sends
  `eth_sendTransaction`; the wallet signs a post-quantum transaction.
* **Do not** use a library's local private-key signer (`new Wallet(key)`,
  `privateKeyToAccount`). Those produce ECDSA transactions, which Ksarovar
  rejects.

## Chain definition

| Field | Value |
|---|---|
| Chain ID | `8897` (`0x22c1`) |
| Name | Ksarovar |
| Currency | KSR, 18 decimals |
| RPC (local network) | `http://127.0.0.1:8545` |

## ethers v6

ethers v6 is tested end to end against the Ksarovar Wallet (connecting,
transfers, contract deployment and calls, error handling).

```js
import { BrowserProvider, Contract, ContractFactory, JsonRpcProvider, parseEther } from 'ethers';

// Send through the wallet
const provider = new BrowserProvider(window.ksarovar);     // or an EIP-6963 provider
const signer = await provider.getSigner();                  // approval window in the wallet

const tx = await signer.sendTransaction({ to: recipient, value: parseEther('1.0') });
const receipt = await tx.wait();                            // a type 0x10 transaction

// Call a contract
const guestbook = new Contract(address, ['function sign(string) payable', 'function count() view returns (uint256)'], signer);
await (await guestbook.sign('hello', { value: parseEther('0.01') })).wait();

// Deploy a contract
const factory = new ContractFactory(abi, bytecode, signer);
const contract = await factory.deploy(/* constructor args */);
await contract.waitForDeployment();

// Read directly from a node (no wallet needed)
const reader = new JsonRpcProvider('http://127.0.0.1:8545', 8897);
console.log(await reader.getBalance(recipient));
```

Things to know:

* `tx.type` and `receipt.type` are `16` (`0x10`).
* Let the wallet choose the gas limit. Do not pass `gasLimit: 21000`; a
  transfer needs 92,712.
* ethers wraps wallet errors. The wallet's code is in `err.error.code`, for
  example `4001` (rejected) or `4200` (unsupported method).
* `signer.signMessage()` and `signer.signTypedData()` call `personal_sign` and
  `eth_signTypedData_v4`, which fail with `4200`. For message signatures call
  the wallet directly:

  ```js
  const signed = await provider.send('ksr_signPersonalMessage', ['Sign in to example.org\nNonce: 8d1f…']);
  ```

  See [Sign-in with Ksarovar](sign-in.md).

## viem

:::note
The viem and web3.js examples use the same EIP-1193 path as ethers, but only
ethers v6 is covered by the automated wallet tests so far.
:::

Define the chain once:

```js
import { createPublicClient, createWalletClient, custom, defineChain, http, parseEther } from 'viem';

export const ksarovar = defineChain({
  id: 8897,
  name: 'Ksarovar',
  nativeCurrency: { name: 'Ksarovar', symbol: 'KSR', decimals: 18 },
  rpcUrls: { default: { http: ['http://127.0.0.1:8545'] } },
});

// Reading
const publicClient = createPublicClient({ chain: ksarovar, transport: http() });
const balance = await publicClient.getBalance({ address });

// Sending through the wallet (JSON-RPC account, signed by Ksarovar Wallet)
const walletClient = createWalletClient({ chain: ksarovar, transport: custom(window.ksarovar) });
const [account] = await walletClient.requestAddresses();
const hash = await walletClient.sendTransaction({ account, to: recipient, value: parseEther('1') });
const receipt = await publicClient.waitForTransactionReceipt({ hash });
```

viem reads Ksarovar transactions, receipts and blocks without problems. It
only names transaction types it knows, so for a type `0x10` transaction
`tx.type` is `undefined`; use `tx.typeHex === '0x10'` instead (receipts report
`type: '0x10'`).

Use a JSON-RPC account (an address string, as above), never
`privateKeyToAccount`. `walletClient.signMessage()` and `signTypedData()` use
ECDSA methods and fail with `4200`; call
`walletClient.request({ method: 'ksr_signPersonalMessage', params: [message] })`
instead.

## web3.js

```js
import { Web3 } from 'web3';

const web3 = new Web3(window.ksarovar);
const [from] = await web3.eth.requestAccounts();
const receipt = await web3.eth.sendTransaction({ from, to: recipient, value: web3.utils.toWei('1', 'ether') });
```

Do not use `web3.eth.accounts.privateKeyToAccount` or `wallet.add(privateKey)`.

## Backend scripts and bots

Server-side code cannot use the browser wallet. Options:

* call [`ksr-wallet send` / `deploy` / `sign-tx`](../reference/ksr-wallet-cli.md)
  from your script (`--json` gives machine-readable output);
* use `ksr-wallet sign-tx` to produce a signed raw transaction, then submit it
  with any library's `eth_sendRawTransaction`
  (`provider.broadcastTransaction(raw)` in ethers).

There is no native JavaScript, Python or Rust signing SDK yet. Anyone can
implement one from the [transaction specification](../concepts/transactions.md)
with a FIPS 204 ML-DSA-44 library.
