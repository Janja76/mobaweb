/* Latica — skript sajta. Dizajn i sezona su Latičini; forme, ponuda i utisci
   rade preko Mobe (_forms, _data, _status), bez servera i bez mejl programa.
   Tekst posetilaca se uvek upisuje kao tekst (textContent), nikad kao HTML. */

const $ = id => document.getElementById(id);
const el = (tag, cls, txt) => { const e = document.createElement(tag); if (cls) e.className = cls; if (txt != null) e.textContent = txt; return e; };
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
const esc = s => String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

/* ---------- nav ---------- */
const nav = $('nav'), burger = $('burger'), drawer = $('drawer');
if (!document.body.classList.contains('sub')) {
  addEventListener('scroll', () => nav.classList.toggle('is-stuck', scrollY > 30));
}
burger.addEventListener('click', () => {
  const open = drawer.classList.toggle('is-open');
  burger.classList.toggle('is-on', open);
  burger.setAttribute('aria-expanded', open);
  burger.setAttribute('aria-label', open ? 'Zatvori meni' : 'Otvori meni');
});
drawer.querySelectorAll('a').forEach(a => a.addEventListener('click', () => {
  drawer.classList.remove('is-open');
  burger.classList.remove('is-on');
  burger.setAttribute('aria-expanded', 'false');
}));
const here = location.pathname.split('/').pop() || 'index.html';
document.querySelectorAll('.nav__links a, .drawer a').forEach(a => {
  if (a.getAttribute('href') === here) a.setAttribute('aria-current', 'page');
});

/* ---------- hero latice ---------- */
const petalBox = $('petals');
if (petalBox && !reduced) {
  const colors = ['#C4788F', '#EBD3DA', '#B8893A', '#2E5748'];
  for (let i = 0; i < 18; i++) {
    const p = el('span', 'petal');
    p.style.background = colors[i % colors.length];
    p.style.left = Math.random() * 100 + '%';
    p.style.top = Math.random() * 100 + '%';
    p.dataset.sp = (.15 + Math.random() * .5).toFixed(2);
    p.dataset.rot = (Math.random() * 360).toFixed(0);
    petalBox.appendChild(p);
  }
  const petals = [...petalBox.children];
  let t = 0;
  (function loop() {
    t += 0.4;
    petals.forEach((p, i) => {
      const sp = +p.dataset.sp;
      const x = Math.sin((t + i * 30) / 40) * 24 * sp;
      const y = ((t * sp * 1.4) % 130) - 15;
      p.style.transform = `translate(${x}px, ${y}px) rotate(${+p.dataset.rot + t * sp}deg)`;
    });
    requestAnimationFrame(loop);
  })();
}

