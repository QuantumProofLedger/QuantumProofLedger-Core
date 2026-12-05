---
id: security-model
title: Wallet security model
sidebar_label: Security model
description: How the Ksarovar Wallet stores keys, isolates web pages, approves requests and protects against wrong-chain signing.
---

# Wallet security model

## Architecture

```mermaid
flowchart LR
    subgraph PAGE["Web page (dapp)"]
        P["window.ksarovar<br/>window.ethereum<br/>EIP-6963 announce<br/>(inpage.js)"]
    end
    subgraph EXT["Extension"]
        C["content.js<br/>(isolated relay)"]
        B["Service worker<br/>approvals · sites · node RPC"]
        W["ksr.wasm (Go)<br/>ML-DSA-44 · keystore"]
        U["Popup and<br/>approval windows"]
    end
    N["Ksarovar node<br/>JSON-RPC"]
    P <-->|postMessage| C
    C <-->|runtime messages| B
    B --- W
    U <-->|"runtime messages<br/>(extension pages only)"| B
    B <-->|HTTP| N
```

The seed is only ever used inside the service worker and its WebAssembly
core. Web pages and the content script never see it.

## Controls

| Topic | Design |
|---|---|
| Key at rest | The 32-byte seed, encrypted in the [`ksarovar-pq-keystore`](../reference/keystore-format.md) format (scrypt N=2¹⁸ + AES-256-GCM), in the extension's local storage. Before saving, the wallet decrypts the new file once to check it. |
| Key in use | After unlocking, the seed is kept in session storage: in memory only, cleared when the browser closes, readable only by the extension's own pages and worker, never by content scripts or web pages. |
| Auto-lock | Clears the session after the configured minutes without signing activity (default 15). Locking sends `accountsChanged []` to connected sites. |
| Who can ask for what | Web pages can only call the [dapp methods](../dapps/provider-api.md). Export, seed reveal and settings are accepted only from the extension's own pages; the worker checks the sender URL. |
| Site identity | Taken from the browser (the top frame's origin), never from the message itself. Only `http(s)` top-level pages are served. |
| Approvals | Connecting, every transaction and every message signature open an approval window showing the requesting site. Closing the window rejects. At most 3 waiting requests per site. |
| Chain safety | Before signing, the wallet asks the node for its chain ID and refuses if it differs from the configured one. The chain ID is inside the signed data, so a transaction is never valid on another chain. |
| Signing domains | Transactions use the FIPS 204 context `ksarovar/tx/v1`; messages use the empty context after the `"\x19Ksarovar Signed Message:\n"` prefix. A site cannot get a transaction signed by disguising it as a message, or the reverse. ECDSA methods are refused. |
| Nonce | Fetched from the node (`pending`) at signing time. A nonce suggested by a site is ignored. |
| Self-check | The core verifies every signature before returning it, and the worker checks that the node returns the expected transaction hash. |
| Randomness | `crypto.getRandomValues` (through Go's `crypto/rand`) for keys, salts and hedged signatures. |

## Known limitations

* One account per wallet.
* No hardware-wallet support: no hardware wallet implements ML-DSA yet.
* No access lists in wallet-built transactions.
* If another wallet owns `window.ethereum`, dapps reach Ksarovar Wallet through
  EIP-6963 or `window.ksarovar`.
* The approval window shows the call-data size and function selector, not a
  decoded function call.
* **Not externally audited.** The browser's extension process holds the
  unlocked seed in memory; malware on the computer can read it, as with any
  software wallet.

## Testing

The wallet is covered by three layers of automated tests:

| Layer | What it checks |
|---|---|
| Go core (native and compiled to WebAssembly) | Byte-for-byte agreement with the node's own transaction code (encoding, hash, signing hash, sender), chain binding, malformed input, message signing checked by the `0x12` precompile, context separation, keystore round trip. |
| Built `ksr.wasm` in Node.js | Every export, error handling, decrypting real keystores, a live transaction (accepted, same hash; replay and wrong chain refused), message signatures verified on chain. |
| The extension in real Chrome | Onboarding, password rules, storage checks, lock/unlock, sending, a test dapp (connect/reject, transfers, contract deployment, closed approvals, node errors, message signing, ECDSA refusal, chain switching), worker restart, chain mismatch, disconnect, keystore export and import, seed reveal, removal; plus ethers v6 against the provider. |
