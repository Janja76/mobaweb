// Moba on the phone (0.18.0). In the browser: one button, "Add to home screen".
// From the home screen: pair with the code from Moba (Ovaj računar → Telefon),
// then the messages, orders and bookings that the gateway sends as encrypted
// notifications (the service worker sw.js keeps them on the phone).
'use strict';
const API = '/_moba/telefon/';
const EN = !/^(sr|hr|bs|sh|cnr|me)\b/i.test(navigator.language || 'sr');
const T = (sr, en) => EN ? en : sr;
const $ = id => document.getElementById(id);
function mk(tag, cls, text) { const e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }

// ---------------------------------------------------------------- storage (shared with sw.js)
function db() {
  return new Promise((ok, no) => {
    const r = indexedDB.open('moba-telefon', 1);
    r.onupgradeneeded = () => { r.result.createObjectStore('kv'); r.result.createObjectStore('msgs', { keyPath: 'id' }); };
    r.onsuccess = () => ok(r.result); r.onerror = () => no(r.error);
  });
}
async function tx(store, mode, fn) {
  const d = await db();
  return new Promise((ok, no) => { const t = d.transaction(store, mode); const s = t.objectStore(store); const res = fn(s); t.oncomplete = () => ok(res instanceof IDBRequest ? res.result : res); t.onerror = () => no(t.error); });
}
const kvGet = k => tx('kv', 'readonly', s => s.get(k));
const kvSet = (k, v) => tx('kv', 'readwrite', s => s.put(v, k));
const allMsgs = () => tx('msgs', 'readonly', s => s.getAll());
const putMsg = m => tx('msgs', 'readwrite', s => s.put(m));
const delMsg = id => tx('msgs', 'readwrite', s => s.delete(id));
const clearMsgs = () => tx('msgs', 'readwrite', s => s.clear());

// ---------------------------------------------------------------- in the browser: the button
const standalone = matchMedia('(display-mode: standalone)').matches || navigator.standalone === true || new URLSearchParams(location.search).get('app') === '1';
let deferred = null;
window.addEventListener('beforeinstallprompt', e => { e.preventDefault(); deferred = e; });
window.addEventListener('appinstalled', () => say(T('Dodato. Otvori Mobu sa početnog ekrana.', 'Added. Open Moba from the home screen.')));
function say(t) { const h = $('hint'); h.textContent = t; h.hidden = false; }
function startInstall() {
  $('install').hidden = false;
  $('add').textContent = T('Dodaj na početni ekran', 'Add to home screen');
  $('add').onclick = async () => {
    if (deferred) {
      deferred.prompt();
      const c = await deferred.userChoice; deferred = null;
      if (c.outcome === 'accepted') say(T('Dodato. Otvori Mobu sa početnog ekrana.', 'Added. Open Moba from the home screen.'));
      return;
    }
    const ua = navigator.userAgent;
    if (/iPhone|iPad|iPod/.test(ua)) {
      say(/CriOS|FxiOS|Instagram|FBAN|FBAV/.test(ua)
        ? T('Otvori ovu stranicu u Safariju, pa dodirni Deli (kvadrat sa strelicom) → „Dodaj na početni ekran“.', 'Open this page in Safari, then tap Share (the square with the arrow) → “Add to Home Screen”.')
        : T('Dodirni Deli (kvadrat sa strelicom na dnu), pa „Dodaj na početni ekran“.', 'Tap Share (the square with the arrow at the bottom), then “Add to Home Screen”.'));
    } else if (/Android/.test(ua)) {
      say(T('U meniju pregledača (⋮ gore desno) izaberi „Dodaj na početni ekran“ ili „Instaliraj aplikaciju“. Ako je već dodata, otvori je sa početnog ekrana.', 'In the browser menu (⋮ top right) choose “Add to Home screen” or “Install app”. If it is already added, open it from the home screen.'));
    } else {
      say(T('Ovu stranicu otvori na telefonu: Chrome na Androidu ili Safari na iPhone-u.', 'Open this page on the phone: Chrome on Android or Safari on iPhone.'));
    }
  };
}

// ---------------------------------------------------------------- the app
const KINDS = {
  porudzbina: [T('Porudžbina', 'Order'), T('Porudžbine', 'Orders')],
  rezervacija: [T('Rezervacija', 'Booking'), T('Rezervacije', 'Bookings')],
  otkazano: [T('Otkazana rezervacija', 'Cancelled booking'), T('Otkazane', 'Cancelled')],
  poruka: [T('Poruka', 'Message'), T('Poruke', 'Messages')],
  podaci: [T('Novi unos', 'New entry'), T('Unosi', 'Entries')]
};
let ME = null, FILTER = 'sve', STACK = [];

