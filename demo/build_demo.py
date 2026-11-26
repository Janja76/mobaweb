#!/usr/bin/env python3
"""Pekara Mrvica: builds the demo site's pages into ../demo-sajt (plain HTML)."""
import os, html

import sys
# real: the site the owner publishes with Moba; browser: the copy inside the
# demo on mobaweb.net (/_moba/demo/), where everything stays in the browser
MODE = sys.argv[1] if len(sys.argv) > 1 else "real"
OUT = sys.argv[2] if len(sys.argv) > 2 else os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "demo-sajt")
os.makedirs(os.path.join(OUT, "slike"), exist_ok=True)
MOBA = "https://mobaweb.net"
BROWSER = MODE == "browser"
STRIP = ('<span><b>Demo u pregledaču</b><span class="long">: pekara je izmišljena, a sve što pošalješ ostaje u tvom pregledaču.</span></span><a href="moba/" target="moba-demo-panel">Pogledaj kako to vidi vlasnik, u Mobi</a>'
         if BROWSER else
         '<span><b>Demo sajt</b><span class="long">: pekara je izmišljena, a sve na sajtu stvarno radi preko Mobe, sa računara vlasnika.</span></span><a href="kako-radi.html">Šta ovde radi Moba?</a>')
FOOT = ('Pekara Mrvica je izmišljena. U ovom demou ništa ne napušta tvoj pregledač: poruke i porudžbine stižu u <a href="moba/" target="moba-demo-panel">demo Mobu</a>.'
        if BROWSER else
        'Pekara Mrvica je izmišljena pekara za prikaz Mobe. Porudžbine i termini sa ovog sajta se ne isporučuju.')

LOGO = '<svg viewBox="0 0 32 32" aria-hidden="true"><ellipse cx="16" cy="19" rx="14" ry="9" fill="#9a5a24"/><ellipse cx="16" cy="17.5" rx="12.5" ry="7" fill="#c07a3a"/><path d="M9 14.5c1.5 2 1.5 4 0 6M14 13.5c1.5 2.3 1.5 4.6 0 7M19 13.5c1.5 2.3 1.5 4.6 0 7M24 14.5c1.5 2 1.5 4 0 6" stroke="#f6dfb4" stroke-width="1.6" fill="none" stroke-linecap="round"/></svg>'

NAV = [("index.html", "Početna"), ("poruci.html", "Poruči"), ("zakazi.html", "Zakaži"),
       ("radionica.html", "Radionica"), ("recenzije.html", "Utisci"), ("kontakt.html", "Kontakt"),
       ("kako-radi.html", "Kako radi")]


def page(fname, title, desc, body, head_extra="", js=""):
    nav = "".join(f'<a href="{h}">{t}</a>' for h, t in NAV)
    doc = f"""<!doctype html>
<html lang="sr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Demo · {html.escape(title)} · Pekara Mrvica</title>
<meta name="description" content="{html.escape(desc)}">
<link rel="icon" href="ikonica.svg" type="image/svg+xml">
<link rel="stylesheet" href="stil.css">
{head_extra}</head>
<body>
<div class="stick"><div class="demo"><div class="wrap">{STRIP}</div></div>
<header class="top"><div class="wrap"><a class="logo" href="index.html">{LOGO}Pekara Mrvica</a><nav class="menu" aria-label="Meni">{nav}</nav></div></header></div>
<main>
{body}
</main>
<footer><div class="wrap"><span>{FOOT}</span><span>Sajt objavljen <a href="{MOBA}/">Mobom</a>: sa sopstvenog računara, bez hostinga.</span></div></footer>
<script src="demo.js" defer></script>{js}
</body>
</html>
"""
    with open(os.path.join(OUT, fname), "w", encoding="utf-8") as f:
        f.write(doc)


def how(visitor, owner):
    """What the visitor does and what the owner then sees in Moba."""
    more = ' <a href="moba/" target="moba-demo-panel">Pogledaj u demo Mobi</a>' if BROWSER else ""
    return f'<div class="how"><div><b>Posetilac</b>{visitor}</div><div><b>Vlasnik, u Mobi</b>{owner}{more}</div></div>'