/* ---------- sezona ---------- */
const MESECI = ['januaru','februaru','martu','aprilu','maju','junu','julu','avgustu','septembru','oktobru','novembru','decembru'];
const SEZONA = {
  0:  [['Kukurek','Helleborus niger','basta','Jedino što kod nas stvarno cveta u januaru. Cveta kroz sneg.'],
       ['Amarilis','Hippeastrum','plastenik','Lukovica isterana u stakleniku. Jedna stabljika je ceo aranžman.'],
       ['Ciklama','Cyclamen persicum','plastenik','U saksiji, ne u vazi. Voli hladan prozor.'],
       ['Eukaliptus','Eucalyptus cinerea','uvoz','Nije cvet — zelenilo. Miriše i kad se osuši.']],
  1:  [['Visibaba','Galanthus nivalis','basta','Prva. Sitna i tiha, prodajemo je samo u busenu.'],
       ['Jaglika','Primula vulgaris','basta','Niska i tvrdoglava. Cveta i kad padne mraz.'],
       ['Mimoza','Acacia dealbata','uvoz','Stiže sa juga Jadrana. Kod nas ne raste — donosimo je.'],
       ['Zumbul','Hyacinthus orientalis','plastenik','Miris koji zauzme celu sobu. Dozirati.']],
  2:  [['Narcis','Narcissus','basta','Rezati odvojeno — sok smeta drugom cveću.'],
       ['Forzicija','Forsythia','basta','Grana bez lista, sva u žutom. Isteramo je i ranije.'],
       ['Ljubičica','Viola odorata','basta','Buket veličine šake. Za sto, ne za poklon.'],
       ['Krokus','Crocus vernus','basta','Otvara se na suncu, zatvara u senci. Pravi mali sat.']],
  3:  [['Lala','Tulipa','basta','Nastavlja da raste u vazi. Ostavi joj mesta.'],
       ['Cvet trešnje','Prunus serrulata','basta','Grana koja procveta u vazi za dva dana.'],
       ['Perunika','Iris germanica','basta','Kraj aprila. Otvara se jedan po jedan pupoljak.'],
       ['Ranunkulus','Ranunculus asiaticus','plastenik','Sto latica po cvetu. Naš omiljeni — ali nije sa polja.']],
  4:  [['Bagremov cvet','Robinia pseudoacacia','basta','Miriše na maj. Traje tri dana i ne izvinjava se.'],
       ['Jorgovan','Syringa vulgaris','basta','Traje kratko. Zato i vredi.'],
       ['Đurđevak','Convallaria majalis','basta','Prvi maj u buketu. Otud i ime praznika.'],
       ['Božur','Paeonia','basta','Stiže kao loptica, otvara se tri dana. Naručiti unapred.']],
  5:  [['Božur','Paeonia','basta','Vrhunac je početak juna. Onda ga nema do sledeće godine.'],
       ['Ruža iz bašte','Rosa','basta','Mekša i mirisnija od uvozne. Nema savršen oblik.'],
       ['Lavanda','Lavandula angustifolia','basta','Sveža ili suva — radi u oba pravca.'],
       ['Hortenzija','Hydrangea macrophylla','basta','Pije mnogo vode. Menjati je svaki dan.']],
  6:  [['Suncokret','Helianthus annuus','basta','Za one koji ne vole ceremoniju.'],
       ['Slez','Alcea rosea','basta','Visoka stabljika iz bašte. Za podne vaze.'],
       ['Ljiljan','Lilium regale','basta','Skinemo prašnike — inače ofarbaju sve.'],
       ['Kadifica','Tagetes','basta','Boja koja u julu ne izgleda preterano.']],
  7:  [['Dalija','Dahlia','basta','Svaki cvet drugačiji. Avgust joj pripada.'],
       ['Gladiola','Gladiolus','basta','Otvara se odozdo naviše. Nedelju dana predstave.'],
       ['Ehinacea','Echinacea purpurea','basta','Ostaje lepa i kad se osuši.'],
       ['Cinija','Zinnia elegans','basta','Boje bez izvinjenja.']],
  8:  [['Dalija','Dahlia','basta','Poslednje i najkrupnije. Sezona ide do prvog mraza.'],
       ['Astra','Aster amellus','basta','Sitna, ljubičasta, izdržljiva.'],
       ['Sedum','Hylotelephium spectabile','basta','Cigla-roze. Menja boju dok stoji u vazi.'],
       ['Šaš','Miscanthus sinensis','basta','Metlica, ne cvet. Tekstura koja nosi jesenji buket.']],
  9:  [['Hrizantema','Chrysanthemum','basta','Zaslužuje bolje od reputacije koju ima.'],
       ['Šipurak','Rosa canina','basta','Nije cvet — crvene bobice. Cvetao je u junu.'],
       ['Fizalis','Physalis alkekengi','basta','Narandžasti lampioni. Plod, ne cvet. Suši se sam.'],
       ['Bukovo lišće','Fagus sylvatica','suvo','Bakarno, glicerinisano, traje godinu dana.']],
  10: [['Hrizantema','Chrysanthemum','basta','Drži do prvog ozbiljnog mraza. Onda je gotovo.'],
       ['Kalina','Ligustrum vulgare','basta','Crne bobice na goloj grani. Grafika, ne cveće.'],
       ['Amarilis','Hippeastrum','plastenik','Vraća se za zimu. Krupno i mirno.'],
       ['Pamuk','Gossypium','suvo','Suva grana, meka tačka. Bez vode.']],
  11: [['Božikovina','Ilex aquifolium','basta','Bobice, ne cvet. Bode — nosi rukavice dok je vezuješ.'],
       ['Imela','Viscum album','basta','Prodajemo bez objašnjenja.'],
       ['Zvezda Betlema','Euphorbia pulcherrima','plastenik','Ne zalivati previše. Ostalo se snađe.'],
       ['Jela i cimet','Abies nordmanniana','suvo','Venac koji miriše na kuću u decembru.']]
};
const POREKLO = {
  basta:     ['iz bašte',      'Otvoreno, iz Srbije. Bere se u sezoni i traje koliko traje.'],
  plastenik: ['iz plastenika', 'Domaći uzgoj pod staklom. Isterano van svog meseca.'],
  uvoz:      ['uvoz',          'Holandska berza ili Jadran. Ne raste kod nas u ovo doba.'],
  suvo:      ['suvo',          'Sušeno ili glicerinisano. Ne cveta — stoji.']
};
const wheel = document.querySelector('.wheel');
if (wheel) {
  const specBox = $('specimens'), mesecNaziv = $('mesecNaziv');
  const renderSezona = m => {
    mesecNaziv.textContent = MESECI[m];
    specBox.innerHTML = SEZONA[m].map(([ime, lat, por, note], i) => `
      <article class="spec spec--${por}" style="animation-delay:${i * .07}s">
        <div class="spec__top">
          <p class="spec__no">${String(m + 1).padStart(2, '0')}.${String(i + 1).padStart(2, '0')}</p>
          <span class="spec__por" title="${POREKLO[por][1]}">${POREKLO[por][0]}</span>
        </div>
        <div class="spec__stem"></div>
        <h3>${ime}</h3>
        <p class="spec__lat">${lat}</p>
        <p class="spec__note">${note}</p>
      </article>`).join('');
    wheel.querySelectorAll('button').forEach(b => b.setAttribute('aria-selected', +b.dataset.m === m));
  };
  wheel.addEventListener('click', e => { const b = e.target.closest('button'); if (b) renderSezona(+b.dataset.m); });
  renderSezona(new Date().getMonth());
}

