# Ksarovar Wallet (browser extension)

Ksarovar accounts are post-quantum (ML-DSA-44, see
[POST-QUANTUM.md](POST-QUANTUM.md)), so MetaMask and other Ethereum wallets
cannot sign Ksarovar transactions. **Ksarovar Wallet** is a browser extension
that can. It manages one ML-DSA-44 account, sends KSR, and gives web pages a
standard Ethereum provider (EIP-1193), so most dapps work unchanged.

| | |
|---|---|
| Browsers | Chrome, Brave, Edge (Chromium 111+, Manifest V3). Firefox and Safari: not yet. |
| Version | 0.1.0 (`wallet/extension/manifest.json`) |
| Status | Tested end to end against the devnet ([TEST-REPORT.md](TEST-REPORT.md) §12). **Not audited**: do not hold significant value in it before an external review. |
| Step-by-step guide | [guides/06-wallet.md](guides/06-wallet.md) |

## 1. Build and install

```bash
scripts/build-wallet.sh
# wallet/extension/core/ksr.wasm   signing core (Go → WebAssembly, ~7.5 MB)
# wallet/extension/core/wasm_exec.js  Go's loader, copied from the pinned toolchain
# bin/ksarovar-wallet.zip           the packed extension
```

Then in the browser: `chrome://extensions` → turn on **Developer mode** →
**Load unpacked** → choose `wallet/extension`. Pin the extension (puzzle icon
→ pin) to keep it in the toolbar. After changing the code, run the build again
and press the reload arrow on the extension's card.

The build is reproducible: the same source and toolchain give the same
`ksr.wasm` (its SHA-256 is printed).

## 2. Using it

| Task | How |
|---|---|
| Create an account | **Create a new account** → password (8+ characters) twice → write down the 64-hex-character **seed** shown once → tick "I have saved the seed" → Continue. |
| Import an account | **Import** → *Seed* (64 hex characters), or *Keystore file*: a `ksarovar-pq-keystore` JSON from `ksr-keygen`, `ksr-wallet new` or a wallet export, plus its password. Then choose a wallet password. |
| Get a funded devnet account | Import `secrets/el-keystore/dev.json` with the password in `secrets/el-passwords/dev.txt` (10,000 KSR at genesis). Devnet only. |
| Receive | Copy the address from the main screen. |
| Send KSR | **Send** → address and amount (optional hex data under *Advanced*) → **Review** (shows gas, maximum fee and total) → **Sign & send**. The screen follows the transaction until it is in a block. |
| Lock / unlock | **Lock**, or wait for the auto-lock (default 15 minutes without use). Unlocking takes about a second (scrypt). |
| Connected sites | *Connected sites* tab → **Disconnect**. |
| Back up | Settings → **Download keystore** (encrypted file, opens in `ksr-wallet` too), or **Show seed** (asks for the password). |
| Change network | Settings → RPC URL, chain ID, auto-lock minutes. For a URL other than `127.0.0.1`/`localhost` the browser asks for permission to reach that host. |
| Remove the wallet | Settings → type `REMOVE`. This deletes the encrypted key, connections and history from this browser. Without a backup the funds are lost. |

**Fees.** A plain transfer costs 92,712 gas; contract calls cost their normal
gas plus 71,712 (POST-QUANTUM.md §5). The wallet estimates the gas with the
node, sets the tip to the node's suggestion (at least 1 wei), and sets the
maximum fee to 2 × base fee + tip.

## 3. How it is built

```
 web page (dapp)                       extension
┌──────────────────────┐   postMessage   ┌──────────────┐  runtime messages  ┌──────────────────────────┐
│ window.ksarovar      │ ──────────────► │ content.js   │ ─────────────────► │ background.js            │
│ window.ethereum      │ ◄────────────── │ (isolated)   │ ◄───────────────── │ (service worker)         │
│ EIP-6963 announce    │   events        └──────────────┘   events           │  • approvals, sites      │
│ inpage.js (main world)                                                     │  • node JSON-RPC (fetch) │
└──────────────────────┘                                                     │  • core/ksr.wasm (Go):   │
                                                                             │    ML-DSA-44, keystore   │
 popup.html / approve.html  ─── runtime messages (extension pages only) ───► └──────────────────────────┘
```

| File | Role |
|---|---|
| `manifest.json` | Permissions: `storage`, `alarms`; hosts `127.0.0.1`, `localhost` (others optional, asked at runtime). CSP `script-src 'self' 'wasm-unsafe-eval'`. |
| `background.js` | All key handling, signing, approvals and RPC. The only place the seed is used. |
| `core/ksr.wasm` | Built from `tools/cmd/ksr-wallet-wasm` + `tools/internal/walletcore`: key generation, keystore encrypt/decrypt (`pqkeystore`), transaction signing (type `0x10`), message signing and verification. |
| `inpage.js` | The provider object that pages see. |
| `content.js` | Relays between the page and the service worker. Adds no data of its own. |
| `popup.*` | The wallet screen. |
| `approve.*` | The approval window for site connections, transactions and messages. |
| `common.js` | Amount parsing/formatting and hex helpers shared by the pages and the worker. |

