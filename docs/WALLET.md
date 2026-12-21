# Ksarovar Wallet (browser extension)

Ksarovar accounts are post-quantum (ML-DSA-44, see
[POST-QUANTUM.md](POST-QUANTUM.md)), so MetaMask and other Ethereum wallets
cannot sign Ksarovar transactions. **Ksarovar Wallet** is the browser extension
that can. It lives in its own repository, **`QuantumProofLedger-Wallet`**; this
repository holds no wallet code. This page is the chain-side reference: how the
wallet fits the node, its security model and the dapp provider API (§5).

| | |
|---|---|
| Repository | `QuantumProofLedger-Wallet` (plain files, nothing to build) |
| Browsers | Chrome, Brave, Edge (Chromium 111+, Manifest V3). Firefox and Safari: not yet. |
| Version | 1.0.0 (`manifest.json` in the wallet repository) |
| Signing | ML-DSA-44 (FIPS 204) in JavaScript (`@noble/post-quantum`), in the extension's service worker |
| Status | Tested end to end in real Chrome against the devnet (43 checks, §6). **Not audited**: do not hold significant value in it before an external review. |
| Step-by-step guide | [guides/06-wallet.md](guides/06-wallet.md) |

## 1. Install

1. Get the `QuantumProofLedger-Wallet` folder.
2. Open `chrome://extensions` (Brave: `brave://extensions`, Edge: `edge://extensions`).
3. Turn on **Developer mode** → **Load unpacked** → choose the wallet folder.
4. Pin it: puzzle icon → pin **Ksarovar Wallet**.

A welcome tab opens. After updating the files, click the reload arrow on the
extension's card and reload open dapp pages.

Defaults: network "Ksarovar Devnet", chain 8897, RPC `http://127.0.0.1:8545`
(node1 of the local devnet), explorer `http://127.0.0.1:4321`, faucet
`http://127.0.0.1:3000`.

## 2. Using it

| Task | How |
|---|---|
| Create a wallet | **Create a new wallet** → password (8+ characters) → write down the **24-word recovery phrase** → confirm three of the words. |
| Import | **I already have a wallet** → recovery phrase, private key (64-hex ML-DSA-44 seed) or a `ksarovar-pq-keystore` file and its password. |
| Funded devnet account | Import the keystore `secrets/el-keystore/dev.json` with the password in `secrets/el-passwords/dev.txt` (10,000 KSR at genesis). Devnet only. |
| More accounts | Account name → **Add account** (next account from the phrase) or **Import**. |
| Send KSR | **Send** → address and amount → **Review** (gas, maximum fee and total) → **Sign & send**. The screen follows the transaction until it is in a block. |
| Receive | **Receive**: QR code and checksummed address. |
| Back up | Settings → **Reveal recovery phrase**; account menu → **Download keystore file** (opens in `ksr-wallet`) or **Show private key**. |
| Connected sites | **Sites** tab: change the account a site sees, or disconnect it. |
| Networks | Network pill or Settings → add/edit a network (RPC URL, chain ID, explorer, faucet). Hosts other than `127.0.0.1`/`localhost` need the browser's permission. |
| Lock | Settings → **Lock now**, or the auto-lock (15 minutes by default). |

**Fees.** A plain transfer costs 92,712 gas; contract calls cost their normal
gas plus 71,712 (POST-QUANTUM.md §5). The wallet estimates gas with the node,
sets the tip to the node's suggestion (at least 1 wei) and the maximum fee to
`2 × baseFee + tip`.

## 3. How it fits the chain

```
 web page (dapp)                       extension
┌──────────────────────┐   postMessage   ┌──────────────┐  runtime messages  ┌──────────────────────────┐
│ window.ksarovar      │ ──────────────► │ content.js   │ ─────────────────► │ background.js            │
│ window.ethereum      │ ◄────────────── │ (isolated)   │ ◄───────────────── │ (service worker)         │
│ EIP-6963 announce    │   events        └──────────────┘   events           │  • vault, accounts       │
│ inpage.js (main world)                                                     │  • approvals, sites      │
└──────────────────────┘                                                     │  • ML-DSA-44 (lib/pq.js) │
                                                                             │  • node JSON-RPC (fetch) │
 popup.html / approve.html  ─── runtime messages (extension pages only) ───► └──────────────────────────┘
```