/* ---------- buketi: ugrađena lista + izmene iz Mobe (Podaci → buketi) ---------- */
// BUKETI dolazi iz js/buketi.js. Ako vlasnik u Mobi promeni cenu, opis ili
// stavi „ima: ne“, sajt to pokaže za par sekundi, bez nove objave.
const nema = v => /^(ne|no|nema|false|0)$/i.test(String(v || '').trim());
let ponuda = BUKETI.map(b => Object.assign({}, b));
function izMobe(items) {
  const byId = {};
  ponuda.forEach(b => { byId[b.img] = b; });
  const out = [];
  items.forEach(it => {
    const id = String(it.sifra || '').trim();
    const b = byId[id] || { img: '', f: 'svakodnevno', t: 'novo', alt: '' };
    if (it.naziv) b.n = String(it.naziv);
    if (it.cena) b.p = /din/.test(it.cena) ? String(it.cena) : (+String(it.cena).replace(/\D/g, '')).toLocaleString('sr-RS') + ' din';
    if (it.opis) b.d = String(it.opis);
    if (it.kategorija && KAT[it.kategorija]) b.f = it.kategorija;
    b.nema = nema(it.ima);
    if (b.n) out.push(b);
  });
  return out;
}

function vis(b, i) {
  if (!b.img) return `<svg viewBox="0 0 32 32" width="64" height="64" aria-hidden="true"><g fill="none" stroke="currentColor" stroke-width="1.2"><path d="M16 30V13"/><path d="M16 17c-4 0-7-2-8-6 4-1 7 1 8 6z"/><path d="M16 17c4 0 7-2 8-6-4-1-7 1-8 6z"/><ellipse cx="16" cy="8" rx="3.4" ry="5.4"/></g></svg>`;
  const eager = i < 2;
  return `<picture>
      <source type="image/webp" srcset="img/${b.img}-sm.webp 400w, img/${b.img}.webp 800w"
        sizes="(max-width:760px) 92vw, (max-width:1180px) 44vw, 280px">
      <img src="img/${b.img}-sm.jpg" width="800" height="800" alt="${esc(b.alt)}"
        loading="${eager ? 'eager' : 'lazy'}" fetchpriority="${eager ? 'high' : 'auto'}" decoding="async">
    </picture>`;
}

