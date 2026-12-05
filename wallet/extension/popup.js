/* Ksarovar Wallet: popup UI. All key operations happen in the service worker. */
'use strict';
const { parseKsr, formatKsr, isAddress, isHexData, short } = KsrCommon;
const $ = (id) => document.getElementById(id);

async function ui(method, params) {
  const r = await chrome.runtime.sendMessage({ kind: 'ui', method, params });
  if (!r) throw new Error('No response from the wallet.');
  if (r.error) throw new Error(r.error.message);
  return r.result;
}

const VIEWS = ['loading', 'welcome', 'create', 'backup', 'import', 'unlock', 'main', 'send', 'review', 'sent', 'settings'];
function show(view) {
  for (const v of VIEWS) $(`v-${v}`).classList.toggle('hidden', v !== view);
  document.body.dataset.view = view;
}

/** Runs fn with the button disabled and errors shown in errEl. */
async function busy(button, errEl, fn) {
  const label = button.textContent;
  button.disabled = true;
  button.innerHTML = '<span class="spinner"></span>';
  if (errEl) errEl.textContent = '';
  try {
    return await fn();
  } catch (e) {
    if (errEl) errEl.textContent = e.message;
    return undefined;
  } finally {
    button.disabled = false;
    button.textContent = label;
  }
}

let state = null;
let draft = null;

async function refresh() {
  state = await ui('state');
  $('net').textContent = `chain ${state.settings.chainId}`;
  if (!state.hasWallet) return show('welcome');
  if (!state.unlocked) {
    $('u-addr').textContent = state.address;
    show('unlock');
    $('u-pw').focus();
    return;
  }
  await showMain();
}

async function showMain() {
  show('main');
  $('m-addr').textContent = state.address;
  $('m-err').textContent = '';
  try {
    const b = await ui('balance');
    $('m-bal').textContent = formatKsr(b.wei, 6);
    $('m-block').textContent = `Block ${b.block} · chain ${b.chainId}`;
    if (b.chainId !== state.settings.chainId) {
      $('m-err').textContent = `The node is chain ${b.chainId}, but the wallet expects ${state.settings.chainId}. Sending is blocked.`;
    }
  } catch (e) {
    $('m-bal').textContent = '?';
    $('m-err').textContent = e.message;
  }
  renderActivity(await ui('activity').catch(() => []));
  renderSites();
}

function renderActivity(items) {
  const ul = $('m-activity');
  ul.textContent = '';
  if (!items.length) {
    ul.innerHTML = '<li class="muted">No transactions yet.</li>';
    return;
  }
  for (const a of items.slice(0, 20)) {
    const li = document.createElement('li');
    li.dataset.hash = a.hash;
    const left = document.createElement('div');
    const what = a.to ? `${formatKsr(a.value, 4)} KSR → ${short(a.to)}` : 'Contract deployment';
    left.innerHTML = `<div></div><div class="muted mono"></div>`;
    left.firstChild.textContent = what;
    left.lastChild.textContent = `${short(a.hash)}${a.origin && a.origin !== 'wallet' ? ' · ' + a.origin : ''}`;
    const badge = document.createElement('span');
    badge.className = `badge ${a.status}`;
    badge.textContent = a.status;
    li.append(left, badge);
    ul.append(li);
  }
}

function renderSites() {
  const ul = $('m-sites');
  ul.textContent = '';
  if (!state.connected.length) {
    ul.innerHTML = '<li class="muted">No sites are connected.</li>';
    return;
  }
  for (const origin of state.connected) {
    const li = document.createElement('li');
    const span = document.createElement('span');
    span.className = 'mono';
    span.textContent = origin;
    const btn = document.createElement('button');
    btn.textContent = 'Disconnect';
    btn.onclick = async () => {
      await ui('disconnect', { origin });
      state = await ui('state');
      renderSites();
    };
    li.append(span, btn);
    ul.append(li);
  }
}

function checkPasswords(a, b) {
  if (a.length < 8) throw new Error('The password must have at least 8 characters.');
  if (a !== b) throw new Error('The passwords are different.');
}

// ---- onboarding
$('go-create').onclick = () => {
  show('create');
  $('c-pw').focus();
};
$('go-import').onclick = () => show('import');
for (const b of document.querySelectorAll('.back')) b.onclick = () => show('welcome');

