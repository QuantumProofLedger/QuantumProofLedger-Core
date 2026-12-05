/* Ksarovar Wallet: background service worker (Manifest V3).
 *
 * - Keys: the account is an ML-DSA-44 key. Its seed is stored encrypted
 *   (pqkeystore: scrypt + AES-256-GCM) in chrome.storage.local. While the
 *   wallet is unlocked the seed is kept in chrome.storage.session, which lives
 *   in memory only and is not readable by content scripts or web pages. The
 *   wallet locks itself after `autoLockMinutes` without use.
 * - Signing: all cryptography runs in the Go WebAssembly core (core/ksr.wasm),
 *   the same code as the node and ksr-wallet.
 * - Dapps: web pages reach the wallet through inpage.js -> content.js -> here.
 *   The site's origin is taken from Chrome (sender.origin), never from the
 *   message. A site must be approved by the user before it sees the account,
 *   and every transaction and message signature needs its own approval.
 */
'use strict';
importScripts('core/wasm_exec.js', 'common.js');
const { big, toHex, isAddress, isHexData, utf8ToHex } = KsrCommon;

const WALLET_VERSION = chrome.runtime.getManifest().version;
const DEFAULTS = Object.freeze({ rpcUrl: 'http://127.0.0.1:8545', chainId: 8897, autoLockMinutes: 15 });
const SCRYPT_N = '262144'; // same strength as ksr-keygen keystores
const MIN_PASSWORD = 8;
const MAX_PENDING_PER_SITE = 3;
const MESSAGE_PREFIX = '\x19Ksarovar Signed Message:\n';

// Read-only methods passed straight to the node.
const READ_METHODS = new Set([
  'eth_blockNumber', 'eth_call', 'eth_estimateGas', 'eth_feeHistory', 'eth_gasPrice',
  'eth_getBalance', 'eth_getBlockByHash', 'eth_getBlockByNumber', 'eth_getBlockReceipts',
  'eth_getBlockTransactionCountByHash', 'eth_getBlockTransactionCountByNumber', 'eth_getCode',
  'eth_getLogs', 'eth_getProof', 'eth_getStorageAt', 'eth_getTransactionByBlockHashAndIndex',
  'eth_getTransactionByBlockNumberAndIndex', 'eth_getTransactionByHash', 'eth_getTransactionCount',
  'eth_getTransactionReceipt', 'eth_maxPriorityFeePerGas', 'eth_syncing', 'web3_clientVersion',
  'eth_blobBaseFee', 'eth_protocolVersion',
]);
// ECDSA signing methods dapps may try; Ksarovar accounts cannot produce these.
const ECDSA_METHODS = new Set([
  'personal_sign', 'eth_sign', 'eth_signTypedData', 'eth_signTypedData_v1',
  'eth_signTypedData_v3', 'eth_signTypedData_v4', 'eth_signTransaction',
]);

// ---------------------------------------------------------------- errors

class RpcError extends Error {
  constructor(code, message, data) {
    super(message);
    this.code = code;
    if (data !== undefined) this.data = data;
  }
}
const E = {
  rejected: () => new RpcError(4001, 'User rejected the request.'),
  unauthorized: (m) => new RpcError(4100, m || 'This site is not connected. Call eth_requestAccounts first.'),
  unsupported: (m) => new RpcError(4200, m),
  chain: (m) => new RpcError(4902, m),
  invalid: (m) => new RpcError(-32602, m),
  internal: (m) => new RpcError(-32603, m),
  pending: () => new RpcError(-32002, 'Requests from this site are already waiting for approval.'),
};
const toRpcError = (e) =>
  e instanceof RpcError
    ? { code: e.code, message: e.message, ...(e.data !== undefined ? { data: e.data } : {}) }
    : { code: -32603, message: (e && e.message) || String(e) };

// ---------------------------------------------------------------- storage

