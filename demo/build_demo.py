#!/usr/bin/env python3
"""Latica, cvećara: the demo site of Moba (since 0.20.1; before it, Pekara Mrvica).

The design, the season wheel and the bouquets are those of the Latica site; the
forms, the offer and the reviews go through Moba. The pages are made here; the
assets (css/, img/, slova/, js/latica.js) live in demo/sajt and are copied for a
real site.

  python3 demo/build_demo.py browser demo/sajt   the copy inside the demo on mobaweb.net
                                                 (/_moba/demo/), everything stays in the browser
  python3 demo/build_demo.py real DIR            the site an owner publishes with Moba
"""
import html, json, os, shutil, sys

MODE = sys.argv[1] if len(sys.argv) > 1 else "real"
HERE = os.path.dirname(os.path.abspath(__file__))
ASSETS = os.path.join(HERE, "sajt")
OUT = sys.argv[2] if len(sys.argv) > 2 else os.path.join(HERE, "..", "demo-sajt")
BROWSER = MODE == "browser"
MOBA = "https://mobaweb.net"
os.makedirs(OUT, exist_ok=True)
if os.path.abspath(OUT) != os.path.abspath(ASSETS):
    for d in ("css", "img", "slova", "js"):
        shutil.copytree(os.path.join(ASSETS, d), os.path.join(OUT, d), dirs_exist_ok=True)
os.makedirs(os.path.join(OUT, "js"), exist_ok=True)

PANEL = ' <a href="moba/" target="moba-demo-panel">Pogledaj u demo Mobi</a>' if BROWSER else ""
STRIP = ('<span><b>Demo u pregledaču</b><span class="long">: cvećara je primer, a sve što pošalješ ostaje u tvom pregledaču.</span></span><span class="dl"><a href="#vodic" data-vodic>Kako da probam?</a><a href="moba/" target="moba-demo-panel">Demo Moba</a></span>'
         if BROWSER else
         '<span><b>Demo sajt</b><span class="long">: cvećara je primer, a forme stvarno rade preko Mobe, sa računara vlasnika.</span></span><a href="kako-radi.html">Šta ovde radi Moba?</a>')
FOOT = ('Latica je primer cvećare. U ovom demou ništa ne napušta tvoj pregledač: porudžbine i poruke stižu u <a href="moba/" target="moba-demo-panel">demo Mobu</a>.'
        if BROWSER else
        'Latica je primer cvećare za prikaz Mobe: porudžbine sa ovog sajta se ne isporučuju.')

LOGO = ('<svg viewBox="0 0 32 32" width="28" height="28" aria-hidden="true"><g fill="none" stroke="currentColor" stroke-width="1.2">'
        '<path d="M16 30V13"/><path d="M16 17c-4 0-7-2-8-6 4-1 7 1 8 6z"/><path d="M16 17c4 0 7-2 8-6-4-1-7 1-8 6z"/>'
        '<ellipse cx="16" cy="8" rx="3.4" ry="5.4"/></g></svg>')

NAV = [("index.html#ponuda", "Buketi"), ("index.html#radionica", "Radionica"), ("zakazi.html", "Venčanja"),
       ("utisci.html", "Utisci"), ("kontakt.html", "Kontakt"), ("kako-radi.html", "Kako radi")]

