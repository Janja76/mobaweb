// Moba on the phone (0.18.0). In the browser: one button, "Add to home screen".
// From the home screen: pair with the code from Moba (Ovaj računar → Telefon),
// then the messages, orders and bookings that the gateway sends as encrypted
// notifications (the service worker sw.js keeps them on the phone).
// 0.21.0: the language can be chosen in the settings; the owner answers a
// visitor and changes an order's status from the phone (signed with the
// phone's own key, also when the computer is off); messages the phone missed
// come from the gateway sealed for the phone.
'use strict';
const API = '/_moba/telefon/';
// 0.22.0: mobaweb.net/phone opens this page with ?lang=en (the English address)
const URL_LANG = (new URLSearchParams(location.search).get('lang') || '').toLowerCase();
const PHONE_LANG = URL_LANG === 'en' || URL_LANG === 'sr' ? URL_LANG : /^(sr|hr|bs|sh|cnr|me)\b/i.test(navigator.language || 'sr') ? 'sr' : 'en';
let EN = PHONE_LANG === 'en';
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
// ---------------------------------------------------------------- icons (0.24.0; drawn here, 24×24, stroke)
const ICONS = {
  all: ['M22 12h-6l-2 3h-4l-2-3H2', 'M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z'],
  porudzbina: ['M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4z', 'M3 6h18', 'M16 10a4 4 0 0 1-8 0'],
  rezervacija: ['M5 4h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z', 'M16 2v4M8 2v4M3 10h18', 'M8 14h2M14 14h2M8 18h2'],
  otkazano: ['M5 4h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z', 'M16 2v4M8 2v4M3 10h18', 'm14.5 13.5-5 5M9.5 13.5l5 5'],
  poruka: ['M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z', 'M8 8h8M8 12h5'],
  podaci: ['M12 2c5 0 9 1.34 9 3s-4 3-9 3-9-1.34-9-3 4-3 9-3z', 'M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5', 'M3 12c0 1.66 4 3 9 3s9-1.34 9-3'],
  back: ['M15 18l-6-6 6-6'],
  close: ['M18 6 6 18M6 6l12 12'],
  gear: ['M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z', 'M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z'],
  call: ['M22 16.92v3a2 2 0 0 1-2.18 2 19.79 19.79 0 0 1-8.63-3.07 19.5 19.5 0 0 1-6-6 19.79 19.79 0 0 1-3.07-8.67A2 2 0 0 1 4.11 2h3a2 2 0 0 1 2 1.72c.13.96.36 1.9.7 2.81a2 2 0 0 1-.45 2.11L8.09 9.91a16 16 0 0 0 6 6l1.27-1.27a2 2 0 0 1 2.11-.45c.91.34 1.85.57 2.81.7A2 2 0 0 1 22 16.92z'],
  sms: ['M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z', 'M8 9h8M8 13h5'],
  viber: ['M7.9 20A9 9 0 1 0 4 16.1L2 22z', 'M15 15.5c-3 0-6.5-3.5-6.5-6.5l1.5-1.5 1.5 2-1 1c.5 1.2 1.8 2.5 3 3l1-1 2 1.5z'],
  mail: ['M4 4h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z', 'm22 7-10 6L2 7'],
  bell: ['M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9', 'M10.3 21a1.94 1.94 0 0 0 3.4 0'],
  lock: ['M7 11h10a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2z', 'M8 11V8a4 4 0 0 1 8 0v3'],
  reply: ['M9 17l-5-5 5-5', 'M20 18v-2a4 4 0 0 0-4-4H4'],
  link: ['M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71', 'M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71'],
  scan: ['M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2', 'M7 12h10'],
  globe: ['M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20z', 'M2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20'],
  lang: ['M5 8l6 6M4 14l6-6 2-3M2 5h12M7 2h1M22 22l-5-10-5 10M14 18h6'],
  info: ['M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20z', 'M12 16v-4M12 8h.01'],
  phone: ['M7 2h10a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2z', 'M11 18h2'],
  eye: ['M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z', 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z'],
  trash: ['M3 6h18', 'M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6', 'M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2'],
  check: ['M20 6 9 17l-5-5'],
  refresh: ['M21 12a9 9 0 1 1-2.64-6.36L21 8', 'M21 3v5h-5']
};
function ico(name, size) {
  const NS = 'http://www.w3.org/2000/svg', s = document.createElementNS(NS, 'svg');
  s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('class', 'i'); s.setAttribute('aria-hidden', 'true');
  if (size) { s.style.width = size + 'px'; s.style.height = size + 'px'; }
  (ICONS[name] || ICONS.poruka).forEach(d => { const p = document.createElementNS(NS, 'path'); p.setAttribute('d', d); s.appendChild(p); });
  return s;
}
function markEl() { return document.getElementById('mark').content.firstElementChild.cloneNode(true); }
function kindIcon(kind, cls) { const k = ICONS[kind] ? kind : 'poruka'; const d = mk('span', 'kic k-' + k + (cls ? ' ' + cls : '')); d.appendChild(ico(k)); return d; }

function startInstall() {
  $('install').hidden = false;
  document.documentElement.lang = EN ? 'en' : 'sr';
  // 0.22.0: browsers without the install prompt (Firefox, Samsung Internet…) add the
  // address shown, so it is already the one that opens the app
  try { history.replaceState(null, '', './?app=1' + (URL_LANG ? '&lang=' + URL_LANG : '')); } catch (e) { }
  if (URL_LANG) kvSet('ui', URL_LANG);
  $('bigmark').appendChild(markEl());
  $('i-title').textContent = T('Tvoj sajt, na telefonu', 'Your site, on your phone');
  $('i-lead').textContent = T('Poruke, porudžbine i rezervacije sa tvojih sajtova stižu čim ih sajt primi, i kad je računar ugašen.', 'Messages, orders and bookings from your sites arrive the moment the site gets them, even when the computer is off.');
  [['bell', T('Obaveštenje odmah', 'Notified at once'), T('Kao poruka na telefonu: vidiš ko je pisao i šta želi.', 'Like a text: you see who wrote and what they want.')],
    ['reply', T('Odgovori i promeni stanje', 'Reply and update'), T('Odgovori kupcu i javi da je porudžbina spremna, sa telefona.', 'Reply to a customer and mark an order ready, from the phone.')],
    ['lock', T('Šifrovano', 'Encrypted'), T('Poruke su šifrovane za ovaj telefon; ni usluga za obaveštenja ih ne može pročitati.', 'Messages are encrypted for this phone; not even the notification service can read them.')]
  ].forEach(([ic, b, d]) => {
    const li = mk('li'); const fi = mk('span', 'fi'); fi.appendChild(ico(ic)); const t = mk('div');
    t.append(mk('b', '', b), mk('span', 'd', d)); li.append(fi, t); $('i-feats').appendChild(li);
  });
  $('note').textContent = T('Najlakše je u Chrome-u na Androidu i u Safariju na iPhone-u; radi i u Firefox-u, Samsung Internetu i Edge-u (dodavanje preko menija pregledača). Bez prodavnice aplikacija i bez naloga na telefonu.', 'Easiest in Chrome on Android and Safari on iPhone; it also works in Firefox, Samsung Internet and Edge (add it from the browser menu). No app store and no account on the phone.');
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
    } else if (/SamsungBrowser/.test(ua)) {
      say(T('Samsung Internet: dodirni meni (☰ dole desno) → „Dodaj stranicu na“ → „Početni ekran“. Posle otvori Mobu sa početnog ekrana.', 'Samsung Internet: tap the menu (☰ bottom right) → “Add page to” → “Home screen”. Then open Moba from the home screen.'));
    } else if (/Firefox/.test(ua) && /Android/.test(ua)) {
      say(T('Firefox: dodirni meni (⋮) → „Instaliraj“ ili „Dodaj na početni ekran“. Posle otvori Mobu sa početnog ekrana.', 'Firefox: tap the menu (⋮) → “Install” or “Add to Home screen”. Then open Moba from the home screen.'));
    } else if (/Android/.test(ua)) {
      say(T('U meniju pregledača (⋮ gore desno) izaberi „Dodaj na početni ekran“ ili „Instaliraj aplikaciju“. Ako je već dodata, otvori je sa početnog ekrana. Ako tvoj pregledač to nema, otvori mobaweb.net/telefon u Chrome-u.', 'In the browser menu (⋮ top right) choose “Add to Home screen” or “Install app”. If it is already added, open it from the home screen. If your browser does not have it, open mobaweb.net/phone in Chrome.'));
    } else {
      say(T('Ovu stranicu otvori na telefonu: Chrome na Androidu ili Safari na iPhone-u.', 'Open this page on the phone: Chrome on Android or Safari on iPhone.'));
    }
  };
}