HP = '<label class="hp" aria-hidden="true">Ne popunjavaj<input name="_gotcha" tabindex="-1" autocomplete="off"></label>'

# ---------------------------------------------------------------- home
page("index.html", "Početna", "Pekara Mrvica: hleb, kifle i torte iz kraja. Demo sajt koji radi preko Mobe.", f"""
<section class="hero"><div class="wrap">
 <div>
  <h1>Hleb iz kraja, pečen pre sedam.</h1>
  <p class="lead">Poruči za preuzimanje, zakaži degustaciju torti ili se prijavi na radionicu kvasa. Sve ide pravo na računar pekara, a sajt radi i kad je računar ugašen.</p>
  <div class="row"><a class="btn" href="poruci.html">Poruči za preuzimanje</a><a class="btn ghost" href="zakazi.html">Zakaži degustaciju</a></div>
 </div>
 <img src="slike/hleb.jpg" width="1800" height="1200" alt="Tri vekne domaćeg hleba sa zarezanom korom">
</div></section>

<section class="s"><div class="wrap">
 <h2>Danas u ponudi</h2>
 <p class="note" id="ponudaIzvor" hidden>Ponuda dolazi iz Mobe (Podaci → proizvodi): pekar promeni cenu ili „nema danas“ u Mobi, i sajt se osveži za par sekundi, bez nove objave.</p>
 <div class="grid" id="ponuda">
  <div class="item"><h3>Raženi hleb</h3><div class="price">220 din</div><p>Kiselo testo, 24 sata fermentacije.</p></div>
  <div class="item"><h3>Kifle sa sirom</h3><div class="price">60 din</div><p>Mlade, mekane, sa domaćim sirom.</p></div>
  <div class="item"><h3>Bela vekna</h3><div class="price">90 din</div><p>Klasična, za svaki dan.</p></div>
 </div>
</div></section>

<section class="s"><div class="wrap">
 <h2>Iz pekare</h2>
 <div class="gal">
  <img src="slike/kifle.jpg" width="1800" height="1200" alt="Kifle na plehu" loading="lazy">
  <img src="slike/torta.jpg" width="1800" height="1200" alt="Dve čokoladne torte" loading="lazy">
  <img src="slike/hleb.jpg" width="1800" height="1200" alt="Hleb sa zarezanom korom" loading="lazy">
 </div>
 <p class="note" style="margin-top:12px">Slike su na računaru pekara velike (1800 px). Moba pri objavi sama napravi i manje kopije, pa telefon preuzme onu koja mu treba.</p>
</div></section>

<section class="s dark"><div class="wrap">
 <h2>Akcija do kraja godine</h2>
 <p>Svakog petka posle 18 h, sav preostali hleb upola cene. <a href="akcija.html">Pogledaj akciju</a> (stranica sama nestaje posle 31. decembra).</p>
</div></section>
""", js='\n<script src="ponuda.js" defer></script>')

