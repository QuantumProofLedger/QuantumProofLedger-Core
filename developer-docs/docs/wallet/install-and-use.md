---
id: install-and-use
title: Ksarovar Wallet
sidebar_label: Wallet
description: Install and use Ksarovar Wallet, the browser extension that holds ML-DSA-44 accounts, sends KSR and serves dapps.
---

# Ksarovar Wallet

Ksarovar accounts use post-quantum keys, so MetaMask and other Ethereum wallets
cannot sign Ksarovar transactions. **Ksarovar Wallet** is a browser extension
that can. It works like the Ethereum wallets you know: a recovery phrase,
several accounts, send, receive, activity and connected sites. Web pages get a
standard Ethereum provider (EIP-1193 and EIP-6963), so most dapps work
unchanged.

| | |
|---|---|
| Browsers | Chrome, Brave, Edge (Chromium 111+, Manifest V3). Firefox and Safari: not yet. |
| Version | 1.0.0 |
| Signing | ML-DSA-44 (FIPS 204), in JavaScript in the extension's service worker |
| Status | Tested end to end in real Chrome against a devnet (43 checks). **Not audited.** |

:::caution
Do not hold significant value in the wallet before it has been externally
audited.
:::

## Install

The wallet is a plain folder of files: there is nothing to build.

1. Get the `ksarovar-wallet` folder from the Ksarovar apps.
2. Open `chrome://extensions` (Brave: `brave://extensions`, Edge: `edge://extensions`).
3. Turn on **Developer mode** (top right).
4. Click **Load unpacked** and choose the `ksarovar-wallet` folder.
5. Click the puzzle icon in the toolbar and pin **Ksarovar Wallet**.

A welcome tab opens. After you update the files, click the reload arrow on the
extension's card, then reload any open dapp pages.

:::note Install only one Ksarovar wallet
The node source also contains a minimal reference wallet (`wallet/extension`,
version 0.1.0: one account, seed only). It offers the same dapp API and uses
the same `window.ksarovar` name, so install one or the other, not both.
:::

## Create a wallet

1. Click **Create a new wallet** and choose a password (at least 8 characters).
   The password encrypts the wallet on this computer only.
2. The next screen shows your **24-word recovery phrase**. Write it down in order.
3. Confirm three of the words to finish.

:::danger The recovery phrase is your wallet
Keep it on paper, offline. Anyone who sees it can take the KSR in every
account made from it. If you forget the password, the phrase is the only way
back.
:::

