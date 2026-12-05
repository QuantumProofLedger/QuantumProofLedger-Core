/* Ksarovar Wallet: helpers shared by the service worker and the extension pages. */
'use strict';
(function (g) {
  const WEI = 10n ** 18n;
  const HEX_DATA = /^0x([0-9a-fA-F]{2})*$/;
  const ADDRESS = /^0x[0-9a-fA-F]{40}$/;

  /** BigInt from a JSON-RPC quantity ("0x1a"), a decimal string, a number or a BigInt. */
  function big(v, name) {
    if (typeof v === 'bigint') return v;
    if (typeof v === 'number') {
      if (!Number.isSafeInteger(v) || v < 0) throw new Error(`${name || 'value'}: invalid number`);
      return BigInt(v);
    }
    if (typeof v === 'string' && /^(0x[0-9a-fA-F]+|[0-9]+)$/.test(v.trim())) return BigInt(v.trim());
    throw new Error(`${name || 'value'}: invalid quantity ${JSON.stringify(v)}`);
  }

  const toHex = (v) => '0x' + big(v).toString(16);

  /** "1.5" KSR -> wei (BigInt). At most 18 decimals, no exponent notation. */
  function parseKsr(s) {
    s = String(s).trim();
    const m = /^(\d+)(?:\.(\d{0,18}))?$/.exec(s);
    if (!m) throw new Error('Enter an amount like 1.5 (at most 18 decimals)');
    return BigInt(m[1]) * WEI + BigInt((m[2] || '').padEnd(18, '0'));
  }

  /** wei -> "1.5" KSR, trimmed to maxDecimals (rounded down). */
  function formatKsr(wei, maxDecimals = 6) {
    wei = big(wei);
    const whole = wei / WEI;
    let frac = (wei % WEI).toString().padStart(18, '0').slice(0, maxDecimals).replace(/0+$/, '');
    return frac ? `${whole}.${frac}` : `${whole}`;
  }

  const isAddress = (a) => typeof a === 'string' && ADDRESS.test(a);
  const isHexData = (d) => typeof d === 'string' && HEX_DATA.test(d);
  const short = (a) => (a && a.length > 12 ? `${a.slice(0, 6)}…${a.slice(-4)}` : a || '');

  function utf8ToHex(s) {
    return '0x' + Array.from(new TextEncoder().encode(s), (b) => b.toString(16).padStart(2, '0')).join('');
  }

  /** Hex -> text if it is printable UTF-8, else null. */
  function hexToText(h) {
    if (!isHexData(h)) return null;
    const bytes = new Uint8Array((h.length - 2) / 2);
    for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(h.substr(2 + i * 2, 2), 16);
    try {
      const t = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
      return /[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/.test(t) ? null : t;
    } catch {
      return null;
    }
  }

  g.KsrCommon = { WEI, big, toHex, parseKsr, formatKsr, isAddress, isHexData, short, utf8ToHex, hexToText };
})(globalThis);