# ---------------------------------------------------------------- order
page("poruci.html", "Poruči", "Poruči hleb i peciva za preuzimanje i dobij kod za proveru porudžbine.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Poruči za preuzimanje</h1>
 <p class="lead">Posle slanja dobijaš <b>kod porudžbine</b>. Njime u svakom trenutku proveriš da li je spremna.</p>
 <form class="f" action="_forms/porudzbina" method="post" data-ajax="Porudžbina je primljena. Javićemo kad bude spremna.">
  <label>Ime i prezime<input name="ime" required autocomplete="name"></label>
  <div class="two"><label>Telefon<input name="telefon" type="tel" required autocomplete="tel"></label><label>Mejl (za obaveštenja)<input name="email" type="email" autocomplete="email"></label></div>
  <label>Šta poručuješ<textarea name="porudzbina" required placeholder="npr. 2 raženi hleba, 6 kifli sa sirom"></textarea></label>
  <div class="two"><label>Dan preuzimanja<input name="dan" type="date" required></label>
  <label>Vreme<select name="vreme"><option>7–9 h</option><option>9–12 h</option><option>12–16 h</option><option>16–19 h</option></select></label></div>
  {HP}
  <input type="hidden" name="_next" value="hvala.html">
  <button class="btn" type="submit">Pošalji porudžbinu</button>
  <div class="out msg" hidden role="status"></div>
 </form>
 {how("Šalje porudžbinu i odmah dobija kod (npr. <code>K7QX-2M4P</code>) i link za proveru statusa.",
      "Porudžbina stiže u Poruke, šifrovana. Pekar menja status (Primljeno, U pripremi, Spremno za preuzimanje…) i kupac to vidi kodom; uz mejl nalog Moba kupcu javlja i mejlom.")}
 <p style="margin-top:22px"><a href="status.html">Već imaš kod? Proveri porudžbinu.</a></p>
</div></section>

<section class="s"><div class="wrap">
 <h2>Pitanje ili veća narudžbina</h2>
 <p>Za proslave, ketering ili ako nisi siguran šta da poručiš: pošalji upit, bez koda, i javićemo se.</p>
 <form class="f" action="_forms/upit" method="post" data-ajax="Upit je poslat. Odgovor stiže na mejl ili telefon.">
  <div class="two"><label>Ime<input name="ime" required></label><label>Mejl ili telefon<input name="kontakt" required></label></div>
  <label>Za kada i za koliko osoba<input name="prilika" placeholder="npr. subota, rođendan za 20 osoba"></label>
  <label>Upit<textarea name="poruka" required></textarea></label>
  {HP}
  <button class="btn" type="submit">Pošalji upit</button>
  <div class="out msg" hidden role="status"></div>
 </form>
 {how("Šalje upit kao običnu poruku, bez koda.", "Upit stiže u Poruke kao svaka poruka sa forme. Moba javlja obaveštenjem, a po želji i mejlom.")}
</div></section>
""")

# ---------------------------------------------------------------- status
page("status.html", "Status porudžbine", "Proveri status porudžbine kodom.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Gde je moja porudžbina?</h1>
 <p class="lead">Upiši kod koji si dobio posle slanja porudžbine.</p>
 <form class="f" id="statusForma" action="_status" method="get">
  <label>Kod porudžbine<input name="k" required autocomplete="off" placeholder="npr. K7QX-2M4P" style="text-transform:uppercase"></label>
  <button class="btn" type="submit">Proveri</button>
  <div id="statusOdgovor" class="msg" hidden role="status"></div>
 </form>
 {how("Upisuje kod i vidi status, i kad je računar pekara ugašen.", "Status menja kod porudžbine u Porukama, uz kratku napomenu („spremno od 15 h“). Kapija čuva samo otisak koda i status, ne i porudžbinu.")}
</div></section>
""")

# ---------------------------------------------------------------- booking
page("zakazi.html", "Zakaži degustaciju", "Zakaži termin za degustaciju torti.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Degustacija torti</h1>
 <p class="lead">Dođi da probaš torte pre nego što poručiš za proslavu. Izaberi slobodan termin; zauzeti termini se ne nude.</p>
 <div data-moba-termini="termini"></div>
 <script src="_book.js" defer></script>
 {how("Bira dan i vreme, upisuje ime i kontakt i dobija kod za proveru i otkazivanje termina.", "Radno vreme, trajanje termina i neradne dane podešava u kartici Rezervacije. Kapija pazi da dvoje ne dobije isti termin, i kad je računar ugašen. Termin zakazan telefonom vlasnik upisuje sam.")}
</div></section>
""")

# ---------------------------------------------------------------- workshop (private collection)
page("radionica.html", "Radionica kiselog testa", "Prijava na radionicu kiselog testa.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Radionica: hleb od kiselog testa</h1>
 <p class="lead">Subotom u 10 h, tri sata, do 8 polaznika. Nosiš kući svoj kvasac i veknu.</p>
 <form class="f" action="_data/prijave" method="post" data-ajax="Prijava je primljena. Potvrdu šaljemo dan pre radionice.">
  <div class="two"><label>Ime i prezime<input name="ime" required></label><label>Telefon<input name="telefon" type="tel" required></label></div>
  <div class="two"><label>Datum<select name="datum"><option>6. decembar</option><option>13. decembar</option><option>20. decembar</option></select></label>
  <label>Broj osoba<input name="broj_osoba" type="number" min="1" max="4" value="1"></label></div>
  <label>Iskustvo sa kvascem<select name="iskustvo"><option>Nikad nisam pravio</option><option>Pravio sam par puta</option><option>Redovno pečem</option></select></label>
  {HP}
  <button class="btn" type="submit">Prijavi se</button>
  <div class="out msg" hidden role="status"></div>
 </form>
 {how("Šalje prijavu kao formu.", "Prijave stižu u <b>Podaci → prijave</b>, privatnu tabelu koju vidi samo vlasnik, sa izvozom u CSV (Excel). Dobro za spiskove, porudžbine i evidencije.")}
</div></section>
""")