// ---------------------------------------------------------------- the app
let KINDS = {};
const mkKinds = () => ({
  porudzbina: [T('Porudžbina', 'Order'), T('Porudžbine', 'Orders')],
  rezervacija: [T('Rezervacija', 'Booking'), T('Rezervacije', 'Bookings')],
  otkazano: [T('Otkazana rezervacija', 'Cancelled booking'), T('Otkazane', 'Cancelled')],
  poruka: [T('Poruka', 'Message'), T('Poruke', 'Messages')],
  podaci: [T('Novi unos', 'New entry'), T('Unosi', 'Entries')]
});
const STATES = () => [['primljeno', T('Primljeno', 'Received')], ['u-pripremi', T('U pripremi', 'Being prepared')], ['spremno', T('Spremno za preuzimanje', 'Ready for pickup')], ['poslato', T('Poslato', 'Sent')], ['isporuceno', T('Isporučeno', 'Delivered')], ['otkazano', T('Otkazano', 'Cancelled')]];

// ---------------------------------------------------------------- the phone's keys (0.21.0)
// two P-256 key pairs made on the phone; the private halves cannot be read out
// (not even by this page), only used: one signs the owner's orders, the other
// opens messages the gateway keeps sealed for this phone
const APP_VER = '0.30.0'; // shown in the settings; the app updates itself (every opening loads the newest from mobaweb.net)
const enc = new TextEncoder();
function b64e(buf) { let s = ''; new Uint8Array(buf).forEach(x => { s += String.fromCharCode(x); }); return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''); }
async function keys() {
  let k = await kvGet('keys');
  if (k && k.sign && k.box) return k;
  const sign = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, ['sign', 'verify']);
  const box = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, false, ['deriveBits']);
  k = { sign, box, signPub: b64e(await crypto.subtle.exportKey('raw', sign.publicKey)), boxPub: b64e(await crypto.subtle.exportKey('raw', box.publicKey)) };
  await kvSet('keys', k);
  return k;
}
async function signed(order) {
  const k = await keys();
  const raw = JSON.stringify(order);
  const sig = await crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, k.sign.privateKey, enc.encode(raw));
  return { cmd: raw, sig: b64e(sig) };
}
// sealFor (0.23.0): the reply sealed for the site's Moba (ECDH P-256 + HKDF + AES-GCM),
// so the gateway keeps it only sealed until Moba fetches it
async function sealFor(pubB64, text) {
  const peer = await crypto.subtle.importKey('raw', b64u(pubB64), { name: 'ECDH', namedCurve: 'P-256' }, false, []);
  const eph = await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits({ name: 'ECDH', public: peer }, eph.privateKey, 256);
  const salt = crypto.getRandomValues(new Uint8Array(16)), iv = crypto.getRandomValues(new Uint8Array(12));
  const hk = await crypto.subtle.importKey('raw', bits, 'HKDF', false, ['deriveKey']);
  const aes = await crypto.subtle.deriveKey({ name: 'HKDF', hash: 'SHA-256', salt, info: enc.encode('moba-telefon-v1') }, hk, { name: 'AES-GCM', length: 256 }, false, ['encrypt']);
  const ct = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, aes, enc.encode(text)));
  const ep = new Uint8Array(await crypto.subtle.exportKey('raw', eph.publicKey));
  const out = new Uint8Array(ep.length + 16 + 12 + ct.length);
  out.set(ep, 0); out.set(salt, 65); out.set(iv, 81); out.set(ct, 93);
  return b64e(out);
}
async function openBox(s) {
  const k = await keys(), b = b64u(s);
  const eph = await crypto.subtle.importKey('raw', b.slice(0, 65), { name: 'ECDH', namedCurve: 'P-256' }, false, []);
  const bits = await crypto.subtle.deriveBits({ name: 'ECDH', public: eph }, k.box.privateKey, 256);
  const hk = await crypto.subtle.importKey('raw', bits, 'HKDF', false, ['deriveKey']);
  const aes = await crypto.subtle.deriveKey({ name: 'HKDF', hash: 'SHA-256', salt: b.slice(65, 81), info: enc.encode('moba-telefon-v1') }, hk, { name: 'AES-GCM', length: 256 }, false, ['decrypt']);
  const pt = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: b.slice(81, 93) }, aes, b.slice(93));
  return JSON.parse(new TextDecoder().decode(pt));
}
async function post(what, body) {
  const r = await fetch(API + what, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({ token: ME.token }, body || {})) });
  const txt = await r.text();
  if (r.status === 401) { await kvSet('me', null); ME = null; showPair(T('Ovaj telefon je odvezan u Mobi. Poveži ga ponovo ako želiš poruke.', 'This phone was unpaired in Moba. Pair it again if you want the messages.')); throw new Error(''); }
  if (!r.ok) throw new Error(txt.trim());
  return JSON.parse(txt);
}
// messages the phone missed (and, the first time, the last ones from before it was paired)
async function sync() {
  if (!ME) return;
  let after = (await kvGet('seq')) || 0, fresh = 0;
  try {
    for (let i = 0; i < 10; i++) {
      const r = await post('sinhro', { after });
      for (const it of r.items || []) {
        try {
          let m = await openBox(it.box);
          // 0.30.0: sealed in the visitor's browser: the box has the fields, the gateway's note the rest
          if (m && m.t === 'polja' && it.m) m = Object.assign({}, it.m, { f: m.f || {}, sealed: false, e2e: true });
          // 0.23.0: the key of the site's Moba for replies (from Moba itself, sealed for this phone)
          if (m && m.t === 'key' && m.site && m.pub) { await kvSet('mkey:' + m.site, m.pub); fresh++; }
          if (m && m.t === 'msg' && m.id) {
            const have = (await allMsgs()).find(x => x.id === m.id);
            if (!have) { m.read = !!m.old; await putMsg(m); fresh++; }
            else if (have.sealed && m.e2e) { m.read = !!have.read; await putMsg(m); fresh++; } // the notification came first, without the content
          }
        } catch (e) { }
        after = Math.max(after, it.seq);
      }
      await kvSet('seq', after);
      if (!r.more) break;
    }
    const n = await post('nalozi');
    await kvSet('cmds', n.cmds || []);
  } catch (e) { return; }
  if (fresh && ME && !$('v-list').hidden) showList();
}
async function cmdsFor(id) { return ((await kvGet('cmds')) || []).filter(c => c.msg === id).sort((a, b) => b.got - a.got); }
let ME = null, FILTER = 'sve', STACK = [];