# one list for the page, the order form and the script (js/buketi.js)
KAT = {"svakodnevno": "Za svaki dan", "proslava": "Proslave", "vencanje": "Venčanja", "suvo": "Suvo cveće"}
BUKETI = [
    dict(n="Nedeljni", f="svakodnevno", img="buket-nedeljni", d="Ono što je te nedelje najlepše. Ne biraš ti, biramo mi.", p="2.200 din", t="sezonski", alt="Rastresit buket sezonskog baštenskog cveća na radnom stolu cvećare"),
    dict(n="Kuhinjski", f="svakodnevno", img="buket-kuhinjski", d="Nizak, širok, staje na sto i ne smeta razgovoru.", p="1.800 din", t="nizak", alt="Nizak i širok buket kratkih stabljika za kuhinjski sto"),
    dict(n="Bez povoda", f="svakodnevno", img="buket-bez-povoda", d="Zelenilo i jedna boja. Za ljude koji ne vole gestove.", p="2.600 din", t="suzdržan", alt="Suzdržan buket od eukaliptusa i zelenila sa jednim tamnim cvetom"),
    dict(n="Božurov", f="proslava", img="buket-bozurov", d="Petnaest božura, ništa drugo. Maj i početak juna.", p="6.400 din", t="sezonski", alt="Buket od petnaest svetloroze božura, neki još zatvoreni"),
    dict(n="Rođendanski", f="proslava", img="buket-rodjendanski", d="Krupno, visoko, vidi se sa vrata.", p="4.500 din", t="veliki", alt="Krupan i visok rođendanski buket od dalija i gladiola u jakim bojama"),
    dict(n="Zahvalnica", f="proslava", img="buket-zahvalnica", d="Za profesorku, komšinicu, doktorku. Topao i pristojan.", p="3.200 din", t="poklon", alt="Uredan buket krem ruža i oker hrizantema umotan u papir"),
    dict(n="Mladin buket", f="vencanje", img="buket-mladin", d="Vezan da se drži jednom rukom celo veče. Proba je besplatna.", p="9.800 din", t="po meri", alt="Beli mladin buket od baštenskih ruža i đurđevka sa trakom"),
    dict(n="Sto za goste", f="vencanje", img="buket-sto-gosti", d="Nizak aranžman, ne krije lice preko puta. Cena po stolu.", p="3.400 din", t="po stolu", alt="Nizak beli aranžman za svadbeni sto, snimljen u visini stola"),
    dict(n="Reverni cvet", f="vencanje", img="buket-reverni", d="Za mladoženju i kumove. Pravimo ujutru na dan.", p="900 din", t="komad", alt="Reverni cvet od jednog pupoljka ruže i grančice eukaliptusa"),
    dict(n="Suvi venac", f="suvo", img="buket-suvi-venac", d="Lavanda, šaš i pamuk. Stoji na vratima godinu dana.", p="3.900 din", t="trajno", alt="Suvi venac od lavande, šaša i čaura pamuka"),
    dict(n="Snop lavande", f="suvo", img="buket-snop-lavande", d="Iz Bačke, brano u junu. Miris drži dve godine.", p="1.200 din", t="trajno", alt="Snop sušene lavande vezan kanapom"),
    dict(n="Sušena vaza", f="suvo", img="buket-susena-vaza", d="Bez vode, bez brige. Za kancelariju i za zaboravne.", p="4.200 din", t="trajno", alt="Aranžman od sušenih trava i fizalisa u prigušenim jesenjim tonovima"),
]
with open(os.path.join(OUT, "js", "buketi.js"), "w", encoding="utf-8") as f:
    f.write("/* Ugrađena ponuda (napravljeno skriptom demo/build_demo.py). Ako je u Mobi\n"
            "   kolekcija „buketi“, sajt prikazuje nju: cene i „ima / nema“ menja vlasnik. */\n")
    f.write("const KAT = " + json.dumps(KAT, ensure_ascii=False) + ";\n")
    f.write("const BUKETI = " + json.dumps(BUKETI, ensure_ascii=False, indent=0) + ";\n")

E = html.escape


def page(fname, title, desc, body, sub=True, head_extra=""):
    def links(cls=""):
        return "".join(f'<a href="{h}">{t}</a>' for h, t in NAV)
    doc = f"""<!DOCTYPE html>
<html lang="sr">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{E(title)}</title>
<meta name="description" content="{E(desc)}">
<link rel="icon" href="ikonica.svg" type="image/svg+xml">
<link rel="stylesheet" href="css/style.css">
<meta property="og:title" content="{E(title)}">
<meta property="og:description" content="{E(desc)}">
<meta property="og:image" content="img/buket-nedeljni.jpg">
<meta property="og:type" content="website">
{head_extra}</head>
<body{' class="sub"' if sub else ''}>

<a class="skip" href="#glavni">Preskoči na sadržaj</a>

<header class="nav{' is-stuck' if sub else ''}" id="nav">
  <div class="demo"><div class="wrap">{STRIP}</div></div>
  <div class="wrap nav__in">
    <a class="logo" href="index.html">
      <span class="logo__mark">{LOGO}</span>
      <span class="logo__txt">Latica</span>
    </a>
    <nav class="nav__links" aria-label="Glavni meni">{links()}</nav>
    <a class="btn btn--sm" href="poruci.html">Poruči buket</a>
    <button class="burger" id="burger" aria-label="Otvori meni" aria-expanded="false"><span></span><span></span></button>
  </div>
  <div class="drawer" id="drawer">{links()}<a href="poruci.html">Poruči buket</a></div>
</header>

<main id="glavni">
{body}
</main>

<footer class="foot">
  <div class="wrap foot__in">
    <span>{FOOT}</span>
    <span>Sajt objavljen <a href="{MOBA}/">Mobom</a>: sa sopstvenog računara, bez hostinga.</span>
  </div>
</footer>

<script src="js/buketi.js"></script>
<script src="js/latica.js"></script>
</body>
</html>
"""
    with open(os.path.join(OUT, fname), "w", encoding="utf-8") as f:
        f.write(doc)


