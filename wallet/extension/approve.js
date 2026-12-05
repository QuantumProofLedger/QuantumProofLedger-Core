/* Ksarovar Wallet: approval window for site connections, transactions and messages. */
'use strict';
const { formatKsr, hexToText, short } = KsrCommon;
const $ = (id) => document.getElementById(id);
const id = new URLSearchParams(location.search).get('id');

async function ui(method, params) {
  const r = await chrome.runtime.sendMessage({ kind: 'ui', method, params });
  if (!r) throw new Error('No response from the wallet.');
  if (r.error) throw new Error(r.error.message);
  return r.result;
}

const SECTIONS = ['a-loading', 'a-gone', 'a-unlock', 'a-request', 'a-done'];
function show(s) {
  for (const x of SECTIONS) $(x).classList.toggle('hidden', x !== s);
  document.body.dataset.view = s;
}

// Keep the service worker alive while the user decides (Chrome stops idle workers).
setInterval(() => ui('ping').catch(() => {}), 15000);

let req = null;

async function load() {
  req = await ui('getPending', { id });
  if (!req) return show('a-gone');
  const state = await ui('state');
  $('net').textContent = `chain ${state.settings.chainId}`;
  for (const el of document.querySelectorAll('[data-origin]')) el.textContent = req.origin;
  if (!req.unlocked) {
    show('a-unlock');
    $('a-pw').focus();
    return;
  }
  render();
}

function rows(list) {
  const dl = $('a-details');
  dl.textContent = '';
  for (const [k, v, mono] of list) {
    const dt = document.createElement('dt');
    dt.textContent = k;
    const dd = document.createElement('dd');
    dd.textContent = String(v);
    if (mono) dd.className = 'mono';
    dl.append(dt, dd);
  }
}

function render() {
  const d = req.details;
  const warn = [];
  $('a-msg-box').classList.add('hidden');
  if (req.type === 'connect') {
    $('a-title').textContent = 'Connect this site?';
    $('a-lead').textContent = 'wants to see your account address and ask you to approve transactions.';
    rows([['Account', d.address, true]]);
    $('a-approve').textContent = 'Connect';
  } else if (req.type === 'transaction') {
    $('a-title').textContent = d.to ? 'Approve transaction' : 'Approve contract deployment';
    $('a-lead').textContent = 'asks you to sign and send:';
    const fee = BigInt(d.gas) * BigInt(d.maxFeePerGas);
    const list = [
      ['From', short(d.from)],
      ['To', d.to || 'new contract', true],
      ['Amount', `${formatKsr(d.value, 18)} KSR`],
    ];
    if (d.data !== '0x') list.push(['Data', `${(d.data.length - 2) / 2} bytes (${d.data.slice(0, 10)}…)`]);
    list.push(
      ['Gas limit', Number(d.gas).toLocaleString()],
      ['Max fee', `${formatKsr(fee, 18)} KSR`],
      ['Max total', `${formatKsr(d.maxCost, 18)} KSR`],
      ['Chain', d.chainId],
      ['Signature', 'ML-DSA-44 (type 0x10)'],
    );
    rows(list);
    if (!d.enoughFunds) warn.push(`The balance (${formatKsr(d.balance, 6)} KSR) is lower than the maximum total; the node will refuse it.`);
    if (!d.to) warn.push('This creates a new contract.');
    $('a-approve').textContent = 'Sign & send';
  } else if (req.type === 'message') {
    $('a-title').textContent = 'Sign a message?';
    $('a-lead').textContent = 'asks you to sign this message with your account:';
    rows([['Account', d.from, true]]);
    const text = hexToText(d.message);
    $('a-msg').textContent = text !== null ? text : d.message;
    $('a-msg').classList.toggle('mono', text === null);
    $('a-msg-box').classList.remove('hidden');
    if (text === null) warn.push('The message is binary data, not text. Only sign it if you trust the site.');
    $('a-approve').textContent = 'Sign';
  }
  $('a-warn').textContent = warn.join(' ');
  $('a-warn').classList.toggle('hidden', !warn.length);
  $('a-err').textContent = '';
  show('a-request');
}

$('a-unlock-go').onclick = async () => {
  $('a-unlock-err').textContent = '';
  $('a-unlock-go').disabled = true;
  try {
    await ui('unlock', { password: $('a-pw').value });
    $('a-pw').value = '';
    req = await ui('getPending', { id });
    if (!req) return show('a-gone');
    render();
  } catch (e) {
    $('a-unlock-err').textContent = e.message;
  } finally {
    $('a-unlock-go').disabled = false;
  }
};
$('a-pw').onkeydown = (e) => e.key === 'Enter' && $('a-unlock-go').click();

$('a-approve').onclick = async () => {
  $('a-approve').disabled = $('a-reject').disabled = true;
  $('a-err').textContent = '';
  try {
    const r = await ui('resolvePending', { id, approve: true });
    $('a-done-title').textContent = req.type === 'transaction' ? 'Sent' : req.type === 'message' ? 'Signed' : 'Connected';
    $('a-done-text').textContent = typeof r.result === 'string' ? r.result : '';
    show('a-done');
    setTimeout(() => window.close(), 900);
  } catch (e) {
    // The request is finished (the site got the same error); show why and allow closing.
    $('a-err').textContent = e.message;
    $('a-approve').classList.add('hidden');
    $('a-reject').disabled = false;
    $('a-reject').textContent = 'Close';
  }
};
for (const b of document.querySelectorAll('.reject')) {
  b.onclick = async () => {
    await ui('resolvePending', { id, approve: false }).catch(() => {});
    window.close();
  };
}
$('a-close').onclick = () => window.close();

load().catch((e) => {
  show('a-request');
  $('a-err').textContent = e.message;
});