// 0.24.0: the header shows the Moba account (e-mail) the sites belong to
function acctLine() {
  const s = (ME && ME.sites) || [];
  const acc = [...new Set(s.map(x => x.account).filter(Boolean))];
  return acc.length ? acc.join(', ') : s.map(x => x.host || x.site).join(', ');
}
function view(id, title, back) {
  ['v-pair', 'v-list', 'v-msg', 'v-set'].forEach(v => { $(v).hidden = v !== id; });
  $('brand').hidden = !!back; $('ttl').hidden = !back; $('ttl').textContent = title;
  $('acct').textContent = ME ? acctLine() : '';
  $('back').hidden = !back; $('gear').hidden = !(ME && id === 'v-list');
  $('tabs').hidden = !(ME && id === 'v-list');
  window.scrollTo(0, 0);
}
// 0.24.0: every screen deeper than the list is a step in the history, so the
// phone's own Back button goes back inside the app
function push(fn) { STACK.push(fn); try { history.pushState({ moba: STACK.length }, ''); } catch (e) { } }
function goBack() { if (STACK.length) history.back(); else showList(); }
window.addEventListener('popstate', () => { if (!ME) return; const f = STACK.pop(); (f || showList)(); });

// closing: the app does not need to stay open; notifications come through the
// service worker also when it is closed
function sheet(title, lines) {
  const b = $('sheet-body'); b.textContent = '';
  b.appendChild(mk('h3', '', title)); lines.forEach(l => b.appendChild(mk('p', '', l)));
  $('sheet').hidden = false; $('sheet-ok').focus();
}
function closeApp() {
  try { window.close(); } catch (e) { }
  setTimeout(() => {
    if (document.visibilityState !== 'visible') return;
    const ios = /iPhone|iPad|iPod/.test(navigator.userAgent);
    sheet(T('Moba radi i kad je zatvorena', 'Moba works when it is closed'), [
      T('Obaveštenja stižu u pozadini, i kad aplikacija nije otvorena i kad je ekran zaključan. Poruke koje telefon propusti stižu sledeći put kad je otvoriš.', 'Notifications arrive in the background, also when the app is not open and the screen is locked. Messages the phone misses arrive the next time you open it.'),
      ios ? T('Zatvori je kao svaku aplikaciju: prevuci nagore sa dna ekrana.', 'Close it like any app: swipe up from the bottom of the screen.')
        : T('Ovaj telefon ne dozvoljava da se zatvori dugmetom. Zatvori je kao svaku aplikaciju: dugme za početni ekran ili prevuci nagore sa dna ekrana.', 'This phone does not let it close with a button. Close it like any app: the home button, or swipe up from the bottom of the screen.')
    ]);
  }, 400);
}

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
const inFilter = (m, k) => k === 'sve' || m.kind === k || (k === 'rezervacija' && m.kind === 'otkazano') || (k === 'poruka' && m.kind === 'podaci');
const TABS = () => [['sve', 'all', T('Sve', 'All')], ['porudzbina', 'porudzbina', KINDS.porudzbina[1]], ['rezervacija', 'rezervacija', KINDS.rezervacija[1]], ['poruka', 'poruka', KINDS.poruka[1]]];