function view(id, title, back) {
  ['v-pair', 'v-list', 'v-msg', 'v-set'].forEach(v => { $(v).hidden = v !== id; });
  $('ttl').textContent = title; $('back').hidden = !back; $('gear').hidden = !(ME && id === 'v-list');
  window.scrollTo(0, 0);
}
function goBack() { const f = STACK.pop(); if (f) f(); else showList(); }

const isPhoneKey = k => /tel|phone|mob|broj/i.test(k);
const isMailKey = k => /mail/i.test(k);
const isNameKey = k => /^(ime|name|ime.?i.?prezime|full.?name|kupac|naziv)$/i.test(k) || /ime|name/i.test(k);
function val(m, test) { for (const k of Object.keys(m.f || {})) if (test(k) && (m.f[k] || [])[0]) return m.f[k][0]; return ''; }
function phoneOf(m) { let v = val(m, isPhoneKey); if (!v) for (const k in (m.f || {})) for (const x of m.f[k]) if (/^\+?[\d\s/().-]{8,}$/.test(x.trim())) { v = x; break; } return v; }
function mailOf(m) { let v = val(m, isMailKey); if (!v) for (const k in (m.f || {})) for (const x of m.f[k]) if (/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(x.trim())) { v = x; break; } return v; }
function whoOf(m) { return val(m, isNameKey) || phoneOf(m) || mailOf(m) || (m.form || T('Poruka', 'Message')); }
function summary(m) {
  const out = [];
  if (m.slot) out.push(m.slot);
  for (const k of Object.keys(m.f || {})) { if (isNameKey(k) || isPhoneKey(k) || isMailKey(k)) continue; const v = (m.f[k] || []).join(', ').trim(); if (v) out.push(v); }
  return out.join(' · ');
}
function when(t) {
  const d = new Date(t * 1000), now = new Date(), s = (now - d) / 1000;
  if (s < 60) return T('upravo', 'just now');
  if (s < 3600) return T('pre ' + Math.floor(s / 60) + ' min', Math.floor(s / 60) + ' min ago');
  const loc = EN ? 'en-GB' : 'sr-Latn-RS';
  if (d.toDateString() === now.toDateString()) return d.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit' });
  return d.toLocaleDateString(loc, { day: 'numeric', month: 'numeric' }) + ' ' + d.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit' });
}

async function showList() {
  STACK = [];
  view('v-list', T('Poruke', 'Messages'), false);
  const box = $('v-list'); box.textContent = '';
  const all = (await allMsgs()).sort((a, b) => b.time - a.time);
  const multi = (ME.sites || []).length > 1;
  const cnt = k => all.filter(m => (k === 'sve' || m.kind === k || (k === 'rezervacija' && m.kind === 'otkazano')) && !m.read).length;
  const chips = mk('div', 'chips');
  [['sve', T('Sve', 'All')], ['porudzbina', KINDS.porudzbina[1]], ['rezervacija', KINDS.rezervacija[1]], ['poruka', KINDS.poruka[1]]].forEach(([k, l]) => {
    const c = mk('button', 'chip' + (FILTER === k ? ' on' : ''), l); const n = cnt(k); if (n) c.appendChild(mk('b', '', String(n)));
    c.onclick = () => { FILTER = k; showList(); }; chips.appendChild(c);
  });
  box.appendChild(chips);
  const list = all.filter(m => FILTER === 'sve' || m.kind === FILTER || (FILTER === 'rezervacija' && m.kind === 'otkazano') || (FILTER === 'poruka' && m.kind === 'podaci'));
  if (!list.length) {
    const e = mk('div', 'empty');
    e.appendChild(mk('p', '', all.length ? T('Ovde još nema ničega.', 'Nothing here yet.') : T('Još nema poruka. Nove stižu ovde čim ih sajt primi.', 'No messages yet. New ones arrive here as soon as the site gets them.')));
    if (!all.length) e.appendChild(mk('p', 'muted', T('Probno obaveštenje šalješ iz Mobe na računaru: Ovaj računar → Telefon.', 'Send a test notification from Moba on the computer: This computer → Phone.')));
    box.appendChild(e);
  }
  list.forEach(m => {
    const b = mk('button', 'item' + (m.read ? '' : ' new'));
    const top = mk('div', 'top'); top.append(mk('span', 'kind k-' + m.kind, (KINDS[m.kind] || KINDS.poruka)[0]), mk('span', '', (multi && m.host ? m.host + ' · ' : '') + when(m.time)));
    b.append(top, mk('div', 'who', whoOf(m)), mk('div', 'sum', summary(m)));
    b.onclick = () => showMsg(m.id);
    box.appendChild(b);
  });
}

