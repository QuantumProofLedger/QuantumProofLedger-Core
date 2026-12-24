// @ts-check
// Docusaurus configuration for the Ksarovar developer documentation.
//
// BEFORE PUBLISHING: set SITE_URL / BASE_URL (or the environment variables of
// the same name) to where the site will be hosted, and REPO_URL to the public
// source repository if there is one. See README.md.

import { themes as prismThemes } from 'prism-react-renderer';

const SITE_URL = process.env.SITE_URL || 'https://docs.ksarovar.example';
const BASE_URL = process.env.BASE_URL || '/';
const REPO_URL = process.env.REPO_URL || 'https://github.com/QuantumProofLedger/QuantumProofLedger-Core'; // e.g. https://github.com/<org>/ksarovar

/** @type {import('@docusaurus/types').Config} */
const config = {
  title: 'Ksarovar Developer Docs',
  tagline: 'Build on the EVM chain with post-quantum accounts',
  favicon: 'img/ksarovar-icon.png',

  url: SITE_URL,
  baseUrl: BASE_URL,
  trailingSlash: false,

  onBrokenLinks: 'throw',
  onBrokenAnchors: 'throw',

  i18n: { defaultLocale: 'en', locales: ['en'] },

  markdown: {
    // .md files are plain CommonMark (no JSX), .mdx files are MDX.
    format: 'detect',
    mermaid: true,
    hooks: { onBrokenMarkdownLinks: 'throw' },
  },
  themes: ['@docusaurus/theme-mermaid'],
  // Works around a Mermaid/d3 bundling issue (see the file for details).
  clientModules: ['./src/clientModules/d3-transition.js'],

  presets: [
    [
      'classic',
      /** @type {import('@docusaurus/preset-classic').Options} */
      ({
        docs: {
          routeBasePath: 'docs',
          sidebarPath: './sidebars.js',
          showLastUpdateTime: false,
          ...(REPO_URL ? { editUrl: `${REPO_URL}/edit/main/developer-docs/` } : {}),
        },
        blog: false,
        theme: { customCss: './src/css/custom.css' },
      }),
    ],
  ],

  themeConfig:
    /** @type {import('@docusaurus/preset-classic').ThemeConfig} */
    ({
      // Dark only, like the Ksarovar wallet, explorer, faucet and portfolio (the theme is built for it).
      colorMode: { defaultMode: 'dark', disableSwitch: true, respectPrefersColorScheme: false },
      image: 'img/ksarovar-logo.jpg',
      navbar: {
        title: 'Ksarovar',
        logo: { alt: 'Ksarovar', src: 'img/ksarovar-logo.jpg' },
        items: [
          { type: 'docSidebar', sidebarId: 'docs', position: 'left', label: 'Docs' },
          { to: '/docs/wallet/install-and-use', label: 'Apps', position: 'left' },
          { to: '/docs/dapps/provider-api', label: 'Dapps', position: 'left' },
          { to: '/docs/contracts/deploy', label: 'Contracts', position: 'left' },
          { to: '/docs/reference/json-rpc', label: 'Reference', position: 'left' },
          ...(REPO_URL ? [{ href: REPO_URL, label: 'Source', position: 'right' }] : []),
        ],
      },
      footer: {
        style: 'dark',
        links: [
          {
            title: 'Learn',
            items: [
              { label: 'Introduction', to: '/docs/intro' },
              { label: 'Why post-quantum', to: '/docs/why-post-quantum' },
              { label: 'Quickstart', to: '/docs/getting-started/local-network' },
            ],
          },
          {
            title: 'Build',
            items: [
              { label: 'Dapp provider API', to: '/docs/dapps/provider-api' },
              { label: 'Deploy contracts', to: '/docs/contracts/deploy' },
              { label: 'Verify signatures', to: '/docs/contracts/verify-signatures' },
            ],
          },
          {
            title: 'Apps',
            items: [
              { label: 'Ksarovar Wallet', to: '/docs/wallet/install-and-use' },
              { label: 'Block explorer', to: '/docs/apps/explorer' },
              { label: 'Faucet', to: '/docs/apps/faucet' },
            ],
          },
          {
            title: 'Reference',
            items: [
              { label: 'JSON-RPC', to: '/docs/reference/json-rpc' },
              { label: 'Transaction format', to: '/docs/concepts/transactions' },
              { label: 'FAQ', to: '/docs/faq' },
            ],
          },
        ],
        copyright: `Ksarovar documentation. Built with Docusaurus.`,
      },
      prism: {
        theme: prismThemes.github,
        darkTheme: prismThemes.nightOwl,
        additionalLanguages: ['solidity', 'bash', 'json', 'go'],
      },
      mermaid: {
        theme: { light: 'neutral', dark: 'dark' },
        options: { themeVariables: { fontFamily: 'system-ui, -apple-system, Segoe UI, Roboto, sans-serif' } },
      },
    }),
};

export default config;