# ---------------------------------------------------------------- reviews (moderated)
page("recenzije.html", "Utisci", "Utisci kupaca Pekare Mrvica.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Utisci kupaca</h1>
 <div class="grid" id="recenzije">
  <div class="rev"><div class="stars">★★★★★</div><p>Najbolji raženi u kraju, i kora i sredina.</p><b>Jelena</b></div>
  <div class="rev"><div class="stars">★★★★☆</div><p>Kifle nestanu pre nego što stignem kući.</p><b>Marko</b></div>
 </div>
</div></section>
<section class="s"><div class="wrap">
 <h2>Ostavi utisak</h2>
 <form class="f" action="_data/recenzije" method="post" data-ajax="Hvala! Utisak se pojavljuje kad ga pekar odobri.">
  <div class="two"><label>Ime<input name="ime" required maxlength="40"></label>
  <label>Ocena<select name="ocena"><option value="5">★★★★★</option><option value="4">★★★★</option><option value="3">★★★</option><option value="2">★★</option><option value="1">★</option></select></label></div>
  <label>Utisak<textarea name="tekst" required maxlength="400"></textarea></label>
  {HP}
  <button class="btn" type="submit">Pošalji utisak</button>
  <div class="out msg" hidden role="status"></div>
 </form>
 {how("Piše utisak; ne pojavljuje se odmah.", "Utisak čeka u <b>Podaci → recenzije</b> (kolekcija „uz odobrenje“). Kad ga vlasnik odobri, odmah se vidi na sajtu, bez nove objave.")}
</div></section>
""", js='\n<script src="utisci.js" defer></script>')

# ---------------------------------------------------------------- contact
page("kontakt.html", "Kontakt", "Kontakt Pekare Mrvica.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Kontakt</h1>
 <p class="lead">{"Pekara Mrvica je izmišljena; poruka ostaje u tvom pregledaču i stiže u <a href=\"moba/\" target=\"moba-demo-panel\">demo Mobu</a>." if BROWSER else "Pekara Mrvica je izmišljena, ali poruka stvarno stiže: na računar vlasnika ovog demo sajta."}</p>
 <form class="f" action="_forms/kontakt" method="post" data-ajax="Poruka je poslata.">
  <div class="two"><label>Ime<input name="ime" required></label><label>Mejl<input name="email" type="email" required></label></div>
  <label>Poruka<textarea name="poruka" required></textarea></label>
  {HP}
  <input type="hidden" name="_next" value="hvala.html">
  <button class="btn" type="submit">Pošalji</button>
  <div class="out msg" hidden role="status"></div>
 </form>
 {how("Šalje poruku; radi i bez JavaScript-a (obična HTML forma).",
      "Poruka stiže u Poruke, šifrovana ključem njegove Mobe. Ako je računar ugašen, čeka šifrovana na kapiji. Neželjene poruke (reči, previše linkova) Moba sama sklanja u „Neželjeno“.")}
</div></section>
""")