async function showMsg(id) {
  const m = (await allMsgs()).find(x => x.id === id);
  if (!m) return showList();
  STACK.push(showList);
  view('v-msg', (KINDS[m.kind] || KINDS.poruka)[0], true);
  if (!m.read) { m.read = true; putMsg(m); }
  const box = $('v-msg'); box.textContent = '';
  const c = mk('div', 'card head');
  c.appendChild(mk('div', 'muted', (m.host ? m.host + ' · ' : '') + when(m.time) + (m.form ? ' · ' + m.form : '')));
  c.appendChild(mk('div', 'who', whoOf(m)));
  if (m.slot) c.appendChild(mk('div', 'slot', (m.kind === 'otkazano' ? T('Otkazan termin: ', 'Cancelled: ') : T('Termin: ', 'Time: ')) + m.slot));
  if (m.code) c.appendChild(mk('div', 'muted', T('Kod porudžbine: ', 'Order code: ') + m.code));
  box.appendChild(c);
  const tel = phoneOf(m), mail = mailOf(m);
  if (tel || mail) {
    const a = mk('div', 'acts'); const num = tel.replace(/[^\d+]/g, '');
    const link = (href, t, alt) => { const l = mk('a', alt ? 'alt' : '', t); l.href = href; a.appendChild(l); };
    if (tel) { link('tel:' + num, T('Pozovi', 'Call')); link('sms:' + num, 'SMS', true); link('viber://chat?number=' + encodeURIComponent(num.replace(/^0/, '+381')), 'Viber', true); }
    if (mail) link('mailto:' + mail.trim() + '?subject=' + encodeURIComponent('Re: ' + (m.host || 'Moba')), T('Mejl', 'E-mail'), !!tel);
    box.appendChild(a);
  }
  const f = mk('div', 'card'); const dl = mk('dl', 'fields');
  Object.keys(m.f || {}).forEach(k => { dl.append(mk('dt', '', k), mk('dd', '', (m.f[k] || []).join('\n'))); });
  if (!dl.childNodes.length) dl.appendChild(mk('dd', 'muted', T('(bez polja)', '(no fields)')));
  f.appendChild(dl); box.appendChild(f);
  if (m.cut) box.appendChild(mk('div', 'msg', T('Poruka je duga pa je ovde skraćena; cela je u Mobi na računaru.', 'The message is long, so it is shortened here; the whole of it is in Moba on the computer.')));
  if (m.kind === 'porudzbina' || m.kind === 'rezervacija') box.appendChild(mk('div', 'muted', T('Stanje porudžbine i rezervacije menjaš u Mobi na računaru.', 'Change the state of the order or booking in Moba on the computer.')));
  const del = mk('button', 'btn ghost', T('Obriši sa telefona', 'Delete from the phone'));
  del.onclick = async () => { await delMsg(m.id); showList(); };
  box.appendChild(del);
}

async function showSettings() {
  STACK.push(showList);
  view('v-set', T('Podešavanja', 'Settings'), true);
  const box = $('v-set'); box.textContent = '';
  const s1 = mk('div', 'card');
  const r = mk('label', 'row'); const t = mk('div', ''); t.appendChild(mk('div', '', T('Sadržaj u obaveštenju', 'Content in the notification')));
  t.appendChild(mk('div', 'muted', T('Isključi da se na zaključanom ekranu vidi samo „Nova poruka“.', 'Turn off so the lock screen shows only “New message”.')));
  const sw = mk('input', 'switch'); sw.type = 'checkbox'; sw.checked = !(await kvGet('hide'));
  sw.onchange = () => kvSet('hide', !sw.checked);
  r.append(t, sw); s1.appendChild(r); box.appendChild(s1);
  const s2 = mk('div', 'card'); s2.appendChild(mk('div', '', T('Sajtovi', 'Sites')));
  const ul = mk('ul', 'sites'); (ME.sites || []).forEach(x => ul.appendChild(mk('li', '', x.host || x.site))); s2.appendChild(ul);
  s2.appendChild(mk('div', 'muted', T('Ovaj telefon: ', 'This phone: ') + (ME.name || '')));
  box.appendChild(s2);
  const clr = mk('button', 'btn ghost', T('Obriši sve poruke sa telefona', 'Delete all messages from the phone'));
  clr.onclick = async () => { if (confirm(T('Obrisati sve poruke sa ovog telefona? U Mobi na računaru ostaju.', 'Delete all messages from this phone? They stay in Moba on the computer.'))) { await clearMsgs(); showList(); } };
  const un = mk('button', 'btn danger', T('Odveži ovaj telefon', 'Unpair this phone'));
  un.onclick = async () => {
    if (!confirm(T('Odvezati telefon? Poruke više neće stizati, a ove na telefonu se brišu.', 'Unpair the phone? Messages will no longer arrive, and those on the phone are deleted.'))) return;
    try { await fetch(API + 'odjavi', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: ME.token }) }); } catch (e) { }
    try { const reg = await navigator.serviceWorker.ready; const s = await reg.pushManager.getSubscription(); if (s) await s.unsubscribe(); } catch (e) { }
    await clearMsgs(); await kvSet('me', null); ME = null; showPair();
  };
  box.append(clr, un);
  box.appendChild(mk('p', 'muted', T('Poruke su samo na ovom telefonu i u Mobi na računaru. Šalju se šifrovano, pa ih usluga za obaveštenja (Google, Apple) ne može pročitati.', 'Messages are only on this phone and in Moba on the computer. They are sent encrypted, so the notification service (Google, Apple) cannot read them.')));
}

