#!/usr/bin/env node
/* End-to-end test of the Ksarovar browser wallet in real Google Chrome
 * against the running devnet. No npm packages: Chrome is driven over the
 * DevTools protocol on a pipe (--remote-debugging-pipe), and the extension is
 * loaded with Extensions.loadUnpacked.
 *
 *   node tests/wallet/browser.test.cjs [--profile DIR] [--headful]
 *
 * Environment: KSR_CHROME (Chrome binary), KSR_RPC (default http://127.0.0.1:8545),
 * KSR_ETHERS_UMD (optional path to ethers v6 dist/ethers.umd.min.js: also tests a
 * dapp that uses ethers' BrowserProvider), KSR_SCREENSHOTS (optional directory).
 * Uses a throw-away Chrome profile; never prints key material. */
'use strict';
const { spawn, execFileSync } = require('child_process');
const fs = require('fs');
const http = require('http');
const path = require('path');

const ROOT = path.resolve(__dirname, '../..');
const EXT = path.join(ROOT, 'wallet/extension');
const RPC = process.env.KSR_RPC || 'http://127.0.0.1:8545';
const CHROME = process.env.KSR_CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const argv = process.argv.slice(2);
const PROFILE = path.resolve(argv.includes('--profile') ? argv[argv.indexOf('--profile') + 1] : path.join(ROOT, '.tmp-wallet-test'));
const HEADFUL = argv.includes('--headful');
const PASSWORD = 'test-password-123';
const PRECOMPILE = '0x0000000000000000000000000000000000000012';

let passed = 0, failed = 0;
function check(name, ok, detail = '') {
  const d = detail === '' ? '' : ` (${typeof detail === 'string' ? detail : JSON.stringify(detail)})`;
  if (ok) { passed++; console.log(`  PASS  ${name}${d}`); }
  else { failed++; console.log(`  FAIL  ${name}${d}`); }
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function waitFor(what, fn, timeoutMs = 30000, everyMs = 250) {
  const end = Date.now() + timeoutMs;
  let last;
  while (Date.now() < end) {
    try {
      last = await fn();
      if (last) return last;
    } catch (e) {
      last = e.message;
    }
    await sleep(everyMs);
  }
  throw new Error(`timed out waiting for ${what} (last: ${JSON.stringify(last)})`);
}

// ------------------------------------------------------------------ node RPC
let rpcId = 0;
async function rpc(method, params = []) {
  const r = await fetch(RPC, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ jsonrpc: '2.0', id: ++rpcId, method, params }) });
  const b = await r.json();
  if (b.error) throw new Error(`${method}: ${b.error.message}`);
  return b.result;
}
const receipt = (hash) => waitFor(`receipt ${hash}`, () => rpc('eth_getTransactionReceipt', [hash]), 90000, 1000);

// ------------------------------------------------------------------ Chrome over a DevTools pipe
class CDP {
  constructor(proc) {
    this.proc = proc;
    this.out = proc.stdio[3];
    this.n = 0;
    this.calls = new Map();
    this.handlers = [];
    let buf = Buffer.alloc(0);
    proc.stdio[4].on('data', (d) => {
      buf = Buffer.concat([buf, d]);
      let i;
      while ((i = buf.indexOf(0)) >= 0) {
        const msg = JSON.parse(buf.subarray(0, i).toString());
        buf = buf.subarray(i + 1);
        this.dispatch(msg);
      }
    });
  }
  dispatch(msg) {
    if (msg.id !== undefined) {
      const c = this.calls.get(msg.id);
      if (!c) return;
      this.calls.delete(msg.id);
      if (msg.error) c.reject(new Error(`${c.method}: ${msg.error.message}`));
      else c.resolve(msg.result);
    } else {
      for (const h of this.handlers) h(msg);
    }
  }
  send(method, params = {}, sessionId) {
    const id = ++this.n;
    const m = { id, method, params };
    if (sessionId) m.sessionId = sessionId;
    this.out.write(JSON.stringify(m) + '\0');
    return new Promise((resolve, reject) => this.calls.set(id, { resolve, reject, method }));
  }
  on(fn) {
    this.handlers.push(fn);
  }
}

let cdp;
const targets = new Map(); // targetId -> info

async function attach(targetId) {
  const { sessionId } = await cdp.send('Target.attachToTarget', { targetId, flatten: true });
  return sessionId;
}
async function openTab(url) {
  const { targetId } = await cdp.send('Target.createTarget', { url });
  const sessionId = await attach(targetId);
  return { targetId, sessionId };
}
async function evaluate(sessionId, expression) {
  const r = await cdp.send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true, userGesture: true }, sessionId);
  if (r.exceptionDetails) throw new Error((r.exceptionDetails.exception && r.exceptionDetails.exception.description) || r.exceptionDetails.text);
  return r.result.value;
}

