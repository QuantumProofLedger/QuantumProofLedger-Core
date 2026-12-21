import React from 'react';
import Link from '@docusaurus/Link';
import useBaseUrl from '@docusaurus/useBaseUrl';
import Layout from '@theme/Layout';
import CodeBlock from '@theme/CodeBlock';

// Line icons (24×24, stroke = currentColor), same style as the Ksarovar apps.
const PATHS_SVG = {
  shield: 'M12 3l8 3v6c0 4.5-3.4 8.3-8 9-4.6-.7-8-4.5-8-9V6l8-3zm-3.5 9l2.5 2.5 4.5-5',
  block: 'M12 3a9 9 0 100 18 9 9 0 000-18zM5.6 5.6l12.8 12.8',
  chip: 'M8 8h8v8H8zM9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3',
  plug: 'M9 3v5M15 3v5M7 8h10v3a5 5 0 01-10 0V8zM12 16v5',
  pen: 'M4 20l4-1 11-11-3-3L5 16l-1 4zM14 6l3 3',
  ruler: 'M4 16L16 4l4 4L8 20l-4-4zM8 12l2 2M11 9l2 2M14 6l2 2',
  rocket: 'M14 4c3 0 6 3 6 6l-7 7-6-6 7-7zM7 11l-3 1 2 2M13 17l-1 3-2-2M15 9h.01',
  send: 'M4 12l16-8-6 16-3-6-7-2zM11 14l9-10',
  puzzle: 'M10 4a2 2 0 014 0v2h4v4h-2a2 2 0 000 4h2v4h-4v-2a2 2 0 00-4 0v2H6v-4h2a2 2 0 000-4H6V6h4V4z',
  file: 'M7 3h7l5 5v13H7zM14 3v5h5M10 13h6M10 17h6',
  wallet: 'M4 7h14a2 2 0 012 2v9a2 2 0 01-2 2H4zM4 7l11-3v3M16 13.5h.01',
  cube: 'M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3zM4 7.5l8 4.5 8-4.5M12 12v9',
  drop: 'M12 3s6 6.5 6 11a6 6 0 01-12 0c0-4.5 6-11 6-11z',
  check: 'M5 12l4 4 10-10',
};

function Icon({ name }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={PATHS_SVG[name]} />
    </svg>
  );
}

const FEATURES = [
  {
    icon: 'shield',
    tone: 'pq',
    title: 'Quantum-resistant accounts',
    text: 'Every transaction is signed with ML-DSA-44, the NIST FIPS 204 lattice signature. From block 0.',
    to: '/docs/why-post-quantum',
  },
  {
    icon: 'block',
    title: 'No ECDSA attack surface',
    text: 'secp256k1 transactions are rejected by the transaction pool, the RPC and block validation.',
    to: '/docs/concepts/transactions',
  },
  {
    icon: 'chip',
    title: 'The EVM you know',
    text: 'Solidity, the EVM through Osaka, JSON-RPC, EIP-1559 fees and proof of stake with finality.',
    to: '/docs/concepts/compatibility',
  },
  {
    icon: 'plug',
    title: 'Dapp-ready wallet',
    text: 'Ksarovar Wallet gives pages a standard EIP-1193 / EIP-6963 provider. ethers v6 works unchanged.',
    to: '/docs/dapps/provider-api',
  },
  {
    icon: 'pen',
    tone: 'pq',
    title: 'Post-quantum signatures in contracts',
    text: 'ML-DSA-44/65/87 verification precompiles plus a ready-made Solidity library.',
    to: '/docs/contracts/verify-signatures',
  },
  {
    icon: 'ruler',
    title: 'Open, exact specification',
    text: 'Transaction format, signing hash, gas and keystore documented byte for byte.',
    to: '/docs/reference/json-rpc',
  },
];