const local = {
  get: async (k, d) => {
    const v = (await chrome.storage.local.get(k))[k];
    return v === undefined ? d : v;
  },
  set: (k, v) => chrome.storage.local.set({ [k]: v }),
};
const settings = async () => ({ ...DEFAULTS, ...(await local.get('settings', {})) });
const session = async () => (await chrome.storage.session.get('unlocked')).unlocked || null;
const vault = () => local.get('vault', null);

// Content scripts must never read the unlocked seed (this is also Chrome's default).
chrome.storage.session.setAccessLevel({ accessLevel: 'TRUSTED_CONTEXTS' }).catch(() => {});

// ---------------------------------------------------------------- WebAssembly core

let corePromise = null;
function loadCore() {
  if (!corePromise) {
    corePromise = (async () => {
      const go = new Go();
      const ready = new Promise((resolve) => (globalThis.__ksrCoreReady = resolve));
      const resp = await fetch(chrome.runtime.getURL('core/ksr.wasm'));
      const { instance } = await WebAssembly.instantiateStreaming(resp, go.importObject);
      go.run(instance).finally(() => (corePromise = null)); // reload if the Go runtime ever exits
      await ready;
      return globalThis.ksrCore;
    })().catch((e) => {
      corePromise = null;
      throw e;
    });
  }
  return corePromise;
}
async function core(name, ...args) {
  const c = await loadCore();
  const r = JSON.parse(c[name](...args.map(String)));
  if (!r.ok) {
    if (/could not decrypt/.test(r.error)) throw new Error('Wrong password.');
    throw new Error(r.error);
  }
  return r.result;
}

// ---------------------------------------------------------------- node RPC

let rpcId = 0;
async function rpc(method, params = []) {
  const { rpcUrl } = await settings();
  let resp;
  try {
    resp = await fetch(rpcUrl, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ jsonrpc: '2.0', id: ++rpcId, method, params }),
    });
  } catch (e) {
    throw E.internal(`Cannot reach the Ksarovar node at ${rpcUrl} (${e.message}).`);
  }
  if (!resp.ok) throw E.internal(`The node at ${rpcUrl} returned HTTP ${resp.status}.`);
  const body = await resp.json();
  if (body.error) throw new RpcError(body.error.code ?? -32603, body.error.message, body.error.data);
  return body.result;
}

/** Fails unless the node is on the chain the wallet is configured for. */
async function checkChain() {
  const s = await settings();
  const id = Number(big(await rpc('eth_chainId')));
  if (id !== s.chainId) {
    throw E.chain(`The node at ${s.rpcUrl} is chain ${id}, but the wallet is set to chain ${s.chainId}. Nothing was signed.`);
  }
  return id;
}

// ---------------------------------------------------------------- lock / unlock

async function touch() {
  const s = await settings();
  await chrome.alarms.create('autolock', { delayInMinutes: Math.max(1, s.autoLockMinutes) });
}
chrome.alarms.onAlarm.addListener((a) => {
  if (a.name === 'autolock') lock();
});

async function unlock(password) {
  const v = await vault();
  if (!v) throw new Error('There is no wallet yet.');
  const r = await core('decryptKeystore', v.keystore, password);
  if (r.address !== v.address) throw new Error('The stored wallet is inconsistent.');
  await chrome.storage.session.set({ unlocked: { seed: r.seed, address: r.address } });
  await touch();
  await broadcastAccounts();
  return r.address;
}

async function lock() {
  await chrome.storage.session.remove('unlocked');
  await chrome.alarms.clear('autolock');
  await broadcastAccounts();
}

async function storeNewWallet(seed, password) {
  if (typeof password !== 'string' || password.length < MIN_PASSWORD) {
    throw new Error(`The password must have at least ${MIN_PASSWORD} characters.`);
  }
  if (await vault()) throw new Error('A wallet already exists. Remove it first (Settings).');
  const acct = await core('account', seed);
  const keystore = await core('encryptSeed', seed, password, SCRYPT_N);
  // Self-check before relying on the file: it must decrypt to the same account.
  const back = await core('decryptKeystore', keystore, password);
  if (back.address !== acct.address) throw new Error('Keystore self-check failed; nothing was saved.');
  await local.set('vault', { keystore, address: acct.address, created: Date.now() });
  await chrome.storage.session.set({ unlocked: { seed, address: acct.address } });
  await touch();
  return acct.address;
}