def how(visitor, owner):
    """What the visitor does, and what the owner then sees in Moba."""
    return f'<div class="how"><div><b class="h">Posetilac</b>{visitor}</div><div><b class="h">Vlasnik, u Mobi</b>{owner}{PANEL}</div></div>'


HP = '<label class="hp" aria-hidden="true">Ne popunjavaj<input name="_gotcha" tabindex="-1" autocomplete="off"></label>'

# ---------------------------------------------------------------- home
cards = "".join(
    f'<article class="card"><div class="card__vis"><span class="card__tag">{E(b["t"])}</span>'
    f'<picture><source type="image/webp" srcset="img/{b["img"]}-sm.webp 400w, img/{b["img"]}.webp 800w" sizes="(max-width:760px) 92vw, (max-width:1180px) 44vw, 280px">'
    f'<img src="img/{b["img"]}-sm.jpg" width="800" height="800" alt="{E(b["alt"])}" loading="{"eager" if i < 2 else "lazy"}" decoding="async"></picture></div>'
    f'<div class="card__b"><h3>{E(b["n"])}</h3><p class="card__d">{E(b["d"])}</p><div class="card__f"><span class="card__p">{E(b["p"])}</span>'
    f'<a class="card__link" href="poruci.html?buket={b["img"]}">Poruči <span aria-hidden="true">→</span></a></div></div></article>'
    for i, b in enumerate(BUKETI))
wheel = "".join(f'<button role="tab" data-m="{i}">{m}</button>' for i, m in enumerate("jan feb mar apr maj jun jul avg sep okt nov dec".split()))