// ------------------------------------------------------------------ test dapp
const ETHERS = process.env.KSR_ETHERS_UMD || '';
const DAPP_HTML = `<!DOCTYPE html><html><head><meta charset="utf-8"><title>Test dapp</title>${ETHERS ? '<script src="/ethers.js"></script>' : ''}</head><body>
<h1>Ksarovar test dapp</h1>
<script>
  window.__events = [];
  window.__announced = [];
  window.addEventListener('eip6963:announceProvider', (e) => window.__announced.push(e.detail.info));
  window.dispatchEvent(new Event('eip6963:requestProvider'));
  function hook() {
    if (!window.ksarovar) return setTimeout(hook, 20);
    for (const ev of ['accountsChanged', 'chainChanged', 'connect']) window.ksarovar.on(ev, (d) => window.__events.push([ev, d]));
  }
  hook();
  window.__res = {};
  window.call = (method, params) => window.ksarovar.request({ method, params })
    .then((result) => ({ result }), (e) => ({ error: { code: e.code, message: e.message } }));
  window.start = (name, method, params) => { window.__res[name] = null; window.call(method, params).then((r) => (window.__res[name] = r)); return true; };
</script></body></html>`;

function startDapp() {
  return new Promise((resolve) => {
    const srv = http.createServer((req, res) => {
      if (req.url === '/ethers.js' && ETHERS) {
        res.writeHead(200, { 'content-type': 'text/javascript' });
        return res.end(fs.readFileSync(ETHERS));
      }
      res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
      res.end(DAPP_HTML);
    });
    srv.listen(0, '127.0.0.1', () => resolve(srv));
  });
}

// ------------------------------------------------------------------ helpers
let extId, popup, dapp, lastApprovalTarget = null;
const seenApprovals = new Set();

const ui = (method, params = {}) =>
  evaluate(popup, `chrome.runtime.sendMessage({kind:'ui', method:${JSON.stringify(method)}, params:${JSON.stringify(params)}})`);
const view = (session) => evaluate(session, 'document.body.dataset.view || ""');
const waitView = (session, v, ms = 30000) => waitFor(`view ${v}`, async () => (await view(session)) === v, ms);
const dappCall = (method, params) => evaluate(dapp, `window.call(${JSON.stringify(method)}, ${JSON.stringify(params)})`);
const dappStart = (name, method, params) => evaluate(dapp, `window.start(${JSON.stringify(name)}, ${JSON.stringify(method)}, ${JSON.stringify(params)})`);
const dappResult = (name, ms = 120000) => waitFor(`dapp result ${name}`, () => evaluate(dapp, `window.__res[${JSON.stringify(name)}]`), ms);

async function nextApproval() {
  const t = await waitFor('approval window', () => {
    for (const [id, info] of targets) {
      if (!seenApprovals.has(id) && info.url.startsWith(`chrome-extension://${extId}/approve.html`)) return { id, info };
    }
    return null;
  }, 20000);
  seenApprovals.add(t.id);
  lastApprovalTarget = t.id;
  const session = await attach(t.id);
  await waitFor('approval page loaded', async () => ['a-request', 'a-unlock', 'a-gone'].includes(await view(session)), 20000);
  return session;
}
// Optional screenshots (KSR_SCREENSHOTS=dir) for checking the layout by eye.
const SHOTS = process.env.KSR_SCREENSHOTS;
async function shot(session, name, width = 360, height = 600) {
  if (!SHOTS) return;
  fs.mkdirSync(SHOTS, { recursive: true });
  await cdp.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 2, mobile: false }, session);
  const { data } = await cdp.send('Page.captureScreenshot', { format: 'png' }, session);
  fs.writeFileSync(path.join(SHOTS, `${name}.png`), Buffer.from(data, 'base64'));
}
const text = (session, id) => evaluate(session, `document.getElementById(${JSON.stringify(id)}).textContent`);
const click = (session, id) => evaluate(session, `document.getElementById(${JSON.stringify(id)}).click(), true`);
const setValue = (session, id, v) =>
  evaluate(session, `(() => { const e = document.getElementById(${JSON.stringify(id)}); e.value = ${JSON.stringify(v)}; e.dispatchEvent(new Event('input')); return true; })()`);

