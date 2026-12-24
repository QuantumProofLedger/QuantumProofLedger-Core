# Ksarovar developer documentation

The public developer documentation site for Ksarovar, built with
[Docusaurus 3](https://docusaurus.io/). It is a static site: the build output
can be hosted anywhere (GitHub Pages, Netlify, Cloudflare Pages, Vercel, S3,
nginx).

## Requirements

Node.js 20 or newer.

## Develop

```bash
cd developer-docs
npm install
npm start            # http://localhost:3100, reloads on save (3000 is the faucet)
```

## Build

```bash
npm run build        # writes build/
npm run serve        # preview build/ at http://localhost:3100
```

The build fails on broken links, broken anchors and broken Markdown links
(`onBrokenLinks: 'throw'`), so a green build means every internal link works.

## Before publishing

1. **Site URL.** Set where the site will live, either in
   `docusaurus.config.js` or with environment variables at build time:

   ```bash
   SITE_URL=https://docs.example.org BASE_URL=/ npm run build
   # GitHub Pages project site: SITE_URL=https://<org>.github.io BASE_URL=/<repo>/
   ```

2. **Source link (optional).** `REPO_URL=https://github.com/<org>/<repo>`
   adds a "Source" link to the navbar and "Edit this page" links.
3. **Security contact.** `docs/security.md` asks people to use "the project's
   security contact". Replace it with a real address or a link to your
   security policy.
4. **Public endpoints.** When a public network exists, fill in the
   "coming soon" rows in `docs/network.md`.
5. **Wallet identifier.** The wallet announces itself with the EIP-6963
   `rdns` `local.ksarovar.wallet`, which the docs quote. If you give the
   wallet a reverse-DNS name based on a domain you own, update
   `docs/dapps/provider-api.md` too.

6. **App downloads.** The docs tell readers to "get the `ksarovar-wallet`,
   `ksarovar-explorer` and `ksarovar-faucet` folders from the Ksarovar apps".
   Replace that with real download or repository links once the apps are
   published (`docs/wallet/install-and-use.md`, `docs/apps/explorer.md`,
   `docs/apps/faucet.md`).
7. **Validator kit download.** `docs/nodes/join-as-validator.md` names the
   `validator-deployment` kit and the official node image. Add where operators
   download them once they are published.

## Deploy examples

**GitHub Pages** (GitHub Actions): build with the `SITE_URL`/`BASE_URL` for
your Pages site and upload `build/` with `actions/upload-pages-artifact` and
`actions/deploy-pages`. `static/.nojekyll` is already included.

**Netlify / Cloudflare Pages / Vercel:** base directory `developer-docs`,
build command `npm run build`, output directory `build`, environment variable
`SITE_URL`.

**Any web server:** copy the contents of `build/` to the web root.

## Structure

```
developer-docs/
├── docusaurus.config.js   site settings (URL, navbar, footer, Mermaid, code highlighting)
├── sidebars.js            sidebar order
├── docs/                  the documentation pages (Markdown)
├── src/pages/index.js     the home page
├── src/css/custom.css     theme (dark only, Ksarovar palette, glass panels) and home-page styles
├── src/theme/Root.js      animated background on every page: node network, logo rings, grid floor
└── static/img/            logo and favicon
```

Pages are plain Markdown (`.md`, CommonMark with admonitions and Mermaid
diagrams). Use `.mdx` only if a page needs React components.

## Writing guidelines

* The audience is external developers. Do not include local paths, machine
  names, keys, seeds, passwords or internal hostnames.
* Keep the status honest: Ksarovar is a development network, not audited;
  validator signatures are post-quantum (ML-DSA-44) only on Phase 3b networks;
  execution-layer node discovery is still classical (and switched off).
* Say "quantum-resistant accounts", not "quantum-proof".
* Check commands and examples against a running network before publishing.
