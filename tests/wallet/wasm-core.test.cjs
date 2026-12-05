#!/usr/bin/env node
/* Tests the compiled wallet core (wallet/extension/core/ksr.wasm) in Node,
 * the same module the browser extension runs:
 *   - every exported function, including error handling
 *   - decrypting a real ksr-keygen keystore (scrypt N=2^18)
 *   - a transaction signed by the module is accepted by the running devnet
 *   - a message signature verifies through the VERIFY_MLDSA44 precompile
 *
 *   node tests/wallet/wasm-core.test.cjs [rpc-url]
 * Never prints key material. */
'use strict';
const fs = require('fs');
const path = require('path');

const ROOT = path.resolve(__dirname, '../..');
const RPC = process.argv[2] || 'http://127.0.0.1:8545';
const EXT = path.join(ROOT, 'wallet/extension');

let passed = 0, failed = 0;
function check(name, ok, detail = '') {
  if (ok) { passed++; console.log(`  PASS  ${name}${detail ? ` (${detail})` : ''}`); }
  else { failed++; console.log(`  FAIL  ${name}${detail ? ` (${detail})` : ''}`); }
}

async function loadCore() {
  require(path.join(EXT, 'core/wasm_exec.js'));
  const go = new globalThis.Go();
  const ready = new Promise((r) => (globalThis.__ksrCoreReady = r));
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(path.join(EXT, 'core/ksr.wasm')), go.importObject);
  go.run(instance);
  await ready;
  return globalThis.ksrCore;
}

let id = 0;
async function rpc(method, params = []) {
  const r = await fetch(RPC, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ jsonrpc: '2.0', id: ++id, method, params }) });
  const b = await r.json();
  if (b.error) throw new Error(`${method}: ${b.error.message}`);
  return b.result;
}

function envFile() {
  const out = {};
  for (const line of fs.readFileSync(path.join(ROOT, 'secrets/devnet-private-keys.env'), 'utf8').split('\n')) {
    const m = /^([A-Z0-9_]+)=(.*)$/.exec(line.trim());
    if (m) out[m[1]] = m[2];
  }
  return out;
}