// ---------------------------------------------------------------- dapp connections and events

const isConnected = async (origin) => Boolean((await local.get('connected', {}))[origin]);

async function accountsFor(origin) {
  const u = await session();
  return u && (await isConnected(origin)) ? [u.address.toLowerCase()] : [];
}

async function disconnect(origin) {
  const c = await local.get('connected', {});
  delete c[origin];
  await local.set('connected', c);
  await broadcast('accountsChanged', [], [origin]);
}

/** Sends an EIP-1193 event to the pages of the given origins (all if omitted). */
async function broadcast(event, data, origins) {
  const tabs = await chrome.tabs.query({});
  for (const t of tabs) {
    chrome.tabs.sendMessage(t.id, { kind: 'ksr-event', event, data, origins }).catch(() => {});
  }
}
async function broadcastAccounts() {
  const origins = Object.keys(await local.get('connected', {}));
  if (!origins.length) return;
  const u = await session();
  await broadcast('accountsChanged', u ? [u.address.toLowerCase()] : [], origins);
}

// ---------------------------------------------------------------- approvals

const pending = new Map(); // id -> {origin, type, details, run, resolve, reject, windowId}

function requestApproval(origin, type, details, run) {
  const waiting = [...pending.values()].filter((p) => p.origin === origin).length;
  if (waiting >= MAX_PENDING_PER_SITE) return Promise.reject(E.pending());
  return new Promise((resolve, reject) => {
    const id = crypto.randomUUID();
    const entry = { id, origin, type, details, run, resolve, reject, windowId: null };
    pending.set(id, entry);
    chrome.windows
      .create({ url: chrome.runtime.getURL(`approve.html?id=${id}`), type: 'popup', width: 440, height: 700, focused: true })
      .then((w) => {
        entry.windowId = w.id;
        if (!pending.has(id)) chrome.windows.remove(w.id).catch(() => {});
      })
      .catch((e) => {
        pending.delete(id);
        reject(E.internal(`Could not open the approval window: ${e.message}`));
      });
  });
}

// Closing the approval window counts as rejecting the request.
chrome.windows.onRemoved.addListener((windowId) => {
  for (const [id, p] of pending) {
    if (p.windowId === windowId) {
      pending.delete(id);
      p.reject(E.rejected());
    }
  }
});

async function resolvePending(id, approved) {
  const p = pending.get(id);
  if (!p) throw new Error('This request is no longer waiting (it was answered or the site went away).');
  if (!approved) {
    pending.delete(id);
    p.reject(E.rejected());
    return { done: true };
  }
  if (!(await session())) throw new Error('Unlock the wallet first.');
  pending.delete(id);
  try {
    const result = await p.run();
    p.resolve(result);
    return { done: true, result };
  } catch (e) {
    p.reject(e);
    throw e;
  }
}

// ---------------------------------------------------------------- transactions

/**
 * Turns a dapp or UI transaction request into a complete draft: chain check,
 * fees, gas estimate, current nonce, balance. Needs no key, so it works while
 * locked. The nonce is fetched again when signing; a dapp-chosen nonce is ignored.
 */
