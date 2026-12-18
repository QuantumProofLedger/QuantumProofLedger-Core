---
id: security-model
title: Wallet security model
sidebar_label: Wallet security model
description: How Ksarovar Wallet stores keys, derives accounts from the recovery phrase, isolates web pages, approves requests and protects against wrong-chain signing.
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
        B["Service worker<br/>vault · accounts · approvals<br/>ML-DSA-44 signing · node RPC"]
        U["Popup and<br/>approval windows"]
    end
    N["Ksarovar node<br/>JSON-RPC"]
    P <-->|postMessage| C
    C <-->|runtime messages| B
    U <-->|"runtime messages<br/>(extension pages only)"| B
    B <-->|HTTP| N
```

Keys are decrypted and used only inside the service worker. Web pages and the
content script never see them.

## Cryptography

| Part | Choice |
|---|---|
| Account keys | ML-DSA-44 (FIPS 204). A key is made from a 32-byte seed with `ML-DSA-44.KeyGen(seed)`; the address is `keccak256(publicKey)[12:]`. |
| Transactions | Type `0x10`, signed with the FIPS 204 context `ksarovar/tx/v1` (see [Transactions](../concepts/transactions.md)). |
| Messages | `"\x19Ksarovar Signed Message:\n" + length + message`, signed with the empty context, checkable on chain with the [`0x12` precompile](../reference/precompiles.md). |
| Recovery phrase | 24 BIP-39 words = 256 bits of entropy. A quantum computer running Grover's search still faces about 2¹²⁸ work. |
| Vault | scrypt (N = 2¹⁷, r = 8, p = 1) + AES-256-GCM. |
| Keystore files | The chain's [`ksarovar-pq-keystore`](../reference/keystore-format.md) format: scrypt (N = 2¹⁸) + AES-256-GCM. |
| Libraries | [`@noble/post-quantum`](https://github.com/paulmillr/noble-post-quantum) (ML-DSA), [`@noble/hashes`](https://github.com/paulmillr/noble-hashes) (Keccak, SHA-2, HMAC, scrypt), [`@scure/bip39`](https://github.com/paulmillr/scure-bip39) (phrases), bundled into the extension. `@noble/hashes` and `@scure/bip39` have been independently audited; `@noble/post-quantum` is self-audited and has not been independently audited yet. |
| Randomness | `crypto.getRandomValues` for phrases, seeds, salts and nonces. |

### Accounts from the recovery phrase

There is no standard yet for deriving ML-DSA keys from a BIP-39 phrase. Ksarovar
Wallet uses this scheme:

```text
bip39Seed = BIP-39 seed of the phrase (PBKDF2-HMAC-SHA512, empty passphrase)
seed[i]   = HMAC-SHA256(key = bip39Seed, message = "ksarovar/ml-dsa-44/account/" + i)
key[i]    = ML-DSA-44.KeyGen(seed[i])          (i = 0, 1, 2, …)
```

`seed[i]` is the account's private key: the same 32-byte value that
`ksr-keygen` and `ksr-wallet` use, so an exported account works in every
Ksarovar tool. The derivation is one-way: a leaked account key does not reveal
the phrase or the other accounts.

## Controls

| Topic | Design |
|---|---|
| Keys at rest | One encrypted vault in the extension's local storage holds the phrase and the seeds of imported accounts. No secret is stored in plain text; the test suite checks this. |
| Keys in use | After unlocking, the decrypted vault is kept in session storage: in memory only, cleared when the browser closes, and readable only by the extension's own pages and worker, never by content scripts or web pages. |
| Auto-lock | Clears the session after the configured minutes without use (default 15). Locking sends `accountsChanged []` to connected sites. |
| Re-authentication | Revealing the phrase or a private key, exporting a keystore and removing an account ask for the password again. |
| Who can ask for what | Web pages can only call the [dapp methods](../dapps/provider-api.md). Wallet functions (export, reveal, settings) are accepted only from the extension's own pages. |
| Site identity | Taken from the browser (the top frame's origin), never from the message itself. |
| Per-site accounts | The user chooses which account each site sees. A site never learns the other accounts. |
| Approvals | Connecting, every transaction, every message signature and every network switch or addition open an approval window showing the requesting site. Closing the window rejects. At most 3 waiting requests per site, and a request is answered only once. |
| Chain safety | Before signing, the wallet asks the node for its chain ID and refuses if it differs from the selected network. The chain ID is inside the signed data, so a transaction is never valid on another chain. |
| Signing domains | Transactions and messages use different FIPS 204 contexts and a message prefix, so a site cannot get a transaction signed by disguising it as a message, or the reverse. ECDSA methods are refused (error 4200). |
| Nonce | Fetched from the node (`pending`) at signing time. A nonce suggested by a site is ignored. |
| Self-check | The wallet verifies every signature before sending it and checks that the node returns the expected transaction hash. |
| Rendering | Extension pages insert text with `textContent` only and run under the CSP `script-src 'self'; object-src 'none'`. |

## Known limitations

* No hardware-wallet support: no hardware wallet implements ML-DSA yet.
* The phrase derivation is specific to Ksarovar Wallet. Other tools restore
  accounts from keystore files or private keys, not from the phrase.
* No access lists in wallet-built transactions.
* If another wallet owns `window.ethereum`, dapps reach Ksarovar Wallet through
  EIP-6963 or `window.ksarovar`.
* The approval window shows the call-data size and function selector, not a
  decoded function call.
* **Not externally audited.** The browser's extension process holds the
  unlocked keys in memory; malware on the computer can read them, as with any
  software wallet.

## Testing

An end-to-end test loads the extension into a fresh Chrome profile and runs 43
checks against a live devnet:

| Area | What it checks |
|---|---|
| Onboarding | Password rules, the 24-word phrase and word quiz, no secret in plain storage. |
| Compatibility | Importing a `ksr-keygen` keystore; an exported keystore opens in the Go `ksr-wallet`. |
| Accounts and sending | Deriving a second account from the phrase; a popup send (type `0x10`, 92,712 gas) mined on chain. |
| Dapps | Connect, reject and closed-window flows (4001), transactions, message signatures accepted by the `0x12` precompile, ECDSA refusal (4200), lock and unlock events. |
| Faucet | The faucet's "Use wallet" button and a `claim()` contract call. |
| Removal | Removing the wallet clears its storage. |

Separately, the signing code is cross-checked against the node's format: the
signing hash matches an independent RLP encoder, and keystores round-trip with
the Go tools.