(async () => {
  const t0 = Date.now();
  const core = await loadCore();
  const call = (name, ...a) => JSON.parse(core[name](...a));
  check('module loads', core.version === 'ksr-wallet-wasm/1', `${Date.now() - t0} ms, ${core.version}`);

  // generate / account
  const g = call('generateSeed');
  check('generateSeed', g.ok && /^0x[0-9a-f]{64}$/.test(g.result));
  const a1 = call('account', g.result), a2 = call('account', g.result.slice(2));
  check('account is deterministic and accepts unprefixed hex', a1.ok && a2.ok && a1.result.address === a2.result.address);
  check('public key is 1312 bytes', a1.result.publicKey.length === 2 + 2 * 1312);
  const g2 = call('generateSeed');
  check('two seeds differ', g2.result !== g.result);

  // matches the devnet's account derived by ksr-keygen
  const env = envFile();
  const dev = call('account', env.DEV_PQ_SEED);
  check('dev seed gives the ksr-keygen address', dev.ok && dev.result.address === env.DEV_ADDRESS, env.DEV_ADDRESS);

  // keystore round trip (light scrypt for speed)
  const ks = call('encryptSeed', g.result, 'correct horse battery', '1024');
  check('encryptSeed', ks.ok && JSON.parse(ks.result).kind === 'ksarovar-pq-keystore');
  check('keystore does not contain the seed', !ks.result.includes(g.result.slice(2)));
  const dk = call('decryptKeystore', ks.result, 'correct horse battery');
  check('decryptKeystore', dk.ok && dk.result.seed === g.result && dk.result.address === a1.result.address);
  const wrong = call('decryptKeystore', ks.result, 'nope');
  check('wrong password is refused', !wrong.ok && /could not decrypt/.test(wrong.error));
  check('keystoreAddress', call('keystoreAddress', ks.result).result === a1.result.address);

  // real ksr-keygen keystore, standard scrypt (what "Import keystore" does)
  const devKs = fs.readFileSync(path.join(ROOT, 'secrets/el-keystore/dev.json'), 'utf8');
  const devPw = fs.readFileSync(path.join(ROOT, 'secrets/el-passwords/dev.txt'), 'utf8').trim();
  let t = Date.now();
  const real = call('decryptKeystore', devKs, devPw);
  const ms = Date.now() - t;
  check('decrypts the ksr-keygen dev keystore (N=2^18)', real.ok && real.result.address === env.DEV_ADDRESS, `${ms} ms`);
  t = Date.now();
  const std = call('encryptSeed', g.result, 'pw-standard-1', '0');
  check('encryptSeed with standard N', std.ok && JSON.parse(std.result).crypto.kdfparams.n === 262144, `${Date.now() - t} ms`);

  // error handling never kills the module
  check('wrong argument count → error', !call('account').ok);
  check('non-string argument → error', !JSON.parse(core.account(42)).ok);
  check('bad seed → error', !call('account', '0x1234').ok);
  check('bad tx JSON → error', !call('signTx', g.result, '{nope').ok);
  check('tx without gas → error', /gas must be set|gas is required/.test(call('signTx', g.result, JSON.stringify({ chainId: '0x22c1', nonce: '0x0', maxPriorityFeePerGas: '0x1', maxFeePerGas: '0x1', value: '0x0', data: '0x' })).error));
  check('module still works after errors', call('account', g.result).ok);

  // live chain: sign with the module, send, check the receipt
  const chainId = await rpc('eth_chainId');
  check('devnet reachable', chainId === '0x22c1', chainId);
  const to = a1.result.address; // fresh account
  const nonce = await rpc('eth_getTransactionCount', [env.DEV_ADDRESS, 'pending']);
  const block = await rpc('eth_getBlockByNumber', ['latest', false]);
  const feeCap = '0x' + (BigInt(block.baseFeePerGas) * 2n + 1n).toString(16);
  const req = { chainId, nonce, maxPriorityFeePerGas: '0x1', maxFeePerGas: feeCap, gas: '0x16a28', to, value: '0x2386f26fc10000', data: '0x' };
  const st = call('signTx', env.DEV_PQ_SEED, JSON.stringify(req));
  check('signTx', st.ok && st.result.raw.startsWith('0x10') && st.result.from === env.DEV_ADDRESS, st.ok ? `${st.result.size} bytes` : st.error);
  const hash = await rpc('eth_sendRawTransaction', [st.result.raw]);
  check('node accepts the raw transaction with the same hash', hash === st.result.hash, hash);
  let rcpt = null;
  for (let i = 0; i < 40 && !rcpt; i++) {
    rcpt = await rpc('eth_getTransactionReceipt', [hash]);
    if (!rcpt) await new Promise((r) => setTimeout(r, 1500));
  }
  check('receipt status 1, type 0x10', rcpt && rcpt.status === '0x1' && rcpt.type === '0x10', rcpt ? `block ${parseInt(rcpt.blockNumber, 16)}, gas ${parseInt(rcpt.gasUsed, 16)}` : 'no receipt');
  check('receipt from = dev address', rcpt && rcpt.from.toLowerCase() === env.DEV_ADDRESS.toLowerCase());
  const bal = await rpc('eth_getBalance', [to, 'latest']);
  check('recipient received 0.01 KSR', BigInt(bal) === 10n ** 16n, bal);
  // replay of the same raw transaction is refused
  let replay = null;
  try { await rpc('eth_sendRawTransaction', [st.result.raw]); } catch (e) { replay = e.message; }
  check('replaying the transaction is refused', replay !== null, replay || '');
  // a transaction for another chain is refused
  const other = call('signTx', env.DEV_PQ_SEED, JSON.stringify({ ...req, chainId: '0x1' }));
  let otherErr = null;
  try { await rpc('eth_sendRawTransaction', [other.result.raw]); } catch (e) { otherErr = e.message; }
  check('a chain 1 transaction is refused', otherErr !== null, otherErr || '');

  // message signing + precompile
  const msg = '0x' + Buffer.from('Sign in to dapp.ksr, nonce 7').toString('hex');
  const sm = call('signPersonalMessage', env.DEV_PQ_SEED, msg);
  check('signPersonalMessage', sm.ok && sm.result.signature.length === 2 + 2 * 2420);
  const v = call('verifyPersonalMessage', env.DEV_ADDRESS, msg, sm.result.publicKey, sm.result.signature);
  check('verifyPersonalMessage (right address)', v.ok && v.result === true);
  const v2 = call('verifyPersonalMessage', a1.result.address, msg, sm.result.publicKey, sm.result.signature);
  check('verifyPersonalMessage (other address) is false', v2.ok && v2.result === false);
  const pc = await rpc('eth_call', [{ to: '0x0000000000000000000000000000000000000012', input: sm.result.precompileInput }, 'latest']);
  check('precompile 0x12 accepts the message signature', BigInt(pc) === 1n);
  const tampered = sm.result.precompileInput.slice(0, -2) + (sm.result.precompileInput.endsWith('00') ? '01' : '00');
  const pc2 = await rpc('eth_call', [{ to: '0x0000000000000000000000000000000000000012', input: tampered }, 'latest']);
  check('precompile 0x12 rejects a tampered message', BigInt(pc2) === 0n);

  console.log(`${passed} passed, ${failed} failed`);
  process.exit(failed ? 1 : 0);
})().catch((e) => {
  console.error('ERROR', e.message);
  process.exit(1);
});