async function prepareTx(tx) {
  const v = await vault();
  if (!v) throw E.unauthorized('There is no wallet yet.');
  const from = v.address;
  if (!tx || typeof tx !== 'object' || Array.isArray(tx)) throw E.invalid('Expected a transaction object.');
  if (tx.from !== undefined && (typeof tx.from !== 'string' || tx.from.toLowerCase() !== from.toLowerCase())) {
    throw E.unauthorized(`"from" ${tx.from} is not this wallet's account.`);
  }
  if (tx.to !== undefined && tx.to !== null && tx.to !== '' && !isAddress(tx.to)) throw E.invalid(`Invalid "to" address: ${tx.to}`);
  const to = tx.to ? tx.to : null;
  if (tx.data !== undefined && tx.input !== undefined && tx.data !== tx.input) throw E.invalid('"data" and "input" differ.');
  const data = tx.data ?? tx.input ?? '0x';
  if (!isHexData(data)) throw E.invalid('"data" must be 0x-prefixed hex bytes.');
  if (!to && data === '0x') throw E.invalid('A contract creation needs "data".');
  if (tx.type !== undefined && !['0x2', '0x02', '0x10', '0x0', '0x00'].includes(String(tx.type).toLowerCase())) {
    throw E.invalid(`Transaction type ${tx.type} is not available; the wallet sends post-quantum transactions (type 0x10).`);
  }
  if (tx.authorizationList || tx.blobVersionedHashes || tx.maxFeePerBlobGas) {
    throw E.invalid('EIP-7702 and blob transactions are not available on Ksarovar.');
  }
  if (tx.accessList && tx.accessList.length) throw E.invalid('Access lists are not supported by the wallet yet.');

  let value, gasIn, tipIn, capIn, priceIn;
  try {
    value = tx.value === undefined ? 0n : big(tx.value, 'value');
    gasIn = tx.gas ?? tx.gasLimit;
    gasIn = gasIn === undefined ? null : big(gasIn, 'gas');
    tipIn = tx.maxPriorityFeePerGas === undefined ? null : big(tx.maxPriorityFeePerGas, 'maxPriorityFeePerGas');
    capIn = tx.maxFeePerGas === undefined ? null : big(tx.maxFeePerGas, 'maxFeePerGas');
    priceIn = tx.gasPrice === undefined ? null : big(tx.gasPrice, 'gasPrice');
  } catch (e) {
    throw E.invalid(e.message);
  }

  const chainId = await checkChain();
  const block = await rpc('eth_getBlockByNumber', ['latest', false]);
  const baseFee = big(block.baseFeePerGas || '0x0');
  let tip, feeCap;
  if (tipIn !== null || capIn !== null) {
    tip = tipIn ?? big(await rpc('eth_maxPriorityFeePerGas'));
    feeCap = capIn ?? 2n * baseFee + tip;
  } else if (priceIn !== null) {
    tip = feeCap = priceIn;
  } else {
    tip = big(await rpc('eth_maxPriorityFeePerGas'));
    feeCap = 2n * baseFee + tip;
  }
  if (tip === 0n) tip = 1n; // the Ksarovar nodes require a tip of at least 1 wei
  if (feeCap < tip) feeCap = tip;

  const call = { from, value: toHex(value), data };
  if (to) call.to = to;
  const gas = gasIn ?? big(await rpc('eth_estimateGas', [call]));
  const [nonce, balance, code] = await Promise.all([
    rpc('eth_getTransactionCount', [from, 'pending']),
    rpc('eth_getBalance', [from, 'latest']),
    to ? rpc('eth_getCode', [to, 'latest']) : Promise.resolve('0x'),
  ]);
  const maxCost = gas * feeCap + value;
  return {
    chainId,
    from,
    to,
    toIsContract: code !== '0x',
    value: value.toString(),
    data,
    gas: gas.toString(),
    maxPriorityFeePerGas: tip.toString(),
    maxFeePerGas: feeCap.toString(),
    baseFee: baseFee.toString(),
    nonce: Number(big(nonce)),
    balance: big(balance).toString(),
    maxCost: maxCost.toString(),
    enoughFunds: big(balance) >= maxCost,
  };
}

