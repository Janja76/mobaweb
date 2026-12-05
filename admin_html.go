package main

// Operator's page: /_moba/admin
const adminHTML = `<!doctype html><html lang="sr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>Moba kapija: upravljanje</title><link rel="icon" href="/_moba/favicon.ico">
<style>
:root{--bg:#f4f5fb;--card:#fff;--ink:#17162e;--ink2:#4b4a66;--muted:#7b7a94;--line:#e4e6f1;--side:#16152f;--side2:#232148;--acc:#4b3fd1;--acc-soft:#ecebfd;--ok:#1f7a4a;--warn:#b25e00;--bad:#b3261e;--series:#2a78d6;--series-soft:#e3eefb;--grid:#eceef6}
*{box-sizing:border-box}[hidden]{display:none!important}
html,body{height:100%}
@font-face{font-family:"Inter";src:url(/_moba/fonts/inter-latin-wght-normal.woff2) format("woff2");font-weight:100 900;font-display:swap;unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}@font-face{font-family:"Inter";src:url(/_moba/fonts/inter-latin-ext-wght-normal.woff2) format("woff2");font-weight:100 900;font-display:swap;unicode-range:U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF}@font-face{font-family:"Inter";src:url(/_moba/fonts/inter-latin-wght-italic.woff2) format("woff2");font-weight:100 900;font-style:italic;font-display:swap;unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.5 "Inter",system-ui,-apple-system,"Segoe UI",sans-serif}
h1{font-size:22px;margin:0;letter-spacing:-.01em}h2{font-size:15px;margin:0;font-weight:650}
.muted{color:var(--muted)}.err{color:var(--bad)}
.row{display:flex;gap:10px;align-items:center;flex-wrap:wrap}
input,select{font:inherit;padding:8px 11px;border:1px solid var(--line);border-radius:10px;background:#fff;color:var(--ink)}
input:focus-visible,select:focus-visible,button:focus-visible{outline:2px solid var(--acc);outline-offset:2px}
input[type=number]{width:90px}input[type=checkbox]{width:auto;accent-color:var(--acc)}
button{font:inherit;font-weight:600;border:0;border-radius:10px;padding:9px 16px;background:var(--acc);color:#fff;cursor:pointer}
button.g{background:#fff;color:var(--acc);box-shadow:inset 0 0 0 1px #cfcdf3}button.d{background:#fff;color:var(--bad);box-shadow:inset 0 0 0 1px #efc9c6}
button.s{padding:5px 11px;font-size:13px;border-radius:8px}

.shell{display:grid;grid-template-columns:232px minmax(0,1fr);min-height:100%}
.side{background:var(--side);color:#fff;padding:22px 14px;display:flex;flex-direction:column;gap:4px;position:sticky;top:0;height:100vh}
.brand{display:flex;align-items:center;gap:10px;padding:2px 8px 20px;font-weight:700;font-size:17px}.brand .wm{font-style:italic;font-weight:800;letter-spacing:-.02em}
.brand i{width:30px;height:30px;border-radius:9px;background:linear-gradient(140deg,#7c6cf5,#4b3fd1);display:grid;place-items:center;font-style:normal;font-size:15px}
.side nav{display:flex;flex-direction:column;gap:4px}
.side nav button{display:flex;align-items:center;gap:10px;justify-content:flex-start;background:none;color:#b9b7d6;font-weight:550;padding:10px 12px;text-align:left}
.side nav button svg{width:18px;height:18px;flex:none}
.side nav button:hover{background:var(--side2);color:#fff}
.side nav button.on{background:var(--acc);color:#fff}
.side nav .cnt{margin-left:auto;background:#fff;color:var(--side);border-radius:99px;font-size:12px;padding:0 7px;font-weight:700}
.side .foot{margin-top:auto;padding:12px 8px 0;font-size:12.5px;color:#9a98bb;border-top:1px solid #2c2a55;word-break:break-all}
.side .foot button{margin-top:10px;width:100%;background:var(--side2);color:#fff}
.main{padding:26px 30px 60px;min-width:0}
.top{display:flex;align-items:center;gap:14px;margin-bottom:20px;flex-wrap:wrap}.top .sp{margin-left:auto}
.live{display:inline-flex;align-items:center;gap:6px;font-size:13px;color:var(--muted)}.live i{width:8px;height:8px;border-radius:50%;background:#2fa866}

#hlCard header{margin-bottom:0}#hlBody{margin-top:14px}.hl{display:grid;grid-template-columns:18px minmax(150px,230px) 1fr auto;gap:4px 12px;align-items:baseline;padding:9px 0;border-top:1px solid var(--line);font-size:14px}.hl:first-child{border-top:0}.hl .d{width:10px;height:10px;border-radius:50%;display:inline-block;transform:translateY(1px)}.hl .d.ok{background:var(--ok)}.hl .d.warn{background:#e19a2b}.hl .d.bad{background:var(--bad)}.hl b{font-weight:600}.hl .t{color:var(--ink2)}.hl .a{color:var(--muted);font-size:12.5px;white-space:nowrap}.hl ul{grid-column:2/-1;margin:4px 0 0;padding-left:18px;color:var(--ink2);font-size:13px}.hl.bad .t{color:var(--bad)}@media(max-width:700px){.hl{grid-template-columns:18px 1fr}.hl .t,.hl .a,.hl ul{grid-column:2}}
.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:18px 20px;box-shadow:0 1px 2px rgba(23,22,46,.04)}
.card>header{display:flex;align-items:baseline;gap:10px;margin-bottom:14px;flex-wrap:wrap}.card>header .sub{font-size:13px;color:var(--muted)}.card>header .sp{margin-left:auto}
.kpis{display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:14px;margin-bottom:14px}
.kpi{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:16px 18px;display:flex;gap:12px;align-items:center}
.kpi .ic{width:40px;height:40px;border-radius:12px;background:var(--acc-soft);color:var(--acc);display:grid;place-items:center;flex:none}
.kpi .ic svg{width:20px;height:20px}
.kpi.att .ic{background:#fff1dc;color:var(--warn)}
.kpi b{display:block;font-size:24px;line-height:1.15;letter-spacing:-.02em;font-variant-numeric:tabular-nums}.kpi span{font-size:13px;color:var(--muted)}
.grid{display:grid;grid-template-columns:minmax(0,2fr) minmax(0,1fr);gap:14px;margin-bottom:14px}
.grid.even{grid-template-columns:minmax(0,1fr) minmax(0,1fr)}

.plot{position:relative}.plot svg{display:block;width:100%;height:240px;overflow:visible}
.plot text{font-size:11.5px;fill:var(--muted);font-variant-numeric:tabular-nums}
.tip{position:absolute;pointer-events:none;background:var(--ink);color:#fff;font-size:12.5px;padding:6px 9px;border-radius:8px;white-space:nowrap;transform:translate(-50%,-100%);margin-top:-12px}
details.tv{margin-top:8px;font-size:13px}details.tv summary{cursor:pointer;color:var(--muted)}
details.tv table{margin-top:8px}details.tv td,details.tv th{padding:4px 8px;font-size:13px}
.bars{display:grid;grid-template-columns:max-content minmax(0,1fr) max-content;gap:9px 12px;align-items:center;font-size:14px}
.bars .lab{color:var(--ink2);max-width:170px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.bars .trk{height:12px;border-radius:4px;background:var(--grid)}.bars .trk i{display:block;height:100%;border-radius:0 4px 4px 0;background:var(--series);min-width:2px}
.bars .trk i.z{background:none;min-width:0}
.bars .val{font-variant-numeric:tabular-nums;font-weight:600;text-align:right}
.msg{border-top:1px solid var(--line);padding:14px 0}.msg:first-child{border-top:0;padding-top:0}.msg.new .who{font-weight:700}.msg .hd{display:flex;gap:10px;align-items:center;flex-wrap:wrap}.msg .hd .sp{margin-left:auto}.msg p{margin:8px 0 0;white-space:pre-wrap;overflow-wrap:anywhere;color:var(--ink2)}.msg .ct{font-size:14px;color:var(--ink2);overflow-wrap:anywhere}
.empty{color:var(--muted);font-size:14px;padding:18px 0}
.due{list-style:none;margin:0;padding:0}.due li{display:flex;flex-wrap:wrap;gap:4px 10px;align-items:center;padding:9px 0;border-top:1px solid var(--line);font-size:14px}.due li:first-child{border-top:0}
.due .when{margin-left:auto;color:var(--muted);text-align:right}.due li>span:first-child{overflow-wrap:anywhere}

table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:11px 8px;border-top:1px solid var(--line);vertical-align:top;font-size:14px}
th{color:var(--muted);font-weight:600;border-top:0;font-size:13px}td.act{white-space:nowrap;text-align:right}td.act button,td.act select{margin-left:4px}td.act select{padding:4px 8px;font-size:13px;border-radius:8px}
td.num{font-variant-numeric:tabular-nums}
.id{font:12px ui-monospace,Consolas,monospace;color:var(--muted)}
.b{display:inline-block;white-space:nowrap;border-radius:99px;padding:2px 10px;font-size:12px;font-weight:600}
.b.ok{background:#e3f4ea;color:var(--ok)}.b.trial{background:var(--acc-soft);color:var(--acc)}.b.grace{background:#fff1dc;color:var(--warn)}
.b.suspended,.b.blocked{background:#fde7e5;color:var(--bad)}.b.pending{background:#eceef5;color:var(--ink2)}
.dot{width:8px;height:8px;border-radius:50%;display:inline-block;background:#c5c7d6;margin-right:6px}.dot.on{background:#2fa866}
tr.edit td{background:#fafaff}
.pol label{display:flex;gap:8px;align-items:center}.pol .f{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:14px 22px}
.pol .f label{justify-content:space-between;border-bottom:1px solid var(--line);padding-bottom:12px}
@media (max-width:1100px){.kpis{grid-template-columns:repeat(3,minmax(0,1fr))}.grid,.grid.even{grid-template-columns:minmax(0,1fr)}}
@media (max-width:760px){.shell{grid-template-columns:minmax(0,1fr)}.side{position:static;height:auto;padding:12px}.brand{padding-bottom:10px}.side nav{flex-direction:row;overflow-x:auto}.side nav button{white-space:nowrap}.side .foot{display:flex;align-items:center;gap:10px;border-top:0;padding-top:8px}.side .foot button{width:auto;margin:0 0 0 auto}.main{padding:18px 14px 50px}.kpis{grid-template-columns:repeat(2,minmax(0,1fr))}}
.mark{width:34px;height:34px;flex:none}.mk-n{animation:mkn 2.5s ease-in-out infinite;transform-box:fill-box;transform-origin:center}.mk-run{animation:mkr 5s linear infinite}@keyframes mkn{0%,70%,100%{opacity:.75;transform:scale(1)}35%{opacity:1;transform:scale(1.25)}}@keyframes mkr{to{stroke-dashoffset:-60}}@media (prefers-reduced-motion:reduce){.mk-run{display:none}.mk-n,.mk-run{animation:none}}
dialog.mdl{border:0;border-radius:16px;padding:22px 24px 18px;max-width:min(440px,calc(100vw - 32px));color:var(--ink);background:#fff;box-shadow:0 20px 60px rgba(23,22,46,.3);font:inherit}
dialog.mdl::backdrop{background:rgba(23,22,46,.5)}
dialog.mdl p{margin:0 0 16px;white-space:pre-line;line-height:1.5}
dialog.mdl input{width:100%;box-sizing:border-box;margin-bottom:16px}
dialog.mdl .mdl-row{display:flex;gap:10px;justify-content:flex-end}
</style></head><body>

<div id="login" class="card" style="max-width:440px;margin:90px auto" hidden>
 <h1 style="margin-bottom:6px">Upravljanje kapijom</h1>
 <p class="muted">Upiši ključ za upravljanje. Na serveru ga prikazuje komanda<br><code>sudo cat /var/lib/moba/admin.key</code></p>
 <div class="row"><input type="password" id="key" placeholder="Ključ" style="flex:1" autocomplete="current-password"><button id="go">Prijavi se</button></div>
 <div class="row" id="codeRow" hidden style="margin-top:10px"><input type="text" id="code" inputmode="numeric" autocomplete="one-time-code" placeholder="Kod iz aplikacije ili rezervni kod" style="flex:1"></div>
 <div class="err" id="lerr" style="margin-top:8px"></div>
</div>

<div id="app" class="shell" hidden>
<aside class="side">
 <div class="brand"><svg class="mark" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="15.6" fill="#232148"/><path d="M16,16L16.00,5.80M16,16L25.70,12.85M16,16L22.00,24.25M16,16L10.00,24.25M16,16L6.30,12.85M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#6fa0f0" stroke-width="1.4" stroke-linejoin="round"/><path class="mk-run" d="M16.00,5.80L25.70,12.85L22.00,24.25L10.00,24.25L6.30,12.85Z" fill="none" stroke="#fff" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="7 53" pathLength="60"/><circle class="mk-n" style="animation-delay:0.0s" cx="16.00" cy="5.80" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:0.5s" cx="25.70" cy="12.85" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.0s" cx="22.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:1.5s" cx="10.00" cy="24.25" r="2.7" fill="#9fc6ff"/><circle class="mk-n" style="animation-delay:2.0s" cx="6.30" cy="12.85" r="2.7" fill="#9fc6ff"/><circle cx="16" cy="16" r="4.6" fill="#fff"/><circle cx="16" cy="16" r="2.9" fill="#1f6fe5"/></svg><span><span class="wm">Moba</span> kapija</span></div>
 <nav id="nav">
  <button data-v="home" class="on"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/></svg>Pregled</button>
  <button data-v="sites"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.8 3 2.8 15 0 18M12 3c-2.8 3-2.8 15 0 18"/></svg>Sajtovi<span class="cnt" id="navAtt" hidden></span></button>
  <button data-v="users"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c.8-3.6 3.4-5.5 6.5-5.5s5.7 1.9 6.5 5.5"/><path d="M16 4.6a3.5 3.5 0 0 1 0 6.8M18.5 14.8c1.6.8 2.6 2.5 3 5.2"/></svg>Nalozi</button>
  <button data-v="rules"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0"/><circle cx="16" cy="6" r="2"/><circle cx="10" cy="12" r="2"/><circle cx="18" cy="18" r="2"/></svg>Pravila</button>
  <button data-v="msgs"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/></svg>Poruke<span class="cnt" id="navMsg" hidden></span></button>
  <button data-v="sec"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3 4 6v6c0 4.5 3.2 7.6 8 9 4.8-1.4 8-4.5 8-9V6z"/><path d="m9 12 2 2 4-4"/></svg>Bezbednost<span class="cnt" id="navSec" hidden>!</span></button>
 </nav>
 <div class="foot"><span id="base"></span><button id="out">Odjavi se</button></div>
</aside>

<div class="main">
<div class="top"><h1 id="ttl">Pregled</h1><span class="live"><i></i><span id="upd"></span></span><span class="sp"></span>
 <span class="row" id="siteTools" hidden><input type="search" id="q" placeholder="Traži po imenu ili napomeni"><label class="muted row" style="gap:6px"><input type="checkbox" id="onlyAtt"> samo oni koji traže pažnju</label></span></div>

<div id="mtBar" hidden style="margin:0 0 16px;padding:14px 18px;border-radius:14px;background:#fff4e0;border:1px solid #f1c27a;color:#6b4300;display:flex;gap:14px;align-items:center;flex-wrap:wrap"><b>Održavanje servera je uključeno.</b><span id="mtBarTxt"></span><span class="sp" style="flex:1"></span><button id="mtBarOff">Isključi održavanje</button></div>
<section id="v-home">
 <div class="card" id="hlCard" style="margin-bottom:16px"><header><h2>Zdravlje servera</h2><span class="sub" id="hlSum"></span><span class="sp"></span><button class="ghost" id="hlTg" type="button" aria-expanded="false" aria-controls="hlBody">Prikaži stavke</button><button class="ghost" id="hlRe" type="button">Osveži</button></header><div id="hlBody" hidden><div id="hlRows"></div>
  <div class="muted" style="font-size:12.5px;margin-top:10px">Proveru servera (DNS, sertifikati, kopije, proba oporavka) radi dnevni nadzor svakog jutra; disk, odbijene posete i verzija su trenutni. Ceo izveštaj na serveru: <code>sudo moba-provera --brzo</code></div></div></div>
 <div class="card" id="brokenCard" hidden style="border-color:#f3b4ab;background:#fde8e6;margin-bottom:16px"></div>
 <div class="kpis" id="kpis"></div>
 <div class="grid">
  <div class="card"><header><h2>Prikazi stranica</h2><span class="sub">po danima, poslednjih 30 dana</span><span class="sp"></span><span class="sub" id="vTot"></span></header>
   <div class="plot" id="vPlot"></div>
   <details class="tv"><summary>Prikaži kao tabelu</summary><div id="vTable"></div></details></div>
  <div class="card"><header><h2>Sajtovi po stanju</h2><span class="sub">svaki sajt ima svoj nalog na kapiji; korisnički nalozi su u kartici Korisnici</span></header><div class="bars" id="stBars"></div></div>
 </div>
 <div class="grid even">
  <div class="card"><header><h2>Najposećeniji sajtovi</h2><span class="sub">prikazi stranica, poslednjih 7 dana</span></header><div id="topSites"></div></div>
  <div class="card"><header><h2>Rokovi koji ističu</h2><span class="sub">narednih 30 dana</span></header><div id="due"></div></div>
 </div>
 <div class="card" id="mtCard" style="margin-top:16px"><header><h2>Održavanje servera</h2><span class="sub">svi sajtovi tada pokazuju stranicu „Održavanje servera u toku“ sa očekivanim vremenom povratka</span></header>
  <div class="row" style="gap:10px;flex-wrap:wrap;align-items:center"><label class="muted">Procena trajanja</label>
   <select id="mtDur"><option value="15">15 minuta</option><option value="30">30 minuta</option><option value="60" selected>1 sat</option><option value="120">2 sata</option><option value="240">4 sata</option><option value="480">8 sati</option><option value="1440">1 dan</option><option value="x">do tačnog vremena…</option></select>
   <input type="datetime-local" id="mtEnd" hidden>
   <input type="text" id="mtNote" maxlength="300" placeholder="Napomena za posetioce (nije obavezna), npr. nadogradnja servera" style="flex:1;min-width:240px">
   <button id="mtOn">Uključi održavanje</button></div>
  <div class="muted" style="font-size:13px;margin-top:10px">Sajtovi i forme na njima odgovaraju „503, održavanje“ (pretraživači to razumeju i ne brišu sajt), a upravljanje, nalozi i veze sa Mobama rade normalno; vlasnici u Mobi vide da je kapija na održavanju. Održavanje se ne isključuje samo: kad prođe procenjeno vreme, stranica kaže da traje duže od očekivanog. Ako je već uključeno, „Uključi“ samo menja procenu i napomenu.</div>
  <div id="mtMsg" style="margin-top:8px;font-size:14px"></div></div>
</section>

<section id="v-sites" hidden>
 <div class="card"><div style="overflow-x:auto"><table id="tbl"></table></div></div>
</section>

<section id="v-msgs" hidden>
 <div class="card"><header><h2>Poruke sa sajta</h2><span class="sub">zahtevi za pristup i pitanja iz kontakt forme</span></header><div id="msgs"></div></div>
</section>

<section id="v-sec" hidden>
 <div class="grid even">
  <div class="card"><header><h2>Prijava u dva koraka</h2><span class="sub" id="tfState"></span></header><div id="tfBox"></div></div>
  <div class="card"><header><h2>Server</h2></header><div class="bars" id="srv" style="grid-template-columns:max-content minmax(0,1fr)"></div></div>
 </div>
 <div class="card" style="margin-bottom:14px"><header><h2>Aktivne prijave</h2><span class="sub" id="sesNote"></span><span class="sp"></span><button class="s d" id="outAll">Odjavi sve</button></header><div style="overflow-x:auto"><table id="sesTbl"></table></div></div>
 <div class="card"><header><h2>Dnevnik upravljanja</h2><span class="sub">poslednjih 100 radnji</span></header><div style="overflow-x:auto"><table id="logTbl"></table></div></div>
</section>

<section id="v-users" hidden>
 <div class="card"><header><h2>Nalozi na sajtu kapije</h2><span class="sub" id="usrSum"></span><span class="sp"></span><input id="usrQ" type="search" placeholder="Traži mejl ili sajt" style="max-width:240px"></header>
 <div style="overflow-x:auto"><table id="usrTbl"></table></div>
 <div class="muted" style="font-size:13px;margin-top:10px">Svi otvoreni nalozi, i oni čiji sajt još nije objavljen. Nalog se otvara u Mobi; ovde se samo gleda. Brisanje naloga je u Mobi vlasnika, a brisanje sajta u kartici Sajtovi briše i nalog bez sajtova.</div></div>
</section>
<section id="v-rules" hidden>
 <div class="card pol"><header><h2>Pravila za nove korisnike</h2></header>
  <div class="f">
   <label><span>Nalog obavezan pre objave (potvrđen mejl)</span><input type="checkbox" id="pUser"></label>
   <label><span>Probni period bez odobrenja</span><input type="checkbox" id="pTrial"></label>
   <label><span>Probni period traje (dana)</span><input type="number" id="pDays" min="1"></label>
   <label><span>Najveći sajt u probnom periodu (MB)</span><input type="number" id="pMB" min="1"></label>
   <label><span>Poček posle isteka (dana)</span><input type="number" id="pGrace" min="0"></label>
   <label><span>Probnih naloga sa iste adrese</span><input type="number" id="pIP" min="1"></label>
   <label><span>Najviše sajtova na jednom nalogu</span><input type="number" id="pSites" min="1" max="100"></label>
   <label><span>Probnih sajtova na jednom nalogu (ostali čekaju odobrenje)</span><input type="number" id="pTrUser" min="1" max="100"></label>
   <label><span>Probni period traje do (prazno = broj dana iznad; čuvanje produžava i postojeće probne naloge)</span><input type="date" id="pUntil"></label>
  </div>
  <div class="muted" id="pUserNote" style="font-size:13px;margin-top:10px"></div>
  <label style="display:block;margin-top:16px">Izuzeci po adresi <span class="muted" style="font-size:13px">(npr. škola: svi učenici dele jednu adresu; po jedan red „adresa = broj probnih naloga za 30 dana“)</span>
   <textarea id="pIPs" rows="3" style="width:100%;margin-top:6px;font:14px ui-monospace,Consolas,monospace;border:1px solid var(--line);border-radius:10px;padding:8px 11px" placeholder="93.87.12.34 = 40"></textarea></label>
  <div class="row" style="margin-top:16px"><label style="flex:1;min-width:260px">Kontakt koji korisnici vide <input type="text" id="pContact" style="flex:1" placeholder="npr. podrska@mobaweb.rs ili 06x xxx xxxx" maxlength="200"></label><button id="pSave">Sačuvaj pravila</button><span class="muted" id="pMsg"></span></div>
  <div class="muted" style="font-size:13px;margin-top:12px">Kad je probni period isključen, novi korisnik ne može da objavi sajt dok ga ne odobriš. Poček važi za sve naloge sa rokom.</div>
 </div>
 <div class="card" style="margin-top:14px"><header><h2>Obaveštenja mejlom</h2><span class="sub">poruke sa sajta, novi nalozi, odbijeni probni nalozi i problemi iz dnevne provere servera</span></header>
  <label class="row" style="gap:8px"><input type="checkbox" id="nOn"> Šalji mi mejl</label>
  <div class="row" style="margin-top:10px"><label class="row" style="gap:6px"><input type="checkbox" id="nC"> poruke sa sajta (pristup, pitanja, zloupotrebe)</label><label class="row" style="gap:6px"><input type="checkbox" id="nA"> novi nalozi i odbijeni probni nalozi</label></div>
  <div class="row" style="margin-top:10px"><input type="text" id="nHost" placeholder="SMTP server, npr. smtp.gmail.com" style="flex:2;min-width:200px"><input type="number" id="nPort" placeholder="587"><input type="text" id="nUser" placeholder="Korisnik (tvoj mejl)" style="flex:2;min-width:180px"><input type="password" id="nPass" placeholder="Lozinka aplikacije" autocomplete="new-password" style="flex:2;min-width:160px"><input type="text" id="nTo" placeholder="Šalji na adresu" style="flex:2;min-width:200px"></div>
  <div class="row" style="margin-top:10px"><button id="nSave">Sačuvaj</button><button id="nTest" class="g">Pošalji probni mejl</button><span class="muted" id="nMsg"></span></div>
  <div class="muted" style="font-size:13px;margin-top:10px">Za Gmail: smtp.gmail.com, port 587, a umesto lozinke „App password“ iz Google naloga. Lozinka ostaje samo na serveru i ne ulazi u rezervne kopije.</div>
 </div>
 <div class="card" style="margin-top:14px"><header><h2>Prijava preko Google-a i GitHub-a</h2><span class="sub">korisnici otvaraju nalog i prijavljuju se jednim klikom; mejl i lozinka ostaju kao druga mogućnost</span></header>
  <div class="muted" id="oState" style="font-size:13px;margin-bottom:8px"></div>
  <div id="oErr" hidden style="font-size:13px;margin-bottom:8px;color:#b3261e"></div>
  <div class="row"><b style="min-width:70px">Google</b><input type="text" id="oGId" placeholder="Client ID" style="flex:2;min-width:220px" autocomplete="off"><input type="password" id="oGSec" placeholder="Client secret" style="flex:2;min-width:180px" autocomplete="new-password"><label class="row" style="gap:6px"><input type="checkbox" id="oGClr"> isključi</label></div>
  <div class="muted" style="font-size:13px;margin:4px 0 0 80px">Adresa za povratak: <code id="oGRed"></code></div>
  <div class="row" style="margin-top:10px"><b style="min-width:70px">GitHub</b><input type="text" id="oHId" placeholder="Client ID" style="flex:2;min-width:220px" autocomplete="off"><input type="password" id="oHSec" placeholder="Client secret" style="flex:2;min-width:180px" autocomplete="new-password"><label class="row" style="gap:6px"><input type="checkbox" id="oHClr"> isključi</label></div>
  <div class="muted" style="font-size:13px;margin:4px 0 0 80px">Adresa za povratak: <code id="oHRed"></code></div>
  <div class="row" style="margin-top:10px"><button id="oSave">Sačuvaj</button><span class="muted" id="oMsg"></span></div>
  <div class="muted" style="font-size:13px;margin-top:10px">Ključeve praviš u Google Cloud Console i na GitHub-u (Developer settings → OAuth Apps); koraci su u UPUTSTVO.md. Prazno polje za tajnu čuva sačuvanu. Tajne ostaju samo na serveru i ne ulaze u rezervne kopije. Dugme se korisnicima pokazuje tek kad su upisani i ID i tajna.</div>
 </div>
 <div class="card" style="margin-top:14px"><header><h2>Google Search Console</h2><span class="sub">pretrage, klikovi i pozicija u Google-u za sajtove na domenu kapije; vlasnik vidi samo svoj sajt u Statistici</span></header>
  <div class="muted" id="gState" style="font-size:13px;margin-bottom:8px"></div>
  <textarea id="gKey" rows="4" style="width:100%;box-sizing:border-box;font:12px ui-monospace,monospace" placeholder="Nalepi ceo JSON ključ servisnog naloga (Google Cloud → IAM → Service accounts → Keys → Add key → JSON)" autocomplete="off" spellcheck="false"></textarea>
  <div class="row" style="margin-top:8px"><input type="text" id="gProp" placeholder="sc-domain:mobaweb.rs" style="flex:1;min-width:200px" autocomplete="off"><button id="gSave">Sačuvaj</button><button class="g" id="gTest">Proveri ključ</button><button class="g" id="gRun">Preuzmi sada</button><label class="row" style="gap:6px"><input type="checkbox" id="gClr"> obriši ključ</label></div>
  <div class="muted" id="gMsg" style="font-size:13px;margin-top:6px"></div>
  <div class="muted" style="font-size:13px;margin-top:10px">Jednom: u Search Console potvrdi ceo domen (svojstvo „Domen“, TXT zapis u Cloudflare-u), u Google Cloud-u napravi servisni nalog, uključi Search Console API, napravi JSON ključ i dodaj mejl servisnog naloga kao korisnika svojstva. Ključ ostaje samo na serveru (0600), ne prikazuje se i ne ulazi u rezervne kopije. Kapija jednom dnevno preuzima podatke (Google kasni 2–3 dana) i šalje sitemap svakog sajta. Sajtovi na sopstvenim domenima se povezuju vlasnikovim Google nalogom (Moba → Sopstveni domen), preko prijave preko Google-a iznad.</div>
 </div>
 <div class="card" style="margin-top:14px"><header><h2>Rezervna kopija kapije</h2><span class="sub">nalozi, imena, pravila, poruke i brojači u jednom fajlu</span></header>
  <div class="row"><input type="password" id="bkPw" placeholder="Lozinka za kopiju (bar 10 znakova)" autocomplete="new-password" style="flex:1;min-width:240px"><button type="button" id="bk1">Preuzmi kopiju podataka</button><button type="button" class="g" id="bk2">Preuzmi kopiju sa sajtovima</button></div>
  <div class="muted" id="bkMsg" style="margin-top:8px"></div>
  <div class="muted" style="font-size:13px;margin-top:12px">Fajl je šifrovan tom lozinkom i u njemu nema ključa za upravljanje ni tajne za prijavu u dva koraka. Kopija sa sajtovima sadrži sadržaj samo odobrenih naloga koji rade ili su u počeku; sajtovi probnih, ugašenih i blokiranih naloga se ne kopiraju (njihova imena i nalozi su u kopiji, a sadržaj ponovo pošalje Moba vlasnika kad se poveže). Bez lozinke kopija ne može da se vrati, pa je zapiši. Server uz to svake noći pravi šifrovanu kopiju u <code>/var/backups/moba</code> i čuva poslednjih 14; ona ne pomaže ako otkaže ceo server.</div>
 </div>
</section>
</div>
</div>
<script>
function modal(text,o){o=o||{};return new Promise(res=>{const d=document.createElement('dialog');d.className='mdl';
 const p=document.createElement('p');p.textContent=text;d.appendChild(p);
 let inp=null;if(o.input!==undefined){inp=document.createElement('input');inp.type='text';inp.value=o.input;d.appendChild(inp)}
 const r=document.createElement('div');r.className='mdl-row';
 const done=v=>{d.close();d.remove();res(v)};
 if(o.cancel!==false){const c=document.createElement('button');c.className='g';c.textContent='Odustani';c.onclick=()=>done(inp?null:false);r.appendChild(c)}
 const ok=document.createElement('button');ok.textContent=o.ok||'U redu';ok.onclick=()=>done(inp?inp.value:true);r.appendChild(ok);
 d.appendChild(r);d.addEventListener('cancel',e=>{e.preventDefault();done(inp?null:false)});
 if(inp)inp.onkeydown=e=>{if(e.key==='Enter')ok.click()};
 document.body.appendChild(d);d.showModal();(inp||ok).focus();if(inp)inp.select()})}
const mAsk=(t,ok)=>modal(t,{ok:ok||'Potvrdi'}),mTell=t=>modal(t,{cancel:false}),mText=(t,v)=>modal(t,{input:v,ok:'Sačuvaj'});
const $=id=>document.getElementById(id);
function mk(t,c,x){const e=document.createElement(t);if(c)e.className=c;if(x!=null)e.textContent=x;return e}
const NS='http://www.w3.org/2000/svg';
function sv(t,at){const e=document.createElementNS(NS,t);for(const k in at)e.setAttribute(k,at[k]);return e}
async function api(path,body){const o=body?{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Admin':'1'},body:JSON.stringify(body)}:{};
 const r=await fetch('/_moba/admin/'+path,o);if(r.status===401){show(false);throw new Error('prijavi se')}if(!r.ok)throw new Error((await r.text()).trim());return r.json()}
function show(inApp){$('login').hidden=inApp;$('app').hidden=!inApp}
const dt=u=>u?new Date(u*1000).toLocaleDateString('sr-RS'):'bez roka';
const ymd=u=>{const d=new Date(u*1000);return d.getFullYear()+'-'+String(d.getMonth()+1).padStart(2,'0')+'-'+String(d.getDate()).padStart(2,'0')};
const nf=n=>Number(n).toLocaleString('sr-RS');
const dayLabel=d=>{const p=d.split('-');return parseInt(p[2],10)+'. '+parseInt(p[1],10)+'.'};
const stName={ok:'Aktivan',trial:'Probni',grace:'Ističe: poček',suspended:'Ugašen',pending:'Čeka odobrenje',blocked:'Blokiran'};
const ICON={globe:'<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.8 3 2.8 15 0 18M12 3c-2.8 3-2.8 15 0 18"/>',pc:'<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>',bell:'<path d="M6 9a6 6 0 1 1 12 0c0 6 2 7 2 7H4s2-1 2-7M10 20a2 2 0 0 0 4 0"/>',eye:'<path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',disk:'<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>'};
let S=null,polTouched=false,openEdit='',view='home';
const titles={home:'Pregled',sites:'Sajtovi',users:'Nalozi',rules:'Pravila',msgs:'Poruke',sec:'Bezbednost'};
function setView(v){view=v;document.querySelectorAll('#nav button').forEach(b=>b.classList.toggle('on',b.dataset.v===v));
 ['home','sites','users','rules','msgs','sec'].forEach(k=>$('v-'+k).hidden=k!==v);if(v==='users')loadUsers();$('ttl').textContent=titles[v];$('siteTools').hidden=v!=='sites';if(v==='home')render();if(v==='sec')loadSec();if(v==='rules'){loadNotify();loadOAuth();loadGSC()}}
document.querySelectorAll('#nav button').forEach(b=>b.onclick=()=>setView(b.dataset.v));
document.querySelectorAll('.pol input').forEach(i=>i.addEventListener('input',()=>polTouched=true));
function badge(a){const k=kind(a);return mk('span','b '+k,stName[k]||k)}
function kind(a){return a.state==='ok'&&a.status==='trial'?'trial':a.state}
function attention(a){return a.state==='grace'||a.state==='suspended'||a.state==='pending'}

function kpi(icon,val,label,att){const d=mk('div','kpi'+(att?' att':''));const i=mk('div','ic');
 i.innerHTML='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">'+ICON[icon]+'</svg>';
 const t=mk('div');t.appendChild(mk('b','',val));t.appendChild(mk('span','',label));d.append(i,t);return d}
function bars(box,items,unit){box.textContent='';const max=Math.max(1,...items.map(x=>x[1]));
 items.forEach(x=>{const l=mk('div','lab',x[0]);l.title=x[0];const t=mk('div','trk');const i=mk('i',x[1]?'':'z');i.style.width=(x[1]/max*100)+'%';t.appendChild(i);t.title=x[0]+': '+nf(x[1])+(unit?' '+unit:'');box.append(l,t,mk('div','val',nf(x[1])))})}
function niceMax(m){if(m<=4)return 4;const p=Math.pow(10,Math.floor(Math.log10(m)));const f=m/p;return (f<=1?1:f<=2?2:f<=5?5:10)*p}
function linePlot(box,data){box.textContent='';const W=Math.max(320,box.clientWidth),H=240,L=40,R=12,T=12,B=26;
 const s=sv('svg',{viewBox:'0 0 '+W+' '+H,role:'img','aria-label':'Prikazi stranica po danima'});
 const max=niceMax(Math.max(...data.map(d=>d.n))),n=data.length;
 const x=i=>L+(W-L-R)*i/(n-1),y=v=>T+(H-T-B)*(1-v/max);
 for(let k=0;k<=4;k++){const v=max*k/4,yy=y(v);s.appendChild(sv('line',{x1:L,x2:W-R,y1:yy,y2:yy,stroke:k?'var(--grid)':'#cfd2e3','stroke-width':1}));
  const t=sv('text',{x:L-8,y:yy+4,'text-anchor':'end'});t.textContent=nf(Math.round(v));s.appendChild(t)}
 const step=W<520?7:5;data.forEach((d,i)=>{if((n-1-i)%step)return;const t=sv('text',{x:x(i),y:H-6,'text-anchor':i===n-1?'end':'middle'});t.textContent=dayLabel(d.day);s.appendChild(t)});
 const pts=data.map((d,i)=>x(i).toFixed(1)+','+y(d.n).toFixed(1));
 s.appendChild(sv('path',{d:'M'+x(0)+','+y(0)+' L'+pts.join(' L')+' L'+x(n-1)+','+y(0)+' Z',fill:'var(--series-soft)'}));
 s.appendChild(sv('path',{d:'M'+pts.join(' L'),fill:'none',stroke:'var(--series)','stroke-width':2,'stroke-linejoin':'round','stroke-linecap':'round'}));
 const last=data[n-1];s.appendChild(sv('circle',{cx:x(n-1),cy:y(last.n),r:4,fill:'var(--series)',stroke:'#fff','stroke-width':2}));
 const ch=sv('line',{y1:T,y2:H-B,stroke:'#9ea2bd','stroke-width':1,visibility:'hidden'}),dotc=sv('circle',{r:5,fill:'var(--series)',stroke:'#fff','stroke-width':2,visibility:'hidden'});
 s.append(ch,dotc);const tip=mk('div','tip');tip.hidden=true;
 const hit=sv('rect',{x:L,y:T,width:W-L-R,height:H-T-B,fill:'transparent'});s.appendChild(hit);
 const move=e=>{const r=s.getBoundingClientRect(),px=(e.clientX-r.left)*W/r.width;let i=Math.round((px-L)/((W-L-R)/(n-1)));i=Math.max(0,Math.min(n-1,i));const d=data[i];
  ch.setAttribute('x1',x(i));ch.setAttribute('x2',x(i));ch.setAttribute('visibility','visible');dotc.setAttribute('cx',x(i));dotc.setAttribute('cy',y(d.n));dotc.setAttribute('visibility','visible');
  tip.hidden=false;tip.textContent=dayLabel(d.day)+' · '+nf(d.n)+(d.n===1?' prikaz':' prikaza');tip.style.left=Math.max(60,Math.min(r.width-60,x(i)*r.width/W))+'px';tip.style.top=(y(d.n)*r.height/H)+'px'};
 const out=()=>{ch.setAttribute('visibility','hidden');dotc.setAttribute('visibility','hidden');tip.hidden=true};
 hit.addEventListener('pointermove',move);hit.addEventListener('pointerleave',out);box.append(s,tip)}

function renderHome(){
 const A=S.accounts,cnt=f=>A.filter(f).length,V=S.views||[];
 const today=V.length?V[V.length-1].n:0,kb=A.reduce((s,a)=>s+(a.kb||0),0),att=cnt(attention);
 {const bc=$('brokenCard'),bl=S.broken||[];bc.hidden=!bl.length;bc.textContent='';if(bl.length){bc.appendChild(mk('b','','Oštećeni fajlovi na kapiji (kapija ih ne prepisuje)'));bl.forEach(f=>bc.appendChild(mk('div','',f.name+' · kopija: '+(f.copy||'—')+' · '+dt(f.at))));bc.appendChild(mk('div','sub','Vrati rezervnu kopiju (UPUTSTVO, „Vraćanje iz kopije“) ili, ako taj fajl nije važan, premesti ga i ponovo pokreni kapiju.'))}}
 const k=$('kpis');k.textContent='';
 k.append(kpi('globe',nf(A.length),'Sajtova'),kpi('pc',nf(S.computers!=null?S.computers:S.nodes),'Povezanih računara · sajtova '+nf(S.nodes)+' · upisanih sajtova '+nf(S.total_nodes||0)+(S.total_computers!=null?' (na '+nf(S.total_computers)+' računara)':'')),kpi('bell',nf(att),'Traži pažnju',att>0),kpi('eye',nf(today),'Prikaza danas · ukupno '+nf(S.total_views||0)),kpi('disk',kb>=1024?(kb/1024).toFixed(1)+' MB':kb+' KB','Zauzeto na kapiji'));
 const tot=V.reduce((s,d)=>s+d.n,0);$('vTot').textContent='ukupno '+nf(tot);
 if(V.length>1)linePlot($('vPlot'),V);
 const tb=mk('table');const hr=mk('tr');hr.append(mk('th','','Dan'),mk('th','','Prikaza'));tb.appendChild(hr);V.slice().reverse().forEach(d=>{const tr=mk('tr');tr.append(mk('td','',dayLabel(d.day)),mk('td','num',nf(d.n)));tb.appendChild(tr)});$('vTable').textContent='';$('vTable').appendChild(tb);
 bars($('stBars'),[['Aktivni',cnt(a=>kind(a)==='ok')],['Probni',cnt(a=>kind(a)==='trial')],['U počeku',cnt(a=>a.state==='grace')],['Ugašeni',cnt(a=>a.state==='suspended')],['Čekaju odobrenje',cnt(a=>a.state==='pending')],['Blokirani',cnt(a=>a.state==='blocked')]]);
 const top=A.filter(a=>a.views7>0).sort((a,b)=>b.views7-a.views7).slice(0,6),ts=$('topSites');ts.textContent='';
 if(top.length){const b=mk('div','bars');ts.appendChild(b);bars(b,top.map(a=>[a.name||a.site,a.views7]),'prikaza')}else ts.appendChild(mk('div','empty','Još nema poseta u poslednjih 7 dana.'));
 const due=A.filter(a=>a.until&&a.state!=='blocked'&&a.until<S.now+30*86400).sort((a,b)=>a.until-b.until).slice(0,7),db=$('due');db.textContent='';
 if(due.length){const ul=mk('ul','due');due.forEach(a=>{const li=mk('li');const d=Math.ceil((a.until-S.now)/86400);
   li.append(mk('span','',a.name||a.site),badge(a),mk('span','when',d>0?(dt(a.until)+' · još '+d+' d'):('istekao '+dt(a.until)+(a.state==='grace'?' · gasi se '+dt(a.off_at):''))));ul.appendChild(li)});db.appendChild(ul)}
 else db.appendChild(mk('div','empty','Nijedan nalog ne ističe u narednih 30 dana.'));
}
function render(){
 if(!S)return;$('base').textContent=S.base.replace(/^https?:\/\//,'')+' · v'+S.version;
 $('upd').textContent='osveženo '+new Date().toLocaleTimeString('sr-RS',{hour:'2-digit',minute:'2-digit'});
 const att=S.accounts.filter(attention).length;$('navAtt').hidden=!att;$('navAtt').textContent=att;
 if(view==='home')renderHome();
 const C=S.contacts||[],un=C.filter(c=>!c.read).length;$('navMsg').hidden=!un;$('navMsg').textContent=un;
 const mb=$('msgs');mb.textContent='';if(!C.length)mb.appendChild(mk('div','empty','Još nema poruka. Kad neko popuni formu na sajtu, poruka se pojavljuje ovde.'));
 C.forEach(c=>{const d=mk('div','msg'+(c.read?'':' new'));const h=mk('div','hd');
  h.append(mk('span','b '+(c.kind==='access'?'trial':c.kind==='abuse'?'blocked':c.kind==='system'?'grace':'pending'),c.kind==='access'?'Zahtev za pristup':c.kind==='abuse'?'Prijava zloupotrebe':c.kind==='system'?'Obaveštenje kapije':'Pitanje'),mk('span','who',c.name||'(bez imena)'),mk('span','muted',new Date(c.time*1000).toLocaleString('sr-RS',{dateStyle:'short',timeStyle:'short'})+(c.lang==='en'?' · EN':'')),mk('span','sp'));
  const act=async a=>{try{await api('contact',{id:c.id,action:a});load()}catch(e){mTell(e.message)}};
  const b1=mk('button','s g',c.read?'Označi kao nepročitano':'Označi kao pročitano');b1.onclick=()=>act(c.read?'unread':'read');
  const b2=mk('button','s d','Obriši');b2.onclick=async()=>{if(await mAsk('Obrisati ovu poruku?','Obriši'))act('delete')};h.append(b1,b2);
  d.appendChild(h);if(c.contact)d.appendChild(mk('div','ct','Kontakt: '+c.contact));if(c.message)d.appendChild(mk('p','',c.message));mb.appendChild(d)});
 if(!polTouched){const p=S.policy;$('pUser').checked=!!p.require_user;$('pTrial').checked=p.trial;$('pDays').value=p.trial_days;$('pMB').value=p.trial_mb;$('pGrace').value=p.grace_days;$('pIP').value=p.trials_per_ip;$('pSites').value=p.sites_per_user||5;$('pTrUser').value=p.trials_per_user||1;$('pUntil').value=p.trial_until?ymd(p.trial_until):'';$('pContact').value=p.contact||'';$('pIPs').value=Object.entries(p.ip_limits||{}).map(e=>e[0]+' = '+e[1]).join('\n')}
 {const p=S.policy,n=$('pUserNote');n.textContent=p.require_user?('Novi sajt objavljuje tek kad je vezan za nalog na mobaweb.net sa potvrđenim mejlom; jedan probni sajt po mejlu, drugi čeka odobrenje.'+(p.require_user_since&&S.now<p.require_user_since+30*86400?' Sajtovi otvoreni pre '+dt(p.require_user_since)+' mogu bez naloga do '+dt(p.require_user_since+30*86400)+'.':'')):'Objava ne traži nalog na mobaweb.net (kao pre 0.13.15).'}
 const t=$('tbl');t.textContent='';const h=mk('tr');['Sajt','Stanje','Važi do','Veličina','Prikaza (7 d)','Napomena',''].forEach(x=>h.appendChild(mk('th','',x)));t.appendChild(h);
 const q=$('q').value.trim().toLowerCase();
 let rows=S.accounts.filter(a=>(!$('onlyAtt').checked||attention(a))&&(!q||(a.name||'').includes(q)||a.site.includes(q)||(a.note||'').toLowerCase().includes(q)));
 rows.sort((a,b)=>(attention(b)-attention(a))||(b.created-a.created));
 if(!rows.length){const tr=mk('tr');const td=mk('td','muted','Nema sajtova za prikaz.');td.colSpan=7;tr.appendChild(td);t.appendChild(tr)}
 rows.forEach(a=>{const tr=mk('tr');
  const c1=mk('td');const dot=mk('span','dot'+(a.online?' on':''));dot.title=a.online?'vlasnik je povezan':'vlasnik nije povezan';c1.appendChild(dot);
  if(a.kb){const l=mk('a','',a.name||a.site);l.href=a.url;l.target='_blank';l.rel='noopener';c1.appendChild(l)}else c1.appendChild(mk('span','',a.name||'(bez imena)'));if(a.domain)c1.appendChild(mk('div','muted',a.domain));
  c1.appendChild(mk('div','id',a.site+' · otvoren '+dt(a.created)+(a.ip?' · otvoren sa '+a.ip:'')));
  if(a.conn){const k=a.conn;c1.appendChild(mk('div','id conn','računar: '+k.ip+(k.city?' ('+k.city+')':'')+(k.version?' · Moba '+k.version:'')+' · povezan od '+dtm(k.since)))}
  tr.appendChild(c1);
  const c2=mk('td');c2.appendChild(badge(a));tr.appendChild(c2);
  const c3=mk('td','',dt(a.until));if(a.until&&a.state==='grace')c3.appendChild(mk('div','muted','gasi se '+dt(a.off_at)));if(a.until&&a.state==='ok'){const d=Math.ceil((a.until-S.now)/86400);if(d<=7)c3.appendChild(mk('div','muted','još '+d+' d'))}tr.appendChild(c3);
  tr.appendChild(mk('td','',(a.kb>=1024?(a.kb/1024).toFixed(1)+' MB':a.kb+' KB')+(a.max_mb?' / '+a.max_mb+' MB':'')));
  tr.appendChild(mk('td','num',nf(a.views7||0)));tr.appendChild(mk('td','',a.note||''));
  const c6=mk('td','act');const btn=(l,cls,fn)=>{const b=mk('button','s '+cls,l);b.onclick=fn;c6.appendChild(b)};
  const act=async(body,ask)=>{if(ask&&!await mAsk(ask))return;try{await api('account',Object.assign({site:a.site},body));load()}catch(e){mTell(e.message)}};
  if(a.status==='blocked')btn('Odblokiraj','g',()=>act({action:'unblock'}));
  else{const sel=mk('select');[['','Odobri…'],['1','+ 1 mesec'],['3','+ 3 meseca'],['12','+ 12 meseci'],['0','bez roka']].forEach(o=>{const op=mk('option','',o[1]);op.value=o[0];sel.appendChild(op)});
   sel.onchange=()=>{if(sel.value==='')return;act({action:'approve',months:parseInt(sel.value,10)})};c6.appendChild(sel);
   btn('Blokiraj','d',()=>act({action:'block'},'Blokirati sajt „'+(a.name||a.site)+'“? Odmah prestaje da se prikazuje.'))}
  btn('Izmeni','g',()=>{openEdit=openEdit===a.site?'':a.site;render()});
  btn('Obriši','d',()=>act({action:'delete'},'Obrisati nalog, kopiju sajta i ime „'+(a.name||a.site)+'“? Ovo se ne može vratiti.'));
  tr.appendChild(c6);t.appendChild(tr);
  if(openEdit===a.site){const er=mk('tr','edit');const td=mk('td');td.colSpan=7;const f=mk('div','row');
   const d=mk('input');d.type='date';if(a.until){const x=new Date(a.until*1000);d.value=x.getFullYear()+'-'+String(x.getMonth()+1).padStart(2,'0')+'-'+String(x.getDate()).padStart(2,'0')}
   const mb=mk('input');mb.type='number';mb.min=0;mb.value=a.max_mb||0;const nt=mk('input');nt.type='text';nt.value=a.note||'';nt.style.flex='1';nt.maxLength=500;nt.placeholder='ime, telefon, da li je platio…';
   const nm=mk('input');nm.type='text';nm.value=a.name||'';nm.placeholder='ime sajta';nm.maxLength=32;nm.style.width='150px';
   f.append(mk('span','muted','Ime'),nm,mk('span','muted','Važi do'),d,mk('span','muted','(prazno = bez roka)  Najviše MB'),mb,mk('span','muted','(0 = bez ograničenja)  Napomena'),nt);
   const sb=mk('button','s','Sačuvaj');sb.onclick=async()=>{try{if(nm.value.trim().toLowerCase()!==(a.name||'')){if(!await mAsk(nm.value.trim()?'Dodeliti ime „'+nm.value.trim().toLowerCase()+'“ ovom sajtu? Dosadašnje ime se oslobađa. Rezervisana imena možeš da dodeliš samo ti.':'Oslobodi ime „'+a.name+'“? Sajt ostaje dostupan preko svog ID-ja.','Potvrdi'))return;await api('account',{site:a.site,action:'name',name:nm.value.trim().toLowerCase()})}
   await api('account',{site:a.site,action:'edit',until:d.value?Math.floor(new Date(d.value+'T23:59:59').getTime()/1000):0,max_mb:parseInt(mb.value,10)||0,note:nt.value});openEdit='';load()}catch(e){mTell(e.message)}};
   f.appendChild(sb);td.appendChild(f);er.appendChild(td);t.appendChild(er)}
 });
}
async function load(){try{S=await api('state');show(true);render();loadMaint();loadHealth();if(view==='sec'||!SEC)loadSec()}catch(e){}}
$('go').onclick=async()=>{try{const r=await fetch('/_moba/admin/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({key:$('key').value,code:$('code').value})});
 if(r.headers.get('X-Moba-Need')==='code'){const first=$('codeRow').hidden;$('codeRow').hidden=false;$('code').focus();if(first){$('lerr').textContent='';return}}
 if(!r.ok)throw new Error((await r.text()).trim());$('key').value='';$('code').value='';$('codeRow').hidden=true;$('lerr').textContent='';load()}catch(e){$('lerr').textContent=e.message}};
$('key').addEventListener('keydown',e=>{if(e.key==='Enter')$('go').click()});$('code').addEventListener('keydown',e=>{if(e.key==='Enter')$('go').click()});
$('out').onclick=async()=>{await fetch('/_moba/admin/logout',{method:'POST'});S=null;show(false)};
$('pSave').onclick=async()=>{try{await api('policy',{require_user:$('pUser').checked,trial:$('pTrial').checked,trial_days:parseInt($('pDays').value,10),trial_mb:parseInt($('pMB').value,10),grace_days:parseInt($('pGrace').value,10),trials_per_ip:parseInt($('pIP').value,10),sites_per_user:parseInt($('pSites').value,10)||5,trials_per_user:parseInt($('pTrUser').value,10)||1,trial_until:$('pUntil').value?Math.floor(new Date($('pUntil').value+'T23:59:59').getTime()/1000):0,contact:$('pContact').value,ip_limits:parseIPs()});
 polTouched=false;$('pMsg').textContent='Sačuvano.';setTimeout(()=>$('pMsg').textContent='',2000);load()}catch(e){$('pMsg').textContent=e.message}};
function parseIPs(){const o={};$('pIPs').value.split('\n').forEach(l=>{l=l.trim();if(!l)return;const m=l.match(/^([0-9a-fA-F:.]+)\s*[=:\s]\s*(\d+)$/);if(!m)throw new Error('Red nije ispravan: '+l);o[m[1]]=parseInt(m[2],10)});return o}
async function loadGSC(){try{const r=await api('gsc');$('gProp').value=r.property||'';$('gProp').placeholder=r.default_property||'';$('gKey').value='';$('gClr').checked=false;
 $('gState').textContent=r.key?('Ključ: '+r.email+' · svojstvo '+r.property+' · poslednje preuzimanje: '+(r.last_run?new Date(r.last_run*1000).toLocaleString('sr-Latn-RS'):'još nije')+' · sajtova sa podacima: '+r.sites+' · poslatih sitemap-a: '+r.sitemaps+' · vlasnika sa svojim nalogom: '+r.owners+(r.last_err?' · GREŠKA: '+r.last_err:'')):'Ključ servisnog naloga nije upisan.'+(r.owners?' Vlasnika sa svojim Google nalogom: '+r.owners+'.':'');
 $('gTest').disabled=$('gRun').disabled=!r.key}catch(e){$('gState').textContent=e.message}}
$('gSave').onclick=async()=>{const m=$('gMsg');try{if($('gClr').checked){if(!await mAsk('Obrisati ključ servisnog naloga? Kapija prestaje da preuzima podatke za sajtove na domenu kapije (vlasnici sa svojim Google nalogom ostaju).'))return;await api('gsc',{clear:true})}else if($('gKey').value.trim())await api('gsc',{key:$('gKey').value,property:$('gProp').value});else await api('gsc',{property:$('gProp').value});m.textContent='Sačuvano.';loadGSC()}catch(e){m.textContent=e.message}};
$('gTest').onclick=async()=>{const m=$('gMsg');m.textContent='Proveravam…';try{const r=await api('gsc',{test:true});m.textContent=r.msg}catch(e){m.textContent=e.message}};
$('gRun').onclick=async()=>{const m=$('gMsg');m.textContent='Preuzimam (može da potraje minut)…';try{await api('gsc',{run:true});m.textContent='Preuzeto.';loadGSC()}catch(e){m.textContent=e.message}};
async function loadOAuth(){try{const r=await api('oauth');$('oGId').value=r.google_id||'';$('oHId').value=r.github_id||'';$('oGSec').value='';$('oHSec').value='';$('oGClr').checked=false;$('oHClr').checked=false;$('oGSec').placeholder=r.google_secret?'Tajna je sačuvana (ostavi prazno)':'Client secret';$('oHSec').placeholder=r.github_secret?'Tajna je sačuvana (ostavi prazno)':'Client secret';$('oGRed').textContent=r.google_redirect;$('oHRed').textContent=r.github_redirect;$('oState').textContent=(r.enabled&&r.enabled.length)?'Uključeno: '+r.enabled.map(x=>x==='google'?'Google':'GitHub').join(', '):'Isključeno: nijedan servis nema upisan ID i tajnu.';const ee=Object.values(r.errors||{});$('oErr').textContent=ee.length?'Poslednja greška: '+ee.join(' | '):'';$('oErr').hidden=!ee.length}catch(e){}}
$('oSave').onclick=async()=>{try{await api('oauth',{google_id:$('oGId').value,google_secret:$('oGSec').value,github_id:$('oHId').value,github_secret:$('oHSec').value,clear_google:$('oGClr').checked,clear_github:$('oHClr').checked});$('oMsg').textContent='Sačuvano.';loadOAuth()}catch(e){$('oMsg').textContent=e.message}};
let USR=[];
async function loadUsers(){try{const r=await api('nalozi');USR=r.accounts||[];drawUsers()}catch(e){$('usrSum').textContent=e.message}}
function drawUsers(){const t=$('usrTbl'),q=($('usrQ').value||'').trim().toLowerCase();t.textContent='';
 const all=USR,conf=all.filter(a=>a.confirmed).length,nopub=all.filter(a=>!a.site_rows.some(x=>x.state)).length;
 $('usrSum').textContent=all.length+' naloga, potvrđenih '+conf+', bez objavljenog sajta '+nopub;
 const hd=mk('tr');['Nalog','Otvoren','Poslednja prijava','Sajtovi'].forEach(h=>hd.appendChild(mk('th','',h)));t.appendChild(hd);
 const rows=all.filter(a=>!q||a.email.toLowerCase().includes(q)||a.site_rows.some(x=>(x.url||x.site).toLowerCase().includes(q)));
 if(!rows.length){const tr=mk('tr'),td=mk('td','muted',all.length?'Ništa ne odgovara pretrazi.':'Još nema naloga.');td.colSpan=4;tr.appendChild(td);t.appendChild(tr);return}
 rows.forEach(a=>{const tr=mk('tr');const c1=mk('td');c1.appendChild(mk('b','',a.email));const tg=mk('div','muted');tg.style.fontSize='13px';
  const how=(a.via||[]).map(x=>x==='google'?'Google':'GitHub');if(a.password)how.unshift('lozinka');tg.textContent='prijava: '+(how.join(', ')||'nema')+(a.sessions?', prijavljen na '+a.sessions+(a.sessions===1?' uređaju':' uređaja'):'');c1.appendChild(tg);
  if(!a.confirmed){const b=mk('span','b pending','mejl nije potvrđen');b.style.marginTop='4px';c1.appendChild(b)}
  tr.appendChild(c1);tr.appendChild(mk('td','',a.created?dt(a.created):''));tr.appendChild(mk('td','',a.last?dt(a.last):'nikad'));
  const c4=mk('td');if(!a.site_rows.length)c4.appendChild(mk('span','muted','nema sajta'));
  a.site_rows.forEach(x=>{const d=mk('div');d.style.cssText='display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin:2px 0';
   if(x.state){const l=mk('a','',(x.url||x.site).replace(/^https?:\/\//,'').replace(/\/$/,''));l.href=x.url;l.target='_blank';l.rel='noopener';d.appendChild(l);d.appendChild(badge(x))}
   else{d.appendChild(mk('span','muted',x.site.slice(0,12)+'…'));d.appendChild(mk('span','b pending','nije objavljen'))}
   c4.appendChild(d)});tr.appendChild(c4);t.appendChild(tr)})}
$('usrQ').oninput=drawUsers;
const HLW={ok:'u redu',warn:'pažnja',bad:'problem'};
function hlAgo(t,now){const d=Math.max(0,now-t);return d<90?'upravo':d<5400?'pre '+Math.round(d/60)+' min':d<129600?'pre '+Math.round(d/3600)+' h':'pre '+Math.round(d/86400)+' d'}
async function loadHealth(){try{const h=await api('zdravlje'),box=$('hlRows');box.textContent='';const n={ok:0,warn:0,bad:0};
 h.rows.forEach(r=>{n[r.state]++;const d=mk('div','hl '+r.state),dot=mk('span','d '+r.state);dot.title=HLW[r.state];dot.setAttribute('role','img');dot.setAttribute('aria-label',HLW[r.state]);
  d.append(dot,mk('b','',r.label),mk('span','t',r.text),mk('span','a',r.at?(r.key==='verzija'?'pokrenuta '+hlAgo(r.at,h.now):hlAgo(r.at,h.now)):''));
  if(r.lines&&r.lines.length){const u=mk('ul');r.lines.slice(0,12).forEach(l=>u.appendChild(mk('li','',l)));if(r.lines.length>12)u.appendChild(mk('li','','… još '+(r.lines.length-12)));d.appendChild(u)}box.appendChild(d)});
 $('hlSum').textContent=h.overall==='ok'?'sve je u redu':(n.bad?n.bad+(n.bad===1?' problem':' problema'):'')+(n.bad&&n.warn?', ':'')+(n.warn?n.warn+(n.warn===1?' stavka traži pažnju':n.warn<5?' stavke traže pažnju':' stavki traži pažnju'):'');$('hlSum').style.color=h.overall==='bad'?'var(--bad)':h.overall==='warn'?'var(--warn)':'var(--ok)'}catch(e){$('hlSum').textContent=e.message}}
$('hlRe').onclick=loadHealth;
$('hlTg').onclick=()=>{const b=$('hlBody'),open=b.hidden;b.hidden=!open;$('hlTg').textContent=open?'Sakrij stavke':'Prikaži stavke';$('hlTg').setAttribute('aria-expanded',String(open))};
let MT=null;
function mtWhen(u){const d=new Date(u*1000);return d.toLocaleDateString('sr-Latn-RS')+' u '+d.toLocaleTimeString('sr-Latn-RS',{hour:'2-digit',minute:'2-digit'})}
function drawMaint(){const m=MT||{},bar=$('mtBar');bar.hidden=!m.on;if(m.on){const late=m.until&&m.until<Date.now()/1000;$('mtBarTxt').textContent='Od '+mtWhen(m.since)+', očekivani kraj '+mtWhen(m.until)+(late?' (prošlo je; posetioci vide da traje duže)':'')+(m.note?'. Napomena: '+m.note.replace(/[.!?]$/,''):'')+'.'}
 $('mtOn').textContent=m.on?'Promeni procenu':'Uključi održavanje'}
async function loadMaint(){try{MT=await api('odrzavanje');drawMaint()}catch(e){}}
$('mtDur').onchange=()=>{$('mtEnd').hidden=$('mtDur').value!=='x'};
$('mtOn').onclick=async()=>{const m=$('mtMsg');let min;if($('mtDur').value==='x'){const v=$('mtEnd').value;if(!v){m.className='err';m.textContent='Izaberi vreme završetka.';return}min=Math.ceil((new Date(v).getTime()-Date.now())/60000)}else min=+$('mtDur').value;
 if(!(MT&&MT.on)&&!confirm('Uključiti održavanje? Svi sajtovi na kapiji odmah počinju da pokazuju stranicu „Održavanje servera u toku“.'))return;
 try{MT=await api('odrzavanje',{on:true,minutes:min,note:$('mtNote').value});m.className='muted';m.textContent='Održavanje je uključeno.';drawMaint()}catch(e){m.className='err';m.textContent=e.message}};
$('mtBarOff').onclick=async()=>{if(!confirm('Isključiti održavanje? Sajtovi odmah ponovo rade.'))return;try{MT=await api('odrzavanje',{on:false});$('mtMsg').textContent='';drawMaint()}catch(e){alert(e.message)}};
let NF=null;async function loadNotify(){try{const r=await api('notify');NF=r;const c=r.conf;$('nOn').checked=c.enabled;$('nC').checked=c.on_contact;$('nA').checked=c.on_account;$('nHost').value=c.host||'';$('nPort').value=c.port||587;$('nUser').value=c.user||'';$('nTo').value=c.to||'';$('nPass').placeholder=r.has_pass?'Lozinka je sačuvana (ostavi prazno)':'Lozinka aplikacije'}catch(e){}}
const nConf=()=>({enabled:$('nOn').checked,on_contact:$('nC').checked,on_account:$('nA').checked,host:$('nHost').value,port:parseInt($('nPort').value,10)||587,user:$('nUser').value,pass:$('nPass').value,to:$('nTo').value});
$('nSave').onclick=async()=>{try{await api('notify',nConf());$('nPass').value='';$('nMsg').textContent='Sačuvano.';loadNotify()}catch(e){$('nMsg').textContent=e.message}};
$('nTest').onclick=async()=>{$('nMsg').textContent='Šaljem…';try{await api('notify/test',nConf());$('nMsg').textContent='Probni mejl je poslat.'}catch(e){$('nMsg').textContent=e.message}};
$('q').oninput=render;$('onlyAtt').onchange=render;
async function dl(full){const m=$('bkMsg'),pw=$('bkPw').value;if(pw.length<10){m.textContent='Lozinka mora imati bar 10 znakova.';return}m.textContent='Pravim i šifrujem kopiju…';
 try{const r=await fetch('/_moba/admin/backup',{method:'POST',headers:{'Content-Type':'application/json','X-Moba-Admin':'1'},body:JSON.stringify({password:pw,full:full})});if(!r.ok)throw new Error((await r.text()).trim());
  const cd=r.headers.get('Content-Disposition')||'',nm=(cd.match(/filename="([^"]+)"/)||[])[1]||'moba-kapija.mobakapija',u=URL.createObjectURL(await r.blob()),a=document.createElement('a');a.href=u;a.download=nm;document.body.appendChild(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(u),5000);
  $('bkPw').value='';m.textContent='Kopija je preuzeta: '+nm}catch(e){m.textContent=e.message}}
$('bk1').onclick=()=>dl(false);$('bk2').onclick=()=>dl(true);
const dtm=u=>new Date(u*1000).toLocaleString('sr-RS',{dateStyle:'short',timeStyle:'short'});
const gb=b=>(b/1073741824).toFixed(1)+' GB';
let SEC=null;
async function loadSec(){try{SEC=await api('security')}catch(e){return}
 $('navSec').hidden=SEC.two_factor;$('tfState').textContent=SEC.two_factor?'uključena · rezervnih kodova: '+SEC.backup_codes:'isključena';
 const b=$('tfBox');if(!b.dataset.busy){b.textContent='';
  if(SEC.two_factor){b.appendChild(mk('p','muted','Uz ključ se pri svakoj prijavi traži i kod iz aplikacije na telefonu.'));const r=mk('div','row'),i=mk('input');i.placeholder='Kod za potvrdu';i.inputMode='numeric';const x=mk('button','d','Isključi');
   x.onclick=async()=>{try{await api('2fa/disable',{code:i.value});loadSec()}catch(e){mTell(e.message)}};r.append(i,x);b.appendChild(r)}
  else{b.appendChild(mk('p','muted','Ko dođe do ključa za upravljanje, sada može da se prijavi. Sa drugim korakom mu treba i tvoj telefon.'));const x=mk('button','','Uključi');x.onclick=tfSetup;b.appendChild(x)}}
 const sv=$('srv');sv.textContent='';const row=(k,v)=>{sv.append(mk('div','lab',k),mk('div','val',v))};
 row('Kapija radi od',dtm(SEC.started));const B=SEC.backup;if(B){const tl=B.time?dtm(B.time):'—';row('Kopija na serveru',B.local_ok?tl:'GREŠKA '+tl);row('Kopija u oblaku',B.remote==='off'?'nije podešena':(B.remote_ok?tl+(B.remote_size?' · '+B.remote_size:''):'GREŠKA '+tl+(B.remote_error?': '+B.remote_error:'')));if(!B.local_ok||(B.remote!=='off'&&!B.remote_ok)||Date.now()/1000-B.time>2*86400)$('navSec').hidden=false}else row('Kopija na serveru','još nije napravljena');if(SEC.disk_total){row('Slobodno na disku',gb(SEC.disk_free)+' od '+gb(SEC.disk_total)+(SEC.disk_critical?' · PUNO: nove objave se odbijaju':''));if(SEC.disk_critical)$('navSec').hidden=false}row('Odbijene posete (preopterećenje)',SEC.visits_shed?nf(SEC.visits_shed)+' od pokretanja kapije':'nijedna');row('Verzija kapije','v'+S.version);row('Go',SEC.go);
 $('sesNote').textContent='prijava traje najduže '+SEC.session_hours+' h, a bez aktivnosti '+SEC.idle_minutes+' min';
 const t=$('sesTbl');t.textContent='';let h=mk('tr');['Prijavljen','Poslednja aktivnost','Adresa','Pregledač',''].forEach(x=>h.appendChild(mk('th','',x)));t.appendChild(h);
 SEC.sessions.forEach(x=>{const tr=mk('tr');tr.append(mk('td','',dtm(x.created)),mk('td','',dtm(x.last)),mk('td','id',x.ip),mk('td','muted',x.agent));const c=mk('td');if(x.current)c.appendChild(mk('span','b ok','ova prijava'));tr.appendChild(c);t.appendChild(tr)});
 const l=$('logTbl');l.textContent='';h=mk('tr');['Vreme','Radnja','Na šta','Adresa'].forEach(x=>h.appendChild(mk('th','',x)));l.appendChild(h);
 if(!SEC.log.length){const tr=mk('tr');const td=mk('td','muted','Još nema zabeleženih radnji.');td.colSpan=4;tr.appendChild(td);l.appendChild(tr)}
 SEC.log.forEach(x=>{const tr=mk('tr');tr.append(mk('td','',dtm(x.time)),mk('td','',x.action),mk('td','id',x.detail||''),mk('td','id',x.ip));l.appendChild(tr)})}
async function tfSetup(){const b=$('tfBox');let d;try{d=await api('2fa/setup',{})}catch(e){mTell(e.message);return}b.dataset.busy='1';b.textContent='';
 b.appendChild(mk('p','','1. U aplikaciji za kodove na telefonu (Google Authenticator, Aegis, Microsoft Authenticator) skeniraj ovaj kod:'));
 const q=mk('div');q.style.cssText='width:190px;border:1px solid var(--line);border-radius:12px;overflow:hidden';q.innerHTML=d.qr;b.appendChild(q);
 const sm=mk('p','muted','Ili upiši ručno: ');sm.style.fontSize='13px';const c=mk('code','',d.secret.replace(/(.{4})/g,'$1 ').trim());sm.appendChild(c);b.appendChild(sm);
 b.appendChild(mk('p','','2. Upiši kod koji aplikacija prikazuje:'));const r=mk('div','row'),i=mk('input');i.placeholder='6 cifara';i.inputMode='numeric';const ok=mk('button','','Potvrdi'),no=mk('button','g','Odustani');r.append(i,ok,no);b.appendChild(r);
 no.onclick=()=>{delete b.dataset.busy;loadSec()};
 ok.onclick=async()=>{let res;try{res=await api('2fa/enable',{code:i.value})}catch(e){mTell(e.message);return}b.textContent='';
  b.appendChild(mk('p','','Prijava u dva koraka je uključena. Ovo su rezervni kodovi za slučaj da izgubiš telefon. Svaki važi jednom. Prikazuju se samo sada: zapiši ih ili odštampaj.'));
  const pre=mk('pre','',res.backup.join('\n'));pre.style.cssText='background:#f4f5fb;border-radius:12px;padding:14px 16px;font:15px/1.7 ui-monospace,Consolas,monospace;columns:2;margin:0 0 12px';b.appendChild(pre);
  const done=mk('button','','Zapisao sam kodove');done.onclick=()=>{delete b.dataset.busy;loadSec()};b.appendChild(done)}}
$('outAll').onclick=async()=>{if(!await mAsk('Odjaviti sve prijave, i ovu?','Odjavi sve'))return;try{await api('logout-all',{})}catch(e){}S=null;show(false)};
let rz;addEventListener('resize',()=>{clearTimeout(rz);rz=setTimeout(()=>{if(S&&view==='home')renderHome()},150)});
show(false);load();setInterval(()=>{if(!$('app').hidden&&!openEdit)load()},15000);
</script>` + pwToggleJS + `</body></html>`