The Go core (`walletcore`) uses only geth's `common`, `rlp`, `crypto/pqsig`
packages and the keystore package, not `core/types`, which keeps the
WebAssembly small. Its tests compare every transaction it builds with
`core/types` byte for byte (same encoding, hash and signing hash), and check
that the node recovers the right sender.

## 4. Security model

| Topic | Design |
|---|---|
| Key at rest | The 32-byte seed, encrypted in the `ksarovar-pq-keystore` format (scrypt N=2¹⁸ + AES-256-GCM), in `chrome.storage.local`. Before saving, the wallet decrypts the new file once to check it. |
| Key in use | After unlocking, the seed is kept in `chrome.storage.session`: memory only, cleared when the browser closes, readable only by the extension's own pages and worker (`TRUSTED_CONTEXTS`), never by content scripts or web pages. |
| Auto-lock | An alarm clears the session after `autoLockMinutes` without signing activity (default 15). Locking sends `accountsChanged []` to connected sites. |
| Who can ask for what | Web pages can only call the dapp methods in §5. The wallet's own functions (export, reveal seed, settings) are accepted only from extension pages: the worker checks that the sender URL is the extension's own. |
| Site identity | Taken from Chrome (`sender.origin` of the top frame), never from the message. Only `http(s)` top-level pages are served. |
| Approvals | Connecting a site, every transaction and every message signature open an approval window that shows the requesting site. Closing the window counts as rejecting. At most 3 waiting requests per site. |
| Chain safety | Before signing, the wallet asks the node for its chain ID and refuses to sign if it differs from the configured one. The chain ID is inside the signed data, so a transaction is never valid on another chain. |
| Signing domains | Transactions are signed with the FIPS 204 context `ksarovar/tx/v1`. Messages are signed with the empty context after the prefix `"\x19Ksarovar Signed Message:\n" + length`. A site cannot get a transaction signed by disguising it as a message, or the reverse. ECDSA methods are refused. |
| Nonce | Fetched from the node (`pending`) at signing time. A nonce suggested by a site is ignored. |
| Self-check | The core verifies every signature before returning it, and the worker checks that the node returns the expected transaction hash. |
| Randomness | `crypto.getRandomValues` (via Go's `crypto/rand`) for keys, salts, nonces and hedged signatures. |

**Known limitations.**

* One account per wallet. No hardware-wallet support (no hardware wallet supports ML-DSA yet).
* No access lists; blob and EIP-7702 transactions do not exist on Ksarovar.
* If MetaMask (or another wallet) is installed, it may own `window.ethereum`.
  Dapps then reach Ksarovar Wallet through EIP-6963 or `window.ksarovar`.
* The approval window shows the call data size and selector, not a decoded
  function call.
* Not reviewed by an external auditor. The browser's extension process holds
  the unlocked seed in memory; malware on the computer can read it, as with
  any software wallet.

## 5. For dapp developers

The provider follows EIP-1193. It is available as `window.ksarovar`, as
`window.ethereum` when no other wallet has taken it, and through EIP-6963
(`rdns: "local.ksarovar.wallet"`, name "Ksarovar Wallet").

```js
// Prefer EIP-6963 if several wallets may be installed.
const provider = window.ksarovar;            // or window.ethereum
const [account] = await provider.request({ method: 'eth_requestAccounts' });   // approval window

// Send a transaction: the wallet fills nonce, gas and fees, and signs a type 0x10 transaction.
const hash = await provider.request({
  method: 'eth_sendTransaction',
  params: [{ from: account, to: '0x…', value: '0xde0b6b3a7640000', data: '0x…' }],
});

// ethers v6 works the same way:
//   const signer = await new ethers.BrowserProvider(window.ksarovar).getSigner();
//   await signer.sendTransaction({ to, value });   await contract.connect(signer).method(...)
```

**Methods.**

| Method | Behaviour |
|---|---|
| `eth_requestAccounts`, `wallet_requestPermissions` | Approval window (unlock first if locked). Returns `[address]` in lower case. |
| `eth_accounts`, `eth_coinbase` | The account if this site is connected and the wallet is unlocked, else `[]` / `null`. |
| `eth_chainId`, `net_version` | `0x22c1` / `"8897"` (the configured chain). |
| `eth_sendTransaction` | Site must be connected. Accepts `from`, `to`, `value`, `data`/`input`, `gas`/`gasLimit`, `maxFeePerGas`, `maxPriorityFeePerGas` or `gasPrice`, `type` `0x2`/`0x10`. The wallet estimates gas if missing. Approval window, then the transaction hash. |
| `ksr_signPersonalMessage` `[message, address?]` | `message` is text or `0x` hex. Approval window. Returns `{address, publicKey, signature, message, precompileInput}`, where `message` holds the exact signed bytes (prefix included). |
| `ksr_verifyPersonalMessage` `[address, message, publicKey, signature]` | Checks a signature off-chain, without a key or an approval. Returns `true`/`false`. |
| `ksr_walletInfo` | `{name, version, signatureAlgorithm, transactionType, messagePrefix, verifyPrecompile}` |
| `wallet_switchEthereumChain`, `wallet_addEthereumChain` | `null` for chain 8897, otherwise error 4902. |
| `wallet_getPermissions`, `wallet_revokePermissions` | Standard. Revoking disconnects the site. |
| Read methods | Passed to the node: `eth_blockNumber`, `eth_call`, `eth_estimateGas`, `eth_getBalance`, `eth_getCode`, `eth_getLogs`, `eth_getStorageAt`, `eth_getTransactionCount`, `eth_getTransactionByHash`, `eth_getTransactionReceipt`, `eth_getBlockByNumber/Hash`, `eth_getBlockReceipts`, `eth_feeHistory`, `eth_gasPrice`, `eth_maxPriorityFeePerGas`, `eth_getProof`, `eth_syncing`, `web3_clientVersion` and the block/transaction lookups by index. |
| `personal_sign`, `eth_sign`, `eth_signTypedData*`, `eth_signTransaction` | Error 4200: Ksarovar accounts cannot make ECDSA signatures. Use `ksr_signPersonalMessage`. |

**Errors** (EIP-1193 / EIP-1474 codes): `4001` user rejected; `4100` site not
connected, wrong `from`, or wallet locked; `4200` method not supported; `4902`
wrong chain; `-32002` too many waiting requests; `-32602` invalid parameters;
`-32603` internal or node error. Node errors (e.g. `insufficient funds`,
reverts during estimation) are passed through with the node's code, message
and data.

**Events:** `connect` (`{chainId}`), `accountsChanged` (on connect, lock,
unlock, disconnect, removal), `chainChanged` (when the configured chain ID
changes).

**Sign-in with a Ksarovar account.** Ask for `ksr_signPersonalMessage` on a
message that contains your domain, a nonce and an expiry. Verify it on your
server with `walletcore.VerifyPersonalMessage` (Go), on chain with
`KsarovarSignatures.isValidPersonalSignature` (POST-QUANTUM.md §6), or with
`ksr_verifyPersonalMessage` through the wallet. The address must equal
`keccak256(publicKey)[12:]`; the helpers check that.

## 6. Tests

```bash
tests/wallet/run.sh             # everything below; needs the devnet running and Google Chrome
tests/wallet/run.sh --headful   # watch the browser
KSR_SCREENSHOTS=/some/dir node tests/wallet/browser.test.cjs   # also save screenshots
```

| Suite | What it covers |
|---|---|
| `tools/internal/walletcore` (Go, native and compiled to WebAssembly under Node) | Byte-for-byte agreement with `core/types`, chain binding, 16 malformed-input cases, seed formats, message signing/verification against the 0x12 precompile, context separation, keystore round trip. |
| `tests/wallet/wasm-core.test.cjs` | The built `ksr.wasm` in Node: every export, error handling, decrypting a real `ksr-keygen` keystore, a live transaction (accepted, same hash, replay and wrong-chain refused), message signature checked by the precompile on the devnet. |
| `tests/wallet/browser.test.cjs` | The extension in real Google Chrome (DevTools protocol over a pipe, throw-away profile, no npm packages): onboarding, password rules, storage checks, lock/unlock, sending from the popup, a test dapp (connect/reject, transfers, contract deployment, rejected and closed approvals, node errors, message signing, ECDSA refusal, chain switching), worker restart, locking while connected, chain mismatch, disconnect, keystore export into `ksr-wallet`, seed reveal, removal, and importing the `ksr-keygen` dev keystore. |
| `tests/e2e/pq-verifier.sh` | Wallet message signatures verified by the `KsarovarSignatureVerifier` contract on the devnet. |

## 7. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| "Cannot reach the Ksarovar node at …" | The devnet is not running (`scripts/net.sh status`), or the RPC URL in Settings is wrong. |
| "The node at … is chain X, but the wallet is set to chain Y" | The RPC points at another network, or Settings has the wrong chain ID. Nothing was signed. |
| A dapp says "no wallet" | Reload the page after installing or reloading the extension. If MetaMask owns `window.ethereum`, the dapp must use EIP-6963 or `window.ksarovar`. |
| `personal_sign` fails with 4200 | Expected: use `ksr_signPersonalMessage`. |
| "Wrong password." when importing a keystore | The keystore password (from `secrets/el-passwords/…` for `ksr-keygen` accounts) is different from the new wallet password. |
| Transaction stays pending | Check the node's transaction pool (`txpool_content` over IPC) and that the tip is at least 1 wei (`--miner.gasprice 1` on the nodes). |