async function signAndSend(draft, origin) {
  const u = await session();
  if (!u) throw E.unauthorized('The wallet is locked.');
  if (u.address.toLowerCase() !== String(draft.from).toLowerCase()) throw E.unauthorized('The account changed; request again.');
  const chainId = await checkChain();
  if (chainId !== draft.chainId) throw E.chain('The network changed since the request was made; request again.');
  const nonce = await rpc('eth_getTransactionCount', [u.address, 'pending']);
  const req = {
    chainId: toHex(chainId),
    nonce,
    maxPriorityFeePerGas: toHex(draft.maxPriorityFeePerGas),
    maxFeePerGas: toHex(draft.maxFeePerGas),
    gas: toHex(draft.gas),
    to: draft.to || '',
    value: toHex(draft.value),
    data: draft.data,
  };
  const signed = await core('signTx', u.seed, JSON.stringify(req));
  const hash = await rpc('eth_sendRawTransaction', [signed.raw]);
  if (String(hash).toLowerCase() !== signed.hash.toLowerCase()) {
    throw E.internal(`The node returned transaction hash ${hash}, expected ${signed.hash}.`);
  }
  const activity = await local.get('activity', []);
  activity.unshift({
    hash: signed.hash, from: u.address, to: draft.to, value: draft.value, nonce: Number(big(nonce)),
    origin, time: Date.now(), status: 'pending', size: signed.size,
  });
  await local.set('activity', activity.slice(0, 50));
  await touch();
  return signed.hash;
}

async function refreshActivity() {
  const activity = await local.get('activity', []);
  let changed = false;
  for (const a of activity.filter((x) => x.status === 'pending').slice(0, 10)) {
    try {
      const r = await rpc('eth_getTransactionReceipt', [a.hash]);
      if (r) {
        a.status = r.status === '0x1' ? 'success' : 'failed';
        a.block = Number(big(r.blockNumber));
        a.gasUsed = big(r.gasUsed).toString();
        if (r.contractAddress) a.contractAddress = r.contractAddress;
        changed = true;
      }
    } catch {
      break; // node unreachable; try later
    }
  }
  if (changed) await local.set('activity', activity);
  return activity;
}

// ---------------------------------------------------------------- dapp requests

function messageToHex(m) {
  if (typeof m !== 'string') throw E.invalid('The message must be a string.');
  return isHexData(m) && m.length > 2 ? m : utf8ToHex(m);
}