const APPS = [
  {
    icon: 'wallet',
    title: 'Ksarovar Wallet',
    text: 'A browser extension for Chrome, Brave and Edge that holds ML-DSA-44 accounts.',
    points: ['24-word recovery phrase, several accounts', 'Send, receive (QR), activity, connected sites', 'Approval window for every dapp request'],
    to: '/docs/wallet/install-and-use',
  },
  {
    icon: 'cube',
    title: 'Ksarovar Explorer',
    text: 'A block explorer that runs entirely in the browser and talks to any node over JSON-RPC.',
    points: ['No backend, no database, no indexer', 'Live blocks over WebSocket', 'Checks ML-DSA-44 transaction signatures in the browser'],
    to: '/docs/apps/explorer',
  },
  {
    icon: 'drop',
    tone: 'ok',
    title: 'Ksarovar Faucet',
    text: 'Hands out test KSR from a smart contract. The contract enforces the amount and the cooldown.',
    points: ['No database: limits live on chain', 'Server pays the gas, users only need an address', 'Works with Ksarovar Wallet'],
    to: '/docs/apps/faucet',
  },
];

const PATHS = [
  { icon: 'rocket', title: 'Run a local network', text: 'A proof-of-stake devnet with 64 validators on your computer.', to: '/docs/getting-started/local-network' },
  { icon: 'send', title: 'Send your first transaction', text: 'From Ksarovar Wallet or the ksr-wallet command line, then inspect it in the explorer.', to: '/docs/getting-started/first-transaction' },
  { icon: 'puzzle', title: 'Connect a dapp', text: 'Use ethers, viem or web3 through the Ksarovar Wallet provider.', to: '/docs/dapps/ethers' },
  { icon: 'file', title: 'Deploy a contract', text: 'Compile with Foundry or Hardhat, deploy with a post-quantum signature.', to: '/docs/contracts/deploy' },
];

const ETHERS_EXAMPLE = `import { BrowserProvider, parseEther } from 'ethers';

// Ksarovar Wallet injects an EIP-1193 provider, like any Ethereum wallet.
const provider = new BrowserProvider(window.ksarovar);
const signer = await provider.getSigner();          // the wallet asks the user to connect

// The wallet builds and signs a type 0x10 (ML-DSA-44) transaction.
const tx = await signer.sendTransaction({ to, value: parseEther('1.0') });
await tx.wait();`;

function Card({ icon, tone, title, text, to }) {
  return (
    <Link className="ksr-card" to={to}>
      <div className={`ksr-card__icon${tone ? ` ksr-card__icon--${tone}` : ''}`}><Icon name={icon} /></div>
      <h3>{title}</h3>
      <p>{text}</p>
    </Link>
  );
}

function AppCard({ icon, tone, title, text, points, to }) {
  return (
    <Link className="ksr-app" to={to}>
      <div className="ksr-app__top">
        <div className={`ksr-card__icon${tone ? ` ksr-card__icon--${tone}` : ''}`}><Icon name={icon} /></div>
        <h3>{title}</h3>
      </div>
      <p>{text}</p>
      <ul>{points.map((p) => <li key={p}>{p}</li>)}</ul>
      <span className="ksr-card__more">Read the guide →</span>
    </Link>
  );
}

const hex = (r) => {
  const pts = [];
  for (let i = 0; i < 6; i += 1) {
    const a = (Math.PI / 3) * i - Math.PI / 2;
    pts.push(`${50 + r * Math.cos(a)},${50 + r * Math.sin(a)}`);
  }
  return pts.join(' ');
};

function Orb({ logo }) {
  return (
    <div className="ksr-orb" aria-hidden="true">
      <svg className="o3" viewBox="0 0 100 100"><polygon points={hex(49)} /></svg>
      <svg className="o2" viewBox="0 0 100 100"><polygon points={hex(48)} /></svg>
      <svg className="o1" viewBox="0 0 100 100"><polygon points={hex(40)} /></svg>
      <img src={logo} alt="" />
    </div>
  );
}