What the wallet shares with the chain's own tools:

| Chain format | In the wallet |
|---|---|
| Type `0x10` transaction, FIPS 204 context `ksarovar/tx/v1` (POST-QUANTUM.md §3–4) | Built and signed in `src/lib/pq.js`; every signature is verified before sending, and the node must return the expected hash. |
| Message signatures: prefix `"\x19Ksarovar Signed Message:\n" + length`, empty context | `ksr_signPersonalMessage`; verifiable on chain with the `0x12` precompile and `KsarovarSignatures` (`tests/e2e/pq-verifier.sh`). |
| Private key = 32-byte ML-DSA-44 seed | Same format as `ksr-keygen`, `ksr-wallet` and the faucet's `FAUCET_PRIVATE_KEY`. |
| `ksarovar-pq-keystore` v1 (`tools/internal/pqkeystore`) | Imports `ksr-keygen` files; exported files open in `ksr-wallet address --keystore …`. |

The recovery phrase is standard BIP-39 (English, 24 words), but accounts are
derived with a Ksarovar-specific scheme
(`seed[i] = HMAC-SHA256(bip39Seed, "ksarovar/ml-dsa-44/account/" + i)`), so
only Ksarovar Wallet restores accounts from a phrase. To use an account in the
chain's tools, export its keystore or private key.

## 4. Security model

| Topic | Design |
|---|---|
| Keys at rest | Vault encrypted with scrypt (N=2¹⁷) + AES-256-GCM in `chrome.storage.local`. Keystore exports: scrypt (N=2¹⁸) + AES-256-GCM. |
| Keys in use | After unlocking, keys live in `chrome.storage.session`: memory only, cleared when the browser closes, readable only by the extension (`TRUSTED_CONTEXTS`), never by content scripts or pages. |
| Auto-lock | After 15 minutes without use by default. Locking sends `accountsChanged []` to connected sites. |
| Who can ask for what | Web pages can only call the dapp methods in §5. Export, reveal, settings and removal are accepted only from extension pages, and revealing or exporting asks for the password again. |
| Site identity | Taken from Chrome (`sender.origin` of the top frame), never from the message. |
| Approvals | Every connection, transaction, message signature and network change from a site opens an approval window; closing it rejects. At most 3 waiting requests per site. |
| Chain safety | Before signing, the wallet checks the node's chain ID against the selected network. The chain ID is inside the signed data. |
| Signing domains | Transactions use the context `ksarovar/tx/v1`; messages use the empty context after the Ksarovar prefix, so neither can pass for the other. ECDSA methods are refused (4200). |
| Rendering | `textContent` only, no `innerHTML`; extension CSP `script-src 'self'`. |

**Known limitations.** Not audited (`@noble/post-quantum` is self-audited
only). No hardware wallets (none support ML-DSA yet). No access lists, token
views or typed-data signing. The approval window shows the function selector
and call data, not a decoded call. If another wallet owns `window.ethereum`,
dapps must use EIP-6963 or `window.ksarovar`. Malware on the computer could
read an unlocked wallet's memory, as with any software wallet.

## 5. For dapp developers

The provider follows EIP-1193. It is available as `window.ksarovar`, as
`window.ethereum` when no other wallet has taken it, and through EIP-6963
(`rdns: "local.ksarovar.wallet"`, name "Ksarovar Wallet"), plus the
`ksarovar#initialized` event. The full reference with examples is the developer
docs page `dapps/provider-api.md`.

```js
const provider = window.ksarovar;            // or EIP-6963, or window.ethereum
const [account] = await provider.request({ method: 'eth_requestAccounts' });   // approval window
const hash = await provider.request({
  method: 'eth_sendTransaction',
  params: [{ from: account, to: '0x…', value: '0xde0b6b3a7640000' }],          // 1 KSR, type 0x10
});
// ethers v6: const signer = await new ethers.BrowserProvider(window.ksarovar).getSigner();
```