page("index.html", "Latica — cvećara | Beograd",
     "Latica je cvećara na Dorćolu. Sezonski buketi, aranžmani za venčanja, radionica vezivanja i dostava istog dana.", f"""
<section class="hero">
  <div class="hero__petals" id="petals" aria-hidden="true"></div>
  <div class="wrap hero__in">
    <p class="eyebrow">Cvećara od 2009 · Dorćol, Beograd</p>
    <h1 class="hero__title">Cveće koje<br><em>zna koji je</em><br>mesec.</h1>
    <p class="hero__lead">Ne držimo isto cveće cele godine. Kad nešto cveta kod nas, uzimamo iz bašte. Kad ne cveta, kažemo ti odakle je stiglo — pa biraš sam.</p>
    <nav class="quick" aria-label="Šta možeš ovde">
      <a class="btn" href="poruci.html">Poruči buket</a>
      <a class="btn btn--ghost" href="status.html">Prati porudžbinu</a>
      <a class="btn btn--ghost" href="zakazi.html">Zakaži dogovor</a>
      <a class="btn btn--ghost" href="poruci.html?izbor=radionica">Prijavi se na radionicu</a>
      <a class="btn btn--ghost" href="utisci.html">Ostavi utisak</a>
      <a class="btn btn--ghost" href="kontakt.html">Piši nam</a>
    </nav>
    <dl class="hero__facts">
      <div><dt>Dostava</dt><dd>istog dana do 18h</dd></div>
      <div><dt>Porudžbina</dt><dd>sa kodom za praćenje</dd></div>
      <div><dt>Sveže</dt><dd>3 isporuke nedeljno</dd></div>
    </dl>
  </div>
  <div class="hero__scroll" aria-hidden="true"><span></span></div>
</section>

<div class="band"><div class="wrap akcija">
  <p><b>Novogodišnji i božićni venci</b> — jela, cimet, suve narandže. Poruči do 14. januara.</p>
  <a href="akcija.html">Pogledaj vence →</a>
</div></div>

<section class="sezona" id="sezona">
  <div class="wrap">
    <div class="sec-head">
      <p class="eyebrow">01 — Herbarijum</p>
      <h2>Šta imamo u <span id="mesecNaziv">ovom mesecu</span></h2>
      <p class="sec-lead">Klikni na mesec i vidi šta tada držimo. Uz svaku vrstu piše odakle stvarno dolazi — jer u januaru kod nas ništa ne cveta, i nećemo se praviti da cveta.</p>
      <div class="legend"><span class="lg lg--basta">iz bašte</span><span class="lg lg--plastenik">iz plastenika</span><span class="lg lg--uvoz">uvoz</span><span class="lg lg--suvo">suvo</span></div>
    </div>
    <div class="wheel" role="tablist" aria-label="Izbor meseca">{wheel}</div>
    <div class="specimens" id="specimens"></div>
  </div>
</section>

<section class="ponuda" id="ponuda">
  <div class="wrap">
    <div class="sec-head">
      <p class="eyebrow">02 — Ponuda</p>
      <h2>Buketi</h2>
      <p class="sec-lead">Cene su za srednju veličinu. Svaki buket možemo da uvećamo ili smanjimo — reci nam budžet i mi se snađemo.</p>
    </div>
    <p class="src" id="ponudaIzvor" hidden>Ponuda dolazi iz Mobe (Podaci → buketi): kad vlasnica promeni cenu ili označi da nečega nema, sajt se osveži za par sekundi, bez nove objave.</p>
    <div class="filters" id="filters">
      <button class="chip is-on" data-f="sve">Sve</button><button class="chip" data-f="svakodnevno">Za svaki dan</button><button class="chip" data-f="proslava">Proslave</button><button class="chip" data-f="vencanje">Venčanja</button><button class="chip" data-f="suvo">Suvo cveće</button>
    </div>
    <div class="grid" id="grid">{cards}</div>
    {how("Bira buket i poručuje ga sa kodom za praćenje. Buket kojeg trenutno nema ne može da poruči.",
         "Ponuda je javna kolekcija <b>buketi</b>: cenu, opis i „ima / nema“ menja u Mobi, kao u tabeli.")}
  </div>
</section>

<section class="radionica" id="radionica">
  <div class="wrap radionica__in">
    <div class="radionica__txt">
      <p class="eyebrow">03 — Radionica</p>
      <h2>Nauči da vežeš<br><em>svoj buket</em></h2>
      <p>Subotom ujutru, šest mesta, dva sata. Doneseš kafu, mi donesemo makaze i cveće sa pijace. Odlaziš sa buketom koji si sam napravio i sa znanjem koje ostaje.</p>
      <ul class="tick"><li>Sav materijal je uključen</li><li>Bez predznanja — počinjemo od stabljike</li><li>2.400 din po osobi</li></ul>
      <a class="btn" href="poruci.html?izbor=radionica">Prijavi se za subotu</a>
      {how("Prijavljuje se na istoj formi kao za buket.", "Prijave stižu u <b>Podaci → prijave</b>, privatnu tabelu sa izvozom u Excel.")}
    </div>
    <div class="radionica__vis" aria-hidden="true">
      <div class="stems"><span style="--d:0s"></span><span style="--d:.4s"></span><span style="--d:.8s"></span><span style="--d:1.2s"></span><span style="--d:1.6s"></span><span style="--d:2s"></span></div>
      <p class="vis-label">šest pari makaza, subotom u 10</p>
    </div>
  </div>
</section>

<section class="kontakt" id="vencanja">
  <div class="wrap kontakt__in">
    <div class="kontakt__side">
      <p class="eyebrow">04 — Venčanja i utisci</p>
      <h2>Venčanje?<br>Dođi na dogovor.</h2>
      <p class="sec-lead">Pola sata u radnji, uz cveće koje tada imamo. Izaberi slobodan termin — dva para nikad ne dobiju isti.</p>
      <div class="hero__cta"><a class="btn" href="zakazi.html">Zakaži dogovor</a><a class="btn btn--ghost" href="utisci.html">Šta kažu mladenci</a></div>
    </div>
    <div class="revs" id="utisci" data-max="2">
      <figure class="rev"><div class="stars">★★★★★</div><p>Mladin buket je izdržao celo veče, i fotografa.</p><b>Tamara</b></figure>
      <figure class="rev"><div class="stars">★★★★★</div><p>Nedeljni buket mi stigne na posao i cela kancelarija pita odakle je.</p><b>Dušan</b></figure>
    </div>
  </div>
</section>
""", sub=False, head_extra='<link rel="preload" as="image" href="img/buket-nedeljni-sm.webp" type="image/webp">\n')

