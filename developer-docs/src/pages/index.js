import React from 'react';
import Link from '@docusaurus/Link';
import useBaseUrl from '@docusaurus/useBaseUrl';
import Layout from '@theme/Layout';
import CodeBlock from '@theme/CodeBlock';

const FEATURES = [
  {
    icon: '🛡️',
    title: 'Quantum-resistant accounts',
    text: 'Every transaction is signed with ML-DSA-44, the NIST FIPS 204 lattice signature. From block 0.',
    to: '/docs/why-post-quantum',
  },
  {
    icon: '🚫',
    title: 'No ECDSA attack surface',
    text: 'secp256k1 transactions are rejected by the transaction pool, the RPC and block validation.',
    to: '/docs/concepts/transactions',
  },
  {
    icon: '⚙️',
    title: 'The EVM you know',
    text: 'Solidity, the EVM through Osaka, JSON-RPC, EIP-1559 fees and proof of stake with finality.',
    to: '/docs/concepts/compatibility',
  },
  {
    icon: '🔌',
    title: 'Dapp-ready wallet',
    text: 'Ksarovar Wallet gives pages a standard EIP-1193 / EIP-6963 provider. ethers v6 works unchanged.',
    to: '/docs/dapps/provider-api',
  },
  {
    icon: '✍️',
    title: 'Post-quantum signatures in contracts',
    text: 'ML-DSA-44/65/87 verification precompiles plus a ready-made Solidity library.',
    to: '/docs/contracts/verify-signatures',
  },
  {
    icon: '📐',
    title: 'Open, exact specification',
    text: 'Transaction format, signing hash, gas and keystore documented byte for byte.',
    to: '/docs/reference/json-rpc',
  },
];

const PATHS = [
  { icon: '🚀', title: 'Run a local network', text: 'Four nodes and 64 validators on your computer in about 30 minutes.', to: '/docs/getting-started/local-network' },
  { icon: '💸', title: 'Send your first transaction', text: 'From the browser wallet or the ksr-wallet command line.', to: '/docs/getting-started/first-transaction' },
  { icon: '🧩', title: 'Connect a dapp', text: 'Use ethers, viem or web3 through the Ksarovar Wallet provider.', to: '/docs/dapps/ethers' },
  { icon: '📜', title: 'Deploy a contract', text: 'Compile with Foundry or Hardhat, deploy with a post-quantum signature.', to: '/docs/contracts/deploy' },
];

const ETHERS_EXAMPLE = `import { BrowserProvider, parseEther } from 'ethers';

// Ksarovar Wallet injects an EIP-1193 provider, like any Ethereum wallet.
const provider = new BrowserProvider(window.ksarovar);
const signer = await provider.getSigner();          // the wallet asks the user to connect

// The wallet builds and signs a type 0x10 (ML-DSA-44) transaction.
const tx = await signer.sendTransaction({ to, value: parseEther('1.0') });
await tx.wait();`;

function Card({ icon, title, text, to }) {
  return (
    <Link className="ksr-card" to={to}>
      <div className="ksr-card__icon" aria-hidden="true">{icon}</div>
      <h3>{title}</h3>
      <p>{text}</p>
    </Link>
  );
}

export default function Home() {
  const logo = useBaseUrl('/img/logo.svg');
  return (
    <Layout
      title="Developer documentation"
      description="Build on Ksarovar, the EVM-compatible proof-of-stake chain whose accounts use NIST post-quantum signatures (ML-DSA-44, FIPS 204).">
      <header className="ksr-hero">
        <div className="container">
          <img className="ksr-hero__logo" src={logo} alt="" />
          <h1>Build on Ksarovar</h1>
          <p className="ksr-hero__tagline">
            The EVM chain whose accounts are built to survive quantum computers.
            Same Solidity, same JSON-RPC, with ML-DSA-44 post-quantum signatures on every transaction.
          </p>
          <div className="ksr-hero__buttons">
            <Link className="button button--secondary button--lg" to="/docs/intro">Read the docs</Link>
            <Link className="button button--outline button--lg" to="/docs/getting-started/local-network">Quickstart</Link>
          </div>
          <div className="ksr-badges">
            <span className="ksr-badge">Chain ID 8897</span>
            <span className="ksr-badge">ML-DSA-44 · FIPS 204</span>
            <span className="ksr-badge">Transaction type 0x10</span>
            <span className="ksr-badge">EVM through Osaka</span>
          </div>
        </div>
      </header>

      <main>
        <section className="ksr-section">
          <div className="container">
            <h2>Why Ksarovar</h2>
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
            <h2>Familiar for Ethereum developers</h2>
            <p className="ksr-section__lead">
              Dapps keep calling <code>eth_sendTransaction</code>. The wallet does the post-quantum part.
            </p>
            <div className="ksr-code">
              <CodeBlock language="js" title="dapp.js">{ETHERS_EXAMPLE}</CodeBlock>
            </div>
          </div>
        </section>

        <section className="ksr-section">
          <div className="container">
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
                  <tr><td>Valid transaction types</td><td>0x00 to 0x04</td><td><strong>0x10 only</strong></td></tr>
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

        <section className="ksr-section ksr-section--alt">
          <div className="container">
            <h2>Start here</h2>
            <p className="ksr-section__lead">Pick a path. Each one takes minutes, not days.</p>
            <div className="ksr-grid">
              {PATHS.map((p) => <Card key={p.title} {...p} />)}
            </div>
          </div>
        </section>
      </main>
    </Layout>
  );
}
