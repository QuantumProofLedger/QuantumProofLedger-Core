// @ts-check

/** @type {import('@docusaurus/plugin-content-docs').SidebarsConfig} */
const sidebars = {
  docs: [
    {
      type: 'category',
      label: 'Introduction',
      collapsible: false,
      items: ['intro', 'why-post-quantum', 'network'],
    },
    {
      type: 'category',
      label: 'Getting started',
      items: ['getting-started/local-network', 'getting-started/first-transaction'],
    },
    {
      type: 'category',
      label: 'Core concepts',
      items: [
        'concepts/accounts-and-keys',
        'concepts/transactions',
        'concepts/gas-and-fees',
        'concepts/compatibility',
      ],
    },
    {
      type: 'category',
      label: 'Wallet',
      items: ['wallet/install-and-use', 'wallet/security-model'],
    },
    {
      type: 'category',
      label: 'Build dapps',
      items: ['dapps/provider-api', 'dapps/ethers', 'dapps/sign-in'],
    },
    {
      type: 'category',
      label: 'Smart contracts',
      items: ['contracts/deploy', 'contracts/verify-signatures', 'contracts/ecdsa-patterns'],
    },
    {
      type: 'category',
      label: 'Reference',
      items: [
        'reference/json-rpc',
        'reference/precompiles',
        'reference/ksr-wallet-cli',
        'reference/keystore-format',
      ],
    },
    {
      type: 'category',
      label: 'Run the network',
      items: ['nodes/run-a-node', 'nodes/validators'],
    },
    'security',
    'roadmap',
    'faq',
    'glossary',
  ],
};

export default sidebars;