# ---------------------------------------------------------------- order: one form, three destinations
grp = lambda k: f'<optgroup label="Buketi iz naše ponude — {KAT[k].lower()}">' + "".join(
    f'<option value="{E(b["n"])} · {E(b["p"])}" data-id="{b["img"]}">{E(b["n"])} · {E(b["p"])}</option>' for b in BUKETI if b["f"] == k) + '</optgroup>'
opts = ('<option value="">— izaberi —</option>'
        '<optgroup label="Buket po posebnoj želji"><option value="drugo">Opiši mi šta želiš</option></optgroup>'
        '<optgroup label="Prijava za radionicu"><option value="radionica">Vezivanje buketa, subotom u 10h</option></optgroup>'
        + "".join(grp(k) for k in KAT))
page("poruci.html", "Poruči buket · Latica cvećara",
     "Poruči buket za preuzimanje ili dostavu po Beogradu, prijavi se na radionicu ili opiši buket po želji. Posle porudžbine dobijaš kod za praćenje.", f"""
<section class="pg"><div class="wrap cols">
  <div>
    <p class="eyebrow">Porudžbina</p>
    <h1>Poruči buket</h1>
    <p class="lead">Gotov buket je porudžbina: odmah dobijaš <b>kod</b> i njime pratiš da li je vezan, poslat i isporučen. Radionica i buket po želji idu kao prijava i upit.</p>
    <form class="form" id="form" action="_forms/porudzbina" method="post" novalidate>
      <div class="f-row">
        <label>Ime<input type="text" name="ime" autocomplete="name" placeholder="Ime i prezime" required></label>
        <label>Telefon<input type="tel" name="telefon" inputmode="tel" autocomplete="tel" placeholder="064 123 4567" required></label>
      </div>
      <label>Mejl, za obaveštenja (nije obavezno)<input type="email" name="email" autocomplete="email" placeholder="ime@primer.rs"></label>
      <label>Šta te zanima<select name="buket" id="buket">{opts}</select></label>
      <div class="pick" id="pick" hidden>
        <img class="pick__img" id="pickImg" alt="" width="80" height="80" decoding="async">
        <div class="pick__txt"><p class="pick__n" id="pickN"></p><p class="pick__d" id="pickD"></p></div>
        <span class="pick__p" id="pickP"></span>
      </div>
      <div class="custom" id="buketBlok">
        <div class="f-row">
          <label>Dan<input type="date" name="dan" id="dan"></label>
          <label>Vreme<select name="vreme"><option>9–12 h</option><option>12–15 h</option><option>15–18 h</option></select></label>
        </div>
        <div class="f-row">
          <label>Preuzimanje<select name="preuzimanje" id="nacin"><option>Preuzimam u radnji</option><option>Dostava na adresu</option></select></label>
          <label id="adresaLbl" hidden>Adresa za dostavu<input type="text" name="adresa" autocomplete="street-address" placeholder="Ulica i broj, sprat"></label>
        </div>
        <label>Poruka na kartici<input type="text" name="kartica" maxlength="160" placeholder="npr. Srećan rođendan, mama!"></label>
      </div>
      <div class="custom custom--rad" id="radBlok" hidden>
        <div class="f-row">
          <label>Termin<select name="termin" id="termin"></select></label>
          <label>Broj osoba<select name="osoba"><option value="1">1 osoba</option><option value="2">2 osobe</option><option value="3">3 osobe</option><option value="4">4 osobe</option></select></label>
        </div>
        <p class="hint">Subotom u 10h · 2 sata · 2.400 din po osobi · materijal uključen · šest mesta</p>
      </div>
      <div class="custom" id="custom" hidden>
        <label>Prilika<select name="prilika"><option>Bez posebnog povoda</option><option>Rođendan</option><option>Godišnjica</option><option>Venčanje</option><option>Sahrana</option><option>Poslovni poklon</option></select></label>
        <label>Budžet<div class="range"><input type="range" name="budzet" min="1500" max="15000" step="500" value="4000" id="range"><output id="rangeOut">4.000 din</output></div></label>
      </div>
      <label><span id="porukaLbl">Napomena</span><textarea name="poruka" id="poruka" rows="4"></textarea></label>
      {HP}
      <input type="hidden" name="_next" value="hvala.html">
      <button class="btn btn--full" type="submit" id="posalji">Poruči buket</button>
      <p class="msg" id="formNote" role="status" hidden></p>
    </form>
  </div>
  <div>
    {how("Šalje jednu formu. Gotov buket postaje porudžbina sa kodom (npr. <code>K7QX-2M4P</code>), buket po želji upit, a radionica prijava.",
         "Porudžbina i upit stižu u <b>Poruke</b>, šifrovani. Status porudžbine (Primljeno, U pripremi, Poslato, Isporučeno…) menja jednim klikom, a kupac ga vidi svojim kodom; ako je ostavio mejl, Moba mu javi i mejlom. Prijava za radionicu ide u <b>Podaci → prijave</b>.")}
    <p style="margin-top:26px"><a class="card__link" href="status.html">Već imaš kod? Proveri porudžbinu →</a></p>
  </div>
</div></section>
""")

