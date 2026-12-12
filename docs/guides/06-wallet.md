# 06 – Wallet: send KSR and use dapps from the browser

Ksarovar accounts are **post-quantum**: their keys are ML-DSA-44 keys, which
stay secure against quantum computers. MetaMask and other Ethereum wallets
can't sign Ksarovar transactions. This guide sets up **Ksarovar Wallet**, a
browser extension that can. It is its own repository,
`QuantumProofLedger-Wallet`; there is nothing to build.

Time: about 10 minutes. The technical reference is [WALLET.md](../WALLET.md).

## What you need

| | |
|---|---|
| Browser | Google Chrome, Brave or Edge (Chromium 111+) |
| Network | a running Ksarovar network. On your own computer: [01 – Local setup](01-local-setup.md) |
| Wallet | the `QuantumProofLedger-Wallet` folder |

## Step 1 – Add it to the browser

1. Open `chrome://extensions` (Brave: `brave://extensions`, Edge: `edge://extensions`).
2. Turn on **Developer mode** (top right).
3. Click **Load unpacked** and choose the `QuantumProofLedger-Wallet` folder.
4. Click the puzzle icon in the toolbar and pin **Ksarovar Wallet**.

A welcome tab opens. The wallet is already set to the local devnet (chain
8897, RPC `http://127.0.0.1:8545`).

## Step 2 – Create or import a wallet

**A new wallet:** click **Create a new wallet** and choose a password (at least
8 characters). The next screen shows your **24-word recovery phrase**. Write it
down in order, then confirm three of the words.

> The phrase *is* your wallet. Keep it on paper, offline. Anyone who sees it can
> take the KSR in every account made from it. If you forget the password, the
> phrase is the only way back. Don't reuse a phrase from an Ethereum wallet.

**The funded devnet account** (local network only): click **I already have a
wallet** → **Keystore**, choose `secrets/el-keystore/dev.json`, and enter the
password from `secrets/el-passwords/dev.txt` as the keystore password. Then
choose a wallet password. The account holds about 10,000 KSR. If the wallet
already exists, use the account name → **Import** → keystore file instead.

**An account you already have:** import its private key (64 hex characters) or
its keystore file. Files from `ksr-keygen`, `bin/ksr-wallet new` and the
wallet's own *Download keystore file* all work.

## Step 3 – Get KSR (new accounts)

Click **Faucet** (it copies your address and opens the local faucet), or send
KSR from a funded account, for example the devnet's dev account:

```bash
bin/ksr-wallet send --dev dev --to 0xYourAddress --value 20ksr
```

The balance appears within one block (12 seconds).

## Step 4 – Send KSR

1. Click **Send**.
2. Enter the recipient address and the amount, for example `1.25`.
3. Click **Review**. The wallet shows the gas (92,712 for a plain transfer),
   the maximum fee and the maximum total.
4. Click **Sign & send**. The screen follows the transaction until it is in a
   block. It also appears under **Activity**.

## Step 5 – Use a dapp

Open the dapp's website and click its "Connect wallet" button. A Ksarovar
Wallet window opens for each request:

* **wants to connect**: check the site address and pick the account to share.
* **wants you to send**: shows the recipient, amount, gas and maximum fee. Click **Sign & send** or **Reject**.
* **asks you to sign a message**: shows the text. Only sign messages you understand.

Closing a window is the same as rejecting. To disconnect a site later, open
the **Sites** tab.

> If the dapp asks for `personal_sign` or "typed data" signatures, it is
> written for Ethereum's ECDSA keys and fails with a clear error. It needs
> to use `ksr_signPersonalMessage` instead ([WALLET.md](../WALLET.md) §5).

## Step 6 – Lock, back up, settings

* **Settings → Lock now** locks the wallet. It also locks itself after 15
  minutes without use.
* **Settings → Reveal recovery phrase** shows the phrase after you enter the password.
* **Account menu (⋯) → Download keystore file** saves an encrypted backup of one
  account; it opens in `ksr-wallet` too.
* **Network pill / Settings → Networks** connects to another Ksarovar node. For a
  server other than this computer, the browser asks for permission to reach it.
* **Settings → Danger zone → Remove wallet from this browser** deletes the
  wallet. Make sure you have the phrase (and keystore files for imported
  accounts) first.

## Check that everything works

With the local network running (and optionally the faucet on port 3000), from
the wallet folder:

```bash
KSR_REPO=/path/to/QuantumProofLedger-Core npm test
```

It runs 43 checks in a throw-away Chrome profile. From this repository,
`tests/e2e/pq-verifier.sh` checks the wallet's message signatures on chain.

## Problems

| You see | Do this |
|---|---|
| "Cannot reach the Ksarovar node" | Start the network (`scripts/net.sh status`), or fix the RPC URL in Settings → Networks. |
| "The node … is chain X, but the wallet is set to chain Y" | The RPC URL points at another network, or the chain ID is wrong. Nothing was signed. |
| A dapp doesn't see the wallet | Reload the page. If MetaMask is also installed, the dapp must support choosing a wallet (EIP-6963). |
| "Wrong password" while importing a keystore | The *keystore* password is the one the file was made with (for `ksr-keygen` accounts: `secrets/el-passwords/NAME.txt`). |
| The extension misbehaves after updating its files | Click the reload arrow on the extension in `chrome://extensions`, then reload open dapp pages. |
