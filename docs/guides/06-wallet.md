# 06 – Wallet: send KSR and use dapps from the browser

Ksarovar accounts are **post-quantum**: their keys are ML-DSA-44 keys, which
stay secure against quantum computers. MetaMask and other Ethereum wallets
can't sign Ksarovar transactions. This guide sets up **Ksarovar Wallet**, a
browser extension that can.

Time: about 10 minutes. The technical reference is [WALLET.md](../WALLET.md).

## What you need

| | |
|---|---|
| Browser | Google Chrome, Brave or Edge (any recent version) |
| Network | a running Ksarovar network. On your own computer: [01 – Local setup](01-local-setup.md) |
| Project | the `ksarovar/` folder with `scripts/build.sh` done |

## Step 1 – Build the wallet

```bash
scripts/build-wallet.sh
```

You should see:

```
==> Wallet 0.1.0
    sha256 …  …/wallet/extension/core/ksr.wasm
    sha256 …  …/bin/ksarovar-wallet.zip
    Load unpacked: …/wallet/extension
```

## Step 2 – Add it to the browser

1. Open `chrome://extensions` (Brave: `brave://extensions`, Edge: `edge://extensions`).
2. Turn on **Developer mode** (top right).
3. Click **Load unpacked** and choose the folder `ksarovar/wallet/extension`.
4. Click the puzzle icon in the toolbar and pin **Ksarovar Wallet**.

## Step 3 – Create or import an account

Click the wallet icon.

**A new account:** click **Create a new account** and choose a password (at
least 8 characters). The next screen shows your **seed**: 64 hex characters.

> The seed *is* your account. Write it down on paper and keep it somewhere
> safe and offline. Anyone who sees it can take your KSR. If you forget the
> password, the seed is the only way back.

Tick "I have saved the seed" and click **Continue**.

**The funded devnet account** (local network only): click **Import** →
**Keystore file**, choose `secrets/el-keystore/dev.json`, and enter the
password from `secrets/el-passwords/dev.txt` as the keystore password. Then
choose a wallet password. The account holds about 10,000 KSR.

**Another account you already have:** paste its seed under **Seed**, or import
its keystore file. Files from `ksr-keygen`, `bin/ksr-wallet new` and this
wallet's *Download keystore* all work.

## Step 4 – Get KSR (new accounts)

Copy your address with **Copy** and send KSR to it from a funded account, for
example the devnet's dev account:

```bash
bin/ksr-wallet send --dev dev --to 0xYourAddress --value 20ksr
```

The balance appears in the wallet within one block (12 seconds).

## Step 5 – Send KSR

1. Click **Send**.
2. Enter the recipient address and the amount, for example `1.25`.
3. Click **Review**. The wallet shows the gas (92,712 for a plain transfer),
   the maximum fee and the maximum total.
4. Click **Sign & send**. The screen says "Confirmed in block …" when the
   transaction is in a block. It also appears under **Activity**.

## Step 6 – Use a dapp

Open the dapp's website and click its "Connect wallet" button. A Ksarovar
Wallet window asks:

* **Connect this site?** Check the website address shown in bold, then click **Connect**.
* **Approve transaction**: shows the recipient, amount, gas and maximum fee. Click **Sign & send** or **Reject**.
* **Sign a message?**: shows the text to sign. Only sign messages you understand.

Closing a window is the same as rejecting. To disconnect a site later, open
the wallet → **Connected sites** → **Disconnect**.

> If the dapp asks for `personal_sign` or "typed data" signatures, it is
> written for Ethereum's ECDSA keys and fails with a clear error. It needs
> to use `ksr_signPersonalMessage` instead ([WALLET.md](../WALLET.md) §5).

## Step 7 – Lock, back up, settings

* **Lock** locks the wallet now. It also locks itself after 15 minutes
  without use (Settings → *Lock after*).
* **Settings → Download keystore** saves an encrypted backup file. It opens
  with your wallet password.
* **Settings → Show seed** shows the seed again after you enter the password.
* **Settings → Node RPC URL / Chain ID** connect to another Ksarovar node. For a
  server other than this computer, the browser asks for permission to reach it.
* **Settings → Remove wallet** (type `REMOVE`) deletes the account from this
  browser. Make sure you have the seed or the keystore first.

## Check that everything works

With the local network running:

```bash
tests/wallet/run.sh
```

It ends with `85 passed, 0 failed` (79 without the optional ethers test; see
[WALLET.md](../WALLET.md) §6).

## Problems

| You see | Do this |
|---|---|
| "Cannot reach the Ksarovar node" | Start the network (`scripts/net.sh status`), or fix the RPC URL in Settings. |
| "The node … is chain X, but the wallet is set to chain Y" | The RPC URL points at another network, or the Chain ID in Settings is wrong. Nothing was signed. |
| A dapp doesn't see the wallet | Reload the page. If MetaMask is also installed, the dapp must support choosing a wallet (EIP-6963). |
| "Wrong password." while importing a keystore | The *keystore* password is the one the file was made with (for `ksr-keygen` accounts: `secrets/el-passwords/NAME.txt`). |
| The extension stopped working after `scripts/build-wallet.sh` | Click the reload arrow on the extension in `chrome://extensions`, then reload open dapp pages. |
