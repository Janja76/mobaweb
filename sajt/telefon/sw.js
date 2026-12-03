// Moba on the phone: the service worker (0.18.0). It gets the notifications the
// gateway sends (encrypted; the browser decrypts them), keeps each message on
// the phone (IndexedDB, at most 500) and shows the notification.
'use strict';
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

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));

const TITLES = {
  sr: { porudzbina: 'Nova porudžbina', rezervacija: 'Nova rezervacija', otkazano: 'Otkazana rezervacija', poruka: 'Nova poruka', podaci: 'Novi unos', hidden: 'Otvori Mobu da vidiš.', sealed: 'Šifrovano u pregledaču posetioca. Otvori Mobu da vidiš.', test: 'Probno obaveštenje: telefon je povezan sa ' },
  en: { porudzbina: 'New order', rezervacija: 'New booking', otkazano: 'Booking cancelled', poruka: 'New message', podaci: 'New entry', hidden: 'Open Moba to see it.', sealed: 'Encrypted in the visitor’s browser. Open Moba to see it.', test: 'Test notification: the phone is paired with ' }
};

function body(m) {
  const parts = [];
  if (m.slot) parts.push(m.slot);
  for (const k of Object.keys(m.f || {})) { const v = (m.f[k] || []).join(', ').trim(); if (v) parts.push(v); }
  const s = parts.join(' · ');
  return s.length > 180 ? s.slice(0, 179) + '…' : s;
}

self.addEventListener('push', e => {
  e.waitUntil((async () => {
    let m = {};
    try { m = e.data ? e.data.json() : {}; } catch (x) { }
    const L = TITLES[(await kvGet('lang')) === 'en' ? 'en' : 'sr'];
    const me = await kvGet('me');
    const multi = me && me.sites && me.sites.length > 1;
    if (m.t === 'test') {
      return self.registration.showNotification('Moba', { body: L.test + (m.host || m.site || ''), icon: 'ikona-192.png', tag: 'moba-test' });
    }
    if (m.t !== 'msg' || !m.id) return self.registration.showNotification('Moba', { body: L.poruka, icon: 'ikona-192.png' });
    m.read = false;
    await tx('msgs', 'readwrite', s => s.put(m));
    // at most 500 on the phone: the oldest go
    const all = await tx('msgs', 'readonly', s => s.getAll());
    if (all.length > 500) {
      all.sort((a, b) => a.time - b.time);
      await tx('msgs', 'readwrite', s => { all.slice(0, all.length - 500).forEach(x => s.delete(x.id)); });
    }
    const hide = await kvGet('hide');
    const title = (L[m.kind] || L.poruka) + (multi && m.host ? ' · ' + m.host : '');
    await self.registration.showNotification(title, { body: hide ? L.hidden : m.sealed ? L.sealed : body(m), icon: 'ikona-192.png', tag: m.id, data: { id: m.id }, timestamp: (m.time || 0) * 1000 });
    const cl = await self.clients.matchAll({ type: 'window' });
    cl.forEach(c => c.postMessage({ fresh: m.id }));
  })());
});

self.addEventListener('notificationclick', e => {
  e.notification.close();
  const id = e.notification.data && e.notification.data.id;
  e.waitUntil((async () => {
    const cl = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    for (const c of cl) {
      if (new URL(c.url).pathname.startsWith('/telefon/')) { await c.focus(); if (id) c.postMessage({ open: id }); return; }
    }
    await self.clients.openWindow('/telefon/?app=1' + (id ? '#' + id : ''));
  })());
});

// the push service changed the phone's address: tell the gateway
self.addEventListener('pushsubscriptionchange', e => {
  e.waitUntil((async () => {
    const me = await kvGet('me'), key = await kvGet('key');
    if (!me || !key) return;
    const s = key.replace(/-/g, '+').replace(/_/g, '/'); const raw = atob(s + '==='.slice((s.length + 3) % 4)); const a = new Uint8Array(raw.length); for (let i = 0; i < raw.length; i++) a[i] = raw.charCodeAt(i);
    const sub = await self.registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: a });
    const j = sub.toJSON();
    await fetch('/_moba/telefon/osvezi', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: me.token, endpoint: j.endpoint, p256dh: j.keys.p256dh, auth: j.keys.auth }) });
  })());
});