# ---------------------------------------------------------------- order status
page("status.html", "Gde je moj buket? · Latica cvećara", "Proveri status porudžbine buketa kodom koji si dobio posle porudžbine.", f"""
<section class="pg"><div class="wrap narrow">
  <p class="eyebrow">Praćenje</p>
  <h1>Gde je moj buket?</h1>
  <p class="lead">Upiši kod koji si dobio posle porudžbine.</p>
  <form class="form" id="statusForma" action="_status" method="get">
    <label>Kod porudžbine<input name="k" required autocomplete="off" placeholder="npr. K7QX-2M4P" style="text-transform:uppercase"></label>
    <button class="btn" type="submit">Proveri</button>
    <p id="statusOdgovor" class="msg" hidden role="status"></p>
  </form>
  {how("Upisuje kod i vidi status, i kad je računar cvećare ugašen.",
       "Menja status porudžbine u Porukama, uz kratku napomenu („kurir kreće u 14 h“). Kapija čuva samo otisak koda i status, ne i porudžbinu.")}
</div></section>
""")

# ---------------------------------------------------------------- booking
page("zakazi.html", "Venčanja: zakaži dogovor · Latica cvećara", "Zakaži pola sata u cvećari za dogovor o cveću za venčanje: buket, reverni cvetovi i stolovi.", f"""
<section class="pg"><div class="wrap cols">
  <div>
    <p class="eyebrow">Venčanja</p>
    <h1>Dogovor za <em>venčanje</em></h1>
    <p class="lead">Pola sata u radnji: pokažemo šta cveta u mesecu venčanja, dogovorimo buket, revere i stolove. Proba mladinog buketa je besplatna.</p>
    <div data-moba-termini="termini"></div>
    <script src="_book.js" defer></script>
  </div>
  <div>
    {how("Bira dan i vreme, upisuje ime i kontakt i dobija kod za proveru i otkazivanje.",
         "Radno vreme, trajanje i neradne dane podešava u kartici <b>Rezervacije</b>. Kapija pazi da dva para ne dobiju isti termin, i kad je računar ugašen. Termin dogovoren telefonom upisuje sama.")}
  </div>
</div></section>
""")