export default function Home() {
  const logo = useBaseUrl('/img/ksarovar-logo.jpg');
  return (
    <Layout
      title="Developer documentation"
      description="Build on Ksarovar, the EVM-compatible proof-of-stake chain whose accounts use NIST post-quantum signatures (ML-DSA-44, FIPS 204).">
      <header className="ksr-hero">
        <div className="ksr-hero__glow" />
        <div className="ksr-hero__floor" />
        <div className="ksr-hero__scan" />
        <div className="container">
          <Orb logo={logo} />
          <h1>Build on <span className="ksr-gt">Ksarovar</span></h1>
          <p className="ksr-hero__tagline">
            The EVM chain whose accounts are built to survive quantum computers.
            Same Solidity, same JSON-RPC, with ML-DSA-44 post-quantum signatures on every transaction.
          </p>
          <div className="ksr-hero__buttons">
            <Link className="button button--primary button--lg" to="/docs/intro">Read the docs</Link>
            <Link className="button button--outline button--lg" to="/docs/getting-started/local-network">Quickstart</Link>
          </div>
          <div className="ksr-badges">
            <span className="ksr-badge">Chain ID 8897</span>
            <span className="ksr-badge ksr-badge--pq"><Icon name="shield" />ML-DSA-44 · FIPS 204</span>
            <span className="ksr-badge">Transaction type 0x10</span>
            <span className="ksr-badge">EVM through Osaka</span>
          </div>
        </div>
      </header>

      <main>
        <section className="ksr-section">
          <div className="container">
            <span className="ksr-eyebrow">Why Ksarovar</span>
            <h2>Post-quantum from the first block</h2>
            <p className="ksr-section__lead">
              A large quantum computer could derive an ECDSA private key from its public key.
              Ksarovar accounts never had ECDSA keys, so there is nothing to migrate later.
            </p>
            <div className="ksr-grid ksr-grid--3">
              {FEATURES.map((f) => <Card key={f.title} {...f} />)}
            </div>
          </div>
        </section>

        <section className="ksr-section ksr-section--alt">
          <div className="container">
            <span className="ksr-eyebrow">Apps</span>
            <h2>Wallet, explorer and faucet</h2>
            <p className="ksr-section__lead">
              Three open-source apps that speak Ksarovar's post-quantum transactions. Run them against a local
              network or your own node.
            </p>
            <div className="ksr-apps">
              {APPS.map((a) => <AppCard key={a.title} {...a} />)}
            </div>
          </div>
        </section>

        <section className="ksr-section">
          <div className="container">
            <span className="ksr-eyebrow">For Ethereum developers</span>
            <h2>Your dapp code stays the same</h2>
            <p className="ksr-section__lead">
              Dapps keep calling <code>eth_sendTransaction</code>. The wallet does the post-quantum part.
            </p>
            <div className="ksr-code">
              <CodeBlock language="js" title="dapp.js">{ETHERS_EXAMPLE}</CodeBlock>
            </div>
          </div>
        </section>

        <section className="ksr-section ksr-section--alt">
          <div className="container">
            <span className="ksr-eyebrow">Compare</span>
            <h2>Standard EVM vs. Ksarovar</h2>
            <p className="ksr-section__lead">What changes, and what stays the same.</p>
            <div className="ksr-compare">
              <table>
                <thead>
                  <tr><th></th><th>Standard EVM chain</th><th>Ksarovar</th></tr>
                </thead>
                <tbody>
                  <tr><td>Account signature</td><td>ECDSA (secp256k1)</td><td><strong>ML-DSA-44 (FIPS 204)</strong></td></tr>
                  <tr><td>Known quantum attack on account keys</td><td>Yes (Shor's algorithm)</td><td><strong>None known</strong></td></tr>
                  <tr><td>Valid transaction types</td><td>0x00 to 0x04</td><td><strong>0x10 (blobs: 0x11, opt-in)</strong></td></tr>
                  <tr><td>Address format</td><td>20 bytes</td><td>20 bytes (<code>keccak256(publicKey)[12:]</code>)</td></tr>
                  <tr><td>Solidity, EVM, JSON-RPC, EIP-1559</td><td>✔</td><td>✔ identical</td></tr>
                  <tr><td>Plain transfer</td><td>21,000 gas</td><td>92,712 gas</td></tr>
                </tbody>
              </table>
              <p className="ksr-note">
                Ksarovar is a development network today: not audited and not production-ready. See the <Link to="/docs/roadmap">roadmap</Link>.
              </p>
            </div>
          </div>
        </section>

        <section className="ksr-section">
          <div className="container">
            <span className="ksr-eyebrow">Start here</span>
            <h2>Pick a path</h2>
            <p className="ksr-section__lead">Each one takes minutes, not days.</p>
            <div className="ksr-grid">
              {PATHS.map((p) => <Card key={p.title} {...p} />)}
            </div>
          </div>
        </section>
      </main>
    </Layout>
  );
}