const grid = $('grid'), filters = $('filters');
let filter = 'sve';
function renderBuketi() {
  if (!grid) return;
  const list = filter === 'sve' ? ponuda : ponuda.filter(b => b.f === filter);
  grid.innerHTML = list.map((b, i) => `
    <article class="card${b.nema ? ' card--nema' : ''}" style="animation-delay:${i * .05}s">
      <div class="card__vis${b.img ? '' : ' card__vis--prazno'}">
        <span class="card__tag">${esc(b.t)}</span>
        ${vis(b, i)}
      </div>
      <div class="card__b">
        <h3>${esc(b.n)}</h3>
        <p class="card__d">${esc(b.d || '')}</p>
        <div class="card__f">
          <span class="card__p">${esc(b.p || '')}</span>
          ${b.nema ? '<span class="card__none">trenutno nema</span>'
                   : `<a class="card__link" href="poruci.html?buket=${encodeURIComponent(b.img || b.n)}">Poruči <span aria-hidden="true">→</span></a>`}
        </div>
      </div>
    </article>`).join('');
}
if (filters) filters.addEventListener('click', e => {
  const c = e.target.closest('.chip');
  if (!c) return;
  filters.querySelectorAll('.chip').forEach(x => x.classList.toggle('is-on', x === c));
  filter = c.dataset.f;
  renderBuketi();
});
renderBuketi();

// ponuda iz Mobe: javna kolekcija „buketi“ (posetioci je samo čitaju)
const ponudaIzMobe = fetch('_data/buketi').then(r => { if (!r.ok) throw 0; return r.json(); }).then(items => {
  if (!Array.isArray(items) || !items.length) return false;
  ponuda = izMobe(items);
  renderBuketi();
  const n = $('ponudaIzvor'); if (n) n.hidden = false;
  return true;
}).catch(() => false); // ugrađena lista ostaje

/* ---------- slanje formi preko Mobe ---------- */
function say(box, ok, text) {
  box.className = 'msg' + (ok ? '' : ' err');
  box.textContent = text;
  box.hidden = false;
}
function send(url, data) {
  return fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' }, body: JSON.stringify(data) })
    .then(r => r.json().catch(() => ({ ok: r.ok })));
}
function showCode(box, code) {
  box.appendChild(el('br'));
  box.appendChild(document.createTextNode('Kod porudžbine: '));
  box.appendChild(el('span', 'code', code));
  box.appendChild(el('br'));
  const a = el('a', '', 'Proveri gde je porudžbina');
  a.href = 'status.html?k=' + encodeURIComponent(code);
  box.appendChild(a);
  box.appendChild(document.createTextNode(' — sačuvaj kod, njime pratiš porudžbinu do isporuke.'));
}

// obične forme (kontakt, utisak): rade i bez JavaScript-a, ovo samo pokaže odgovor na stranici
document.querySelectorAll('form[data-ajax]').forEach(f => {
  const out = f.querySelector('.msg');
  f.addEventListener('submit', e => {
    e.preventDefault();
    const data = {};
    new FormData(f).forEach((v, k) => { data[k] = v; });
    const btn = f.querySelector('button[type=submit]');
    btn.disabled = true;
    send(f.getAttribute('action'), data).then(j => {
      btn.disabled = false;
      if (!j.ok) { say(out, false, j.error || 'Slanje nije uspelo. Pokušaj ponovo.'); return; }
      f.reset();
      say(out, true, f.dataset.ajax);
    }).catch(() => { btn.disabled = false; say(out, false, 'Nema veze sa sajtom. Pokušaj ponovo.'); });
  });
});