The phrase uses the standard BIP-39 English word list, but Ksarovar accounts
are made from it with a Ksarovar-specific scheme (see
[Accounts and keys](../concepts/accounts-and-keys.md#recovery-phrases)).
**Do not reuse a phrase from an Ethereum wallet**, and do not type your
Ksarovar phrase into other wallets.

## Import a wallet or an account

**I already have a wallet** on the welcome screen accepts:

| Import | What it is |
|---|---|
| **Phrase** | The 24-word phrase from another Ksarovar Wallet. Restores account 1, 2, 3 … as you add them. |
| **Private key** | A 32-byte ML-DSA-44 seed (64 hex characters), the key format of `ksr-keygen` and `ksr-wallet`. |
| **Keystore** | A [`ksarovar-pq-keystore`](../reference/keystore-format.md) file and its password. |

Once the wallet exists, add more accounts from the account menu: **Add
account** makes the next account from your phrase; **Import** adds an account
from a private key or a keystore file. Imported accounts are not restored by
the phrase, so back them up separately.

**Local network:** import the pre-funded `dev` keystore of your local network
(see [Run a local network](../getting-started/local-network.md)) to start with
10,000 KSR, or use the [faucet](../apps/faucet.md).

## Everyday use

| Task | How |
|---|---|
| Receive | **Receive** shows a QR code and the checksummed address, with a copy button. |
| Send KSR | **Send** → address and amount → **Review** (gas, maximum fee and total) → **Sign & send**. The screen follows the transaction until it is in a block. |
| Activity | The **Activity** tab lists your recent transfers, found by scanning recent blocks. Each entry links to the explorer. |
| Get test KSR | **Faucet** copies your address and opens the network's faucet. |
| Look up an account | **Explorer** opens the account in the network's [block explorer](../apps/explorer.md). |
| Switch account | Click the account name at the top. |
| Rename or remove an account | Account menu (⋯). Removing asks for the password. |
| Connected sites | The **Sites** tab: change which account a site sees, or disconnect it. |
| Networks | The network pill at the top, or Settings → add or edit a network (name, RPC URL, chain ID, symbol, explorer, faucet). For hosts other than `127.0.0.1` / `localhost`, the browser asks for permission to reach them. |
| Lock | Settings → **Lock now**, or wait for the auto-lock (15 minutes without use by default). |
| Full-page view | Settings → **Open in a tab**. |
| Security facts | The **Security** tab shows the account's post-quantum details and links to the explorer's signature check. |

**Fees.** A plain transfer uses 92,712 gas. The wallet estimates gas with the
node, uses the node's suggested tip (at least 1 wei) and sets the maximum fee
to `2 × baseFee + tip`. You pay only for the gas used, at the actual base fee.

## Back up

| Backup | Covers | How |
|---|---|---|
| Recovery phrase | Every account made from the phrase | Settings → **Reveal recovery phrase** (asks for the password) |
| Keystore file | One account | Account menu → **Download keystore file**. Encrypted with a password you choose; opens in `ksr-wallet` and other Ksarovar tools. |
| Private key | One account | Account menu → **Show private key** (asks for the password) |

To use an account from this wallet in other tools (for example `ksr-wallet` or
a server that signs with a seed), export its keystore file or private key.
Only Ksarovar Wallet can restore accounts from the recovery phrase.

## Using dapps

Open the dapp and click its "Connect wallet" button. A Ksarovar Wallet window
opens for each request and shows the requesting site at the top:

| Window | What to check |
|---|---|
| **wants to connect** | The site address, and the account you want to share (you choose). Each site sees only the account you picked for it. |
| **wants you to send** / **contract call** | Amount, recipient, network, gas, maximum fee and total. For contract calls, the function selector and the call data. |
| **asks you to sign a message** | The text. Only sign messages you understand. |
| **wants to switch / add a network** | The network name, chain ID and RPC URL. Add only networks you trust. |

Closing a window is the same as rejecting. If the wallet is locked, the window
asks you to unlock it first.

If a dapp asks for `personal_sign` or "typed data" signatures, it was written
for Ethereum's ECDSA keys and gets a clear error. It needs to use
`ksr_signPersonalMessage` instead: see [Sign-in with Ksarovar](../dapps/sign-in.md).

## Remove the wallet

Settings → **Danger zone** → **Remove wallet from this browser**. This deletes the encrypted
vault, connections and settings from this browser. Without the recovery phrase
(and keystore files for imported accounts) the funds are lost.

## Troubleshooting

| You see | Do this |
|---|---|
| "Node offline", or "Cannot reach the Ksarovar node at …" | Start the network, or fix the RPC URL in Settings → Networks. |
| "The node at … is chain X, but the wallet is set to chain Y" | The RPC URL points at another network, or the chain ID is wrong. Nothing was signed. |
| A dapp says "no wallet" | Reload the page after installing or reloading the extension. If MetaMask owns `window.ethereum`, the dapp must use EIP-6963 or `window.ksarovar`. |
| `personal_sign` fails with error 4200 | Expected. Use `ksr_signPersonalMessage`. |
| "Wrong password" when importing a keystore | Use the password the *file* was created with, not your wallet password. |
| "This is not a valid recovery phrase" | Check the spelling and order of the 24 words. Phrases from Ethereum wallets give different accounts. |
| The approval window does not appear | Check other windows and screens; it opens as a small separate window. Too many waiting requests from one site (more than 3) are refused. |
| A transaction stays pending | Check that the node is synced and producing blocks (one every 12 seconds on a devnet). |

Next: [how the wallet protects your keys](security-model.md).