async function showList() {
  STACK = [];
  view('v-list', T('Poruke', 'Messages'), false);
  const box = $('v-list'); box.textContent = '';
  const all = (await allMsgs()).sort((a, b) => b.time - a.time);
  const multi = (ME.sites || []).length > 1;
  const unread = k => all.filter(m => inFilter(m, k) && !m.read).length;
  // the tabs at the bottom: an icon, the name under it, the number of new ones
  const tabs = $('tabs'); tabs.textContent = '';
  TABS().forEach(([k, ic, l]) => {
    const b = mk('button', 'tab' + (FILTER === k ? ' on' : '')); b.setAttribute('aria-pressed', FILTER === k ? 'true' : 'false');
    const ti = mk('span', 'ti'); ti.appendChild(ico(ic)); b.append(ti, mk('span', '', l));
    const n = unread(k); if (n) b.appendChild(mk('span', 'badge', n > 99 ? '99+' : String(n)));
    b.onclick = () => { FILTER = k; showList(); }; tabs.appendChild(b);
  });
  const list = all.filter(m => inFilter(m, FILTER));
  const head = mk('div', 'lhead'); const h = mk('h2', '', (TABS().find(x => x[0] === FILTER) || [0, 0, ''])[2]);
  const nu = unread(FILTER); if (nu) h.appendChild(mk('span', 'n', nu === 1 ? T('1 nova', '1 new') : T(nu + (nu % 10 >= 2 && nu % 10 <= 4 && (nu % 100 < 12 || nu % 100 > 14) ? ' nove' : ' novih'), nu + ' new')));
  head.appendChild(h);
  if (nu) {
    const r = mk('button', 'link', T('Označi pročitano', 'Mark as read'));
    r.onclick = async () => { for (const m of list) if (!m.read) { m.read = true; await putMsg(m); } showList(); };
    head.appendChild(r);
  }
  box.appendChild(head);
  if (!list.length) {
    const e = mk('div', 'empty'); const pic = mk('div', 'pic'); pic.appendChild(ico(FILTER === 'sve' ? 'all' : FILTER)); e.appendChild(pic);
    e.appendChild(mk('p', '', '')).appendChild(mk('b', '', all.length ? T('Ovde još nema ničega', 'Nothing here yet') : T('Još nema poruka', 'No messages yet')));
    e.appendChild(mk('p', '', all.length ? T('Kad stigne nešto ove vrste, videćeš ga ovde.', 'When something of this kind arrives, you will see it here.') : T('Nove stižu ovde čim ih sajt primi.', 'New ones arrive here as soon as the site gets them.')));
    if (!all.length) e.appendChild(mk('p', 'muted', T('Probno obaveštenje šalješ iz Mobe na računaru: Ovaj računar → Telefon.', 'Send a test notification from Moba on the computer: This computer → Phone.')));
    box.appendChild(e);
  }
  list.forEach(m => {
    const b = mk('button', 'item' + (m.read ? '' : ' new'));
    const ib = mk('span', 'ib'); const top = mk('span', 'top');
    top.append(mk('span', 'who', whoOf(m)), mk('time', '', when(m.time)));
    ib.append(top, mk('span', 'meta', (KINDS[m.kind] || KINDS.poruka)[0] + (multi && m.host ? ' · ' + m.host : '')));
    const s = summary(m); if (s) ib.appendChild(mk('span', 'sum', s));
    b.append(kindIcon(m.kind), ib);
    b.onclick = () => showMsg(m.id);
    box.appendChild(b);
  });
}