/* ---------- porudžbina / upit / radionica: jedna forma, tri odredišta ---------- */
const form = $('form');
if (form) {
  const note = $('formNote'), buketSel = $('buket'), pick = $('pick');
  const blk = { buket: $('buketBlok'), drugo: $('custom'), radionica: $('radBlok') };
  const range = $('range'), rangeOut = $('rangeOut'), poruka = $('poruka'), porukaLbl = $('porukaLbl');
  const termin = $('termin'), nacin = $('nacin'), adresaLbl = $('adresaLbl'), dan = $('dan');
  const CENA_RADIONICE = 2400;
  const nadji = id => ponuda.find(b => b.img === id);
  const mode = () => { const v = buketSel.value; return v === 'drugo' || v === 'radionica' ? v : v ? 'buket' : ''; };

  const normTel = s => (s || '').replace(/[\s\-().]/g, '');
  function validTel(s) {
    let t = normTel(s);
    if (!/^[+0-9]+$/.test(t)) return false;
    if (t.startsWith('+381')) t = '0' + t.slice(4);
    else if (t.startsWith('00381')) t = '0' + t.slice(5);
    else if (t.startsWith('381') && t.length > 9) t = '0' + t.slice(3);
    if (!/^0\d+$/.test(t)) return false;
    if (/^06[0-9]/.test(t)) return t.length >= 9 && t.length <= 11;
    if (/^0(1[0-9]|2[0-9]|3[0-9])/.test(t)) return t.length >= 9 && t.length <= 10;
    return false;
  }
  function greska(elm, msg) {
    const wrap = elm.closest('label') || elm.parentElement;
    wrap.classList.add('has-err');
    elm.setAttribute('aria-invalid', 'true');
    let e = wrap.querySelector('.err');
    if (!e) { e = el('span', 'err'); e.setAttribute('role', 'alert'); wrap.appendChild(e); }
    e.textContent = msg;
    return elm;
  }
  function ocisti(elm) {
    const wrap = elm.closest('label') || elm.parentElement;
    wrap.classList.remove('has-err');
    elm.removeAttribute('aria-invalid');
    const e = wrap.querySelector('.err'); if (e) e.remove();
  }
  function ocistiSve() {
    form.querySelectorAll('.has-err').forEach(w => w.classList.remove('has-err'));
    form.querySelectorAll('.err').forEach(e => e.remove());
    form.querySelectorAll('[aria-invalid]').forEach(e => e.removeAttribute('aria-invalid'));
    note.hidden = true;
  }

  const srDatum = d => d.toLocaleDateString('sr-Latn-RS', { day: 'numeric', month: 'long', year: 'numeric' });
  const iso = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  function sledecaSubota(od = new Date()) {
    const d = new Date(od.getFullYear(), od.getMonth(), od.getDate());
    d.setDate(d.getDate() + ((6 - d.getDay() + 7) % 7 || 7));
    return d;
  }
  // četiri naredne subote
  let d = sledecaSubota();
  const opts = [];
  for (let i = 0; i < 4; i++) {
    opts.push(`<option value="${srDatum(d)}">subota, ${srDatum(d)}${i === 0 ? ' — prva slobodna' : ''}</option>`);
    d = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 7);
  }
  termin.innerHTML = opts.join('');
  // isporuka najranije danas, najkasnije za dva meseca
  const danas = new Date();
  dan.min = iso(danas);
  dan.max = iso(new Date(danas.getFullYear(), danas.getMonth() + 2, danas.getDate()));
  if (!dan.value) dan.value = iso(new Date(danas.getFullYear(), danas.getMonth(), danas.getDate() + 1));

  function osvezi() {
    const m = mode(), b = m === 'buket' ? nadji(buketSel.selectedOptions[0].dataset.id) : null;
    pick.hidden = !b;
    if (b) {
      $('pickImg').src = b.img ? `img/${b.img}-sm.jpg` : 'ikonica.svg';
      $('pickImg').alt = b.alt || '';
      $('pickN').textContent = b.n;
      $('pickD').textContent = b.d || '';
      $('pickP').textContent = b.p || '';
    }
    Object.keys(blk).forEach(k => {
      blk[k].hidden = k !== m;
      blk[k].querySelectorAll('input,select').forEach(x => { x.disabled = k !== m; });
    });
    adresaLbl.hidden = nacin.value !== 'Dostava na adresu';
    porukaLbl.textContent = m === 'drugo' ? 'Opiši buket' : 'Napomena';
    poruka.placeholder = m === 'drugo' ? 'Boje, cveće koje voliš, veličina, kome je namenjeno, datum isporuke…'
      : m === 'radionica' ? 'Da li si već vezao buket, dolaziš li sa nekim…'
      : 'Izmene na buketu, sprat i interfon, kada je primalac kod kuće…';
    $('posalji').textContent = m === 'radionica' ? 'Prijavi se' : m === 'drugo' ? 'Pošalji upit' : 'Poruči buket';
  }
  function izaberi(v) {
    const o = [...buketSel.options].find(x => x.value === v || x.dataset.id === v);
    if (!o) return;
    buketSel.value = o.value;
    osvezi();
    buketSel.classList.add('is-flash');
    setTimeout(() => buketSel.classList.remove('is-flash'), 1200);
  }
  buketSel.addEventListener('change', () => { ocisti(buketSel); osvezi(); });
  nacin.addEventListener('change', osvezi);
  const setRange = () => { rangeOut.textContent = (+range.value).toLocaleString('sr-RS') + ' din'; };
  range.addEventListener('input', setRange);
  setRange();
  ['ime', 'telefon', 'poruka', 'adresa'].forEach(n => form[n].addEventListener('input', () => ocisti(form[n])));
  // buketi kojih trenutno nema (Mobi: ima = ne) se ne mogu poručiti
  ponudaIzMobe.then(() => {
    [...buketSel.options].forEach(o => {
      const b = o.dataset.id && nadji(o.dataset.id);
      if (o.dataset.id) { o.disabled = !b || !!b.nema; if (b) o.textContent = b.n + ' · ' + b.p + (b.nema ? ' (trenutno nema)' : ''); }
    });
    osvezi();
  });
  const q = new URLSearchParams(location.search);
  if (q.get('buket')) izaberi(q.get('buket'));
  else if (q.get('izbor')) izaberi(q.get('izbor'));
  osvezi();

  form.addEventListener('submit', e => {
    e.preventDefault();
    ocistiSve();
    const fd = new FormData(form), m = mode(), greske = [];
    const v = k => String(fd.get(k) || '').trim();
    if (!v('ime')) greske.push(greska(form.ime, 'Upiši ime.'));
    if (!v('telefon')) greske.push(greska(form.telefon, 'Upiši telefon.'));
    else if (!validTel(v('telefon'))) greske.push(greska(form.telefon, 'Proveri broj — npr. 064 123 4567 ili +381 64 123 4567.'));
    if (!m) greske.push(greska(buketSel, 'Izaberi buket, poseban buket ili radionicu.'));
    if (m === 'drugo' && !v('poruka')) greske.push(greska(poruka, 'Opiši ukratko kakav buket želiš.'));
    if (m === 'buket' && !v('dan')) greske.push(greska(dan, 'Izaberi dan.'));
    if (m === 'buket' && nacin.value === 'Dostava na adresu' && !v('adresa')) greske.push(greska(form.adresa, 'Upiši adresu za dostavu.'));
    if (greske.length) {
      say(note, false, greske.length === 1 ? 'Popravi označeno polje.' : `Popravi ${greske.length} označena polja.`);
      greske[0].focus();
      return;
    }
    // šta ide gde: buket je porudžbina sa kodom, poseban buket je upit,
    // a radionica je prijava u privatnu tabelu (Podaci → prijave)
    const base = { ime: v('ime'), telefon: normTel(v('telefon')), _gotcha: v('_gotcha') };
    let url, data, ok;
    if (m === 'buket') {
      url = '_forms/porudzbina';
      data = Object.assign(base, { email: v('email'), buket: buketSel.selectedOptions[0].textContent, dan: v('dan'), vreme: v('vreme'), preuzimanje: v('preuzimanje'), kartica: v('kartica'), poruka: v('poruka') });
      if (data.preuzimanje === 'Dostava na adresu') data.adresa = v('adresa');
      ok = 'Porudžbina je primljena. Javljamo se ako nešto treba da dogovorimo.';
    } else if (m === 'drugo') {
      url = '_forms/upit';
      data = Object.assign(base, { email: v('email'), prilika: v('prilika'), budzet: (+v('budzet')).toLocaleString('sr-RS') + ' din', poruka: v('poruka') });
      ok = 'Upit je poslat. Javljamo se telefonom sa predlogom i cenom.';
    } else {
      const n = +v('osoba') || 1;
      url = '_data/prijave';
      data = Object.assign(base, { termin: v('termin'), osoba: String(n), ukupno: (n * CENA_RADIONICE).toLocaleString('sr-RS') + ' din', napomena: v('poruka') });
      ok = 'Prijava je primljena. Dan pre radionice javljamo se porukom.';
    }
    const btn = $('posalji');
    btn.disabled = true;
    send(url, data).then(j => {
      btn.disabled = false;
      if (!j.ok) { say(note, false, j.error || 'Slanje nije uspelo. Pokušaj ponovo.'); return; }
      say(note, true, ok);
      if (j.code) showCode(note, j.code);
      form.poruka.value = '';
      form.kartica.value = '';
    }).catch(() => { btn.disabled = false; say(note, false, 'Nema veze sa sajtom. Pokušaj ponovo.'); });
  });
}