$('c-go').onclick = (ev) =>
  busy(ev.currentTarget, $('c-err'), async () => {
    checkPasswords($('c-pw').value, $('c-pw2').value);
    const r = await ui('createWallet', { password: $('c-pw').value });
    $('c-pw').value = $('c-pw2').value = '';
    $('b-seed').textContent = r.seed;
    $('b-addr').textContent = r.address;
    $('b-ok').checked = false;
    $('b-done').disabled = true;
    show('backup');
  });
$('b-ok').onchange = () => ($('b-done').disabled = !$('b-ok').checked);
$('b-done').onclick = () => {
  $('b-seed').textContent = '';
  refresh();
};

let importMode = 'seed';
$('i-tab-seed').onclick = () => setImportMode('seed');
$('i-tab-ks').onclick = () => setImportMode('keystore');
function setImportMode(m) {
  importMode = m;
  $('i-tab-seed').classList.toggle('on', m === 'seed');
  $('i-tab-ks').classList.toggle('on', m === 'keystore');
  $('i-seed-box').classList.toggle('hidden', m !== 'seed');
  $('i-ks-box').classList.toggle('hidden', m !== 'keystore');
}
$('i-ks-file').onchange = async () => {
  const f = $('i-ks-file').files[0];
  if (f) $('i-ks').value = await f.text();
};
$('i-go').onclick = (ev) =>
  busy(ev.currentTarget, $('i-err'), async () => {
    checkPasswords($('i-pw').value, $('i-pw2').value);
    const params = { password: $('i-pw').value };
    if (importMode === 'seed') {
      const s = $('i-seed').value.trim();
      if (!/^(0x)?[0-9a-fA-F]{64}$/.test(s)) throw new Error('The seed must be 64 hex characters.');
      params.seed = s;
    } else {
      if (!$('i-ks').value.trim()) throw new Error('Choose or paste a keystore file.');
      params.keystore = $('i-ks').value;
      params.keystorePassword = $('i-ks-pw').value;
    }
    await ui('importWallet', params);
    for (const id of ['i-seed', 'i-ks', 'i-ks-pw', 'i-pw', 'i-pw2']) $(id).value = '';
    await refresh();
  });

// ---- unlock / lock
$('u-go').onclick = (ev) =>
  busy(ev.currentTarget, $('u-err'), async () => {
    await ui('unlock', { password: $('u-pw').value });
    $('u-pw').value = '';
    await refresh();
  });
$('u-pw').onkeydown = (e) => e.key === 'Enter' && $('u-go').click();
$('m-lock').onclick = async () => {
  await ui('lock');
  await refresh();
};
$('m-copy').onclick = async () => {
  await navigator.clipboard.writeText(state.address);
  $('m-copy').textContent = 'Copied';
  setTimeout(() => ($('m-copy').textContent = 'Copy'), 1200);
};
$('t-activity').onclick = () => setTab('activity');
$('t-sites').onclick = () => setTab('sites');
function setTab(t) {
  $('t-activity').classList.toggle('on', t === 'activity');
  $('t-sites').classList.toggle('on', t === 'sites');
  $('m-activity-card').classList.toggle('hidden', t !== 'activity');
  $('m-sites-card').classList.toggle('hidden', t !== 'sites');
}
for (const b of document.querySelectorAll('.back-main')) b.onclick = () => refresh();

// ---- send
$('m-send').onclick = () => {
  $('s-err').textContent = '';
  show('send');
  $('s-to').focus();
};
$('s-review').onclick = (ev) =>
  busy(ev.currentTarget, $('s-err'), async () => {
    const to = $('s-to').value.trim();
    if (!isAddress(to)) throw new Error('Enter a valid 0x address (40 hex characters).');
    const value = parseKsr($('s-amount').value || '0');
    const data = $('s-data').value.trim() || '0x';
    if (!isHexData(data)) throw new Error('Data must be 0x-prefixed hex bytes.');
    draft = await ui('prepareSend', { to, value: value.toString(), data });
    renderReview(draft);
    show('review');
  });

