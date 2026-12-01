// Moba demo (0.13.41; since 0.20.1 the site is the flower shop "Latica", before
// it the bakery "Pekara Mrvica"; the site keeps its fonts in slova/, since fonts/ are the panel's): the demo site and the real Moba panel, both
// on mobaweb.net/_moba/demo/, without a server behind them. This script stands
// in for the gateway (forms, data, bookings, order status) and for Moba (the
// panel's /api/...). Everything is kept in this browser (localStorage); nothing
// is sent anywhere, and "Vrati demo na početak" starts again from the sample.
(function () {
  'use strict';
  var KEY = 'moba-demo-2'; // 0.20.1: a new sample (the flower shop), the bakery's state is dropped
  try { localStorage.removeItem('moba-demo-1'); } catch (e) {}
  var BASE = '/_moba/demo/';
  var SITE = 'latica4demo7k2xq9';
  var NO = 'U demonstraciji ovo nije omogućeno, da bi demo radio isto za sve. U pravoj Mobi ovo radi.';
  var NO_EN = 'This is not available in the demo, so that the demo works the same for everyone. In the real Moba it works.';
  var realFetch = window.fetch.bind(window);
  window.mobaDemoPhoto = function (p) { return BASE + p; }; // the panel shows a picture of the site from here
  // the tab says Demo, also when the panel sets its own title
  try {
    var td = Object.getOwnPropertyDescriptor(Document.prototype, 'title');
    Object.defineProperty(document, 'title', { configurable: true, get: function () { return td.get.call(document); },
      set: function (v) { v = String(v); td.set.call(document, /^Demo\b/.test(v) ? v : 'Demo ' + v); } });
  } catch (e) {}
  var now = function () { return Math.floor(Date.now() / 1000); };
  var en = function () { try { return localStorage.getItem('moba_lang') === 'en'; } catch (e) { return false; } };

  // ---------------------------------------------------------------- state
  function rnd(n) { var a = '0123456789abcdefghjkmnpqrstvwxyz', s = ''; for (var i = 0; i < n; i++) s += a[Math.floor(Math.random() * a.length)]; return s; }
  function code() { var a = '23456789ABCDEFGHJKMNPQRSTVWXYZ', s = ''; for (var i = 0; i < 8; i++) s += a[Math.floor(Math.random() * a.length)]; return s.slice(0, 4) + '-' + s.slice(4); }
  function norm(k) { return String(k || '').toUpperCase().replace(/[^0-9A-Z]/g, ''); }
  function id() { return String(Date.now()) + String(Math.floor(Math.random() * 1e6)).padStart(6, '0') + '-' + rnd(12); }
  function day(off) { var d = new Date(); d.setDate(d.getDate() + off); return d; }
  function ymd(d) { return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0'); }
  function at(off, h, m) { var d = day(off); d.setHours(h, m || 0, 0, 0); return Math.floor(d.getTime() / 1000); }
  function label(t) {
    var d = new Date(t * 1000);
    var wd = d.toLocaleDateString(en() ? 'en-GB' : 'sr-Latn-RS', { weekday: 'short' });
    return wd + ' ' + d.getDate() + '.' + (d.getMonth() + 1) + '.' + d.getFullYear() + '. u ' + String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0');
  }
  function f(o) { var r = {}; Object.keys(o).forEach(function (k) { r[k] = [String(o[k])]; }); return r; }

  function sample() {
    var S = { v: 1, at: ymd(new Date()), msgs: [], orders: {}, bookings: [], colls: [], recs: {}, settings: { tour_done: true, optimize_images: true, replicate: true, auto_publish: 0, city: '' },
      biz: { track: ['porudzbina'], max_links: 3, per_day: 20 }, forms: [],
      cal: { name: 'termini', title: 'Izaberi termin za dogovor', tz: 'Europe/Belgrade', hours: [[], [], [[600, 1080]], [[600, 1080]], [[600, 1080]], [[600, 1080]], [[600, 840]]], slot_min: 45, capacity: 1, days_ahead: 28, notice_min: 120 } };
    function msg(form, page, ago, fields, extra) {
      var m = { id: id(), site: SITE, form: form, page: BASE + page, time: now() - ago, fields: f(fields), read: ago > 7200 };
      for (var k in extra) m[k] = extra[k];
      S.msgs.push(m); return m;
    }
    function order(ago, fields, st, note) {
      var c = code(); S.orders[norm(c)] = { status: st, note: note || '', created: now() - ago, updated: now() - ago + 600 };
      msg('porudzbina', 'poruci.html', ago, fields, { order: { code: 'demo-' + norm(c), status: st, note: note || '', updated: now() - ago + 600 }, _code: c });
    }
    order(900, { ime: 'Jelena Marković', telefon: '0641112233', email: 'jelena@primer.rs', buket: 'Rođendanski · 4.500 din', dan: ymd(day(1)), vreme: '9–12 h', preuzimanje: 'Dostava na adresu', adresa: 'Gospodar Jevremova 18, 2. sprat', kartica: 'Srećan rođendan, mama!', poruka: 'Bez ljiljana, molim.' }, 'primljeno');
    order(5400, { ime: 'Marko Ilić', telefon: '0632223344', email: '', buket: 'Zahvalnica · 3.200 din', dan: ymd(day(0)), vreme: '12–15 h', preuzimanje: 'Preuzimam u radnji', kartica: 'Hvala za sve, Vaš 4/2', poruka: '' }, 'u-pripremi', 'gotov u 13 h');
    order(86400, { ime: 'Ana Petrović', telefon: '0653334455', email: 'ana@primer.rs', buket: 'Nedeljni · 2.200 din', dan: ymd(day(0)), vreme: '15–18 h', preuzimanje: 'Dostava na adresu', adresa: 'Dobračina 7', kartica: '', poruka: 'Interfon ne radi, pozvati na telefon.' }, 'poslato', 'kurir kreće u 15 h');
    msg('upit', 'poruci.html', 3600, { ime: 'Nikola', telefon: '0601234567', email: 'nikola@primer.rs', prilika: 'Poslovni poklon', budzet: '8.000 din', poruka: 'Za otvaranje kancelarije u petak: nešto veće, zeleno i belo, bez jakog mirisa. Može li dostava u 9 h?' });
    msg('kontakt', 'kontakt.html', 7400, { ime: 'Milica', email: 'milica@primer.rs', poruka: 'Da li radite 31. decembra i do kada?' });
    msg('kontakt', 'kontakt.html', 200000, { ime: 'Prodaja', email: 'akcija@reklame.example', poruka: 'Najjeftiniji krediti!!! http://a.example http://b.example http://c.example http://d.example' }, { spam: true, read: true });
    var b1 = at(2, 11, 15), b2 = at(4, 16, 0), b0 = at(-2, 12, 0);
    [[b1, 'Sanja i Vuk', '062 444 5566', 2000], [b2, 'Ivana Jovanović', '060 555 6677', 30000], [b0, 'Vesna i Dragan', '064 888 9900', 300000, true]].forEach(function (x) {
      var bid = id();
      S.bookings.push({ id: bid, cal: 'termini', slot: x[0], label: label(x[0]), name: x[1], phone: x[2], code: 'demo-' + rnd(10), received: now() - x[3] });
      var m = msg('rezervacija', 'zakazi.html', x[3], { ime: x[1], telefon: x[2], termin: label(x[0]) }, { booking: { cal: 'termini', slot: x[0], label: label(x[0]), code: 'demo' } });
      m.id = bid; if (x[4]) m.read = true;
    });
    S.colls = [{ name: 'buketi', mode: 'public', fields: ['sifra', 'naziv', 'kategorija', 'cena', 'opis', 'ima'] },
      { name: 'recenzije', mode: 'moderated', fields: ['ime', 'tekst', 'ocena'] },
      { name: 'prijave', mode: 'private', fields: ['ime', 'telefon', 'termin', 'osoba', 'ukupno', 'napomena'] }];
    var rec = function (data, o) { var r = { id: id(), created: now() - 50000, updated: now() - 50000, data: data }; for (var k in o) r[k] = o[k]; return r; };
    S.recs.buketi = [['buket-nedeljni', 'Nedeljni', 'svakodnevno', '2200', 'Ono što je te nedelje najlepše. Ne biraš ti, biramo mi.', 'da'],
      ['buket-kuhinjski', 'Kuhinjski', 'svakodnevno', '1800', 'Nizak, širok, staje na sto i ne smeta razgovoru.', 'da'],
      ['buket-bez-povoda', 'Bez povoda', 'svakodnevno', '2600', 'Zelenilo i jedna boja. Za ljude koji ne vole gestove.', 'da'],
      ['buket-bozurov', 'Božurov', 'proslava', '6400', 'Petnaest božura, ništa drugo. Vraća se u maju.', 'ne'],
      ['buket-rodjendanski', 'Rođendanski', 'proslava', '4500', 'Krupno, visoko, vidi se sa vrata.', 'da'],
      ['buket-zahvalnica', 'Zahvalnica', 'proslava', '3200', 'Za profesorku, komšinicu, doktorku. Topao i pristojan.', 'da'],
      ['buket-mladin', 'Mladin buket', 'vencanje', '9800', 'Vezan da se drži jednom rukom celo veče. Proba je besplatna.', 'da'],
      ['buket-sto-gosti', 'Sto za goste', 'vencanje', '3400', 'Nizak aranžman, ne krije lice preko puta. Cena po stolu.', 'da'],
      ['buket-reverni', 'Reverni cvet', 'vencanje', '900', 'Za mladoženju i kumove. Pravimo ujutru na dan.', 'da'],
      ['buket-suvi-venac', 'Praznični venac', 'suvo', '3900', 'Jela, cimet i suve narandže. Do 14. januara.', 'da'],
      ['buket-snop-lavande', 'Snop lavande', 'suvo', '1200', 'Iz Bačke, brano u junu. Miris drži dve godine.', 'da'],
      ['buket-susena-vaza', 'Sušena vaza', 'suvo', '4200', 'Bez vode, bez brige. Za kancelariju i za zaboravne.', 'da']]
      .map(function (x) { return rec({ sifra: x[0], naziv: x[1], kategorija: x[2], cena: x[3], opis: x[4], ima: x[5] }); });
    S.recs.recenzije = [rec({ ime: 'Tamara', tekst: 'Mladin buket je izdržao celo veče, i fotografa.', ocena: '5' }), rec({ ime: 'Dušan', tekst: 'Nedeljni buket mi stigne na posao i cela kancelarija pita odakle je.', ocena: '5' }),
      rec({ ime: 'Bojana', tekst: 'Radionica je bila najlepša subota ove jeseni. Buket i dalje stoji!', ocena: '5' }, { pending: true, new: true })];
    S.recs.prijave = [rec({ ime: 'Petar Nikolić', telefon: '0617778899', termin: 'subota, ' + day(5 + (6 - new Date().getDay() + 7) % 7 - 5).toLocaleDateString('sr-Latn-RS', { day: 'numeric', month: 'long', year: 'numeric' }), osoba: '2', ukupno: '4.800 din', napomena: 'Dolazim sa ćerkom.' }, { new: true })];
    // made-up statistics: 30 days of visits, weekends busier
    var days = [];
    for (var i = 29; i >= 0; i--) { var d = day(-i), w = d.getDay(), base = 35 + Math.round(18 * Math.sin(i / 3)) + (w === 6 ? 40 : w === 0 ? 25 : 0); days.push({ day: ymd(d), views: Math.max(5, base + (i * 7) % 11), nf: i % 9 === 0 ? 1 : 0, bytes: base * 180000, on: i < 2 ? 50000 : 60000 + (i % 5) * 4000 }); }
    S.stats = { days: days, pages: [{ k: '/', n: 812 }, { k: '/poruci.html', n: 344 }, { k: '/zakazi.html', n: 201 }, { k: '/akcija.html', n: 118 }, { k: '/utisci.html', n: 96 }, { k: '/status.html', n: 74 }, { k: '/kontakt.html', n: 51 }],
      refs: [{ k: 'instagram.com', n: 188 }, { k: 'google.com', n: 141 }, { k: 'facebook.com', n: 57 }], missing: [{ k: '/cenovnik.pdf', n: 3 }, { k: '/vencanja.html', n: 4 }],
      search: [{ k: '/', n: 92 }, { k: '/zakazi.html', n: 31 }, { k: '/akcija.html', n: 14 }, { k: '/utisci.html', n: 6 }], search_total: 143, search_miss: [{ k: '/vencanja.html', n: 4 }],
      copies: [{ city: 'beograd', online: true, state: 'ok', seen: now() - 60 }, { city: 'novi-sad', online: true, state: 'ok', seen: now() - 300 }, { city: 'nis', online: false, state: 'offline', seen: now() - 40000 }],
      want: 3, since: ymd(day(-29)), online_sec: 30 * 86400 * 0.82, window_sec: 30 * 86400,
      // 0.27.0: Search Console (made up)
      google: { source: 'kapija', clicks: 143, impr: 2860, pos: 7.4, delay: 3, until: ymd(day(-3)), days: days.slice(0, 28).map(function (d, i) { return { k: d.day, c: 3 + i % 5, i: 80 + (i * 13) % 40, pos: 7 }; }),
        queries: [{ k: 'cvećara dorćol', c: 41, i: 380, pos: 2.1 }, { k: 'buket za rođendan beograd', c: 23, i: 510, pos: 6.8 }, { k: 'cveće za venčanje', c: 17, i: 420, pos: 9.3 }, { k: 'latica cvećara', c: 15, i: 22, pos: 1 }, { k: 'radionica aranžiranja cveća', c: 9, i: 140, pos: 5.2 }],
        pages: [{ k: '/', c: 71, i: 1300, pos: 5.9 }, { k: '/zakazi.html', c: 31, i: 690, pos: 8.1 }, { k: '/akcija.html', c: 22, i: 470, pos: 7.7 }, { k: '/utisci.html', c: 12, i: 260, pos: 9.4 }] } };
    S.history = [{ v: now() - 3600, files: 64, kb: 2140, change: { added: [], changed: ['index.html'], removed: [] } }, { v: now() - 86400 * 3, files: 64, kb: 2140, change: { added: ['akcija.html'], changed: ['css/style.css'], removed: [] } }, { v: now() - 86400 * 20, files: 63, kb: 2120, first: true, change: { added: [], changed: [], removed: [] } }];
    return S;
  }
  function load() { try { var s = JSON.parse(localStorage.getItem(KEY)); if (s && s.v === 1) { if (age(s)) save(s); return s; } } catch (e) {} var x = sample(); save(x); return x; }
  // age (0.16.1): the examples were made relative to the day the demo was first
  // opened; on a later day everything moves forward by the days in between, so the
  // demo always looks fresh (orders due tomorrow, a booking the day after) and the
  // visitor's own changes stay, at the same distance in time.
  function age(S) {
    var today = ymd(new Date());
    if (!S.at) { var t = 0; S.msgs.forEach(function (m) { t = Math.max(t, m.time || 0); }); S.at = t ? ymd(new Date(t * 1000)) : today; }
    if (S.at >= today) return false;
    var D = Math.round((new Date(today + 'T12:00:00') - new Date(S.at + 'T12:00:00')) / 864e5);
    S.at = today;
    if (D < 1) return true;
    var mv = function (t) { if (!t) return t; var d = new Date(t * 1000); d.setDate(d.getDate() + D); return Math.floor(d.getTime() / 1000); };
    var mvDay = function (x) { if (!/^\d{4}-\d{2}-\d{2}$/.test(x)) return x; var d = new Date(x + 'T12:00:00'); d.setDate(d.getDate() + D); return ymd(d); };
    S.msgs.forEach(function (m) {
      m.time = mv(m.time);
      (m.replies || []).forEach(function (x) { x.time = mv(x.time); });
      if (m.order) m.order.updated = mv(m.order.updated);
      if (m.booking) { m.booking.slot = mv(m.booking.slot); m.booking.label = label(m.booking.slot); if (m.fields && m.fields.termin) m.fields.termin = [m.booking.label]; }
      ['dan', 'datum'].forEach(function (k) { if (m.fields && m.fields[k]) m.fields[k] = m.fields[k].map(mvDay); });
    });
    Object.keys(S.orders).forEach(function (k) { var o = S.orders[k]; o.created = mv(o.created); o.updated = mv(o.updated); });
    S.bookings.forEach(function (b) { b.slot = mv(b.slot); b.label = label(b.slot); b.received = mv(b.received); });
    Object.keys(S.recs).forEach(function (k) { S.recs[k].forEach(function (x) { x.created = mv(x.created); x.updated = mv(x.updated); }); });
    S.history.forEach(function (h) { h.v = mv(h.v); });
    if (S.stats) { S.stats.days.forEach(function (d) { d.day = mvDay(d.day); }); S.stats.since = mvDay(S.stats.since); }
    return true;
  }
  window.mobaDemoAge = age; // for the self-test of the demo
  function save(s) { try { localStorage.setItem(KEY, JSON.stringify(s)); } catch (e) {} }
  window.mobaDemoReset = function () { try { localStorage.removeItem(KEY); } catch (e) {} location.reload(); };

  // ---------------------------------------------------------------- responses
  function json(o, st) { return Promise.resolve(new Response(JSON.stringify(o), { status: st || 200, headers: { 'Content-Type': 'application/json' } })); }
  function text(t, st) { return Promise.resolve(new Response(t + '\n', { status: st || 400, headers: { 'Content-Type': 'text/plain; charset=utf-8' } })); }
  function no() { return text(en() ? NO_EN : NO, 403); }
  function body(init) { try { return JSON.parse(init && init.body || '{}') || {}; } catch (e) { return {}; } }

  // ---------------------------------------------------------------- the site: what the gateway does
  function slots(S, od, dana) {
    var c = S.cal, out = [], start = new Date(od + 'T00:00:00'), limit = now() + c.days_ahead * 86400, soon = now() + c.notice_min * 60;
    for (var i = 0; i < dana; i++) {
      var d = new Date(start.getTime()); d.setDate(d.getDate() + i);
      var list = [];
      (c.hours[d.getDay()] || []).forEach(function (h) {
        for (var m = h[0]; m + c.slot_min <= h[1]; m += c.slot_min) {
          var x = new Date(d.getTime()); x.setHours(0, m, 0, 0); var t = Math.floor(x.getTime() / 1000);
          if (t < soon || t > limit) continue;
          var used = S.bookings.filter(function (b) { return b.slot === t; }).length;
          if (used < c.capacity) list.push({ t: t, time: String(Math.floor(m / 60)).padStart(2, '0') + ':' + String(m % 60).padStart(2, '0'), free: c.capacity - used });
        }
      });
      out.push({ date: ymd(d), slots: list });
    }
    return { ok: true, title: c.title, days_ahead: c.days_ahead, days: out };
  }
  function site(path, method, init, url) {
    var S = load(), m;
    if ((m = path.match(/_book\/([a-z0-9-]+)\/kod$/))) {
      var k = url.searchParams.get('k'), b = S.bookings.filter(function (x) { return x._code && norm(x._code) === norm(k); })[0];
      return b ? json({ ok: true, label: b.label, t: b.slot, past: b.slot < now() }) : json({ ok: false, error: 'Rezervacija sa tim kodom ne postoji.' }, 404);
    }
    if ((m = path.match(/_book\/([a-z0-9-]+)\/otkazi$/))) {
      var kk = body(init).k, i = -1;
      S.bookings.forEach(function (x, j) { if (x._code && norm(x._code) === norm(kk)) i = j; });
      if (i < 0) return json({ ok: false, error: 'Rezervacija sa tim kodom ne postoji.' }, 404);
      var gone = S.bookings.splice(i, 1)[0];
      S.msgs.push({ id: id(), site: SITE, form: 'rezervacija', page: BASE + 'zakazi.html', time: now(), fields: f({ ime: gone.name, termin: gone.label, otkazano: 'posetilac je otkazao termin' }), read: false });
      save(S); return json({ ok: true });
    }
    if ((m = path.match(/_book\/([a-z0-9-]+)$/))) {
      if (method === 'GET') return json(slots(S, url.searchParams.get('od') || ymd(new Date()), Math.min(31, parseInt(url.searchParams.get('dana'), 10) || 14)));
      var v = body(init);
      if (v._gotcha) return json({ ok: true, code: code(), label: '' });
      var free = slots(S, ymd(new Date(v.t * 1000)), 1).days[0].slots.some(function (s) { return s.t === v.t; });
      if (!free) return json({ ok: false, error: 'Termin je u međuvremenu zauzet. Izaberi drugi.' }, 409);
      var c = code(), bid = id();
      S.bookings.push({ id: bid, cal: 'termini', slot: v.t, label: label(v.t), name: v.ime || '', phone: v.telefon || '', email: v.email || '', note: v.napomena || '', code: 'demo-' + norm(c), _code: c, received: now() });
      S.msgs.push({ id: bid, site: SITE, form: 'rezervacija', page: BASE + 'zakazi.html', time: now(), fields: f({ ime: v.ime || '', telefon: v.telefon || '', email: v.email || '', napomena: v.napomena || '', termin: label(v.t) }), booking: { cal: 'termini', slot: v.t, label: label(v.t), code: 'demo' }, read: false });
      save(S); return json({ ok: true, code: c, label: label(v.t) });
    }
    if (/\/_status$/.test(path)) {
      var o = S.orders[norm(url.searchParams.get('k'))];
      if (!o) return json({ ok: false, error: 'Porudžbina sa tim kodom ne postoji. Proveri kod.' }, 404);
      var st = { primljeno: 'Primljeno', 'u-pripremi': 'U pripremi', spremno: 'Spremno za preuzimanje', poslato: 'Poslato', isporuceno: 'Isporučeno', otkazano: 'Otkazano' };
      return json({ ok: true, status: o.status, label: st[o.status] || o.status, note: o.note, updated: o.updated, created: o.created });
    }
    if ((m = path.match(/_forms\/([a-z0-9_-]+)$/)) && method === 'POST') {
      var d = body(init); if (d._gotcha) return json({ ok: true, status: 'primljeno' });
      var fields = {}; Object.keys(d).forEach(function (k) { if (k[0] !== '_') fields[k] = [String(d[k])]; });
      var msg = { id: id(), site: SITE, form: m[1], page: location.pathname, time: now(), fields: fields, read: false };
      var res = { ok: true, status: 'primljeno' };
      if (S.biz.track.indexOf(m[1]) >= 0) {
        var oc = code(); S.orders[norm(oc)] = { status: 'primljeno', note: '', created: now(), updated: now() };
        msg.order = { code: 'demo-' + norm(oc), status: 'primljeno', updated: now() }; msg._code = oc;
        res.code = oc; res.check = BASE + '_status?k=' + oc;
      }
      S.msgs.push(msg); save(S); return json(res);
    }
    if ((m = path.match(/_data\/([a-z0-9_-]+)$/))) {
      var col = S.colls.filter(function (x) { return x.name === m[1]; })[0];
      if (method === 'GET') {
        if (!col || col.mode === 'private') return json({ ok: false, error: 'nema' }, 404);
        return json((S.recs[col.name] || []).filter(function (r) { return !r.pending; }).map(function (r) { return r.data; }));
      }
      if (!col || col.mode === 'public') return json({ ok: false, error: 'U ovu kolekciju posetioci ne upisuju.' }, 403);
      var data = {}, dd = body(init); Object.keys(dd).forEach(function (k) { if (k[0] !== '_') data[k] = String(dd[k]).slice(0, 2000); });
      if (dd._gotcha) return json({ ok: true, status: 'primljeno' });
      var r = { id: id(), created: now(), updated: now(), data: data, new: true }; if (col.mode === 'moderated') r.pending = true;
      (S.recs[col.name] = S.recs[col.name] || []).push(r); save(S); return json({ ok: true, status: 'primljeno' });
    }
    return null;
  }

  // ---------------------------------------------------------------- the panel: what Moba does
  var STATES = [['primljeno', 'Primljeno', 'Received'], ['u-pripremi', 'U pripremi', 'Being prepared'], ['spremno', 'Spremno za preuzimanje', 'Ready for pickup'], ['poslato', 'Poslato', 'Sent'], ['isporuceno', 'Isporučeno', 'Delivered'], ['otkazano', 'Otkazano', 'Cancelled']]
    .map(function (x) { return { key: x[0], sr: x[1], en: x[2] }; });
  function siteURL() { return location.origin + BASE; }
  function unreadOf(S) { var u = 0, b = 0; S.msgs.forEach(function (m) { if (m.read || m.spam) return; if (m.booking) b++; else u++; }); return [u, b]; }
  function seoReport() {
    var I = function (c, l, n, v, sg) { var o = { code: c, level: l }; if (n) o.n = n; if (v) o.value = v; if (sg) o.suggest = sg; return o; }, og = I('og_auto', 'info');
    var pg = function (p, t, d, sc, kb, is) { is.push(og); return { path: p, title: t, desc: d, score: sc, kb: kb, issues: is }; };
    var pages = [
      pg('akcija.html', 'Venci · Latica', 'Venci za praznike.', 64, 2310, [I('title_short', 'preporuka', 14, '', 'Novogodišnji i božićni venci | Latica cvećara, Dorćol'), I('desc_short', 'preporuka', 18, 'Venci za praznike.', 'Venci od jele, cimeta i suvih narandži, vezani na grani vrbe. Porudžbine do 14. januara, dostava po Beogradu.'), I('img_alt', 'preporuka', 1), I('heavy', 'preporuka', 2310), I('img_dims', 'preporuka', 1), I('img_lazy', 'info', 2)]),
      pg('kontakt.html', 'Kontakt · Latica cvećara', '', 69, 96, [I('desc_missing', 'vazno', 0, '', 'Latica cvećara, Cara Dušana 41, Dorćol, Beograd. Radimo od ponedeljka do subote 9–20, nedeljom 10–15. Pozovite ili pošaljite poruku.'), I('render_block', 'preporuka', 1), I('link_text', 'preporuka', 2)]),
      pg('zakazi.html', 'Venčanja: zakaži dogovor · Latica cvećara', 'Zakažite dogovor za venčanje.', 86, 120, [I('desc_short', 'preporuka', 29, 'Zakažite dogovor za venčanje.'), I('h1_many', 'preporuka', 2)]),
      pg('utisci.html', 'Utisci · Latica cvećara', 'Šta kažu kupci i mladenci o buketima Latice. Ostavite i vi utisak posle kupovine ili venčanja.', 98, 64, [I('head_skip', 'info')]),
      pg('index.html', 'Latica — cvećara | Beograd', 'Latica je cvećara na Dorćolu. Sezonski buketi, aranžmani za venčanja, radionica vezivanja i dostava istog dana.', 100, 880, []),
      pg('poruci.html', 'Poruči buket · Latica cvećara', 'Poruči buket za preuzimanje ili dostavu po Beogradu, prijavi se na radionicu ili opiši buket po želji.', 100, 140, [])];
    var sum = 0; pages.forEach(function (p) { sum += p.score; });
    return { score: Math.round(sum / pages.length), pages: pages, site: [I('favicon', 'info')],
      top: [I('desc_missing', 'vazno', 1), I('desc_short', 'preporuka', 2), I('h1_many', 'preporuka', 1), I('heavy', 'preporuka', 1), I('img_alt', 'preporuka', 1), I('img_dims', 'preporuka', 1), I('link_text', 'preporuka', 1), I('render_block', 'preporuka', 1), I('title_short', 'preporuka', 1)] };
  }
  function status(S) {
    var un = unreadOf(S), unread = un[0];
    var set = {}; for (var k in S.settings) set[k] = S.settings[k];
    set.name = 'latica-cvecara'; set.site_dir = 'C:\\Users\\Latica\\Documents\\Latica cvecara'; set.gateway = location.origin; set.mail = { enabled: true, host: 'smtp.primer.rs', pass_set: true, port: 587, to: 'cvecara@primer.rs', user: 'cvecara@primer.rs' };
    set.private = false; set.unpublished = false; set.last_backup = now() - 86400 * 4; set.access_link = null; set.domain = null; set.expire = 0; set.preview = null; set.scheduled = null; set.auto = {}; set.active_dir = false; set.replica_mb = 500; set.copy_goal = 3;
    var last = S.history[0];
    return { account: { exists: true, status: 'trial', state: 'ok', until: 1830297599, off_at: 1830729599, max_mb: 25, trial_days: 30, trial_mb: 25, trial_until: 1830297599, trial: true, contact: 'mobaweb.admin@gmail.com' },
      boot: 'demo', brand: { gateway: location.origin, managed: true, product: 'Moba', support: '' }, connected: true, download: '', download_setup: '', first: true, gateway: location.origin, installed: true,
      last_error: '', latest: '', local_gw: { ips: null, lan: false, url: '' }, log: ['demo: ovo je primer, izmene ostaju samo u ovom pregledaču'], os: 'windows',
      own: { files: last.files, kb: last.kb, version: last.v * 1e9 }, publish_warn: '', refused: false, replicas: [{ site: 'pekara-mrvica', kb: 1840 }, { site: 'frizer-ana', kb: 920 }], restart_err: '', restore_pending: false,
      settings: set, site: SITE, unread: unread, unread_book: un[1], url: siteURL(), version: window.MOBA_DEMO_VERSION || '' };
  }
  function colls(S) {
    return S.colls.map(function (c) { var rs = S.recs[c.name] || []; return { name: c.name, mode: c.mode, fields: c.fields, count: rs.length, pending: rs.filter(function (r) { return r.pending; }).length, new: rs.filter(function (r) { return r.new; }).length }; });
  }
  function bizOut(S) { return { biz: S.biz, states: STATES, status_url: siteURL() + '_status' }; }
  function bookingsOut(S) { return { bookings: S.bookings.map(function (b) { var o = {}; for (var k in b) if (k[0] !== '_') o[k] = b[k]; return o; }), cals: [S.cal] }; }

  function panel(path, method, init, url) {
    var S = load(), b = method === 'POST' ? body(init) : {}, m;
    switch (path) {
      case '/api/status': return json(status(S));
      case '/api/auth': return method === 'GET' ? json({ enabled: false }) : no();
      case '/api/sajtovi': return method === 'GET' ? json({ max: 5, sites: [{ site: SITE, name: 'latica-cvecara', url: siteURL(), online: true, current: true, first: true, dir: status(S).settings.site_dir }, { site: 'mrvica4demo2x9k', name: 'pekara-mrvica', url: siteURL(), online: true, current: false, first: false, dir: '' }] }) : no();
      case '/api/nalog': return method === 'GET' ? json({ confirmed: true, email: 'demo@mobaweb.rs', link: '', password: true, providers: null, reauth: false, sites: 1, url: location.origin + '/nalog/', via: null }) : no();
      case '/api/recovery': return method === 'GET' ? json({ created: now() - 86400 * 20, err: '', err_time: 0, mode: '', on: true, pending: false, sent: now() - 5400, sites: 1, size: 148000 }) : no();
      case '/api/stats':
        S.stats.version = S.history[0].v * 1e9;
        var tv = 0, tr = 0; S.stats.days.forEach(function (d) { tv += d.views; }); S.stats.refs.forEach(function (x) { tr += x.n; }); S.stats.direct = Math.max(0, tv - tr);
        return json(S.stats);
      case '/api/telefon': // a phone cannot be paired with the demo (the gateway would send it the demo's messages)
        if (method === 'POST') return no();
        return json({ phones: [] });
      case '/api/slike': // 0.22.0: the pictures of the demo site (adding one is not possible in the demo)
        if (method === 'POST') return no();
        return json({ photos: ['buket-bez-povoda', 'buket-bozurov', 'buket-kuhinjski', 'buket-mladin', 'buket-nedeljni', 'buket-reverni', 'buket-rodjendanski', 'buket-snop-lavande', 'buket-sto-gosti', 'buket-susena-vaza', 'buket-suvi-venac', 'buket-zahvalnica'].map(function (n) { return { path: 'img/' + n + '-sm.jpg', kb: 40 }; }) });
      case '/api/geocode': // the demo does not ask OpenStreetMap: the shop is an example, Dorćol is not
        return json({ found: true, lat: 44.8227, lng: 20.4628, name: 'Cara Dušana, Dorćol, Beograd', kind: 'road', exact: true });
      case '/api/gsc': // 0.27.0: the demo has no own domain and connects no Google account
        if (method === 'POST') return text(en() ? 'In the demo no Google account is connected.' : 'U demou se Google nalog ne povezuje.', 400);
        return json({ connected: false, google: true, domain: '' });
      case '/api/nadogradnja': return json({ state: 'najnovija', latest: window.MOBA_DEMO_VERSION || '', auto: true }); // 0.26.0
      case '/api/novosti': return realFetch('/novosti.json');
      case '/api/preusmerenja': // 0.25.0: redirects (kept in the demo's own storage, like the rest)
        var R = S.redirs || (S.redirs = { '/ponuda.html': '/akcija.html' });
        var PG = ['/', '/akcija.html', '/hvala.html', '/kako-radi.html', '/kontakt.html', '/poruci.html', '/status.html', '/utisci.html', '/zakazi.html'];
        if (method === 'POST') {
          var fr = String(b.from || '').trim().split('?')[0];
          if (!/^\/[^\s\\]/.test(fr) || fr.indexOf('//') === 0) return text(en() ? 'The old address must be a path on this site, e.g. /old-page.html' : 'Stara adresa mora biti putanja na ovom sajtu, npr. /stara-strana.html', 400);
          if (b.delete) delete R[fr];
          else {
            if (PG.indexOf(fr) >= 0) return text(en() ? 'A page with that address exists; only an address that does not exist can be redirected' : 'Stranica sa tom adresom postoji; preusmerava se samo adresa koje nema', 400);
            if (PG.indexOf(b.to) < 0) return text(en() ? 'Choose a page' : 'Izaberi stranicu', 400);
            if (Object.keys(R).length >= 200 && !R[fr]) return text(en() ? 'At most 200 redirects' : 'Najviše 200 preusmerenja', 400);
            R[fr] = b.to;
          }
          save(S);
        }
        return json({ list: Object.keys(R).sort().map(function (k) { return { from: k, to: R[k], active: true }; }), pages: PG, max: 200 });
      case '/api/seo':
        if (method === 'POST') {
          var bz = b.biz || {}, out = {};
          ['name', 'type', 'street', 'city', 'postal', 'phone', 'email', 'hours'].forEach(function (k) { out[k] = String(bz[k] || '').trim().slice(0, 200); });
          if (out.type && !/^[A-Za-z]{3,40}$/.test(out.type)) return text(en() ? 'Unknown kind of business.' : 'Nepoznata delatnost.', 400);
          if (!out.name && (out.street || out.city || out.phone || out.email || out.hours)) return text(en() ? 'Enter the business name.' : 'Upiši naziv firme.', 400);
          var la = Number(bz.lat) || 0, lo = Number(bz.lng) || 0;
          if ((la === 0) !== (lo === 0) || Math.abs(la) > 90 || Math.abs(lo) > 180) return text(en() ? 'The point on the map is not valid.' : 'Tačka na mapi nije ispravna.', 400);
          if (la) { out.lat = la; out.lng = lo; }
          S.seobiz = out; save(S); return json({ ok: true });
        }
        return json({ report: seoReport(), biz: S.seobiz || { name: 'Latica cvećara', type: 'Florist', street: 'Cara Dušana 41', city: 'Beograd', postal: '11000', phone: '+381 60 000 0000', email: '', hours: 'Mo-Sa 09:00-20:00, Su 10:00-15:00', lat: 44.8227, lng: 20.4628 }, base: siteURL().replace(/\/$/, '') });
      case '/api/history': return json({ current: String(S.history[0].v * 1e9), versions: S.history.map(function (h) { return { version: String(h.v * 1e9), time: h.v, files: h.files, kb: h.kb, first: h.first, change: h.change }; }) });
      case '/api/biz':
        if (method === 'POST') { ['track', 'words'].forEach(function (k) { if (b[k]) S.biz[k] = b[k].map(function (x) { return String(x).trim(); }).filter(Boolean); }); ['max_links', 'per_day'].forEach(function (k) { if (b[k] != null) S.biz[k] = b[k]; }); save(S); }
        return json(bizOut(S));
      case '/api/bookings':
        if (method === 'POST') {
          if (b.cal) S.cal = b.cal;
          else if (b.cancel) S.bookings = S.bookings.filter(function (x) { return x.id !== b.cancel; });
          else if (b.add) { var a = b.add; if (!a.t) return text('izaberi termin'); S.bookings.push({ id: id(), cal: a.cal, slot: a.t, label: label(a.t), name: a.name, phone: a.phone, email: a.email, note: a.note, code: 'demo', received: now(), owner: true }); }
          else return no();
          save(S);
        }
        return json(bookingsOut(S));
      case '/api/messages':
        if (method === 'POST') {
          var msg = S.msgs.filter(function (x) { return x.id === b.id; })[0];
          if (b.action === 'read_all') S.msgs.forEach(function (x) { x.read = true; });
          else if (b.action === 'delete') S.msgs = S.msgs.filter(function (x) { return x.id !== b.id; });
          else if (msg && b.action === 'status' && msg.order) { msg.order.status = b.status; msg.order.note = b.note || ''; msg.order.updated = now(); var o = S.orders[norm(msg._code)]; if (o) { o.status = b.status; o.note = b.note || ''; o.updated = now(); } }
          else if (msg && (b.action === 'spam' || b.action === 'not_spam')) msg.spam = b.action === 'spam';
          else if (b.action === 'read_bookings') S.msgs.forEach(function (x) { if (x.booking) x.read = true; });
          else if (msg && b.action === 'reply') {
            var to = '';
            Object.keys(msg.fields).sort().forEach(function (k) { var v = (msg.fields[k][0] || '').trim(); if (!to && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v)) to = v; });
            if (!to) return text('u poruci nema mejla na koji bi otišao odgovor');
            if (!String(b.text || '').trim()) return text('upiši odgovor');
            (msg.replies = msg.replies || []).push({ time: now(), to: to, text: String(b.text).trim() }); msg.read = true; save(S);
            return json({ ok: true, to: to + (en() ? ' (in the demo nothing is sent)' : ' (u demou se ništa ne šalje)') });
          }
          else if (msg) msg.read = true;
          save(S); return json({ ok: true });
        }
        var list = S.msgs.slice().sort(function (x, y) { return y.time - x.time; }).map(function (x) { var o = {}; for (var k in x) if (k[0] !== '_') o[k] = x[k]; return o; });
        var un2 = unreadOf(S);
        return json({ messages: list, unread: un2[0], unread_book: un2[1], mail_ready: true });
      case '/api/data':
        if (method === 'POST') {
          if (b.action === 'delete') { S.colls = S.colls.filter(function (c) { return c.name !== b.name; }); delete S.recs[b.name]; }
          else { var ex = S.colls.filter(function (c) { return c.name === b.name; })[0]; if (ex) { ex.mode = b.mode; ex.fields = b.fields; } else { if (!/^[a-z0-9_-]{1,40}$/.test(b.name || '')) return text('ime kolekcije: mala slova, cifre, crtica'); S.colls.push({ name: b.name, mode: b.mode, fields: b.fields || [] }); S.recs[b.name] = []; } }
          save(S); return json({ ok: true });
        }
        return json({ collections: colls(S) });
      case '/api/forms':
        if (method === 'GET') return json({ forms: S.forms });
        if (b.render) return realFetch(BASE + 'render', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(b.render) });
        if (b.save) { S.forms = S.forms.filter(function (x) { return x.name !== b.save.name; }); S.forms.push(b.save); save(S); return json({ form: b.save, forms: S.forms }); }
        if (b.delete) { S.forms = S.forms.filter(function (x) { return x.name !== b.delete; }); save(S); return json({ forms: S.forms }); }
        return no();
      case '/api/settings':
        if (method !== 'POST') return text('POST', 405);
        var okKeys = ['lang', 'tour_done', 'optimize_images', 'replicate', 'city', 'auto_publish'], bad = false;
        Object.keys(b).forEach(function (k) { if (okKeys.indexOf(k) < 0) bad = true; });
        if (bad) return no();
        Object.keys(b).forEach(function (k) { if (k !== 'lang') S.settings[k] = b[k]; }); save(S); return json({ ok: true });
      case '/api/cities': return realFetch(BASE + 'cities');
      case '/api/scan': return json({ scanned: true, forms: [], collections: colls(S).map(function (c) { return { name: c.name, mode: c.mode, fields: c.fields, shown: c.mode !== 'private', written: c.mode !== 'public', pages: ['index.html'] }; }) });
      case '/api/name': return json({ available: false, name: url.searchParams.get('name') || '', reason: en() ? NO_EN : NO });
    }
    if ((m = path.match(/^\/api\/data\/([a-z0-9_-]+)$/))) {
      var name = m[1]; var rs = S.recs[name];
      if (!rs) return text('nema te kolekcije', 404);
      if (method === 'POST') {
        if (b.action === 'save') { var r = rs.filter(function (x) { return x.id === b.id; })[0]; if (r) { r.data = b.data; r.updated = now(); } else rs.push({ id: id(), created: now(), updated: now(), data: b.data }); }
        else if (b.action === 'seen_all') rs.forEach(function (x) { x.new = false; });
        else if (b.action === 'approve') rs.forEach(function (x) { if (x.id === b.id) { x.pending = false; x.new = false; } });
        else if (b.action === 'delete') S.recs[name] = rs.filter(function (x) { return x.id !== b.id; });
        else rs.forEach(function (x) { if (x.id === b.id) x.new = false; });
        save(S); return json({ ok: true });
      }
      return json({ records: rs });
    }
    // everything else changes the site, the computer or the account: not in the demo
    if (method === 'POST') return no();
    return text(en() ? NO_EN : NO, 404);
  }

  // ---------------------------------------------------------------- fetch
  window.fetch = function (input, init) {
    var u, method = ((init && init.method) || (input && input.method) || 'GET').toUpperCase();
    try { u = new URL(typeof input === 'string' ? input : input.url, location.href); } catch (e) { return realFetch(input, init); }
    if (u.origin === location.origin) {
      var p = u.pathname, r = null;
      if (p.indexOf('/api/') === 0) r = panel(p, method, init, u);
      else if (p.indexOf(BASE) === 0 && /\/(_forms|_data|_book)\/|\/_status$/.test(p)) r = site(p, method, init, u);
      if (r) return r.then(function (x) { return x; });
    }
    return realFetch(input, init);
  };

  // ---------------------------------------------------------------- the bar at the bottom, and blocked links
  function bar() {
    var inPanel = location.pathname.indexOf(BASE + 'moba') === 0;
    var b = document.createElement('div');
    b.id = 'mobaDemoBar';
    b.setAttribute('role', 'note');
    var narrow = window.matchMedia && window.matchMedia('(max-width: 640px)').matches;
    if (!inPanel) siteGuide();
    // 0.20.1: on a phone the bar at the bottom covered too much; the strip at the
    // top (on the site and in the panel) already says it is a demo
    if (narrow) {
      if (inPanel) { top(true); var S0 = load(); if (!S0.phoneNoted) { S0.phoneNoted = true; save(S0); phoneNote(); } }
      return;
    }
    b.style.cssText = 'position:fixed;z-index:2147483000;display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;background:#16224a;color:#e6ecfb;box-shadow:0 12px 40px rgba(8,14,35,.35);font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;' +
      (narrow ? 'left:6px;right:6px;bottom:6px;gap:2px 12px;border-radius:10px;padding:6px 10px;font-size:12px;line-height:1.25' : 'left:12px;right:12px;bottom:12px;gap:8px 14px;border-radius:14px;padding:10px 16px;font-size:14px;line-height:1.4');
    var t = document.createElement('span');
    t.textContent = en() ? 'Moba demo: sample data; what you change or send stays in this browser only.' : 'Demo Mobe: podaci su primer, a sve što menjaš ili pošalješ ostaje samo u ovom pregledaču.';
    var links = document.createElement('span'); links.style.cssText = 'display:flex;gap:14px;flex-wrap:wrap;align-items:center';
    function a(txt, href, fn, target) { var x = document.createElement(href ? 'a' : 'button'); x.textContent = txt; if (href) x.href = href; if (target) x.target = target; x.style.cssText = 'color:#f0c35a;font-weight:600;background:none;border:0;padding:0;cursor:pointer;font:inherit;font-weight:600;text-decoration:underline'; if (fn) x.onclick = fn; links.appendChild(x); }
    if (inPanel) a(en() ? 'The site' : 'Sajt Latice', BASE, null, 'moba-demo-sajt'); else a(en() ? 'Open the demo Moba' : 'Otvori demo Mobu', BASE + 'moba/', null, 'moba-demo-panel');
    a(en() ? 'Start the demo over' : 'Vrati demo na početak', null, function () { if (confirm(en() ? 'Start the demo over? Your messages and changes here are deleted.' : 'Vratiti demo na početak? Tvoje poruke i izmene ovde se brišu.')) window.mobaDemoReset(); });
    a(en() ? 'Download Moba' : 'Preuzmi Mobu', '/pristup.html#preuzimanje');
    b.appendChild(t); b.appendChild(links);
    document.body.appendChild(b);
    document.body.style.paddingBottom = '86px';
    if (inPanel) top(false);
  }
  // 0.20.3: the site's short guide, on the first visit and from "Kako da probam?"
  var GKEY = 'moba-demo-vodic';
  function siteGuide() {
    document.querySelectorAll('[data-vodic]').forEach(function (a) { a.addEventListener('click', function (e) { e.preventDefault(); guide(); }); });
    var seen = false; try { seen = !!localStorage.getItem(GKEY); } catch (e) {}
    if (!seen) guide();
  }
  function guide() {
    try { localStorage.setItem(GKEY, '1'); } catch (e) {}
    if (document.getElementById('mobaDemoVodic')) return;
    var font = 'font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;';
    var o = document.createElement('div'); o.id = 'mobaDemoVodic';
    o.style.cssText = 'position:fixed;inset:0;z-index:2147483001;background:rgba(18,16,14,.55);display:flex;align-items:center;justify-content:center;padding:16px';
    var c = document.createElement('div'); c.setAttribute('role', 'dialog'); c.setAttribute('aria-modal', 'true'); c.setAttribute('aria-labelledby', 'mobaDemoVodicH');
    c.style.cssText = font + 'background:#fff;color:#12100E;border-radius:14px;padding:22px 22px 18px;max-width:420px;width:100%;font-size:15px;line-height:1.5;box-shadow:0 24px 70px rgba(0,0,0,.35)';
    function el(t, txt, css) { var x = document.createElement(t); if (txt != null) x.textContent = txt; if (css) x.style.cssText = css; return x; }
    var h = el('b', en() ? 'Try it in a minute' : 'Probaj za minut', 'display:block;font-size:19px;margin-bottom:10px'); h.id = 'mobaDemoVodicH';
    c.appendChild(h);
    var ol = el('ol', null, 'margin:0 0 12px;padding-left:22px');
    (en() ? ['Order a bouquet. After sending you get a code.', 'Open the demo Moba: your order is in Messages. Change its status.', 'Come back and check the code on “Gde je moj buket?”.']
      : ['Poruči buket. Posle slanja dobijaš kod.', 'Otvori demo Mobu: tvoja porudžbina je u Porukama. Promeni joj status.', 'Vrati se ovde i proveri kod na „Gde je moj buket?“.'])
      .forEach(function (t) { ol.appendChild(el('li', t, 'margin-bottom:6px')); });
    c.appendChild(ol);
    c.appendChild(el('p', en() ? 'Also try a booking, the workshop and a review (you approve it in Moba). Everything stays in this browser.' : 'Probaj i zakazivanje, radionicu i utisak (odobravaš ga u Mobi). Sve ostaje u ovom pregledaču.', 'margin:0 0 16px;color:#4A453E;font-size:14px'));
    var row = el('div', null, 'display:flex;gap:10px;flex-wrap:wrap');
    var go = el('a', en() ? 'Order a bouquet' : 'Poruči buket', 'flex:1 1 140px;text-align:center;background:#1B3A2F;color:#fff;border-radius:8px;padding:11px 14px;font-weight:600;text-decoration:none');
    go.href = BASE + 'poruci.html';
    var cl = el('button', en() ? 'Just looking' : 'Samo razgledam', font + 'flex:1 1 120px;background:#fff;color:#1B3A2F;border:1.5px solid #1B3A2F;border-radius:8px;padding:10px 14px;font-weight:600;font-size:15px;cursor:pointer');
    function close() { o.remove(); document.removeEventListener('keydown', esc); }
    function esc(e) { if (e.key === 'Escape') close(); }
    cl.onclick = close; o.addEventListener('click', function (e) { if (e.target === o) close(); }); document.addEventListener('keydown', esc);
    row.appendChild(go); row.appendChild(cl); c.appendChild(row);
    o.appendChild(c); document.body.appendChild(o); go.focus();
  }
  // the demo Moba on a phone: once, when the demo starts from the sample
  function phoneNote() {
    var o = document.createElement('div');
    o.style.cssText = 'position:fixed;inset:0;z-index:2147483001;background:rgba(8,14,35,.55);display:flex;align-items:center;justify-content:center;padding:20px';
    var c = document.createElement('div');
    c.setAttribute('role', 'dialog'); c.setAttribute('aria-modal', 'true');
    c.style.cssText = 'background:#fff;color:#16224a;border-radius:16px;padding:20px 20px 16px;max-width:340px;font:15px/1.5 system-ui,-apple-system,Segoe UI,Roboto,sans-serif;box-shadow:0 20px 60px rgba(0,0,0,.35)';
    var h = document.createElement('b'); h.style.cssText = 'display:block;font-size:17px;margin-bottom:8px'; h.textContent = en() ? 'Moba is made for a computer' : 'Moba je napravljena za računar';
    var p = document.createElement('p'); p.style.margin = '0 0 14px';
    p.textContent = en() ? 'Moba runs on a Windows, macOS or Linux computer, so this demo is best viewed on a computer, where you see all its features. You can still look around here.' : 'Moba radi na računaru (Windows, macOS ili Linux), pa je ovaj demo najbolje pogledati na računaru, gde se vide sve njene mogućnosti. Ovde možeš da ga razgledaš i na telefonu.';
    var ok = document.createElement('button'); ok.textContent = en() ? 'Continue' : 'Nastavi';
    ok.style.cssText = 'background:#1f6fe5;color:#fff;border:0;border-radius:10px;padding:10px 18px;font:600 15px system-ui,-apple-system,Segoe UI,Roboto,sans-serif;cursor:pointer;width:100%';
    ok.onclick = function () { o.remove(); };
    c.appendChild(h); c.appendChild(p); c.appendChild(ok); o.appendChild(c); document.body.appendChild(o); ok.focus();
  }
  // in the panel also a strip at the top, above the panel's own bars
  function top(narrow) {
    var h = narrow ? 42 : 30, d = document.createElement('div'); // 0.20.3: taller on a phone, easier to tap
    d.id = 'mobaDemoTop';
    d.style.cssText = 'position:sticky;top:0;z-index:40;height:' + h + 'px;display:flex;align-items:center;justify-content:center;gap:14px;background:#f0c35a;color:#2f2118;font:600 ' + (narrow ? 15.5 : 13.5) + 'px/1 system-ui,-apple-system,Segoe UI,Roboto,sans-serif;margin:0 calc(50% - 50vw);padding:0 12px;white-space:nowrap;overflow:hidden';
    d.appendChild(document.createTextNode(narrow ? (en() ? 'Moba demo' : 'Demo Moba') : en() ? 'Demo Moba: the panel of the example flower shop Latica' : 'Demo Moba: panel cvećare Latica (primer)'));
    var l = document.createElement('a'); l.href = BASE; l.target = 'moba-demo-sajt'; l.textContent = en() ? 'Open the site' : 'Otvori sajt'; l.style.cssText = 'color:#2f2118;text-decoration:underline';
    d.appendChild(l);
    if (narrow) { // without the bottom bar: starting over is here
      var r = document.createElement('button'); r.type = 'button'; r.textContent = en() ? 'Start over' : 'Ispočetka';
      r.style.cssText = 'color:#2f2118;text-decoration:underline;background:none;border:0;padding:0;font:inherit;cursor:pointer';
      r.onclick = function () { if (confirm(en() ? 'Start the demo over? Your messages and changes here are deleted.' : 'Vratiti demo na početak? Tvoje poruke i izmene ovde se brišu.')) window.mobaDemoReset(); };
      d.appendChild(r);
    }
    var main = document.querySelector('main') || document.body;
    main.insertBefore(d, main.firstChild);
    var st = document.createElement('style');
    st.textContent = '.topbar{top:' + h + 'px!important}.sidenav{top:' + h + 'px!important;height:calc(100vh - ' + h + 'px)!important}section>.card{scroll-margin-top:' + (h + 80) + 'px}';
    document.head.appendChild(st);
  }
  document.addEventListener('click', function (e) {
    var a = e.target.closest && e.target.closest('a[href^="/api/"]');
    if (a) { e.preventDefault(); alert(en() ? NO_EN : NO); }
  }, true);
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', bar); else bar();
})();