# ---------------------------------------------------------------- reviews (moderated)
page("utisci.html", "Utisci · Latica cvećara", "Šta kažu kupci i mladenci o buketima Latice. Ostavi i ti utisak.", f"""
<section class="pg"><div class="wrap">
  <p class="eyebrow">Utisci</p>
  <h1>Šta kažu kupci</h1>
  <div class="revs" id="utisci">
    <figure class="rev"><div class="stars">★★★★★</div><p>Mladin buket je izdržao celo veče, i fotografa.</p><b>Tamara</b></figure>
    <figure class="rev"><div class="stars">★★★★★</div><p>Nedeljni buket mi stigne na posao i cela kancelarija pita odakle je.</p><b>Dušan</b></figure>
  </div>
</div></section>
<section class="pg"><div class="wrap narrow">
  <h2>Ostavi utisak</h2>
  <form class="form" action="_data/recenzije" method="post" data-ajax="Hvala! Utisak se pojavljuje kad ga odobrimo.">
    <div class="f-row">
      <label>Ime<input name="ime" required maxlength="40"></label>
      <label>Ocena<select name="ocena"><option value="5">★★★★★</option><option value="4">★★★★</option><option value="3">★★★</option><option value="2">★★</option><option value="1">★</option></select></label>
    </div>
    <label>Utisak<textarea name="tekst" required maxlength="400" rows="4"></textarea></label>
    {HP}
    <button class="btn" type="submit">Pošalji utisak</button>
    <p class="msg" hidden role="status"></p>
  </form>
  {how("Piše utisak; ne pojavljuje se odmah.",
       "Utisak čeka u <b>Podaci → recenzije</b> (kolekcija „uz odobrenje“). Kad ga odobri, odmah je na sajtu, bez nove objave.")}
</div></section>
""")

# ---------------------------------------------------------------- contact (works without JavaScript)
page("kontakt.html", "Kontakt · Latica cvećara", "Latica cvećara, Cara Dušana 41, Dorćol, Beograd. Radimo od ponedeljka do subote 9–20, nedeljom 10–15.", f"""
<section class="pg"><div class="wrap kontakt__in">
  <div class="kontakt__side">
    <p class="eyebrow">Kontakt</p>
    <h1>Dođi ili<br>nam piši</h1>
    <address>
      <p><strong>Cara Dušana 41</strong><br>Dorćol, Beograd</p>
      <p>Pon–Sub &nbsp;09–20<br>Ned &nbsp;10–15</p>
      <p><a href="tel:+381600000000">060 000 0000</a></p>
    </address>
  </div>
  <div>
    <form class="form" action="_forms/kontakt" method="post" data-ajax="Poruka je poslata. Odgovaramo istog dana.">
      <div class="f-row">
        <label>Ime<input name="ime" required autocomplete="name"></label>
        <label>Mejl<input name="email" type="email" required autocomplete="email"></label>
      </div>
      <label>Poruka<textarea name="poruka" required rows="5"></textarea></label>
      {HP}
      <input type="hidden" name="_next" value="hvala.html">
      <button class="btn" type="submit">Pošalji poruku</button>
      <p class="msg" hidden role="status"></p>
    </form>
    {how("Šalje poruku; forma radi i bez JavaScript-a (obična HTML forma).",
         "Poruka stiže u Poruke, šifrovana ključem njene Mobe, a odgovara iz Mobe mejlom. Ako je računar ugašen, poruka čeka šifrovana na kapiji. Neželjene poruke Moba sama sklanja u „Neželjeno“.")}
  </div>
</div></section>
""")

# ---------------------------------------------------------------- expiring page
page("akcija.html", "Novogodišnji venci · Latica cvećara", "Novogodišnji i božićni venci od jele, cimeta i suvih narandži. Porudžbine do 14. januara.", f"""
<section class="pg"><div class="wrap cols">
  <div>
    <p class="eyebrow">Do 14. januara</p>
    <h1>Venci za <em>praznike</em></h1>
    <p class="lead">Jela, cimet, suve narandže i šišarke, vezani na grani vrbe. Stoje na vratima do Bogojavljenja i mirišu na kuću u decembru.</p>
    <p><a class="btn" href="poruci.html?izbor=drugo">Poruči venac</a></p>
  </div>
  <div>
    <picture><source type="image/webp" srcset="img/buket-suvi-venac-sm.webp 400w, img/buket-suvi-venac.webp 800w" sizes="(max-width:900px) 92vw, 460px">
    <img src="img/buket-suvi-venac-sm.jpg" width="800" height="800" alt="Venac od suvog bilja na drvenom stolu"></picture>
  </div>
</div>
<div class="wrap">
  {how("Vidi ponudu dok traje. Posle 14. januara na ovoj adresi piše „Stranica više nije dostupna“.",
       "Ništa ne briše: u stranici je oznaka <code>moba-expires</code>, i kapija je posle tog trenutka sama skloni, i kad je računar ugašen.")}
</div></section>
""", head_extra='<meta name="moba-expires" content="2027-01-14 23:59">\n')