function renderReview(d) {
  const fee = BigInt(d.gas) * BigInt(d.maxFeePerGas);
  const rows = [
    ['From', short(d.from)],
    ['To', d.to],
    ['Amount', `${formatKsr(d.value, 18)} KSR`],
    ['Gas limit', Number(d.gas).toLocaleString()],
    ['Max fee', `${formatKsr(fee, 18)} KSR`],
    ['Max total', `${formatKsr(d.maxCost, 18)} KSR`],
    ['Nonce', d.nonce],
    ['Chain', d.chainId],
    ['Signature', 'ML-DSA-44 (type 0x10)'],
  ];
  if (d.data !== '0x') rows.splice(3, 0, ['Data', `${(d.data.length - 2) / 2} bytes`]);
  const dl = $('r-details');
  dl.textContent = '';
  for (const [k, v] of rows) {
    const dt = document.createElement('dt');
    dt.textContent = k;
    const dd = document.createElement('dd');
    dd.textContent = String(v);
    dd.className = k === 'To' ? 'mono' : '';
    dl.append(dt, dd);
  }
  const warn = [];
  if (!d.enoughFunds) warn.push(`The balance (${formatKsr(d.balance, 6)} KSR) is lower than the maximum total.`);
  if (d.toIsContract && d.data === '0x') warn.push('The recipient is a contract.');
  $('r-warn').textContent = warn.join(' ');
  $('r-warn').classList.toggle('hidden', !warn.length);
  $('r-go').disabled = !d.enoughFunds;
  $('r-err').textContent = '';
}

$('r-go').onclick = (ev) =>
  busy(ev.currentTarget, $('r-err'), async () => {
    const { hash } = await ui('send', { draft });
    $('s-to').value = $('s-amount').value = $('s-data').value = '';
    $('d-hash').textContent = hash;
    $('d-title').textContent = 'Sent';
    $('d-status').innerHTML = '<span class="spinner"></span> Waiting for a block…';
    show('sent');
    watch(hash);
  });

async function watch(hash) {
  for (let i = 0; i < 60 && document.body.dataset.view === 'sent'; i++) {
    const items = await ui('activity').catch(() => []);
    const a = items.find((x) => x.hash === hash);
    if (a && a.status !== 'pending') {
      $('d-status').textContent = a.status === 'success' ? `Confirmed in block ${a.block}` : `Failed in block ${a.block}`;
      $('d-status').className = a.status === 'success' ? 'ok' : 'error';
      $('d-status').dataset.status = a.status;
      return;
    }
    await new Promise((r) => setTimeout(r, 2000));
  }
}

// ---- settings
$('m-settings').onclick = () => {
  const s = state.settings;
  $('st-rpc').value = s.rpcUrl;
  $('st-chain').value = s.chainId;
  $('st-lock').value = s.autoLockMinutes;
  $('st-seed').classList.add('hidden');
  $('st-version').textContent = `Ksarovar Wallet ${state.version}`;
  for (const id of ['st-err', 'st-err2', 'st-err3']) $(id).textContent = '';
  show('settings');
};
$('st-save').onclick = (ev) =>
  busy(ev.currentTarget, $('st-err'), async () => {
    const url = new URL($('st-rpc').value.trim());
    // Hosts other than this computer need the user's permission (asked by Chrome).
    const origins = [`${url.origin}/*`];
    if (!(await chrome.permissions.contains({ origins })) && !(await chrome.permissions.request({ origins }))) {
      throw new Error(`Permission to reach ${url.origin} was not granted.`);
    }
    await ui('saveSettings', { rpcUrl: url.href, chainId: $('st-chain').value.trim(), autoLockMinutes: $('st-lock').value.trim() });
    await refresh();
  });
$('st-export').onclick = async () => {
  const ks = await ui('exportKeystore');
  const a = document.createElement('a');
  a.href = URL.createObjectURL(new Blob([ks], { type: 'application/json' }));
  a.download = `ksarovar-${state.address}.json`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
};
$('st-reveal').onclick = (ev) =>
  busy(ev.currentTarget, $('st-err2'), async () => {
    const seed = await ui('revealSeed', { password: $('st-pw').value });
    $('st-pw').value = '';
    $('st-seed').textContent = seed;
    $('st-seed').classList.remove('hidden');
  });
$('st-remove').onclick = (ev) =>
  busy(ev.currentTarget, $('st-err3'), async () => {
    await ui('removeWallet', { confirm: $('st-rm').value.trim() });
    $('st-rm').value = '';
    await refresh();
  });

refresh().catch((e) => {
  show('main');
  $('m-err').textContent = e.message;
});