async function handleDapp(origin, method, params) {
  if (typeof method !== 'string') throw E.invalid('"method" must be a string.');
  if (params !== undefined && params !== null && !Array.isArray(params) && typeof params !== 'object') {
    throw E.invalid('"params" must be an array or object.');
  }
  const s = await settings();
  const p = Array.isArray(params) ? params : params ? [params] : [];
  switch (method) {
    case 'eth_chainId':
      return toHex(s.chainId);
    case 'net_version':
      return String(s.chainId);
    case 'eth_accounts':
      return accountsFor(origin);
    case 'eth_coinbase':
      return (await accountsFor(origin))[0] || null;
    case 'eth_requestAccounts':
      return requestAccounts(origin);
    case 'wallet_requestPermissions':
      await requestAccounts(origin);
      return [{ parentCapability: 'eth_accounts', invoker: origin, caveats: [] }];
    case 'wallet_getPermissions':
      return (await isConnected(origin)) ? [{ parentCapability: 'eth_accounts', invoker: origin, caveats: [] }] : [];
    case 'wallet_revokePermissions':
      await disconnect(origin);
      return null;
    case 'wallet_switchEthereumChain':
    case 'wallet_addEthereumChain': {
      let want;
      try {
        want = Number(big(p[0] && p[0].chainId, 'chainId'));
      } catch (e) {
        throw E.invalid(e.message);
      }
      if (want === s.chainId) return null;
      throw E.chain(`Ksarovar Wallet only works on chain ${s.chainId} (Ksarovar); chain ${want} is not available.`);
    }
    case 'eth_sendTransaction': {
      if (!(await isConnected(origin))) throw E.unauthorized();
      const draft = await prepareTx(p[0]);
      return requestApproval(origin, 'transaction', draft, () => signAndSend(draft, origin));
    }
    case 'ksr_signPersonalMessage': {
      if (!(await isConnected(origin))) throw E.unauthorized();
      const v = await vault();
      const msgHex = messageToHex(p[0]);
      if ((msgHex.length - 2) / 2 > 65536) throw E.invalid('The message is longer than 64 KiB.');
      if (p[1] !== undefined && (typeof p[1] !== 'string' || p[1].toLowerCase() !== v.address.toLowerCase())) {
        throw E.unauthorized(`${p[1]} is not this wallet's account.`);
      }
      return requestApproval(origin, 'message', { from: v.address, message: msgHex, prefix: MESSAGE_PREFIX }, async () => {
        const u = await session();
        if (!u) throw E.unauthorized('The wallet is locked.');
        await touch();
        return core('signPersonalMessage', u.seed, msgHex);
      });
    }
    case 'ksr_verifyPersonalMessage': {
      if (p.length !== 4 || p.some((x) => typeof x !== 'string')) {
        throw E.invalid('Expected [address, message, publicKey, signature].');
      }
      return core('verifyPersonalMessage', p[0], messageToHex(p[1]), p[2], p[3]);
    }
    case 'ksr_walletInfo':
      return {
        name: 'Ksarovar Wallet',
        version: WALLET_VERSION,
        signatureAlgorithm: 'ML-DSA-44 (FIPS 204)',
        transactionType: '0x10',
        messagePrefix: MESSAGE_PREFIX,
        verifyPrecompile: '0x0000000000000000000000000000000000000012',
      };
    default:
      if (ECDSA_METHODS.has(method)) {
        throw E.unsupported(
          `${method} is not available: Ksarovar accounts are post-quantum (ML-DSA-44) and cannot make ECDSA signatures. ` +
            'Use eth_sendTransaction for transactions and ksr_signPersonalMessage for messages.',
        );
      }
      if (READ_METHODS.has(method)) return rpc(method, p);
      throw E.unsupported(`The method ${method} is not supported by Ksarovar Wallet.`);
  }
}

async function requestAccounts(origin) {
  const v = await vault();
  if (!v) throw E.unauthorized('Ksarovar Wallet is not set up yet. Open the extension to create or import an account.');
  const u = await session();
  if (u && (await isConnected(origin))) return [u.address.toLowerCase()];
  return requestApproval(origin, 'connect', { address: v.address }, async () => {
    const c = await local.get('connected', {});
    c[origin] = { since: Date.now() };
    await local.set('connected', c);
    const now = await session();
    const accounts = [now.address.toLowerCase()];
    await broadcast('accountsChanged', accounts, [origin]);
    return accounts;
  });
}

// ---------------------------------------------------------------- extension UI requests