function defaultName() {
  const ua = navigator.userAgent;
  if (/iPhone/.test(ua)) return 'iPhone';
  if (/iPad/.test(ua)) return 'iPad';
  const m = ua.match(/Android [\d.]+; ([^;)]+?)(?: Build|\))/);
  return m && m[1] && m[1] !== 'K' ? m[1].trim() : T('Android telefon', 'Android phone');
}

function codeFrom(text) {
  try { const u = new URL(text); const k = u.searchParams.get('kod'); if (k) return k; } catch (e) { }
  return text;
}

async function showPair(note) {
  view('v-pair', T('Poveži sa Mobom', 'Pair with Moba'), false);
  const box = $('v-pair'); box.textContent = '';
  if (note) box.appendChild(mk('div', 'msg err', note));
  const c = mk('div', 'card');
  c.appendChild(mk('div', '', T('Na računaru u Mobi:', 'In Moba on the computer:')));
  const ol = mk('ol', 'steps'); [T('Ovaj računar → Telefon', 'This computer → Phone'), T('Poveži telefon', 'Pair a phone'), T('Skeniraj kod ili upiši slova ispod', 'Scan the code or type the letters below')].forEach(x => ol.appendChild(mk('li', '', x)));
  c.appendChild(ol);
  const scanBox = mk('div', '');
  if ('BarcodeDetector' in window) {
    const sc = mk('button', 'btn ghost', T('Skeniraj kod', 'Scan the code'));
    sc.onclick = () => scan(scanBox, code => { inp.value = codeFrom(code); go(); });
    c.append(sc, scanBox);
  }
  const l1 = mk('label', 'f', T('Kod iz Mobe', 'Code from Moba')); const inp = mk('input'); inp.id = 'code'; inp.placeholder = 'ABCD-EFGH'; inp.autocomplete = 'off'; inp.autocapitalize = 'characters'; inp.spellcheck = false; l1.appendChild(inp);
  const pre = new URLSearchParams(location.search).get('kod'); if (pre) inp.value = pre;
  const l2 = mk('label', 'f', T('Ime ovog telefona (vidi se u Mobi)', 'Name of this phone (shown in Moba)')); const nm = mk('input'); nm.value = defaultName(); nm.maxLength = 60; l2.appendChild(nm);
  const btn = mk('button', 'btn', T('Poveži i dozvoli obaveštenja', 'Pair and allow notifications'));
  const out = mk('div', '');
  c.append(l1, l2, btn, out); box.appendChild(c);
  async function go() {
    out.className = ''; out.textContent = '';
    const code = codeFrom(inp.value).replace(/[^a-z0-9]/gi, '').toUpperCase();
    if (code.length !== 8) { out.className = 'msg err'; out.textContent = T('Kod ima 8 slova i brojeva, npr. ABCD-EFGH.', 'The code has 8 letters and digits, e.g. ABCD-EFGH.'); return; }
    if (!('serviceWorker' in navigator) || !('PushManager' in window) || !('Notification' in window)) {
      out.className = 'msg err'; out.textContent = /iPhone|iPad/.test(navigator.userAgent)
        ? T('Na iPhone-u obaveštenja rade od iOS 16.4, i samo kad je Moba otvorena sa početnog ekrana.', 'On iPhone notifications work from iOS 16.4, and only when Moba is opened from the home screen.')
        : T('Ovaj pregledač ne podržava obaveštenja. Probaj Chrome.', 'This browser does not support notifications. Try Chrome.');
      return;
    }
    btn.disabled = true; btn.textContent = T('Povezujem…', 'Pairing…');
    try {
      const perm = await Notification.requestPermission();
      if (perm !== 'granted') throw new Error(T('Obaveštenja nisu dozvoljena. Dozvoli ih u podešavanjima telefona (Aplikacije → Moba → Obaveštenja), pa probaj ponovo.', 'Notifications are not allowed. Allow them in the phone settings (Apps → Moba → Notifications), then try again.'));
      await navigator.serviceWorker.register('sw.js', { scope: './' });
      const reg = await navigator.serviceWorker.ready;
      const key = (await (await fetch(API + 'kljuc')).json()).key;
      await kvSet('key', key);
      let sub = await reg.pushManager.getSubscription();
      if (sub) await sub.unsubscribe();
      sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64u(key) });
      const j = sub.toJSON();
      const r = await fetch(API + 'upari', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code, name: nm.value, endpoint: j.endpoint, p256dh: j.keys.p256dh, auth: j.keys.auth }) });
      const txt = await r.text();
      if (!r.ok) throw new Error(txt.trim());
      const p = JSON.parse(txt);
      ME = { id: p.id, token: p.token, sites: p.sites, name: nm.value };
      await kvSet('me', ME); await kvSet('lang', EN ? 'en' : 'sr');
      if (location.search.indexOf('kod=') >= 0) history.replaceState(null, '', './?app=1');
      showList();
    } catch (e) {
      out.className = 'msg err'; out.textContent = e.message || String(e);
    }
    btn.disabled = false; btn.textContent = T('Poveži i dozvoli obaveštenja', 'Pair and allow notifications');
  }
  btn.onclick = go;
}

