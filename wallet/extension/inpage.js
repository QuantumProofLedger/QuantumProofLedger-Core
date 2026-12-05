/* Ksarovar Wallet: EIP-1193 provider injected into web pages (main world).
 *
 *   window.ksarovar           always
 *   window.ethereum           only if no other wallet has claimed it
 *   EIP-6963 announcement     rdns "local.ksarovar.wallet", for multi-wallet dapps
 *
 * Dapps use it like any Ethereum provider: eth_requestAccounts,
 * eth_sendTransaction (the wallet signs a post-quantum type 0x10 transaction),
 * read-only calls, events. ECDSA signing methods (personal_sign, eth_sign,
 * eth_signTypedData*) are refused; ksr_signPersonalMessage signs messages
 * with ML-DSA-44 instead. */
'use strict';
(() => {
  if (window.ksarovar) return;
  const ORIGIN = window.location.origin;
  const listeners = new Map(); // event -> Set(fn)
  const waiting = new Map(); // id -> {resolve, reject}
  let state = { chainId: null, accounts: [] };

  function emit(event, ...args) {
    for (const fn of [...(listeners.get(event) || [])]) {
      try {
        fn(...args);
      } catch (e) {
        console.error('Ksarovar Wallet: listener error', e);
      }
    }
  }

  class ProviderRpcError extends Error {
    constructor({ code, message, data }) {
      super(message);
      this.code = code;
      if (data !== undefined) this.data = data;
    }
  }

  function request(args) {
    if (!args || typeof args !== 'object' || typeof args.method !== 'string') {
      return Promise.reject(new ProviderRpcError({ code: -32600, message: 'request() expects { method, params }' }));
    }
    const id = crypto.randomUUID();
    return new Promise((resolve, reject) => {
      waiting.set(id, { resolve, reject, method: args.method });
      window.postMessage({ target: 'ksarovar-content', id, method: args.method, params: args.params }, ORIGIN);
    });
  }

  window.addEventListener('message', (ev) => {
    if (ev.source !== window || ev.origin !== ORIGIN) return;
    const d = ev.data;
    if (!d || d.target !== 'ksarovar-inpage') return;
    if (d.event) {
      if (d.event === 'accountsChanged') {
        state.accounts = d.data;
        provider.selectedAddress = d.data[0] || null;
      }
      if (d.event === 'chainChanged') state.chainId = d.data;
      emit(d.event, d.data);
      return;
    }
    const w = waiting.get(d.id);
    if (!w) return;
    waiting.delete(d.id);
    if (d.error) return w.reject(new ProviderRpcError(d.error));
    if (w.method === 'eth_accounts' || w.method === 'eth_requestAccounts') {
      state.accounts = d.result;
      provider.selectedAddress = d.result[0] || null;
    }
    w.resolve(d.result);
  });

  const provider = {
    isKsarovar: true,
    isMetaMask: false,
    selectedAddress: null,
    get chainId() {
      return state.chainId;
    },
    request,
    on(event, fn) {
      if (!listeners.has(event)) listeners.set(event, new Set());
      listeners.get(event).add(fn);
      return provider;
    },
    once(event, fn) {
      const wrap = (...a) => {
        provider.removeListener(event, wrap);
        fn(...a);
      };
      return provider.on(event, wrap);
    },
    removeListener(event, fn) {
      const s = listeners.get(event);
      if (s) s.delete(fn);
      return provider;
    },
    off(event, fn) {
      return provider.removeListener(event, fn);
    },
    removeAllListeners(event) {
      if (event) listeners.delete(event);
      else listeners.clear();
      return provider;
    },
    isConnected: () => true,
    // Legacy APIs still used by older dapps.
    enable: () => request({ method: 'eth_requestAccounts' }),
    sendAsync(payload, cb) {
      request(payload).then(
        (result) => cb(null, { id: payload.id, jsonrpc: '2.0', result }),
        (error) => cb(error, { id: payload.id, jsonrpc: '2.0', error }),
      );
    },
    send(methodOrPayload, paramsOrCb) {
      if (typeof methodOrPayload === 'string') return request({ method: methodOrPayload, params: paramsOrCb });
      if (typeof paramsOrCb === 'function') return provider.sendAsync(methodOrPayload, paramsOrCb);
      throw new Error('Synchronous send() is not supported; use request().');
    },
  };

  Object.defineProperty(window, 'ksarovar', { value: provider, writable: false, configurable: false });
  if (!window.ethereum) {
    try {
      Object.defineProperty(window, 'ethereum', { value: provider, writable: true, configurable: true });
    } catch {
      /* another wallet locked window.ethereum; dapps can still use EIP-6963 */
    }
  }

  // EIP-6963: announce ourselves to multi-wallet dapps.
  const icon =
    'data:image/svg+xml;base64,' +
    btoa(
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#0d6e6e"/>' +
        '<path d="M20 14v36M20 32l20-18M24 29l18 21" stroke="#fff" stroke-width="7" stroke-linecap="round" fill="none"/></svg>',
    );
  const info = Object.freeze({ uuid: crypto.randomUUID(), name: 'Ksarovar Wallet', icon, rdns: 'local.ksarovar.wallet' });
  const announce = () =>
    window.dispatchEvent(new CustomEvent('eip6963:announceProvider', { detail: Object.freeze({ info, provider }) }));
  window.addEventListener('eip6963:requestProvider', announce);
  announce();

  // Learn the chain, then tell the page we are connected (EIP-1193 "connect").
  request({ method: 'eth_chainId' }).then(
    (chainId) => {
      state.chainId = chainId;
      emit('connect', { chainId });
    },
    () => {},
  );
})();