async function handleUI(method, p) {
  switch (method) {
    case 'ping':
      return 'pong';
    case 'state': {
      const v = await vault();
      const u = await session();
      return {
        hasWallet: Boolean(v),
        unlocked: Boolean(u),
        address: v ? v.address : null,
        settings: await settings(),
        connected: Object.keys(await local.get('connected', {})),
        version: WALLET_VERSION,
      };
    }
    case 'createWallet': {
      const seed = await core('generateSeed');
      const address = await storeNewWallet(seed, p.password);
      return { address, seed }; // shown once so the user can write it down
    }
    case 'importWallet': {
      let seed = p.seed;
      if (p.keystore) {
        seed = (await core('decryptKeystore', p.keystore, p.keystorePassword || '')).seed;
      }
      if (!seed) throw new Error('Paste a seed or a keystore file.');
      return { address: await storeNewWallet(seed.trim(), p.password) };
    }
    case 'unlock':
      return { address: await unlock(p.password || '') };
    case 'lock':
      await lock();
      return null;
    case 'balance': {
      const v = await vault();
      const [bal, block, chainId] = await Promise.all([
        rpc('eth_getBalance', [v.address, 'latest']),
        rpc('eth_blockNumber'),
        rpc('eth_chainId'),
      ]);
      return { wei: big(bal).toString(), block: Number(big(block)), chainId: Number(big(chainId)) };
    }
    case 'prepareSend':
      return prepareTx({ to: p.to, value: toHex(p.value), data: p.data || '0x' });
    case 'send':
      return { hash: await signAndSend(p.draft, 'wallet') };
    case 'activity':
      return refreshActivity();
    case 'disconnect':
      await disconnect(p.origin);
      return null;
    case 'saveSettings': {
      const cur = await settings();
      const next = { ...cur };
      if (p.rpcUrl !== undefined) {
        let u;
        try {
          u = new URL(p.rpcUrl);
        } catch {
          throw new Error('The RPC URL is not valid.');
        }
        if (!/^https?:$/.test(u.protocol)) throw new Error('The RPC URL must start with http:// or https://');
        if (!(await chrome.permissions.contains({ origins: [`${u.origin}/*`] }))) {
          throw new Error(`The wallet has no permission to reach ${u.origin}.`);
        }
        next.rpcUrl = u.href;
      }
      if (p.chainId !== undefined) {
        const id = Number(p.chainId);
        if (!Number.isSafeInteger(id) || id <= 0) throw new Error('The chain ID must be a positive integer.');
        next.chainId = id;
      }
      if (p.autoLockMinutes !== undefined) {
        const m = Number(p.autoLockMinutes);
        if (!Number.isInteger(m) || m < 1 || m > 1440) throw new Error('Auto-lock must be 1 to 1440 minutes.');
        next.autoLockMinutes = m;
      }
      await local.set('settings', next);
      if (next.chainId !== cur.chainId) await broadcast('chainChanged', toHex(next.chainId));
      if (await session()) await touch();
      return next;
    }
    case 'exportKeystore':
      return (await vault()).keystore;
    case 'revealSeed': {
      const v = await vault();
      return (await core('decryptKeystore', v.keystore, p.password || '')).seed;
    }
    case 'removeWallet': {
      if (p.confirm !== 'REMOVE') throw new Error('Type REMOVE to confirm.');
      const origins = Object.keys(await local.get('connected', {}));
      for (const [id, q] of pending) {
        pending.delete(id);
        q.reject(E.rejected());
      }
      await chrome.storage.session.clear();
      await chrome.storage.local.clear();
      await chrome.alarms.clearAll();
      if (origins.length) await broadcast('accountsChanged', [], origins);
      return null;
    }
    case 'getPending': {
      const q = pending.get(p.id);
      if (!q) return null;
      const u = await session();
      return { id: q.id, origin: q.origin, type: q.type, details: q.details, unlocked: Boolean(u) };
    }
    case 'resolvePending':
      return resolvePending(p.id, Boolean(p.approve));
    default:
      throw new Error(`Unknown request ${method}`);
  }
}

// ---------------------------------------------------------------- message routing

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (sender.id !== chrome.runtime.id || !msg || typeof msg !== 'object') return false;
  const extensionPage = typeof sender.url === 'string' && sender.url.startsWith(chrome.runtime.getURL(''));
  let work;
  if (msg.kind === 'ui' && extensionPage) {
    work = handleUI(msg.method, msg.params || {});
  } else if (
    msg.kind === 'dapp' && !extensionPage && sender.tab && sender.frameId === 0 &&
    typeof sender.origin === 'string' && /^https?:\/\/[^/]+$/.test(sender.origin)
  ) {
    work = handleDapp(sender.origin, msg.method, msg.params);
  } else {
    return false;
  }
  work.then(
    (result) => sendResponse({ result: result === undefined ? null : result }),
    (err) => sendResponse({ error: toRpcError(err) }),
  );
  return true; // respond asynchronously
});