async function showMsg(id, again) {
  const m = (await allMsgs()).find(x => x.id === id);
  if (!m) return showList();
  if (!again) push(showList);
  const kl = (KINDS[m.kind] || KINDS.poruka)[0];
  view('v-msg', kl, true);
  $('v-msg').dataset.id = m.id;
  if (!m.read) { m.read = true; putMsg(m); }
  const box = $('v-msg'); box.textContent = '';
  const c = mk('div', 'card');
  const mh = mk('div', 'mhead'); const t = mk('div', ''); t.append(mk('div', 'kl', kl), mk('div', 'who', whoOf(m)));
  mh.append(kindIcon(m.kind), t); c.appendChild(mh);
  const meta = mk('div', 'mmeta');
  meta.appendChild(mk('div', 'muted', (m.host ? m.host + ' · ' : '') + when(m.time) + (m.form ? ' · ' + m.form : '')));
  if (m.slot) meta.appendChild(mk('div', 'slot', (m.kind === 'otkazano' ? T('Otkazan termin: ', 'Cancelled: ') : T('Termin: ', 'Time: ')) + m.slot));
  if (m.code) meta.appendChild(mk('div', 'muted', T('Kod porudžbine: ', 'Order code: ') + m.code));
  c.appendChild(meta); box.appendChild(c);
  const tel = phoneOf(m), mail = mailOf(m);
  if (tel || mail) {
    const a = mk('div', 'acts'); const num = tel.replace(/[^\d+]/g, '');
    const link = (href, ic, l, main) => { const x = mk('a', main ? 'main' : ''); x.href = href; const ai = mk('span', 'ai'); ai.appendChild(ico(ic, 20)); x.append(ai, mk('span', '', l)); a.appendChild(x); };
    if (tel) { link('tel:' + num, 'call', T('Pozovi', 'Call'), true); link('sms:' + num, 'sms', 'SMS'); link('viber://chat?number=' + encodeURIComponent(num.replace(/^0/, '+381')), 'viber', 'Viber'); }
    if (mail) link('mailto:' + mail.trim() + '?subject=' + encodeURIComponent('Re: ' + (m.host || 'Moba')), 'mail', T('Mejl', 'E-mail'), !tel);
    a.style.gridTemplateColumns = 'repeat(' + Math.max(a.childNodes.length, 2) + ',1fr)';
    box.appendChild(a);
  }
  const f = mk('div', 'card'); const dl = mk('dl', 'fields');
  Object.keys(m.f || {}).forEach(k => { dl.append(mk('dt', '', k), mk('dd', '', (m.f[k] || []).join('\n'))); });
  if (!dl.childNodes.length) dl.appendChild(mk('dd', 'muted', m.sealed ? T('Šifrovano u pregledaču posetioca; sadržaj stiže za koji trenutak.', 'Encrypted in the visitor’s browser; the content comes in a moment.') : T('(bez polja)', '(no fields)')));
  if (m.e2e) f.appendChild(mk('div', 'muted', T('🔒 Šifrovano u pregledaču posetioca: ni kapija nije videla ovu poruku.', '🔒 Encrypted in the visitor’s browser: not even the gateway saw this message.')));
  f.appendChild(dl); box.appendChild(f);
  if (m.cut) box.appendChild(mk('div', 'msg', T('Poruka je duga pa je ovde skraćena; cela je u Mobi na računaru.', 'The message is long, so it is shortened here; the whole of it is in Moba on the computer.')));
  if (m.kind === 'porudzbina' && m.code) box.appendChild(orderCard(m));
  if (mail) box.appendChild(replyCard(m, mail));
  if (m.kind === 'rezervacija') box.appendChild(mk('p', 'muted', T('Rezervaciju otkazuješ u Mobi na računaru.', 'Cancel the booking in Moba on the computer.')));
  const done = await cmdsFor(m.id);
  if (done.length) {
    const h = mk('div', 'card'); h.appendChild(mk('div', 'ct', T('Sa ovog telefona', 'From this phone')));
    const ul = mk('ul', 'hist');
    done.forEach(c => {
      const what = c.act === 'reply' ? T('Odgovor', 'Reply') : T('Stanje: ', 'Status: ') + ((STATES().find(x => x[0] === c.status) || [0, c.status])[1]);
      const st = c.state === 'ok' ? (c.act === 'reply' ? T('poslat', 'sent') : T('upisano u Mobu', 'saved in Moba'))
        : c.state === 'greska' ? T('nije uspelo: ', 'failed: ') + (c.err || '')
          : (c.applied ? T('kupac već vidi; Moba upisuje kad se računar uključi', 'the customer sees it; Moba saves it when the computer is on') : T('čeka da se Moba na računaru uključi', 'waiting for Moba on the computer'));
      ul.appendChild(mk('li', c.state === 'greska' ? 'bad' : '', what + ' · ' + when(c.got) + ' · ' + st));
    });
    h.appendChild(ul); box.appendChild(h);
  }
  const del = mk('button', 'btn ghost'); del.append(ico('trash', 18), mk('span', '', T('Obriši sa telefona', 'Delete from the phone')));
  del.onclick = async () => { await delMsg(m.id); goBack(); };
  box.appendChild(del);
}