function b64u(s) { s = s.replace(/-/g, '+').replace(/_/g, '/'); const raw = atob(s + '==='.slice((s.length + 3) % 4)); const a = new Uint8Array(raw.length); for (let i = 0; i < raw.length; i++) a[i] = raw.charCodeAt(i); return a; }

async function scan(box, done) {
  box.textContent = '';
  let stream;
  try { stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' } }); }
  catch (e) { box.appendChild(mk('div', 'msg err', T('Kamera nije dostupna; upiši slova.', 'The camera is not available; type the letters.'))); return; }
  const v = mk('video', 'scan'); v.playsInline = true; v.muted = true; v.srcObject = stream; box.appendChild(v); await v.play();
  const det = new BarcodeDetector({ formats: ['qr_code'] });
  const stop = () => { stream.getTracks().forEach(t => t.stop()); box.textContent = ''; };
  const until = Date.now() + 60000;
  (async function loop() {
    if (!v.isConnected || Date.now() > until) return stop();
    try { const r = await det.detect(v); if (r.length) { stop(); return done(r[0].rawValue); } } catch (e) { }
    setTimeout(loop, 250);
  })();
}

// the gateway learns that the phone is still here (and its current push address)
async function checkIn() {
  try {
    const reg = await navigator.serviceWorker.ready;
    const sub = await reg.pushManager.getSubscription();
    const j = sub ? sub.toJSON() : {};
    const r = await fetch(API + 'osvezi', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: ME.token, endpoint: j.endpoint || '', p256dh: j.keys ? j.keys.p256dh : '', auth: j.keys ? j.keys.auth : '' }) });
    if (r.status === 401) { await kvSet('me', null); ME = null; showPair(T('Ovaj telefon je odvezan u Mobi. Poveži ga ponovo ako želiš poruke.', 'This phone was unpaired in Moba. Pair it again if you want the messages.')); return; }
    if (r.ok) { const p = await r.json(); ME.sites = p.sites; await kvSet('me', ME); }
  } catch (e) { }
}

async function startApp() {
  $('app').hidden = false;
  document.documentElement.lang = EN ? 'en' : 'sr';
  $('back').onclick = goBack; $('gear').onclick = showSettings;
  $('back').setAttribute('aria-label', T('Nazad', 'Back')); $('gear').setAttribute('aria-label', T('Podešavanja', 'Settings'));
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('sw.js', { scope: './' }).catch(() => { });
    navigator.serviceWorker.addEventListener('message', e => {
      if (!ME) return;
      if (e.data && e.data.open) showMsg(e.data.open);
      else if (!$('v-list').hidden) showList();
    });
  }
  ME = await kvGet('me');
  if (!ME) return showPair();
  await kvSet('lang', EN ? 'en' : 'sr');
  const open = location.hash.slice(1);
  if (open) { history.replaceState(null, '', location.pathname + location.search); showMsg(open); } else showList();
  checkIn();
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible' && ME && !$('v-list').hidden) showList(); });
}

if (standalone) startApp(); else startInstall();
