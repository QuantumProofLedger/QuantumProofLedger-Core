---
id: install-and-use
title: Ksarovar Wallet
sidebar_label: Install and use
description: Build, install and use the Ksarovar Wallet browser extension, which signs ML-DSA-44 transactions and serves dapps.
---

# Ksarovar Wallet

Ksarovar accounts are post-quantum, so MetaMask and other Ethereum wallets
cannot sign Ksarovar transactions. **Ksarovar Wallet** is a browser extension
that can. It manages one ML-DSA-44 account, sends KSR, and gives web pages a
standard Ethereum provider (EIP-1193 and EIP-6963), so most dapps work
unchanged.

| | |
|---|---|
| Browsers | Chrome, Brave, Edge (Chromium 111+, Manifest V3). Firefox and Safari: not yet. |
| Version | 0.1.0 |
| Signing core | Go compiled to WebAssembly: the same code paths the node uses |
| Status | Tested end to end in real Chrome against a devnet. **Not audited.** |

:::caution
Do not hold significant value in the wallet before it has been externally
audited.
:::

## Build and install

The wallet is built from the Ksarovar source:

```bash
scripts/build-wallet.sh
```

```text
==> Wallet 0.1.0
    sha256 …  wallet/extension/core/ksr.wasm
    sha256 …  bin/ksarovar-wallet.zip
    Load unpacked: wallet/extension
```

The build is reproducible: the same source and toolchain give the same
`ksr.wasm`, and the script prints its SHA-256.

Then in the browser:

1. Open `chrome://extensions` (Brave: `brave://extensions`, Edge: `edge://extensions`).
2. Turn on **Developer mode** (top right).
3. Click **Load unpacked** and choose the `wallet/extension` folder.
4. Click the puzzle icon in the toolbar and pin **Ksarovar Wallet**.

## Create or import an account

**New account:** click **Create a new account** and choose a password (at
least 8 characters). The next screen shows your **seed**: 64 hexadecimal
characters, shown once.

:::danger The seed is your account
Write it down on paper and keep it offline. Anyone who sees it can take your
KSR. If you forget the password, the seed is the only way back.
:::

**Import:** choose **Import**, then either

* **Seed**: paste the 64 hex characters, or
* **Keystore file**: a `ksarovar-pq-keystore` JSON file (from `ksr-keygen`,
  `ksr-wallet new`, or this wallet's *Download keystore*) and its password.

Then choose a wallet password.

**Local network:** import `secrets/el-keystore/dev.json` with the password in
`secrets/el-passwords/dev.txt` to get the pre-funded `dev` account (10,000 KSR).

## Everyday use

| Task | How |
|---|---|
| Receive | Copy the address from the main screen. |
| Send KSR | **Send** → address and amount (optional hex data under *Advanced*) → **Review** → **Sign & send**. The screen follows the transaction until it is in a block. |
| Lock / unlock | **Lock**, or wait for the auto-lock (default 15 minutes without use). Unlocking takes about a second (scrypt). |
| Connected sites | *Connected sites* tab → **Disconnect**. |
| Back up | Settings → **Download keystore** (encrypted file; also opens in `ksr-wallet`), or **Show seed** (asks for the password). |
| Change network | Settings → RPC URL, chain ID, auto-lock minutes. For hosts other than `127.0.0.1` / `localhost`, the browser asks for permission to reach them. |
| Remove the wallet | Settings → type `REMOVE`. Deletes the encrypted key, connections and history from this browser. Without a backup the funds are lost. |

**Fees.** The review screen shows the gas, the maximum fee and the maximum
total. A plain transfer uses 92,712 gas. The wallet estimates gas with the
node, uses the node's suggested tip (at least 1 wei) and sets the maximum fee
to `2 × baseFee + tip`.

## Using dapps

Open the dapp and click its "Connect wallet" button. A Ksarovar Wallet window
opens for each request:

* **Connect this site?** Check the website address shown in bold, then click **Connect**.
* **Approve transaction**: shows the recipient, amount, gas and maximum fee.
* **Sign a message?**: shows the text to sign. Only sign messages you understand.

Closing a window is the same as rejecting.

If a dapp asks for `personal_sign` or "typed data" signatures, it was written
for Ethereum's ECDSA keys and gets a clear error. It needs to use
`ksr_signPersonalMessage` instead: see [Sign-in with Ksarovar](../dapps/sign-in.md).

## Troubleshooting

| You see | Do this |
|---|---|
| "Cannot reach the Ksarovar node at …" | Start the network, or fix the RPC URL in Settings. |
| "The node at … is chain X, but the wallet is set to chain Y" | The RPC URL points at another network, or the chain ID in Settings is wrong. Nothing was signed. |
| A dapp says "no wallet" | Reload the page after installing or reloading the extension. If MetaMask owns `window.ethereum`, the dapp must use EIP-6963 or `window.ksarovar`. |
| `personal_sign` fails with error 4200 | Expected. Use `ksr_signPersonalMessage`. |
| "Wrong password." when importing a keystore | The *keystore* password is the one the file was created with, not your new wallet password. |
| The extension stopped working after a rebuild | Click the reload arrow on the extension in `chrome://extensions`, then reload open dapp pages. |
| A transaction stays pending | Check that the node is synced, and that the tip is at least 1 wei. |

Next: [how the wallet protects your key](security-model.md).