function orderCard(m) {
  const c = mk('div', 'card');
  c.appendChild(mk('div', 'ct', T('Stanje porudžbine', 'Order status')));
  const sel = mk('select', 'sel'); STATES().forEach(([k, l]) => { const o = mk('option', '', l); o.value = k; if (k === (m.st || 'primljeno')) o.selected = true; sel.appendChild(o); });
  const lf = mk('label', 'f', T('Napomena za kupca (nije obavezno)', 'Note for the customer (optional)')); const note = mk('input'); note.maxLength = 200; note.placeholder = T('npr. spremno posle 15 h', 'e.g. ready after 3 pm'); lf.appendChild(note);
  const go = mk('button', 'btn', T('Sačuvaj stanje', 'Save the status')); const out = mk('div', '');
  go.onclick = async () => {
    go.disabled = true; out.className = ''; out.textContent = '';
    try {
      const s = await signed({ v: 1, phone: ME.id, site: m.site, msg: m.id, act: 'status', status: sel.value, note: note.value.trim(), code: m.code, t: Math.floor(Date.now() / 1000), n: b64e(crypto.getRandomValues(new Uint8Array(12))) });
      const r = await post('radnja', s);
      m.st = sel.value; await putMsg(m);
      out.className = 'msg ok'; out.textContent = r.applied ? T('Sačuvano. Kupac već vidi novo stanje svojim kodom.', 'Saved. The customer already sees the new status with the code.') : T('Sačuvano; Moba ga upisuje čim se računar uključi.', 'Saved; Moba saves it as soon as the computer is on.');
      sync().then(() => setTimeout(() => { if (!$('v-msg').hidden) showMsg(m.id, true); }, 300));
    } catch (e) { if (ME) { out.className = 'msg err'; out.textContent = e.message || String(e); } }
    go.disabled = false;
  };
  c.append(sel, lf, go, out);
  return c;
}

function replyCard(m, mail) {
  const c = mk('div', 'card');
  c.appendChild(mk('div', 'ct', T('Odgovori', 'Reply')));
  c.appendChild(mk('div', 'muted', T('Za: ', 'To: ') + mail.trim()));
  const ta = mk('textarea', 'txt'); ta.rows = 4; ta.maxLength = 10000; ta.placeholder = T('Tvoj odgovor…', 'Your reply…');
  const go = mk('button', 'btn'); go.append(ico('reply', 18), mk('span', '', T('Pošalji odgovor', 'Send the reply'))); const out = mk('div', '');
  // 0.21.1: only when Moba on the computer has a mail account (it says so to the gateway)
  const site = (ME.sites || []).find(x => x.site === m.site);
  if (!site || site.mail !== true) {
    ta.disabled = true; go.disabled = true; c.classList.add('off');
    c.append(ta, go, mk('div', 'msg', T('Odgovor sa telefona šalje Moba sa tvog mejl naloga, a on još nije podešen. U Mobi na računaru: Ovaj računar → Mejl nalog i obaveštenja. Do tada odgovori dugmetom Mejl iznad, iz mejl aplikacije telefona.', 'Moba sends a reply from the phone from your mail account, which is not set up yet. In Moba on the computer: This computer → Mail account and notifications. Until then, reply with the E-mail button above, from the phone\'s mail app.')));
    return c;
  }
  c.append(ta, go, out, mk('p', 'muted', T('Odgovor se šifruje ključem tvoje Mobe, pa ga ni kapija ne može pročitati; šalje ga Moba sa tvog mejl naloga, kao iz panela. Ako je računar ugašen, odlazi kad se uključi.', 'The reply is encrypted with your Moba\'s key, so not even the gateway can read it; Moba sends it from your mail account, as from the panel. If the computer is off, it goes when it is on.')));
  go.onclick = async () => {
    const text = ta.value.trim(); if (!text) { ta.focus(); return; }
    go.disabled = true; out.className = ''; out.textContent = '';
    try {
      const pub = await kvGet('mkey:' + m.site);
      if (!pub) throw new Error(T('Telefon još nema ključ tvoje Mobe za šifrovanje odgovora. Stiže čim se Moba na računaru uključi; pokušaj tada ponovo.', 'The phone does not have your Moba\'s key for encrypting replies yet. It arrives as soon as Moba on the computer is on; try again then.'));
      const s = await signed({ v: 1, phone: ME.id, site: m.site, msg: m.id, act: 'reply', enc: await sealFor(pub, text), t: Math.floor(Date.now() / 1000), n: b64e(crypto.getRandomValues(new Uint8Array(12))) });
      await post('radnja', s);
      ta.value = ''; out.className = 'msg ok'; out.textContent = T('Primljeno. Moba šalje odgovor; stanje vidiš ispod.', 'Received. Moba sends the reply; you see how it went below.');
      sync().then(() => setTimeout(() => { if (!$('v-msg').hidden) showMsg(m.id, true); }, 300));
    } catch (e) { if (ME) { out.className = 'msg err'; out.textContent = e.message || String(e); } }
    go.disabled = false;
  };
  return c;
}