/* ---------- status porudžbine (kod) ---------- */
const st = $('statusForma');
if (st) {
  const out = $('statusOdgovor'), inp = st.querySelector('input[name=k]');
  const show = k => {
    fetch('_status?format=json&k=' + encodeURIComponent(k)).then(r => r.json().catch(() => ({}))).then(j => {
      if (j && j.status) {
        say(out, true, `Porudžbina ${k}: ${j.label || j.status}` + (j.note ? ` — ${j.note}` : ''));
      } else say(out, false, (j && j.error) || 'Porudžbina sa tim kodom nije pronađena. Proveri kod.');
    }).catch(() => say(out, false, 'Nema veze sa sajtom. Pokušaj ponovo.'));
  };
  st.addEventListener('submit', e => { e.preventDefault(); if (inp.value.trim()) show(inp.value.trim().toUpperCase()); });
  const k = new URLSearchParams(location.search).get('k');
  if (k) { inp.value = k; show(k); }
}

/* ---------- utisci: piše posetilac, odobrava vlasnik u Mobi ---------- */
const revs = $('utisci');
if (revs) {
  const max = +revs.dataset.max || 9;
  fetch('_data/recenzije').then(r => { if (!r.ok) throw 0; return r.json(); }).then(items => {
    if (!Array.isArray(items) || !items.length) return;
    revs.textContent = '';
    items.slice(-max).reverse().forEach(it => {
      const c = el('figure', 'rev');
      const n = Math.max(0, Math.min(5, parseInt(it.ocena, 10) || 0));
      if (n) c.appendChild(el('div', 'stars', '★★★★★'.slice(0, n) + '☆☆☆☆☆'.slice(0, 5 - n)));
      c.appendChild(el('p', '', it.tekst || ''));
      c.appendChild(el('b', '', it.ime || 'Gost'));
      revs.appendChild(c);
    });
  }).catch(() => {});
}

/* ---------- blago pojavljivanje sekcija ---------- */
if (!reduced && 'IntersectionObserver' in window) {
  const io = new IntersectionObserver(es => es.forEach(en => {
    if (en.isIntersecting) { en.target.style.opacity = 1; en.target.style.transform = 'none'; io.unobserve(en.target); }
  }), { threshold: .12 });
  document.querySelectorAll('.sec-head, .radionica__txt, .kontakt__side').forEach(x => {
    x.style.opacity = 0;
    x.style.transform = 'translateY(18px)';
    x.style.transition = 'opacity .7s ease, transform .7s ease';
    io.observe(x);
  });
}