# ---------------------------------------------------------------- thanks (forms without JavaScript)
page("hvala.html", "Hvala · Latica cvećara", "Poruka je primljena.", """
<section class="pg"><div class="wrap narrow">
  <h1>Hvala!</h1>
  <p class="lead">Stiglo je. Ako si poručio buket, kod za praćenje je u adresi ove stranice; javljamo se ako nešto treba da dogovorimo.</p>
  <p><a class="btn" href="index.html">Nazad na početnu</a></p>
</div></section>
""")

# ---------------------------------------------------------------- how it works
rows = [
    ("Sajt sa računara", "Ove stranice su fascikla na računaru cvećare. Moba ih objavljuje jednim klikom; nema hostinga, FTP-a ni servera.", "index.html"),
    ("Porudžbine sa kodom", "Kupac dobija kod i prati buket do isporuke; vlasnica menja status u Mobi.", "poruci.html"),
    ("Upiti i poruke", "Buket po želji i kontakt stižu u Mobu, šifrovani. Kad je računar ugašen, čekaju na kapiji.", "kontakt.html"),
    ("Rezervacija termina", "Dogovori za venčanja po radnom vremenu; kapija ne dozvoljava isti termin dvaput.", "zakazi.html"),
    ("Ponuda iz Mobe", "Buketi i cene su javna kolekcija: izmena u Mobi je na sajtu za par sekundi.", "index.html#ponuda"),
    ("Prijave u tabelu", "Prijave na radionicu idu u privatnu tabelu sa izvozom u Excel.", "poruci.html?izbor=radionica"),
    ("Utisci uz odobrenje", "Posetilac piše, vlasnica odobrava, sajt prikazuje.", "utisci.html"),
    ("Stranica koja ističe", "Praznična ponuda sama nestaje posle zadatog datuma.", "akcija.html"),
    ("SEO i brzina", "Moba proverava naslove, opise i težinu stranica i predlaže tekst; slova su na sajtu, ne sa Google-a.", "index.html"),
]
feats = "".join(f'<div class="feat"><h3><a href="{h}">{E(t)}</a></h3><p>{E(d)}</p></div>' for t, d, h in rows)
page("kako-radi.html", "Šta ovde radi Moba · Latica cvećara", "Šta na ovom demo sajtu cvećare radi Moba: porudžbine sa kodom, termini, ponuda iz Mobe, prijave i utisci.", f"""
<section class="pg"><div class="wrap">
  <p class="eyebrow">Iza sajta</p>
  <h1>Šta ovde radi <em>Moba</em></h1>
  <p class="lead">Ovaj sajt je obična fascikla sa HTML stranicama na računaru. Sve ispod radi bez programiranja servera: Moba i kapija mobaweb.net rade ostalo.</p>
  <div class="feats">{feats}</div>
</div></section>
<section class="pg"><div class="wrap narrow">
  <h2>Šta vlasnica vidi i radi</h2>
  <p class="lead">Poruke, porudžbine sa statusom, termine, prijave i utiske, statistiku poseta i pretrage, i koliko računara čuva kopiju sajta. Sve je u Mobi, na njenom računaru; kapija ne čita poruke. Kad je računar ugašen, sajt radi u poslednjoj objavljenoj verziji, a porudžbine i termini se primaju i čekaju šifrovani.</p>
  <div class="hero__cta"><a class="btn" href="{MOBA}/pristup.html#preuzimanje">Preuzmi Mobu</a><a class="btn btn--ghost" href="{MOBA}/cene.html">Cene i ograničenja</a></div>
</div></section>
""")

with open(os.path.join(OUT, "ikonica.svg"), "w") as f:
    f.write('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="#F6F3ED"/>'
            '<g fill="none" stroke="#1B3A2F" stroke-width="1.6"><path d="M16 30V13"/><path d="M16 17c-4 0-7-2-8-6 4-1 7 1 8 6z"/>'
            '<path d="M16 17c4 0 7-2 8-6-4-1-7 1-8 6z"/><ellipse cx="16" cy="8" rx="3.4" ry="5.4"/></g></svg>')
if not BROWSER:
    with open(os.path.join(OUT, "robots.txt"), "w") as f:
        f.write("User-agent: *\nAllow: /\n")
print("ok", MODE, OUT)