function rowi(icon, title, sub, right, cls) {
  const r = mk(right && right.tagName === 'INPUT' ? 'label' : 'div', 'rowi' + (cls ? ' ' + cls : ''));
  if (icon) { if (icon.nodeType) r.appendChild(icon); else { const ri = mk('span', 'ri'); ri.appendChild(ico(icon)); r.appendChild(ri); } }
  const t = mk('div', 'rt'); t.appendChild(mk('div', '', title)); if (sub) t.appendChild(mk('div', 'muted', sub)); r.appendChild(t);
  if (right) r.appendChild(right);
  return r;
}
async function showSettings() {
  push(showList);
  view('v-set', T('Podešavanja', 'Settings'), true);
  const box = $('v-set'); box.textContent = '';
  const sites = ME.sites || [];
  // the Moba account (0.24.0) and the sites
  box.appendChild(mk('div', 'sh', T('Moba nalog', 'Moba account')));
  const g0 = mk('div', 'group');
  const acc = [...new Set(sites.map(x => x.account).filter(Boolean))];
  if (acc.length) acc.forEach(a => g0.appendChild(rowi(mk('span', 'av', a.charAt(0).toUpperCase()), a, T('nalog na mobaweb.net', 'account on mobaweb.net'))));
  else g0.appendChild(rowi('info', T('Nalog nije povezan', 'No account linked'), T('Sajt još nije vezan za nalog na mobaweb.net.', 'The site is not linked to an account on mobaweb.net yet.')));
  box.appendChild(g0);
  box.appendChild(mk('div', 'sh', sites.length === 1 ? T('Sajt', 'Site') : T('Sajtovi', 'Sites')));
  const g1 = mk('div', 'group');
  sites.forEach(x => g1.appendChild(rowi('globe', x.host || x.site, x.mail ? T('odgovor sa telefona: može', 'reply from the phone: on') : T('odgovor sa telefona: podesi mejl nalog u Mobi', 'reply from the phone: set up the mail account in Moba'))));
  box.appendChild(g1);
  // notifications and language
  box.appendChild(mk('div', 'sh', T('Obaveštenja', 'Notifications')));
  const g2 = mk('div', 'group');
  const sw = mk('input', 'switch'); sw.type = 'checkbox'; sw.checked = !(await kvGet('hide'));
  sw.onchange = () => kvSet('hide', !sw.checked);
  g2.appendChild(rowi('eye', T('Sadržaj u obaveštenju', 'Content in the notification'), T('Isključi da se na zaključanom ekranu vidi samo „Nova poruka“.', 'Turn off so the lock screen shows only “New message”.'), sw));
  const ls = mk('select', 'sel sm'); [['auto', T('Kao na telefonu', 'As on the phone')], ['sr', 'Srpski'], ['en', 'English']].forEach(([k, l]) => { const o = mk('option', '', l); o.value = k; ls.appendChild(o); });
  ls.value = (await kvGet('ui')) || 'auto';
  ls.onchange = async () => { await kvSet('ui', ls.value); location.reload(); };
  g2.appendChild(rowi('lang', T('Jezik', 'Language'), '', ls));
  box.appendChild(g2);
  // the app: version (0.22.0: no reinstalling, every opening loads the newest)
  box.appendChild(mk('div', 'sh', T('Aplikacija', 'App')));
  const g3 = mk('div', 'group');
  const up = mk('button', 'btn ghost sm', T('Učitaj najnoviju', 'Load the newest'));
  up.onclick = async () => { try { const r = await navigator.serviceWorker.getRegistration(); if (r) await r.update(); } catch (e) { } location.reload(); };
  g3.appendChild(rowi('refresh', T('Verzija ', 'Version ') + APP_VER, T('Sama se osvežava pri otvaranju.', 'Updates itself when opened.'), up));
  g3.appendChild(rowi('phone', ME.name || defaultName(), T('ime ovog telefona u Mobi', 'this phone’s name in Moba')));
  box.appendChild(g3);
  const clr = mk('button', 'btn ghost', T('Obriši sve poruke sa telefona', 'Delete all messages from the phone'));
  clr.onclick = async () => { if (confirm(T('Obrisati sve poruke sa ovog telefona? U Mobi na računaru ostaju.', 'Delete all messages from this phone? They stay in Moba on the computer.'))) { await clearMsgs(); goBack(); } };
  const un = mk('button', 'btn danger', T('Odveži ovaj telefon', 'Unpair this phone'));
  un.onclick = async () => {
    if (!confirm(T('Odvezati telefon? Poruke više neće stizati, a ove na telefonu se brišu.', 'Unpair the phone? Messages will no longer arrive, and those on the phone are deleted.'))) return;
    try { await fetch(API + 'odjavi', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: ME.token }) }); } catch (e) { }
    try { const reg = await navigator.serviceWorker.ready; const s = await reg.pushManager.getSubscription(); if (s) await s.unsubscribe(); } catch (e) { }
    await clearMsgs(); await kvSet('me', null); ME = null; STACK = []; showPair();
  };
  box.append(clr, un);
  box.appendChild(mk('p', 'foot', T('Poruke su na ovom telefonu i u Mobi na računaru. Šalju se šifrovano, pa ih usluga za obaveštenja (Google, Apple) ne može pročitati. Da bi stigle i one koje telefon propusti, kapija 30 dana čuva kopiju zapečaćenu ključem ovog telefona; ni kapija je ne može otvoriti.', 'Messages are on this phone and in Moba on the computer. They are sent encrypted, so the notification service (Google, Apple) cannot read them. So that the ones the phone misses arrive too, the gateway keeps a copy sealed with this phone\'s key for 30 days; the gateway cannot open it either.')));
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
  const ph = mk('div', 'pairhead'); const pic = mk('div', 'pic'); pic.appendChild(ico('link')); ph.appendChild(pic);
  ph.append(mk('h2', '', T('Poveži sa Mobom', 'Pair with Moba')), mk('div', 'muted', T('Jednom, za sve sajtove u tvojoj Mobi. Kod važi 10 minuta.', 'Once, for every site in your Moba. The code is valid for 10 minutes.')));
  box.appendChild(ph);
  const c0 = mk('div', 'card'); c0.appendChild(mk('div', 'ct', T('Na računaru, u Mobi', 'On the computer, in Moba')));
  box.appendChild(c0);
  const c = mk('div', 'card');
  const ol = mk('ol', 'steps'); [T('Ovaj računar → Telefon', 'This computer → Phone'), T('Poveži telefon', 'Pair a phone'), T('Skeniraj kod ili upiši slova ispod', 'Scan the code or type the letters below')].forEach(x => ol.appendChild(mk('li', '', x)));
  c0.appendChild(ol);
  const scanBox = mk('div', '');
  if ('BarcodeDetector' in window) {
    const sc = mk('button', 'btn ghost'); sc.append(ico('scan', 18), mk('span', '', T('Skeniraj kod', 'Scan the code')));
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
      await navigator.serviceWorker.register('sw.js', { scope: './', updateViaCache: 'none' });
      const reg = await navigator.serviceWorker.ready;
      const key = (await (await fetch(API + 'kljuc')).json()).key;
      await kvSet('key', key);
      let sub = await reg.pushManager.getSubscription();
      if (sub) await sub.unsubscribe();
      sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64u(key) });
      const j = sub.toJSON();
      const k = await keys();
      const r = await fetch(API + 'upari', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code, name: nm.value, endpoint: j.endpoint, p256dh: j.keys.p256dh, auth: j.keys.auth, sign: k.signPub, box: k.boxPub }) });
      const txt = await r.text();
      if (!r.ok) throw new Error(txt.trim());
      const p = JSON.parse(txt);
      ME = { id: p.id, token: p.token, sites: p.sites, name: nm.value };
      await kvSet('me', ME); await kvSet('lang', EN ? 'en' : 'sr'); await kvSet('seq', 0); await kvSet('cmds', []);
      if (location.search.indexOf('kod=') >= 0) history.replaceState(null, '', './?app=1');
      showList();
      setTimeout(sync, 1500); setTimeout(sync, 70000); // the last messages, once Moba has sealed them for this phone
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
    let k = {}; try { k = await keys(); } catch (e) { }
    const r = await fetch(API + 'osvezi', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: ME.token, endpoint: j.endpoint || '', p256dh: j.keys ? j.keys.p256dh : '', auth: j.keys ? j.keys.auth : '', sign: k.signPub || '', box: k.boxPub || '' }) });
    if (r.status === 401) { await kvSet('me', null); ME = null; showPair(T('Ovaj telefon je odvezan u Mobi. Poveži ga ponovo ako želiš poruke.', 'This phone was unpaired in Moba. Pair it again if you want the messages.')); return; }
    if (r.ok) {
      const p = await r.json(), before = JSON.stringify(ME.sites); ME.sites = p.sites; await kvSet('me', ME); $('acct').textContent = acctLine();
      // the mail account was set up (or removed) in Moba: the open message shows it
      if (before !== JSON.stringify(ME.sites) && !$('v-msg').hidden) { const id = $('v-msg').dataset.id; if (id) showMsg(id, true); }
    }
  } catch (e) { }
}

