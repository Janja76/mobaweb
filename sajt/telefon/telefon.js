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
function startInstall() {
  $('install').hidden = false;
  document.documentElement.lang = EN ? 'en' : 'sr';
  // 0.22.0: browsers without the install prompt (Firefox, Samsung Internet…) add the
  // address shown, so it is already the one that opens the app
  try { history.replaceState(null, '', './?app=1' + (URL_LANG ? '&lang=' + URL_LANG : '')); } catch (e) { }
  if (URL_LANG) kvSet('ui', URL_LANG);
  $('note').textContent = T('Najlakše je u Chrome-u na Androidu i u Safariju na iPhone-u; radi i u Firefox-u, Samsung Internetu i Edge-u (dodavanje preko menija pregledača).', 'Easiest in Chrome on Android and Safari on iPhone; it also works in Firefox, Samsung Internet and Edge (add it from the browser menu).');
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
const APP_VER = '0.23.0'; // shown in the settings; the app updates itself (every opening loads the newest from mobaweb.net)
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
          const m = await openBox(it.box);
          // 0.23.0: the key of the site's Moba for replies (from Moba itself, sealed for this phone)
          if (m && m.t === 'key' && m.site && m.pub) { await kvSet('mkey:' + m.site, m.pub); fresh++; }
          if (m && m.t === 'msg' && m.id) {
            const have = (await allMsgs()).find(x => x.id === m.id);
            if (!have) { m.read = !!m.old; await putMsg(m); fresh++; }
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

async function showMsg(id, again) {
  const m = (await allMsgs()).find(x => x.id === id);
  if (!m) return showList();
  if (!again) STACK.push(showList);
  view('v-msg', (KINDS[m.kind] || KINDS.poruka)[0], true);
  $('v-msg').dataset.id = m.id;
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
  if (m.kind === 'porudzbina' && m.code) box.appendChild(orderCard(m));
  if (mail) box.appendChild(replyCard(m, mail));
  if (m.kind === 'rezervacija') box.appendChild(mk('div', 'muted', T('Rezervaciju otkazuješ u Mobi na računaru.', 'Cancel the booking in Moba on the computer.')));
  const done = await cmdsFor(m.id);
  if (done.length) {
    const h = mk('div', 'card'); h.appendChild(mk('div', 'muted', T('Sa ovog telefona', 'From this phone')));
    const ul = mk('ul', 'sites');
    done.forEach(c => {
      const what = c.act === 'reply' ? T('Odgovor', 'Reply') : T('Stanje: ', 'Status: ') + ((STATES().find(x => x[0] === c.status) || [0, c.status])[1]);
      const st = c.state === 'ok' ? (c.act === 'reply' ? T('poslat', 'sent') : T('upisano u Mobu', 'saved in Moba'))
        : c.state === 'greska' ? T('nije uspelo: ', 'failed: ') + (c.err || '')
          : (c.applied ? T('kupac već vidi; Moba upisuje kad se računar uključi', 'the customer sees it; Moba saves it when the computer is on') : T('čeka da se Moba na računaru uključi', 'waiting for Moba on the computer'));
      const li = mk('li', c.state === 'greska' ? 'bad' : '', what + ' · ' + when(c.got) + ' · ' + st); ul.appendChild(li);
    });
    h.appendChild(ul); box.appendChild(h);
  }
  const del = mk('button', 'btn ghost', T('Obriši sa telefona', 'Delete from the phone'));
  del.onclick = async () => { await delMsg(m.id); showList(); };
  box.appendChild(del);
}

function orderCard(m) {
  const c = mk('div', 'card');
  c.appendChild(mk('div', '', T('Stanje porudžbine', 'Order status')));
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
  c.appendChild(mk('div', '', T('Odgovori na ', 'Reply to ') + mail.trim()));
  const ta = mk('textarea', 'txt'); ta.rows = 4; ta.maxLength = 10000; ta.placeholder = T('Tvoj odgovor…', 'Your reply…');
  const go = mk('button', 'btn', T('Pošalji odgovor', 'Send the reply')); const out = mk('div', '');
  // 0.21.1: only when Moba on the computer has a mail account (it says so to the gateway)
  const site = (ME.sites || []).find(x => x.site === m.site);
  if (!site || site.mail !== true) {
    ta.disabled = true; go.disabled = true; c.classList.add('off');
    c.append(ta, go, mk('div', 'msg', T('Odgovor sa telefona šalje Moba sa tvog mejl naloga, a on još nije podešen. U Mobi na računaru: Ovaj računar → Mejl nalog i obaveštenja. Do tada odgovori dugmetom Mejl iznad, iz mejl aplikacije telefona.', 'Moba sends a reply from the phone from your mail account, which is not set up yet. In Moba on the computer: This computer → Mail account and notifications. Until then, reply with the E-mail button above, from the phone\'s mail app.')));
    return c;
  }
  c.append(ta, go, mk('div', 'muted', T('Odgovor se šifruje ključem tvoje Mobe, pa ga ni kapija ne može pročitati; šalje ga Moba sa tvog mejl naloga, kao iz panela. Ako je računar ugašen, odlazi kad se uključi.', 'The reply is encrypted with your Moba\'s key, so not even the gateway can read it; Moba sends it from your mail account, as from the panel. If the computer is off, it goes when it is on.')), out);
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
  const sl = mk('div', 'card');
  const lr = mk('label', 'row'); lr.appendChild(mk('div', '', T('Jezik', 'Language')));
  const ls = mk('select', 'sel sm'); [['auto', T('Kao na telefonu', 'As on the phone')], ['sr', 'Srpski'], ['en', 'English']].forEach(([k, l]) => { const o = mk('option', '', l); o.value = k; ls.appendChild(o); });
  ls.value = (await kvGet('ui')) || 'auto';
  ls.onchange = async () => { await kvSet('ui', ls.value); location.reload(); };
  lr.appendChild(ls); sl.appendChild(lr); box.appendChild(sl);
  // 0.22.0: no reinstalling: every opening loads the newest app; this button just loads it again right now
  const sv = mk('div', 'card'); const vr = mk('div', 'row'); vr.appendChild(mk('div', '', T('Verzija ', 'Version ') + APP_VER));
  const up = mk('button', 'btn ghost sm', T('Učitaj najnoviju', 'Load the newest'));
  up.onclick = async () => { try { const r = await navigator.serviceWorker.getRegistration(); if (r) await r.update(); } catch (e) { } location.reload(); };
  vr.appendChild(up); sv.appendChild(vr);
  sv.appendChild(mk('div', 'muted', T('Aplikacija se sama osvežava: pri svakom otvaranju učita najnoviju verziju sa mobaweb.net. Ne treba je brisati i ponovo dodavati.', 'The app updates itself: every time it opens it loads the newest version from mobaweb.net. No need to remove it and add it again.')));
  box.appendChild(sv);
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
  box.appendChild(mk('p', 'muted', T('Poruke su na ovom telefonu i u Mobi na računaru. Šalju se šifrovano, pa ih usluga za obaveštenja (Google, Apple) ne može pročitati. Da bi stigle i one koje telefon propusti, kapija 30 dana čuva kopiju zapečaćenu ključem ovog telefona; ni kapija je ne može otvoriti.', 'Messages are on this phone and in Moba on the computer. They are sent encrypted, so the notification service (Google, Apple) cannot read them. So that the ones the phone misses arrive too, the gateway keeps a copy sealed with this phone\'s key for 30 days; the gateway cannot open it either.')));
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
      const p = await r.json(), before = JSON.stringify(ME.sites); ME.sites = p.sites; await kvSet('me', ME);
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
  $('back').onclick = goBack; $('gear').onclick = showSettings;
  $('back').setAttribute('aria-label', T('Nazad', 'Back')); $('gear').setAttribute('aria-label', T('Podešavanja', 'Settings'));
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('sw.js', { scope: './', updateViaCache: 'none' }).catch(() => { });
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
  checkIn().then(sync);
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible' && ME) { sync(); if (!$('v-list').hidden) showList(); } });
}

if (standalone) startApp(); else startInstall();