| Method | Behaviour |
|---|---|
| `eth_requestAccounts`, `wallet_requestPermissions` | Approval window: the user picks the account to share. |
| `eth_accounts`, `eth_coinbase` | The site's account if connected and unlocked, else `[]` / `null`. |
| `eth_chainId`, `net_version` | The selected network (`0x22c1` / `"8897"` on the devnet). |
| `eth_sendTransaction` | Approval window. The wallet fills nonce (from the node), gas and fees and signs a type `0x10` transaction. A `type` other than `0x2` or `0x10`, including blob transactions (`0x11`), is refused; send blobs with `ksr-wallet send-blob`. |
| `ksr_signPersonalMessage [message, address?]` | Approval window. Returns `{address, publicKey, signature, message, precompileInput}`. |
| `ksr_verifyPersonalMessage [address, message, publicKey, signature]` | `true` / `false`, no approval. |
| `ksr_walletInfo` | Name, version, algorithm, transaction type, message prefix, precompile. |
| `wallet_switchEthereumChain`, `wallet_addEthereumChain` | Approval window for configured or new networks; unknown chain → 4902. |
| `wallet_getPermissions`, `wallet_revokePermissions` | Standard. |
| Read methods (`eth_call`, `eth_getBalance`, `eth_getLogs`, …) | Passed to the node. |
| `personal_sign`, `eth_sign`, `eth_signTypedData*`, `eth_signTransaction` | Error 4200: Ksarovar accounts cannot make ECDSA signatures. |

**Errors:** `4001` rejected, `4100` not connected / locked / wrong account,
`4200` unsupported (ECDSA), `4902` unknown chain, `-32002` too many waiting
requests, `-32602` bad parameters; node errors are passed through.

**Events:** `connect`, `accountsChanged`, `chainChanged`.

**Sign-in with a Ksarovar account.** Ask for `ksr_signPersonalMessage` on a
message that contains your domain, a nonce and an expiry. Verify it on chain
with `KsarovarSignatures.isValidPersonalSignature` (POST-QUANTUM.md §6), off
chain with any FIPS 204 library (empty context, over the prefixed message), or
with `ksr_verifyPersonalMessage` through the wallet. The address must equal
`keccak256(publicKey)[12:]`.

## 6. Tests

| Test | Where | What it covers |
|---|---|---|
| `npm test` (`test/e2e.mjs`) | wallet repository, `KSR_REPO=<this repository>` | 43 checks in real Chrome against the running devnet: onboarding, storage checks, dev keystore import, account derivation, a transfer from the popup (type `0x10`, 92,712 gas), a test dapp (connect, rejected and closed approvals, message signatures checked by the `0x12` precompile, ECDSA refusal, lock/unlock events), keystore export into `ksr-wallet`, the faucet's `claim()`, removal. |
| `tests/e2e/pq-verifier.sh` | this repository, `KSR_WALLET=<wallet repository>` | Messages signed with the wallet's own signing code (`src/lib/pq.js`) are verified by the `KsarovarSignatureVerifier` contract on the devnet (9 checks). |

## 7. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| "Cannot reach the Ksarovar node at …" | The devnet is not running (`scripts/net.sh status`), or the RPC URL in Settings → Networks is wrong. |
| "The node at … is chain X, but the wallet is set to chain Y" | The RPC points at another network, or the network's chain ID is wrong. Nothing was signed. |
| A dapp says "no wallet" | Reload the page after installing or reloading the extension. If MetaMask owns `window.ethereum`, the dapp must use EIP-6963 or `window.ksarovar`. |
| `personal_sign` fails with 4200 | Expected: use `ksr_signPersonalMessage`. |
| "Wrong password" when importing a keystore | Use the password the file was made with (for `ksr-keygen` accounts: `secrets/el-passwords/NAME.txt`), not the wallet password. |