// ------------------------------------------------------------------ main
async function main() {
  if (!fs.existsSync(path.join(EXT, 'core/ksr.wasm'))) throw new Error('wallet not built: run scripts/build-wallet.sh');
  const env = Object.fromEntries(
    fs.readFileSync(path.join(ROOT, 'secrets/devnet-private-keys.env'), 'utf8').split('\n')
      .map((l) => /^([A-Z0-9_]+)=(.*)$/.exec(l.trim())).filter(Boolean).map((m) => [m[1], m[2]]),
  );
  check('devnet reachable', (await rpc('eth_chainId')) === '0x22c1');

  fs.rmSync(PROFILE, { recursive: true, force: true });
  fs.mkdirSync(PROFILE, { recursive: true });
  const args = [
    `--user-data-dir=${path.join(PROFILE, 'profile')}`, `--disk-cache-dir=${path.join(PROFILE, 'cache')}`,
    '--remote-debugging-pipe', '--enable-unsafe-extension-debugging',
    '--no-first-run', '--no-default-browser-check', '--disable-sync', '--disable-background-networking',
    '--disable-component-update', '--disable-default-apps', '--disable-breakpad', '--disable-crash-reporter',
    '--password-store=basic', '--use-mock-keychain', '--window-size=1200,900',
    ...(HEADFUL ? [] : ['--headless=new']), 'about:blank',
  ];
  const proc = spawn(CHROME, args, { stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe'] });
  cdp = new CDP(proc);
  const dappServer = await startDapp();
  const DAPP = `http://127.0.0.1:${dappServer.address().port}`;
  try {
    cdp.on((m) => {
      if (m.method === 'Target.targetCreated' || m.method === 'Target.targetInfoChanged') targets.set(m.params.targetInfo.targetId, m.params.targetInfo);
      if (m.method === 'Target.targetDestroyed') targets.delete(m.params.targetId);
    });
    await cdp.send('Target.setDiscoverTargets', { discover: true });
    const version = await cdp.send('Browser.getVersion');
    console.log(`Chrome ${version.product}, dapp ${DAPP}`);

    // -------------------------------------------------------------- install
    console.log('== install');
    ({ id: extId } = await cdp.send('Extensions.loadUnpacked', { path: EXT }));
    check('extension loads', /^[a-p]{32}$/.test(extId), extId);
    await waitFor('service worker', () => [...targets.values()].some((t) => t.type === 'service_worker' && t.url.includes(extId)), 15000);
    check('service worker runs', true);

    // -------------------------------------------------------------- create a wallet in the popup
    console.log('== create account (popup)');
    ({ sessionId: popup } = await openTab(`chrome-extension://${extId}/popup.html`));
    await waitView(popup, 'welcome');
    check('first run shows the welcome screen', true);
    await shot(popup, '1-welcome');
    await click(popup, 'go-create');
    await setValue(popup, 'c-pw', PASSWORD);
    await setValue(popup, 'c-pw2', 'different-password');
    await click(popup, 'c-go');
    await waitFor('mismatch error', async () => (await text(popup, 'c-err')).includes('different'));
    check('different passwords are refused', true);
    await setValue(popup, 'c-pw', 'short');
    await setValue(popup, 'c-pw2', 'short');
    await click(popup, 'c-go');
    await waitFor('short error', async () => (await text(popup, 'c-err')).includes('at least 8'));
    check('a short password is refused', true);
    await setValue(popup, 'c-pw', PASSWORD);
    await setValue(popup, 'c-pw2', PASSWORD);
    let t0 = Date.now();
    await click(popup, 'c-go');
    await waitView(popup, 'backup', 60000);
    const createMs = Date.now() - t0;
    const shownSeed = await text(popup, 'b-seed');
    const address = await text(popup, 'b-addr');
    check('backup screen shows a 32-byte seed and the address', /^0x[0-9a-f]{64}$/.test(shownSeed) && /^0x[0-9a-fA-F]{40}$/.test(address), `${address}, ${createMs} ms incl. scrypt`);
    check('continue needs the "saved" checkbox', await evaluate(popup, `document.getElementById('b-done').disabled`));
    await evaluate(popup, `(() => { const c = document.getElementById('b-ok'); c.checked = true; c.dispatchEvent(new Event('change')); return true; })()`);
    await click(popup, 'b-done');
    await waitView(popup, 'main');
    await waitFor('balance', async () => (await text(popup, 'm-bal')) === '0');
    check('main view shows the new account with balance 0', (await text(popup, 'm-addr')) === address);

    // The seed must not be stored in clear text anywhere persistent.
    const stored = JSON.stringify(await evaluate(popup, 'chrome.storage.local.get(null)'));
    check('chrome.storage.local holds no plaintext seed', !stored.includes(shownSeed.slice(2)) && stored.includes('ksarovar-pq-keystore'));
    const sess = await evaluate(popup, 'chrome.storage.session.get(null)');
    check('the unlocked key lives in chrome.storage.session', sess.unlocked && sess.unlocked.address === address);

    // -------------------------------------------------------------- fund it with ksr-wallet (CLI)
    console.log('== fund from the dev account (ksr-wallet CLI)');
    execFileSync(path.join(ROOT, 'bin/ksr-wallet'), ['send', '--dev', 'dev', '--keys-file', path.join(ROOT, 'secrets/devnet-private-keys.env'), '--to', address, '--value', '20ksr'], { stdio: 'ignore' });
    await click(popup, 'm-lock'); // re-render path: lock and unlock
    await waitView(popup, 'unlock');
    check('lock shows the unlock screen', true);
    await setValue(popup, 'u-pw', 'wrong-password');
    await click(popup, 'u-go');
    await waitFor('wrong password', async () => (await text(popup, 'u-err')).includes('Wrong password'), 30000);
    check('a wrong password does not unlock', (await view(popup)) === 'unlock');
    await setValue(popup, 'u-pw', PASSWORD);
    t0 = Date.now();
    await click(popup, 'u-go');
    await waitView(popup, 'main', 60000);
    check('the right password unlocks', true, `${Date.now() - t0} ms`);
    await waitFor('funded balance', async () => (await text(popup, 'm-bal')) === '20');
    await shot(popup, '2-main');
    check('popup shows the 20 KSR balance', true);

    // -------------------------------------------------------------- send from the popup
    console.log('== send from the popup');
    const recipient = '0x' + Buffer.from(require('crypto').randomBytes(20)).toString('hex');
    await click(popup, 'm-send');
    await waitView(popup, 'send');
    await setValue(popup, 's-to', '0x1234');
    await setValue(popup, 's-amount', '1');
    await click(popup, 's-review');
    await waitFor('address error', async () => (await text(popup, 's-err')).includes('valid'));
    check('an invalid address is refused', true);
    await setValue(popup, 's-to', recipient);
    await setValue(popup, 's-amount', '1.2.3');
    await click(popup, 's-review');
    await waitFor('amount error', async () => (await text(popup, 's-err')).includes('amount'));
    check('an invalid amount is refused', true);
    await setValue(popup, 's-amount', '1.25');
    await click(popup, 's-review');
    await waitView(popup, 'review');
    await shot(popup, '3-review');
    const review = await text(popup, 'r-details');
    check('review shows amount, gas 92,712 and ML-DSA-44', review.includes('1.25 KSR') && review.includes('92,712') && review.includes('ML-DSA-44'), review.replace(/\s+/g, ' ').slice(0, 120));
    await click(popup, 'r-go');
    await waitView(popup, 'sent', 60000);
    const popupHash = await text(popup, 'd-hash');
    const r1 = await receipt(popupHash);
    check('popup transaction mined: status 1, type 0x10, from = wallet', r1.status === '0x1' && r1.type === '0x10' && r1.from.toLowerCase() === address.toLowerCase(), `block ${parseInt(r1.blockNumber, 16)}`);
    check('recipient got exactly 1.25 KSR', BigInt(await rpc('eth_getBalance', [recipient, 'latest'])) === 1250000000000000000n);
    await waitFor('popup confirmation', async () => (await evaluate(popup, `document.getElementById('d-status').dataset.status || ''`)) === 'success', 60000);
    check('popup shows the confirmation', true);
    const txObj = await rpc('eth_getTransactionByHash', [popupHash]);
    check('the transaction carries a 2420-byte ML-DSA signature', txObj.pqSignature && txObj.pqSignature.length === 2 + 2 * 2420 && txObj.signature === undefined);

    // -------------------------------------------------------------- dapp
    console.log('== dapp (EIP-1193 provider)');
    ({ sessionId: dapp } = await openTab(DAPP));
    await waitFor('provider', () => evaluate(dapp, 'Boolean(window.ksarovar)'), 15000);
    check('window.ksarovar is injected', true);
    check('window.ethereum is the Ksarovar provider (no other wallet)', await evaluate(dapp, 'window.ethereum === window.ksarovar && window.ksarovar.isKsarovar === true'));
    const announced = await evaluate(dapp, 'window.__announced');
    check('EIP-6963 announcement', announced.some((i) => i.rdns === 'local.ksarovar.wallet' && i.name === 'Ksarovar Wallet'));
    check('eth_chainId', (await dappCall('eth_chainId')).result === '0x22c1');
    check('net_version', (await dappCall('net_version')).result === '8897');
    const bn = await dappCall('eth_blockNumber');
    check('read call passes through to the node (eth_blockNumber)', /^0x[0-9a-f]+$/.test(bn.result), bn.result);
    check('eth_accounts is empty before connecting', (await dappCall('eth_accounts')).result.length === 0);
    const early = await dappCall('eth_sendTransaction', [{ to: recipient, value: '0x1' }]);
    check('eth_sendTransaction before connecting → 4100', early.error && early.error.code === 4100);
    const uiProbe = await dappCall('exportKeystore');
    check('a page cannot call wallet-internal methods (exportKeystore → 4200)', uiProbe.error && uiProbe.error.code === 4200);
    const ps = await dappCall('personal_sign', ['0x68656c6c6f', address]);
    check('personal_sign (ECDSA) → 4200 with an explanation', ps.error && ps.error.code === 4200 && ps.error.message.includes('ML-DSA-44'));
    const sw1 = await dappCall('wallet_switchEthereumChain', [{ chainId: '0x1' }]);
    check('switching to chain 1 → 4902', sw1.error && sw1.error.code === 4902);
    check('switching to Ksarovar → null', (await dappCall('wallet_switchEthereumChain', [{ chainId: '0x22c1' }])).result === null);
    check('ksr_walletInfo', (await dappCall('ksr_walletInfo')).result.transactionType === '0x10');

    // connect: reject, then approve
    await dappStart('c1', 'eth_requestAccounts', []);
    let ap = await nextApproval();
    check('eth_requestAccounts opens an approval window naming the site', (await text(ap, 'a-title')).includes('Connect') && (await evaluate(ap, `document.querySelector('[data-origin]').textContent`)) === DAPP);
    await click(ap, 'a-reject');
    const c1 = await dappResult('c1');
    check('rejecting → 4001', c1.error && c1.error.code === 4001);

    await dappStart('c2', 'eth_requestAccounts', []);
    ap = await nextApproval();
    await click(ap, 'a-approve');
    const c2 = await dappResult('c2');
    check('approving → the account (lower-case)', c2.result && c2.result[0] === address.toLowerCase(), c2.result);
    check('eth_accounts now returns the account', (await dappCall('eth_accounts')).result[0] === address.toLowerCase());
    await waitFor('accountsChanged', () => evaluate(dapp, `window.__events.some(e => e[0]==='accountsChanged' && e[1][0]===${JSON.stringify(address.toLowerCase())})`), 10000);
    check('accountsChanged event fired', true);
    check('a second eth_requestAccounts needs no approval', (await dappCall('eth_requestAccounts')).result[0] === address.toLowerCase());

    // transfer from the dapp
    const dappRecipient = '0x' + Buffer.from(require('crypto').randomBytes(20)).toString('hex');
    await dappStart('t1', 'eth_sendTransaction', [{ from: address.toLowerCase(), to: dappRecipient, value: '0xde0b6b3a7640000' }]);
    ap = await nextApproval();
    await shot(ap, '4-approve-tx', 440, 640);
    const apText = await text(ap, 'a-details');
    check('transaction approval shows recipient and 1 KSR', apText.includes(dappRecipient) && apText.includes('1 KSR'));
    await click(ap, 'a-approve');
    const t1 = await dappResult('t1');
    check('eth_sendTransaction returns a hash', t1.result && /^0x[0-9a-f]{64}$/.test(t1.result), t1.error);
    const r2 = await receipt(t1.result);
    check('dapp transfer mined: status 1, type 0x10, gas 92712', r2.status === '0x1' && r2.type === '0x10' && parseInt(r2.gasUsed, 16) === 92712);
    check('dapp recipient got 1 KSR', BigInt(await rpc('eth_getBalance', [dappRecipient, 'latest'])) === 10n ** 18n);

    // user rejects a transaction: nothing is sent
    const nonceBefore = await rpc('eth_getTransactionCount', [address, 'pending']);
    await dappStart('t2', 'eth_sendTransaction', [{ to: dappRecipient, value: '0x1' }]);
    ap = await nextApproval();
    await click(ap, 'a-reject');
    const t2 = await dappResult('t2');
    check('rejected transaction → 4001 and the nonce is unchanged', t2.error && t2.error.code === 4001 && (await rpc('eth_getTransactionCount', [address, 'pending'])) === nonceBefore);

    // closing the approval window also rejects
    await dappStart('t3', 'eth_sendTransaction', [{ to: dappRecipient, value: '0x1' }]);
    ap = await nextApproval();
    await cdp.send('Target.closeTarget', { targetId: lastApprovalTarget });
    const t3 = await dappResult('t3');
    check('closing the approval window → 4001', t3.error && t3.error.code === 4001);

    // deploy a contract (runtime returns 42) and call it
    const initCode = '0x6008600a5f3960085ff3' + '602a5f5260205ff3';
    await dappStart('d1', 'eth_sendTransaction', [{ data: initCode }]);
    ap = await nextApproval();
    check('deployment approval says it creates a contract', (await text(ap, 'a-title')).includes('deployment'));
    await click(ap, 'a-approve');
    const d1 = await dappResult('d1');
    const r3 = await receipt(d1.result);
    check('contract deployed from the dapp', r3.status === '0x1' && Boolean(r3.contractAddress), r3.contractAddress);
    const c42 = await dappCall('eth_call', [{ to: r3.contractAddress, data: '0x' }, 'latest']);
    check('eth_call on the new contract returns 42', BigInt(c42.result) === 42n);

    // the node's error comes back to the dapp (insufficient funds)
    await dappStart('t4', 'eth_sendTransaction', [{ to: dappRecipient, value: '0x' + (10n ** 24n).toString(16), gas: '0x16a28' }]);
    ap = await nextApproval();
    check('approval warns about the balance', (await text(ap, 'a-warn')).includes('lower than'));
    await click(ap, 'a-approve');
    const t4 = await dappResult('t4');
    check('node error is returned to the dapp', t4.error && /insufficient funds/i.test(t4.error.message), t4.error && t4.error.message);

    // message signing
    const msgText = `Sign in to ${DAPP}\nNonce: 1234`;
    await dappStart('m1', 'ksr_signPersonalMessage', [msgText, address]);
    ap = await nextApproval();
    await shot(ap, '5-approve-message', 440, 640);
    check('message approval shows the text', (await text(ap, 'a-msg')) === msgText);
    await click(ap, 'a-approve');
    const m1 = await dappResult('m1');
    check('ksr_signPersonalMessage returns an ML-DSA-44 signature', m1.result && m1.result.signature.length === 2 + 2 * 2420 && m1.result.address === address);
    const pc = await dappCall('eth_call', [{ to: PRECOMPILE, data: m1.result.precompileInput }, 'latest']);
    check('the signature verifies in the 0x12 precompile', BigInt(pc.result) === 1n);
    const ver = await dappCall('ksr_verifyPersonalMessage', [address, msgText, m1.result.publicKey, m1.result.signature]);
    check('ksr_verifyPersonalMessage → true', ver.result === true);
    const ver2 = await dappCall('ksr_verifyPersonalMessage', [address, msgText + '!', m1.result.publicKey, m1.result.signature]);
    check('ksr_verifyPersonalMessage on a changed message → false', ver2.result === false);
    const wrongAcct = await dappCall('ksr_signPersonalMessage', ['hi', dappRecipient]);
    check('signing for another account → 4100', wrongAcct.error && wrongAcct.error.code === 4100);

    // ethers v6 BrowserProvider (optional): a typical dapp library
    if (ETHERS) {
      console.log('== dapp using ethers v6');
      const art = JSON.parse(fs.readFileSync(path.join(ROOT, 'contracts/out/KsarovarGuestbook.sol/KsarovarGuestbook.json'), 'utf8'));
      check('ethers loaded', await evaluate(dapp, 'typeof ethers !== "undefined" && ethers.version'), await evaluate(dapp, 'window.ethers && ethers.version'));
      const run = (name, body) => evaluate(dapp, `window.__res[${JSON.stringify(name)}] = null; (async () => { ${body} })().then((r) => (window.__res[${JSON.stringify(name)}] = { result: r }), (e) => (window.__res[${JSON.stringify(name)}] = { error: { code: e.code, message: e.shortMessage || e.message, walletCode: e.error && e.error.code, walletMessage: e.error && e.error.message } })); true`);
      await run('e1', `const p = new ethers.BrowserProvider(window.ksarovar); const s = await p.getSigner();
        return { address: await s.getAddress(), chainId: (await p.getNetwork()).chainId.toString(), balance: (await p.getBalance(await s.getAddress())).toString() };`);
      const e1 = await dappResult('e1');
      check('ethers: getSigner, getNetwork, getBalance', e1.result && e1.result.address.toLowerCase() === address.toLowerCase() && e1.result.chainId === '8897', e1.error || e1.result.address);
      await run('e2', `const s = await new ethers.BrowserProvider(window.ksarovar).getSigner();
        const tx = await s.sendTransaction({ to: ${JSON.stringify(dappRecipient)}, value: ethers.parseEther('0.5') });
        const r = await tx.wait(); return { hash: tx.hash, status: r.status, type: r.type, gasUsed: r.gasUsed.toString() };`);
      ap = await nextApproval();
      await click(ap, 'a-approve');
      const e2 = await dappResult('e2');
      check('ethers: signer.sendTransaction + wait', e2.result && e2.result.status === 1 && e2.result.gasUsed === '92712', e2.error || e2.result);
      await run('e3', `const s = await new ethers.BrowserProvider(window.ksarovar).getSigner();
        const f = new ethers.ContractFactory(${JSON.stringify(art.abi)}, ${JSON.stringify(art.bytecode.object)}, s);
        const c = await f.deploy(); await c.waitForDeployment(); window.__book = c; return await c.getAddress();`);
      ap = await nextApproval();
      await click(ap, 'a-approve');
      const e3 = await dappResult('e3');
      check('ethers: ContractFactory.deploy + waitForDeployment', e3.result && /^0x[0-9a-fA-F]{40}$/.test(e3.result), e3.error || e3.result);
      await run('e4', `const tx = await window.__book.sign('hello from ethers', { value: ethers.parseEther('0.1') });
        const r = await tx.wait(); const ev = r.logs.map((l) => window.__book.interface.parseLog(l)).find((x) => x && x.name === 'Signed');
        return { status: r.status, count: (await window.__book.count()).toString(), event: Boolean(ev) };`);
      ap = await nextApproval();
      await click(ap, 'a-approve');
      const e4 = await dappResult('e4');
      check('ethers: contract write, event decoding, read', e4.result && e4.result.status === 1 && e4.result.count === '1' && e4.result.event, e4.error || e4.result);
      await run('e5', `const s = await new ethers.BrowserProvider(window.ksarovar).getSigner(); return await s.signMessage('hi');`);
      const e5 = await dappResult('e5');
      // ethers wraps wallet errors it does not know ("could not coalesce error") and keeps the original in e.error.
      check('ethers: signer.signMessage (ECDSA) is refused with 4200', e5.error && e5.error.walletCode === 4200 && /ML-DSA-44/.test(e5.error.walletMessage), e5.error && `${e5.error.walletCode}: ${String(e5.error.walletMessage).slice(0, 60)}`);
    }

    // service worker restart: stays unlocked (session storage), wasm reloads
    console.log('== service worker restart');
    const sw = [...targets.values()].find((t) => t.type === 'service_worker' && t.url.includes(extId));
    await cdp.send('Target.closeTarget', { targetId: sw.targetId }).catch(() => {});
    const stopped = await waitFor('worker stopped', () => ![...targets.values()].some((t) => t.targetId === sw.targetId), 10000).then(() => true, () => false);
    check('the service worker was stopped', stopped);
    check('eth_accounts still works after a worker restart', (await dappCall('eth_accounts')).result[0] === address.toLowerCase());
    await dappStart('t5', 'eth_sendTransaction', [{ to: dappRecipient, value: '0x2' }]);
    ap = await nextApproval();
    await click(ap, 'a-approve');
    const t5 = await dappResult('t5');
    check('signing works after a worker restart', t5.result && (await receipt(t5.result)).status === '0x1');

    // locking: the dapp is told, and a request while locked asks to unlock first
    console.log('== lock while connected');
    await evaluate(dapp, 'window.__events = [], true');
    await ui('lock');
    await waitFor('accountsChanged []', () => evaluate(dapp, `window.__events.some(e => e[0]==='accountsChanged' && e[1].length===0)`), 10000);
    check('locking sends accountsChanged []', true);
    check('eth_accounts is empty while locked', (await dappCall('eth_accounts')).result.length === 0);
    await dappStart('t6', 'eth_sendTransaction', [{ to: dappRecipient, value: '0x3' }]);
    ap = await nextApproval();
    check('a transaction while locked asks to unlock first', (await view(ap)) === 'a-unlock');
    await setValue(ap, 'a-pw', 'nope-nope');
    await click(ap, 'a-unlock-go');
    await waitFor('approval unlock error', async () => (await text(ap, 'a-unlock-err')).includes('Wrong password'), 30000);
    check('wrong password in the approval window is refused', true);
    await setValue(ap, 'a-pw', PASSWORD);
    await click(ap, 'a-unlock-go');
    await waitView(ap, 'a-request', 60000);
    await click(ap, 'a-approve');
    const t6 = await dappResult('t6');
    check('after unlocking, the transaction is sent', t6.result && (await receipt(t6.result)).status === '0x1');

    // wrong chain: nothing is signed
    console.log('== chain mismatch and disconnect');
    await ui('saveSettings', { chainId: 1 });
    await waitFor('chainChanged', () => evaluate(dapp, `window.__events.some(e => e[0]==='chainChanged' && e[1]==='0x1')`), 10000);
    check('changing the chain ID sends chainChanged', true);
    const wrongChain = await dappCall('eth_sendTransaction', [{ to: dappRecipient, value: '0x1' }]);
    check('node on another chain → 4902, nothing signed', wrongChain.error && wrongChain.error.code === 4902, wrongChain.error && wrongChain.error.message);
    await ui('saveSettings', { chainId: 8897 });

    // disconnect from the popup
    await ui('disconnect', { origin: DAPP });
    check('after disconnecting, eth_accounts is empty', (await dappCall('eth_accounts')).result.length === 0);
    const afterDisc = await dappCall('eth_sendTransaction', [{ to: dappRecipient, value: '0x1' }]);
    check('after disconnecting, eth_sendTransaction → 4100', afterDisc.error && afterDisc.error.code === 4100);

    // -------------------------------------------------------------- backup and cross-tool compatibility
    console.log('== backup and compatibility');
    const ks = (await ui('exportKeystore')).result;
    const ksFile = path.join(PROFILE, 'exported.json'), pwFile = path.join(PROFILE, 'pw.txt');
    fs.writeFileSync(ksFile, ks, { mode: 0o600 });
    fs.writeFileSync(pwFile, PASSWORD + '\n', { mode: 0o600 });
    const cliAddr = execFileSync(path.join(ROOT, 'bin/ksr-wallet'), ['address', '--keystore', ksFile, '--password-file', pwFile]).toString().trim();
    check('the exported keystore opens with ksr-wallet (CLI)', cliAddr.toLowerCase() === address.toLowerCase(), cliAddr);
    const badReveal = await ui('revealSeed', { password: 'wrong' });
    check('revealing the seed needs the password', Boolean(badReveal.error));
    const reveal = await ui('revealSeed', { password: PASSWORD });
    check('revealed seed matches the backup', reveal.result === shownSeed);

    // remove the wallet, then import the dev keystore made by ksr-keygen
    const rmBad = await ui('removeWallet', { confirm: 'yes' });
    check('removing needs the word REMOVE', Boolean(rmBad.error));
    await ui('removeWallet', { confirm: 'REMOVE' });
    await evaluate(popup, 'location.reload(), true');
    await sleep(500);
    await waitView(popup, 'welcome');
    check('after removing, the popup is back at welcome', true);
    await click(popup, 'go-import');
    await click(popup, 'i-tab-ks');
    await setValue(popup, 'i-ks', fs.readFileSync(path.join(ROOT, 'secrets/el-keystore/dev.json'), 'utf8'));
    await setValue(popup, 'i-ks-pw', 'wrong');
    await setValue(popup, 'i-pw', PASSWORD);
    await setValue(popup, 'i-pw2', PASSWORD);
    await click(popup, 'i-go');
    await waitFor('import error', async () => (await text(popup, 'i-err')).includes('Wrong password'), 60000);
    check('importing with the wrong keystore password fails', true);
    await setValue(popup, 'i-ks-pw', fs.readFileSync(path.join(ROOT, 'secrets/el-passwords/dev.txt'), 'utf8').trim());
    await click(popup, 'i-go');
    await waitView(popup, 'main', 90000);
    check('the ksr-keygen dev keystore imports', (await text(popup, 'm-addr')) === env.DEV_ADDRESS, env.DEV_ADDRESS);
    await waitFor('dev balance', async () => Number(await text(popup, 'm-bal')) > 1000, 20000);
    check('the imported dev account shows its balance', true, `${await text(popup, 'm-bal')} KSR`);
    const ps2 = (await ui('state')).result;
    check('the old site connection was removed with the wallet', ps2.connected.length === 0);
  } finally {
    dappServer.close();
    proc.kill('SIGTERM');
    await sleep(1000);
    if (!argv.includes('--keep')) fs.rmSync(PROFILE, { recursive: true, force: true });
  }
  console.log(`${passed} passed, ${failed} failed`);
  process.exit(failed ? 1 : 0);
}

main().catch((e) => {
  console.error('ERROR', e.stack || e.message);
  console.log(`${passed} passed, ${failed + 1} failed`);
  process.exit(1);
});