async function startApp() {
  if (URL_LANG && !(await kvGet('ui'))) await kvSet('ui', URL_LANG);
  const ui = await kvGet('ui');
  EN = (ui === 'sr' || ui === 'en' ? ui : PHONE_LANG) === 'en';
  KINDS = mkKinds();
  $('app').hidden = false;
  document.documentElement.lang = EN ? 'en' : 'sr';
  $('back').appendChild(ico('back', 26)); $('gear').appendChild(ico('gear')); $('exit').appendChild(ico('close'));
  $('smallmark').appendChild(markEl());
  $('back').onclick = goBack; $('gear').onclick = showSettings; $('exit').onclick = closeApp;
  $('sheet-ok').onclick = () => { $('sheet').hidden = true; };
  $('sheet').onclick = e => { if (e.target === $('sheet')) $('sheet').hidden = true; };
  $('back').setAttribute('aria-label', T('Nazad', 'Back')); $('gear').setAttribute('aria-label', T('Podešavanja', 'Settings')); $('exit').setAttribute('aria-label', T('Zatvori', 'Close'));
  $('exit').title = T('Zatvori (obaveštenja i dalje stižu)', 'Close (notifications keep coming)');
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('sw.js', { scope: './', updateViaCache: 'none' }).catch(() => { });
    navigator.serviceWorker.addEventListener('message', e => {
      if (!ME) return;
      if (e.data && e.data.open) { const id = e.data.open; STACK = []; showMsg(id); sync().then(() => { if (!$('v-msg').hidden) showMsg(id, true); }); }
      else { if (!$('v-list').hidden) showList(); sync(); } // 0.30.0: a sealed message's content is in the box
    });
  }
  ME = await kvGet('me');
  if (!ME) return showPair();
  await kvSet('lang', EN ? 'en' : 'sr');
  const open = location.hash.slice(1);
  if (open) { history.replaceState(null, '', location.pathname + location.search); showMsg(open); } else showList();
  checkIn().then(sync).then(() => { if (open && !$('v-msg').hidden) showMsg(open, true); });
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible' && ME) { sync(); if (!$('v-list').hidden) showList(); } });
}

if (standalone) startApp(); else startInstall();