# ---------------------------------------------------------------- expiring page
page("akcija.html", "Akcija petkom", "Petkom posle 18 h hleb upola cene, do kraja godine.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Petkom posle 18 h: hleb upola cene</h1>
 <p class="lead">Sav hleb koji ostane posle 18 h petkom prodajemo upola cene, do kraja godine.</p>
 <img src="slike/kifle.jpg" width="1800" height="1200" alt="Kifle na plehu" style="border-radius:16px;margin:10px 0 20px">
 {how("Vidi akciju dok traje. Posle 31. decembra na ovoj adresi piše „Stranica više nije dostupna“.", "Ništa ne mora da briše: u stranici je oznaka <code>moba-expires</code> i kapija je posle tog trenutka sama skloni, i kad je računar ugašen.")}
</div></section>
""", head_extra='<meta name="moba-expires" content="2026-12-31 23:59">\n')

# ---------------------------------------------------------------- thanks (forms without JavaScript)
page("hvala.html", "Hvala", "Poruka je primljena.", """
<section class="s" style="border:0"><div class="wrap">
 <h1>Hvala!</h1>
 <p class="lead">Poruka je stigla. Ako si poslao porudžbinu, kod i link za proveru su na stranici koju si upravo video, i u adresi ove stranice.</p>
 <p><a class="btn" href="index.html">Nazad na početnu</a></p>
</div></section>
""")

# ---------------------------------------------------------------- how it works
rows = [
 ("Sajt sa računara", "Ovi fajlovi su u folderu na računaru vlasnika. Moba ih objavljuje jednim klikom; nema hostinga, FTP-a ni servera za održavanje.", "index.html"),
 ("Poruke sa formi", "Kontakt i upit stižu u Mobu, šifrovani. Kad je računar ugašen, čekaju na kapiji i stižu kad se uključi.", "kontakt.html"),
 ("Porudžbine sa kodom", "Kupac dobija kod i proverava status; vlasnik menja status u Mobi.", "poruci.html"),
 ("Rezervacija termina", "Slobodni termini po radnom vremenu; kapija ne dozvoljava dvostruko zauzimanje. Kod za proveru i otkazivanje.", "zakazi.html"),
 ("Ponuda iz Mobe", "Proizvodi i cene su javna kolekcija: izmena u Mobi je na sajtu za par sekundi.", "index.html"),
 ("Prijave u tabelu", "Prijave na radionicu idu u privatnu tabelu sa izvozom u Excel.", "radionica.html"),
 ("Utisci uz odobrenje", "Posetilac piše, vlasnik odobrava, sajt prikazuje.", "recenzije.html"),
 ("Stranica koja ističe", "Akcija sama nestaje posle zadatog datuma.", "akcija.html"),
 ("Slike za telefone", "Moba pravi manje kopije slika i briše GPS podatke iz fotografija.", "index.html"),
]
cards = "".join(f'<div class="item"><h3><a href="{h}">{html.escape(t)}</a></h3><p>{html.escape(d)}</p></div>' for t, d, h in rows)
page("kako-radi.html", "Kako radi", "Šta na ovom demo sajtu radi Moba.", f"""
<section class="s" style="border:0"><div class="wrap">
 <h1>Šta ovde radi Moba</h1>
 <p class="lead">Ovaj sajt je obična fascikla sa HTML stranicama na računaru. Sve ispod radi bez programiranja servera: Moba i kapija mobaweb.net rade ostalo.</p>
 <div class="grid">{cards}</div>
</div></section>
<section class="s"><div class="wrap">
 <h2>Šta vlasnik vidi i radi</h2>
 <p>Poruke, porudžbine sa statusom, rezervacije, prijave i utiske, statistiku poseta i koliko komšija čuva kopiju sajta. Sve je u Mobi, na njegovom računaru; kapija ne čita poruke.</p>
 <p>Kad je računar ugašen, sajt i dalje radi u poslednjoj objavljenoj verziji, a poruke, porudžbine i termini se primaju i čekaju šifrovani.</p>
 <p><a class="btn" href="{MOBA}/pristup.html#preuzimanje">Preuzmi Mobu</a> <a class="btn ghost" href="{MOBA}/cene.html">Cene i ograničenja</a></p>
</div></section>
""")
with open(os.path.join(OUT, "ikonica.svg"), "w") as f:
    f.write('<svg xmlns="http://www.w3.org/2000/svg" ' + LOGO[5:].replace(' aria-hidden="true"', ""))
print("ok")
