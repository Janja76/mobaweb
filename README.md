# 🤝 Moba 0.40.0

**Sajt:** [mobaweb.net](https://mobaweb.net) · **Kod:** [github.com/Janja76/mobaweb](https://github.com/Janja76/mobaweb) · **Licenca:** [FSL-1.1-ALv2](LICENSE) (vidi „Licenca“) · **Bezbednost:** [SECURITY.md](SECURITY.md)

*Moba je stari običaj: komšije se okupe i rade jedni za druge. Tako i ovde: tvoji komšije čuvaju tvoj sajt dok ti spavaš.*

Hostuj sajt sa svog kompjutera. Kad ti je kompjuter ugašen, sajt i dalje služe komšije, odnosno drugi Moba čvorovi koji čuvaju potpisanu kopiju.

## Kako radi

```
Posetilac ──HTTPS──▶ Kapija ──tunel──▶ Tvoj kompjuter   (vlasnik online)
                       │
                       ├──tunel──▶ Komšija sa kopijom   (vlasnik offline)
                       └── keš kapije                   (niko nije online)
```

- **Identitet = ključ.** Pri prvom pokretanju se pravi ed25519 par ključeva, a ime sajta (npr. `h3b76yocxg5kk4mkw`) se izvodi iz javnog ključa. Samo onaj ko ima privatni ključ može da objavi novu verziju.
- **Potpisan paket.** Svaka objava je `tar.gz` sa `manifest.json`, u kome je SHA-256 svakog fajla, i potpisom. Kapija i komšije proveravaju potpis i svaki hash pre nego što bilo šta sačuvaju.
- **Tunel ka spolja.** Tvoj kompjuter sam otvara vezu ka kapiji, pa ruter, port forwarding, javna IP adresa i CGNAT nisu bitni.
- **Komšije.** Svaki čvor (ako je uključeno) preuzima sajtove koji imaju najmanje kopija, do zadatog prostora. Kapija prihvata odgovor komšije samo ako se hash poklapa sa potpisanim manifestom. Izmenjena ili zastarela kopija se odbija i loguje.
- **Čitljiva imena.** U panelu biraš ime (npr. `latica`). Ko ga prvi zauzme, njegovo je, a ime je vezano za tvoj ključ. Jedan identitet ima jedno ime, a kad uzmeš novo, staro se oslobađa. Rezervisana imena (`www`, `api`, `admin`…) ne mogu da se zauzmu.
- **Prijateljski prema pretraživačima.** Kad sajt postoji, ali ga trenutno niko ne može servirati, kapija vraća **503 + Retry-After** („privremeno, dođi kasnije“), a ne 404, pa Google ne izbacuje stranice iz indeksa. 404 dobija samo ime koje ne postoji.
- **Kontakt forme.** Forma na sajtu šalje na `_forms/<ime>`. Kapija poruku šifruje tvojim ključem (X25519 + AES-256-GCM), čuva je u redu i isporučuje kroz tunel čim si online. Kapija poruku vidi samo u trenutku prijema, odmah je šifruje i dalje je drži samo šifrovanu, pa je kasnije ne može otvoriti; nijedna se ne gubi ako si offline, a ni kad Moba ne može da je sačuva (pun disk): Moba je tada ne potvrđuje, pa je kapija šalje ponovo. Poruke vidiš u panelu.
- **Zaštita.** Za botove postoji skriveno polje `_gotcha`, uz ograničenje od 10 slanja na 10 minuta po IP adresi i sajtu i najviše 64 KB po poruci. Operater kapije uklanja sajt dodavanjem imena u `blocklist.txt`, nakon čega sajt vraća 410, a objava, forme, ime i replikacija se odbijaju.
- **Podaci (baza).** U panelu praviš kolekcije (npr. proizvodi, porudžbine, recenzije), a sajt ih čita sa `_data/<ime>` kao JSON. Piše samo vlasnik, pa nema sukoba. Javni podaci idu u potpisani paket i rade i kad si offline, jer ih služe komšije, koje kapija odmah obaveštava o novoj verziji. Posetioci mogu samo da dodaju stavke u kolekcije koje to dozvoljavaju, šifrovano, kroz isti red kao forme. Više u odeljku „Podaci“.
- **Obaveštenje mejlom.** U panelu upišeš SMTP podatke (za Gmail: `smtp.gmail.com`, port 587, „App password“) i za svaku novu poruku stiže ti mejl. Ako forma ima polje sa mejlom, „Odgovori“ ide pravo pošiljaocu. Lozinka se čuva samo na tvom računaru, a panel je nikad ne prikazuje.
- **Izvoz u Excel.** Sve poruke preuzimaš kao CSV (UTF-8, `;`), koji Excel otvara direktno. Tekst koji liči na formulu se neutrališe.
- **Panel** (od 0.19.0) ima levu listu kao upravljanje kapije: **Pregled** (stanje sajta, posete 7 i 30 dana, poruke i porudžbine za obradu, sledeći termin, ocena za Google, poslednje poruke, preporuke, stanje), grupa **Sajt** (Objava: kartica Tvoj sajt sa imenom sajta iznad foldera, provera, pregled, zakazivanje, pristup, istorija, kapija; Statistika; Google i pretraga; Sopstveni domen), grupa **Posao** (Poruke, Porudžbine, Rezervacije, Forme, Podaci) i grupa **Moba** (Ovaj računar, Telefon, Kopije kod komšija, Pomoć). Izbor sajta je gore u listi; dugme ⇤ skuplja listu na ikonice (pamti se u pregledaču), a na telefonu je lista u meniju ☰. Gornja traka ima putanju (sajt / strana), jezik i dugme **Objavi**. Dok je sajt na sopstvenom domenu, izbor imena je isključen.
- **Vodič za prvu objavu:** kad se Moba pokrene prvi put (sajt još nije objavljen), vodič pokaže izbor imena sajta (poddomen, nije obavezno), „Izaberi…“, „Objavi“ i adresu sajta (na svakom koraku čeka „Dalje“, ima „Nazad“, a „Preskoči vodič“ ili Esc ga zatvara), pa predloži da korisnik sam istraži napredne opcije u kartici Pomoć. Može se preskočiti i ponovo pokrenuti iz Pomoći („Pokreni vodič“).

## Najbrže: dupli klik

**Nova verzija:** kad kapija zna za noviju Mobu, panel ponudi dugme „Preuzmi novu verziju“. Kad se pokrene novija Moba dok starija radi, starija se sama zatvori (novija joj to traži ključem panela iz foldera podataka, `panel.token`, koji može da pročita samo isti korisnik), a „Pokreni sa Windowsom“ prelazi na novi program. Moba starija od 0.10.20 ne zna za taj zahtev, pa je novija na Windowsu zatvori sama: nađe proces koji sluša na adresi panela i završi ga samo ako je to program Mobe (po imenu); ako ni to ne uspe, kaže korisniku da staru zatvori preko ikonice pored sata. Otvoren panel se sam osveži kad nova verzija preuzme. Ista ili starija verzija samo otvori panel Mobe koja radi.

**Instalacija (od 0.13.30):** `MobaSetup.exe` je isti program kao `Moba.exe`; pokrenut pod imenom sa „setup“ otvori u pregledaču stranicu za instalaciju (srpski ili engleski, po jeziku pregledača). Instalira se samo za tog korisnika, bez administratora i bez UAC prozora, u `%LOCALAPPDATA%\Programs\Moba`. Pravi prečicu u Start meniju i po izboru na radnoj površini, „Pokreni sa Windowsom“ (podrazumevano uključeno) i upis u Podešavanja → Aplikacije za uklanjanje (`Moba.exe uninstall`: pita da li da obriše i podatke, podrazumevano ne). Ponovno pokretanje `MobaSetup.exe` nadograđuje instaliranu Mobu (pamti izbore, zatvori Mobu koja radi i zameni program). Kapija za novu verziju daje link na `MobaSetup.exe`, pa starije (portabl) Mobe dobiju stranicu sa izborom „Instaliraj“ ili „Pokreni bez instalacije“; od 0.13.30 instalirana Moba nudi `MobaSetup.exe`, a portabl nudi `Moba.exe` i, kao drugi izbor, link „Ili instaliraj Mobu“. Podaci su i dalje u `%AppData%\moba`, pa instalacija nastavlja gde je portabl stao. Stranica je dostupna samo na 127.0.0.1, sa ključem koji je samo u njoj; prečicu pravi Windows (PowerShell), a ako je to zabranjeno, Moba je napiše sama (`lnk.go`). `Moba.exe` iz ZIP-a ostaje portabl.

Pokreni `moba-windows-amd64.exe` duplim klikom. Dok se Moba pokreće, na sredini ekrana je veliki animirani znak Mobe (umesto točkića pored strelice miša); nestane kad se panel otvori u pregledaču, najkasnije posle 25 sekundi. Moba se smesti kao **ikonica pored sata** (plavi znak Mobe), bez crnog prozora, i otvori panel na http://127.0.0.1:7777. Pri tihom pokretanju sa Windowsom znaka nema.

- **Klik na ikonicu** otvara panel.
- **Desni klik** daje meni: Otvori panel · Pokreni sa Windowsom · Izlaz.
- Kad stigne poruka sa forme, pojavi se obaveštenje pored sata.
- Ako je uključeno „Pokreni sa Windowsom“, Moba se posle uključivanja računara tiho pokreće u traci, bez otvaranja panela.
- Ako Moba već radi, novi dupli klik samo otvori panel.
- Log se upisuje u `%AppData%\moba\moba.log`.

**Telefon na istom WiFi-ju:** u panelu, u kartici „Kapija“, uključi **Dostupno u kućnoj mreži**. Panel pokaže adresu za telefon (npr. `http://192.168.3.124:8080/s/latica/`). Kad Windows pita za dozvolu, izaberi „Private networks“. Podešavanje se pamti. Moba bira adresu preko koje računar izlazi na internet. Ako računar ima više adresa (VirtualBox, VPN, Hyper-V), ispod prekidača se pojavi izbor adrese. Adresu možeš zadati i preko promenljive okruženja `MOBA_LAN_IP`.

**Kapija:** adresu kapije menjaš u panelu, u kartici „Kapija“. Ostaje zapamćena i važi odmah, bez restarta. Dok ne upišeš drugu, Moba koristi probnu kapiju na tvom računaru (`http://127.0.0.1:8080`), pa sajt vidiš samo ti, na `http://localhost:8080/s/<ime>/`.

Ako Windows prikaže „Windows protected your PC“, klikni **More info → Run anyway**. Program još nije digitalno potpisan.

## Pokretanje

Server sa javnom IP adresom (kapija):
```
moba gateway -listen :8080 -public http://moj-server.rs:8080
```
Za adrese oblika `https://<sajt>.moba.rs`: wildcard DNS `*.moba.rs` usmeriš na server, ispred staviš Caddy/nginx sa wildcard sertifikatom i dodaš `-domain moba.rs -public https://moba.rs`.

Tvoj kompjuter (čvor):
```
moba node -gateway http://moj-server.rs:8080
```
Zatim otvori http://127.0.0.1:7777, klikni **Izaberi…** (ili upiši putanju do foldera sa sajtom, koji mora imati `index.html`) i klikni **Objavi**. U kartici **Tvoj sajt** (Objava), iznad foldera, upiši željeno ime. Panel odmah javlja da li je slobodno, a klikom na **Zauzmi** ono postaje tvoje.

Adrese:
- bez domena: `http://kapija:8080/s/latica/`
- sa `-domain`: `https://latica.tvoj-domen.rs/`

Stari ID-jevi (`/s/h3b76…/`) i dalje rade.

Objava bez panela:
```
moba publish -gateway http://moj-server.rs:8080 ./moj-sajt
```

Podaci se čuvaju u korisničkom config folderu (`%AppData%\moba` na Windowsu, `~/.config/moba` na Linuxu; podaci iz ranije verzije pod imenom Hearth se prebacuju sami). **`identity.key` je tvoj sajt, pa ga sačuvaj na sigurnom.**

## Forma na sajtu

```html
<form action="_forms/kontakt" method="post">
  <input name="ime" required>
  <input name="email" type="email">
  <textarea name="poruka"></textarea>
  <input name="_gotcha" style="display:none" tabindex="-1" autocomplete="off">
  <input type="hidden" name="_next" value="/hvala.html">
  <button>Pošalji</button>
</form>
```
- `kontakt` je ime forme, a možeš ih imati više (npr. `porudzbina`).
- Polja koja počinju sa `_` se ne čuvaju.
- `_next` je opciono. Bez njega posetilac vidi stranu „Hvala!“ sa linkom nazad.
- Važno: sajt mora biti **ponovo objavljen** sa verzijom 0.3, jer tek tada manifest dobija ključ za poruke.

## Podaci (baza)

### Moba sama čita sajt

U tabu **Podaci** kartica **Predlozi sa sajta** pokazuje šta tvoj sajt zaista koristi. Fajlovi ostaju netaknuti.

- **Postojeće forme** (Formspree, PHP, bilo koja `<form>`): Moba pronađe polja i predloži ime iz `id`-a forme, naslova iznad nje ili imena strane. Jedan klik je povezuje:
  - **kao poruke**: stižu u tab Poruke (kontakt, pitanja),
  - **kao kolekciju**: privatna tabela sa CSV izvozom (porudžbine, rezervacije).
  
  Tvoj HTML se ne menja. Moba preusmeri `action` forme tek u kopiji koja se objavljuje, a „Prekini vezu“ vraća sve kako je bilo.
- **JavaScript koji čita podatke** (`fetch('_data/ponuda')` pa `stavka.naziv`, `stavka.cena`): Moba pronađe kolekciju i polja koja kod koristi i ponudi „Napravi kolekciju“ ili „Dodaj polja koja nedostaju“.
- Vrsta kolekcije se zaključuje sama: samo prikaz je **javno**, samo forma je **privatno**, a prikaz sa formom je **uz odobrenje**.
- Kolekcije koje se nigde ne koriste dobijaju upozorenje.

### Nova kolekcija

- **Iz šablona**: Proizvodi, Galerija, Događaji, Cenovnik, Recenzije, Porudžbine, Rezervacije, sa standardnim poljima i gotovim HTML-om za sajt (dugme „HTML za sajt“, uz „Kopiraj“). Moba posle prepozna i taj kod.
- **Uvoz iz fajla**: Excel (.xlsx, prvi list), CSV (Excel, Supabase, WooCommerce; separator i kodiranje se prepoznaju sami) ili JSON. Kolone postaju polja, a redovi stavke. Uvoz radi i u postojeću kolekciju: kolone se same povežu sa poljima istog imena, a ostale biraš ili preskačeš. Moguće je i „Obriši postojeće pre uvoza“.
- **Ručno (napredno)**: dobija upozorenje ako se ime ne koristi na sajtu.

### Vrste kolekcija

| vrsta | ko piše | ko čita | primer |
|---|---|---|---|
| **Javno** | ti, u panelu | svi, `_data/proizvodi` | ponuda, cenovnik, događaji |
| **Privatno** | posetioci (forma ili JSON) | samo ti, u panelu | porudžbine, rezervacije |
| **Uz odobrenje** | posetioci | svi, tek kad odobriš | recenzije, komentari |

Čitanje na sajtu:
```js
fetch('_data/proizvodi').then(r => r.json()).then(items => { /* niz objekata */ })
```
Upis posetioca, kao obična forma (`<form action="_data/porudzbine" method="post">`) ili kao JSON:
```js
fetch('_data/recenzije', { method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ ime: 'Ana', tekst: 'Divno!' }) })   // → {"ok":true,"status":"primljeno"}
```
- Koristi **relativne** adrese (`_data/…`, bez `/` na početku) i prikazuj tekst sa `textContent`, ne `innerHTML`, jer tekst posetilaca nije proveren.
- Folder `_data/` u sajtu je rezervisan, jer ga Moba pravi sama.
- Svaka izmena se objavi sama za oko 2 sekunde. Svaka kolekcija ima i CSV izvoz.
- Ograničenja: do 50 kolekcija, 10.000 stavki po kolekciji, 50 polja po stavki. Za sada se čuva u JSON fajlovima, a kasnije u SQLite-u, bez izmena na sajtu.
- Ne može: trenutni odgovor dok si offline („ostala su još 2 komada“). Porudžbina znači „primljeno“, a potvrđuješ je ti.


## Provera, pregled i istorija objava

- **Proveri sajt** (i automatski pre svake objave): linkovi i slike koje ne postoje, razlika u velikim i malim slovima (na Windowsu radi, na internetu ne), putanje sa računara (`C:\…`), `http://` resursi, linkovi van foldera, tajni ključevi u fajlovima (Supabase `service_role`, Stripe, AWS, GitHub, privatni ključevi), javni `.sql`/`.bak`/`.env` fajlovi, stranice bez naslova i opisa, prevelike slike. Ako ima grešaka ili upozorenja, Moba pre objave pita „Objavi ipak“ ili „Odustani i popravi“. Sve radi na računaru.
- **Pregledaj pre objave:** sajt iz foldera otvara se u pregledaču na posebnoj lokalnoj adresi (drugi port, pa skripte sajta ne vide panel). Forme se u pregledu ne šalju; javni podaci (`_data/…`) rade.
- **Istorija objava:** poslednjih 20 objava čuva se u `history/` (svaki fajl jednom, po sadržaju). Za svaku verziju: šta je dodato, izmenjeno, obrisano; „Pogledaj“ i „Vrati ovu“. Vraćena verzija se objavljuje kao nova potpisana verzija; folder se ne menja, a sledeće „Objavi“ ponovo šalje folder. Objave posle izmene samo podataka ne prave novu stavku.

## Automatsko objavljivanje i komandna linija

- **Automatski objavi** (kartica Sajt, ispod dugmadi za proveru): isključeno, 5 s, 15 s ili 1 minut posle poslednje izmene u folderu. Moba poredi folder svake 2 sekunde, pa deset sačuvanih fajlova odjednom daje jednu objavu. Pre objave pokreće proveru; ako ima grešaka, ne objavljuje i u panelu piše zašto. Za sada se šalje ceo sajt; slanje samo izmenjenih fajlova traži izmenu protokola.
- **Komandna linija.** Kad Moba radi, komande idu preko njenog panela (adresa i token su u `panel.json` u folderu podataka, dostupnom samo korisniku). Kad ne radi, rade direktno nad folderom podataka.

```
moba status              adresa, kapija, poslednja objava, nalog
moba check [folder]      provera sajta; izlazni kod 1 ako ima grešaka
moba publish [folder]    provera pa objava; -force objavljuje i sa greškama
moba history             poslednjih 20 objava (* = na mreži)
moba rollback <broj>     ponovo objavljuje verziju sa tim brojem iz „moba history“
```

Objava posle svakog commit-a u Git-u (`.git/hooks/post-commit`, na Windowsu kroz Git Bash):

```
#!/bin/sh
moba publish "$(git rev-parse --show-toplevel)/sajt"
```

Pažnja: komande koriste ključ sajta sa ovog računara. Ne kopiraj folder podataka Mobe (`identity.key`) na tuđi server ili u CI servis: ko ima ključ, objavljuje u ime tvog sajta.

## Statistika i kopije kod komšija

Kartica **Statistika** u Mobi (podaci dolaze sa kapije, na zahtev potpisan ključem sajta, pa ih vidi samo vlasnik):

- posete po danima za 30 dana, danas, preneti podaci i broj grešaka 404;
- najčitanije stranice (`/` i `/index.html` su ista stranica), domeni sa kojih posetioci dolaze (samo domen, npr. `google.com`; vlasnikov računar i kućna mreža, npr. `127.0.0.1` ili `192.168.…`, se ne prikazuju), red **Direktno** (posete bez sajta odakle se došlo: upisana adresa, aplikacije, obeleživači) i adrese koje ne postoje;
- **kopije kod komšija:** koliko računara čuva sajt (u poslednjih 30 dana), koji su sada na mreži i da li je kopija ispravna. Kapija pri otvaranju kartice traži od svake komšije jedan fajl i poredi ga sa prihvaćenom verzijom: „ispravna“, „stara verzija“ (osveži se sama), „ne poklapa se“ (kapija je ionako ne prikazuje) ili „ne odgovara“. Komšije su prikazane samo po gradu koji su same izabrale za mapu.

**Google i pretraga (SEO)** (od 0.16.0), od 0.19.0 na svojoj strani u levoj listi: Moba pregleda stranice iz foldera sajta (bez `404.html`) i za svaku daje ocenu od 0 do 100 i nalaze sa objašnjenjem šta je, zašto je važno i kako se popravlja: naslov (nema ga, kratak ispod 15, dugačak preko 65 znakova, isti na više stranica), opis (`meta description`: nema ga, ispod 50, preko 165 znakova, isti), glavni naslov H1 (nema ga ili ih je više), preskočen nivo podnaslova, podešavanje za telefon (`viewport`), jezik (`<html lang>`), slike bez `alt`, `noindex`, stranica do koje ne vodi nijedan link (osim početne i stranica posle forme, npr. `hvala.html`) i težina stranice sa slikama (preko 1,5 MB preporuka, preko 3 MB važno). Gore su najvažniji nalazi za ceo sajt, a po stranici i izgled u Google rezultatu (adresa, naslov, opis). **Podaci o firmi za Google** (naziv, delatnost, adresa, telefon, mejl, radno vreme) se čuvaju u podešavanjima Mobe. Od 0.16.1 i **mesto na mapi**: „Pronađi adresu na mapi“ pokaže sivom oznakom gde adresa pokazuje (i da li samo približno, na ulicu ili mesto), a klik na mapu bira tačno mesto, koje Google dobija kao koordinate (`geo`). Mapa je OpenStreetMap; panel ne učitava ništa sa drugih sajtova, nego pločice mape i pretragu adrese traži Moba (`/api/maptile`, `/api/geocode`) sa svojim imenom, pločice čuva 30 dana u folderu podataka (`mapa`), a adresu traži najviše jednom u sekundi (pravila OpenStreetMap-a i Nominatim-a). OpenStreetMap dobija samo upisanu adresu i delove mape koji se gledaju. Pri objavi Moba u objavljenu kopiju (ne u fajlove u folderu) dodaje Open Graph oznake (naslov, opis, adresa, prva slika) stranicama koje nemaju `og:title`, a na početnu stranicu podatke o firmi kao schema.org JSON-LD, ako ih sajt nema sam. `sitemap.xml`, `robots.txt` i `canonical` kapija daje sama (od ranije). Od 0.17.0 i **brzina i linkovi**: skripte u `<head>` bez `async`/`defer`, više od 400 KB CSS-a i skripti, fontovi sa drugog sajta (npr. Google Fonts), slike bez `width`/`height` (tekst skače dok se učitavaju), linkovi sa opštim tekstom („klikni ovde“, „više“) i linkovi `javascript:`. Za naslov i opis koji nedostaju ili ne valjaju Moba predlaže tekst iz same stranice (glavni naslov i ime firme sa početne; prvi pravi pasus, do 155 znakova, do kraja rečenice ili reči), uz dugme Kopiraj. Pri objavi sve slike osim prve dve dobijaju `loading="lazy"` (osim onih koje već kažu kako da se učitaju). **Iz pretrage:** kapija broji na koje stranice ljudi dolaze iz pretraživača (Google, i Google aplikacija na Androidu, Bing, DuckDuckGo, Yahoo, Yandex, Ecosia, Brave, Startpage, Qwant…) i koje adrese iz pretrage ne postoje (404); SEO kartica pokazuje broj i udeo poseta iz pretrage, stranice, stranice bez ijedne posete iz pretrage i adrese koje Google šalje, a ne postoje. Pamti se samo stranica i broj, ne posetilac ni šta je tražio (to pretraživači ne šalju). **Izvezi PDF** (od 0.20.0): izveštaj za štampu ili „Sačuvaj kao PDF“ u pregledaču: ocena, nalazi po važnosti i za svaki tabela stranica na koje se odnosi (šta je nađeno, predlog), zatim spisak stranica sa ocenom i za svaku izgled u Google rezultatu i njeni nalazi. Pozicije u pretrazi zna samo Google (Search Console).

Ne pamti se ništa o posetiocu (ni IP adresa, ni kolačić). Roboti se ne broje kao posete, ali se njihov saobraćaj računa u prenete podatke. Brojevi se čuvaju 90 dana (`owner-stats.json` u folderu kapije).

## Objava samo izmenjenih fajlova i link za pregled

- **Objava samo izmenjenih fajlova:** pre slanja Moba pita kapiju koje fajlove već ima (`/_moba/api/have/<sajt>`). Šalje potpisan manifest celog sajta i samo fajlove kojih na kapiji nema ili su promenjeni. Kapija ostale fajlove uzima iz verzije koju već čuva i proverava svaki fajl prema potpisanom hash-u, isto kao kod cele objave. Komšijama zatim daje ceo paket. Ako je kapija starija ili joj se kopija u međuvremenu promenila, Moba šalje ceo paket. Kad kapija već ima tu verziju (npr. posle ponovnog povezivanja), ne šalje se ništa. Tako i preko Cloudflare-a (najviše 100 MB po zahtevu) prolaze velike izmene, osim prve objave sajta većeg od 100 MB.
- **Link za pregled:** dugme „Link za pregled“ šalje kapiji sajt iz foldera, bez objave, i daje adresu `pregled-<nasumično>.mobaweb.rs` koja važi 1, 3, 7 ili 14 dana. Pregled vidi samo onaj ko ima link; pretraživačima je zabranjen (`X-Robots-Tag: noindex`), forme u njemu ništa ne šalju, a komšije ga ne dobijaju. Novi link zamenjuje stari, a „Ukloni link“ ga odmah gasi. Imena koja počinju sa `pregled-` su rezervisana.

`go test` sada pokreće i `moba selftest` (`go test -short` ga preskače).

## Zakazano objavljivanje i privatni sajtovi

- **Zakaži objavu:** sajt iz foldera, onakav kakav je sada, potpisuje se sa vremenom objave kao brojem verzije i čeka na kapiji (najmanje minut, najviše 60 dana unapred). U to vreme kapija ga sama objavi, i kad je računar vlasnika ugašen. Moba vlasnika ga posle preuzme u svoju kopiju i u istoriju. Po sajtu može biti jedna zakazana objava i može se otkazati. Ako se u međuvremenu objavi verzija novija od zakazanog vremena, zakazana se ne objavljuje i Moba prijavljuje razlog.
- **Privatan sajt:** posetioci upisuju lozinku na stranici kapije. U potpisanom manifestu je samo PBKDF2 otisak lozinke (120.000 ponavljanja, so); lozinka ne napušta računar vlasnika. Posle tačne lozinke pregledač dobija kolačić `moba_pristup` (30 dana, HttpOnly, potpisan ključem kapije i vezan za otisak, pa nova lozinka odjavljuje sve). Posle 10 pogrešnih pokušaja za 10 minuta sa iste adrese kapija čeka. Zaštićeni su stranice, javni podaci (`_data`) i forme. Privatan sajt se ne nudi komšijama, postojeće kopije oni brišu, a paket sajta se ne izdaje. Privatnost uključuje i isključuje vlasnik u kartici „Pristup sajtu“; svaka promena je nova objava.

## Preusmerenja (0.25.0)

Stara adresa (preimenovana ili obrisana stranica) vodi na stranicu koja postoji, sa „preseljeno zauvek“ (301), pa posetioci i Google stižu na pravu stranicu, a pozicija u pretrazi se prenosi.

- **Panel:** Google i pretraga → Preusmerenja (spisak, „Novo preusmerenje“, „Ukloni“), i dugme „Preusmeri na…“ u Statistici kod svake adrese koja ne postoji i u SEO-u kod adrese na koju Google šalje ljude a nema je. Posle izmene sajt se ponovo objavljuje iz foldera.
- **Potpisano:** spisak je u manifestu objave (`redirects`), potpisan ključem sajta. Kapija ga primenjuje i kad je računar vlasnika ugašen; niko ne može da doda ili promeni preusmerenje. Upit iz adrese (`?izvor=letak`) se prenosi.
- **Pravila:** samo putanje ovog sajta (ne tuđa adresa, ne `//host`), cilj je stranica koja postoji, bez lanaca i petlji, najviše 200, početna strana se ne preusmerava. Stranica koja postoji uvek ima prednost. Adresa važi i bez `.html` (`/stara` i `/stara.html`). U objavu idu samo preusmerenja koja rade sa tim fajlovima; panel kod ostalih piše zašto ne rade. Kapija (i svaki računar sa kopijom) odbija manifest koji krši pravila.
- **Nadogradnja:** kapija i komšije pre 0.25.0 ne prepoznaju potpis verzije sa preusmerenjima, pa prvo nadogradi kapiju.

## Isticanje, link za ulaz i slike

- **Stranica koja ističe:** u `<head>` stranice `<meta name="moba-expires" content="2026-12-31 18:00">` (prihvata i `2026-12-31T18:00`, `31.12.2026. 18:00`, RFC3339; sam datum znači kraj tog dana, po vremenu računara vlasnika). Provera sajta upozorava na vreme koje Moba ne razume i na stranicu koja je već istekla. Vreme ulazi u potpisani manifest, pa ga komšije ne mogu promeniti. Posle tog trenutka kapija za tu stranicu vraća 410 „Stranica više nije dostupna“, i kad je vlasnik ugašen.
- **Zakaži uklanjanje:** ceo sajt se u zadato vreme sam uklanja sa mreže (kao „Ukloni sajt sa mreže“: kapija, komšije, linkovi za ulaz), i kad je računar ugašen. Najmanje minut, najviše godinu dana unapred; potpisan zahtev, može se otkazati. Fajlovi i podaci na računaru ostaju, a sajt se vraća običnom objavom.
- **Link za ulaz u privatan sajt:** u kartici „Pristup sajtu“ vlasnik pravi link koji važi 1, 7, 30 ili 90 dana (`…/_moba/pristup?k=…`). Ko ga otvori dobija isti kolačić kao posle lozinke, ali vezan za link i najviše do isteka linka. „Poništi sve linkove“ odmah odjavljuje sve koji su ušli preko linkova; lozinka i dalje važi. Uklanjanje sajta poništava i linkove.
- **Optimizacija slika** (uključena sama, od 0.10.14; isključuje se u Mobi, kartica „Tvoj sajt“): JPEG i PNG veći od 150 KB se u objavljenoj kopiji smanjuju na najviše 2000 px po dužoj strani i ponovo kompresuju (JPEG kvalitet 82). Fotografija se okreće po EXIF oznaci, a EXIF (i GPS lokacija) se ne objavljuje. Nova verzija se zadržava samo ako je bar 10% manja. Originali u folderu se ne menjaju; rezultat se pamti, pa sledeća objava ne radi isto ponovo.
- **Manje kopije slika za telefone** (`srcset`, od 0.12.4, ide uz optimizaciju slika): JPEG ili PNG koji neka strana prikazuje oznakom `<img>`, a širi je od 600 px, dobija u objavljenoj kopiji i manje verzije širine 480, 960 i 1440 px (samo one koje su bar četvrtinu uže od originala i stvarno manje u bajtovima), npr. `slike/foto.moba-480w.jpg`. Oznaka `<img>` dobija `srcset`, pa pregledač na telefonu preuzme odgovarajuću veličinu. Ne dira se: `<img>` koji već ima `srcset`, slika u `<picture>`, spoljne adrese, adrese sa `?` ili `#`, slike iz CSS-a i `<img data-moba="bez-srcset">`. Fajlovi u folderu ostaju kakvi jesu. WebP i AVIF se ne prave: Go bez dodatnih biblioteka nema enkoder za njih, a ručno napisan WebP ne bi bio manji od dobrog JPEG-a; najveća ušteda je u veličini slike.

## Cilj za broj kopija

U kartici Statistika → „Kopije kod komšija“ vlasnik bira „Najmanje kopija na mreži“ (2–5, ili bez cilja). Zahtev je potpisan ključem sajta; cilj čuva kapija (`copy-goals.json`), a uklanjanje sajta ga briše. Privatan sajt ne može imati cilj.

- Katalog koji komšije čitaju ide redom: prvo sajtovi kojima do cilja fali najviše kopija (sajt bez cilja traži jednu), pa oni sa najmanje kopija.
- Komšija čije je mesto popunjeno (broj sajtova ili MB) pravi mesto sajtu ispod cilja tako što ispusti kopiju sajta koji i posle toga ima bar svoj cilj i bar dve kopije (onog sa najvećim viškom). Stara kopija se briše tek kad je nova preuzeta i proverena. Kopija uzeta u istom krugu se ne ispušta, pa se kopije ne premeštaju u krug. Niko ne čuva više nego što je dozvolio.
- U Statistici vlasnik vidi koliko kopija fali do cilja.

## Rezervacije termina (0.10.23)

Vlasnik u Mobi (kartica Rezervacije) podesi kalendar: radne dane i vreme, trajanje termina, broj mesta u terminu, koliko dana unapred i koliko najkasnije pre termina, neradne dane. Moba ga šalje kapiji potpisanog (`/_moba/api/booking`, potpis pokriva ceo raspored) i čuva ga i kod sebe. Na sajtu:

```html
<div data-moba-termini="termini"></div>
<script src="/_book.js" defer></script>
```

- `GET /_book/<kalendar>?od=GGGG-MM-DD&dana=14`: slobodni termini (vreme u zoni vlasnika, sa ugrađenim podacima o zonama).
- `POST /_book/<kalendar>` (JSON `t`, `ime`, `telefon` ili `email`, `napomena`, skriveno `_gotcha`): kapija pod bravom proveri da je `t` početak termina u dozvoljenom periodu i da ima mesta, zauzme mesto i odmah šifruje ime i kontakt za vlasnikovo sanduče (kao poruku sa forme). Posetilac dobije kod (8 znakova); kapija čuva samo njegov SHA-256 otisak. Zauzet termin: 409.
- `GET /_book/<kalendar>/kod?k=…` i `POST …/otkazi`: posetilac proverava ili otkazuje svoj termin; vlasnik dobija obaveštenje.
- Vlasnik otkazuje iz Mobe (potpisan zahtev sa otiskom koda); termin se oslobađa.
- Radi i kad je vlasnikov računar ugašen: rezervacije čekaju šifrovane u sandučetu. Ograničenje po adresi kao kod formi. Prošli termini se brišu sa kapije dan posle. Kalendar i zauzeti termini ostaju i kad se sajt privremeno ukloni.

Dodato u 0.10.24:

- Provera sajta zna da `_book.js` i `_book/…` daje kapija (0.10.25), kao `_forms/` i `_data/`, pa ih ne prijavljuje kao fajlove koji ne postoje.
- **Kako da dodam zakazivanje na sajt**: u kartici je uputstvo u 4 koraka i dugme „Napravi stranicu zakazi.html“, koje u folderu sajta napravi gotovu stranicu sa blokom (nikad ne prepisuje postojeću `zakazi.html`). Posle se doda link u meni i objavi.
- **Pauza**: dan može imati dva dela radnog vremena (npr. 9–12 i 13–17); termini u pauzi se ne nude i kapija ih odbija.
- **Termin koji upiše vlasnik** (npr. zakazan telefonom): potpisan zahtev `booking-add`; kapija proveri početak termina i mesto i zauzme ga, a ime i telefon ostaju samo u Mobi. Označen je u spisku i otkazuje se kao i ostali.
- **Potvrda mejlom posetiocu** (uključuje se po kalendaru): kad posetilac ostavi mejl, Moba mu preko vlasnikovog mejl naloga pošalje termin, kod i link `…?moba-kod=KOD` za proveru i otkazivanje; „odgovori“ ide vlasniku. Kod putuje do vlasnika samo unutar šifrovane poruke, šalje se jednom (ne i kad kapija ponovi isporuku) i ne čuva se u porukama ni u spisku rezervacija. Kapija ne šalje mejlove.

## Poslovno: porudžbine sa kodom, neželjene poruke, podsetnik (0.10.27)

Kartica „Forme“ → „Pravila za poruke i porudžbine“ (mejl nalog: Ovaj računar → „Mejl nalog i obaveštenja“):

- **Porudžbine sa kodom.** Za forme koje vlasnik navede (npr. `porudzbina`), kapija pri slanju napravi kod (8 znakova, kao kod rezervacija) i čuva samo njegov otisak sa statusom; sama porudžbina se šifruje kao svaka poruka. Kupac posle slanja vidi kod i link za proveru (ili, uz `_next`, stiže na tvoju stranicu sa `?moba-kod=KOD`; JSON odgovor ima `code` i `check`). Status proverava na `/_status` na adresi sajta (HTML, ili JSON sa `?format=json`; `&lang=en` na engleskom; najviše 30 provera za 10 minuta sa jedne adrese). Vlasnik menja status kod porudžbine u spisku poruka (Primljeno, U pripremi, Spremno za preuzimanje, Poslato, Isporučeno, Otkazano) uz napomenu do 200 znakova; potpisan zahtev `/_moba/api/business`. Uz „Pošalji kupcu kod mejlom“ Moba preko vlasnikovog mejl naloga šalje kupcu kod i mejl pri svakoj promeni statusa. Kapija briše status šest meseci posle poslednje promene.
- **Neželjene poruke.** Reči i izrazi (do 200) i najveći broj linkova: Moba takvu poruku stavlja u „Neželjeno“ (ne broji se kao nova, bez mejla i obaveštenja); „Nije neželjeno“ je vraća, ništa se ne briše samo. Pravila primenjuje Moba, kapija ih ne vidi.
- **Dnevno ograničenje** sa jedne adrese (kapija, uz postojećih 10 poruka za 10 minuta): preko broja odgovor je 429.
- **Podsetnik dan pre termina** (opcija kalendara rezervacija): oko 24 sata pre termina, jednom, za termine zakazane bar dan ranije, ako je posetilac ostavio mejl.

## Novi izgled panela i prijava na panel (0.10.29)

**Izgled:** tamna traka na vrhu (stanje, jezik, meni sa inicijalima sajta), bela traka sa znakom i karticama, kartice sa ikonicom u naslovu. Početna ima pozdrav, četiri pločice (posete danas, nove poruke, predstojeći termini, kopije kod komšija; klik vodi na karticu) i bočnu karticu sa imenom sajta, adresom, stanjem i prečicama; bočna kartica je visoka koliko pozdrav, pločice i kartica Kapija zajedno, a ostale kartice idu preko cele širine (od 0.10.30). Meni sa inicijalima vodi na delove panela i zaključava panel; „Promeni nalog“ čeka nalog na mobaweb.rs.

**Prijava na panel** (dobrovoljna; Ovaj računar → „Prijava na panel“):

- lozinka (bar 8 znakova), čuva se samo otisak (PBKDF2-SHA256, 300.000 ponavljanja) u `settings.json`;
- bez prijave panel daje samo stranicu za prijavu; svaki API odgovara `401` sa `X-Moba-Login: 1`;
- prijava u dva koraka: kod iz aplikacije (TOTP, RFC 6238, 30 s, ±1 korak), uključuje se QR kodom i potvrdom prvog koda;
- zaključavanje posle neaktivnosti (5 min do 4 sata ili nikad): stranica šalje `X-Moba-Idle` (sekunde od poslednjeg rada vlasnika), pa samo osvežavanje ne produžava prijavu;
- „Zapamti me 30 dana“: prijava preživi ponovno pokretanje Mobe (`panel-sessions.json` čuva samo otiske ključeva prijave);
- kod za oporavak (prikazuje se jednom) otvara panel i uklanja lozinku; posle 5 pogrešnih pokušaja prijava čeka 30 s, pa sve duže (do 16 min);
- komanda `moba` i nova verzija Mobe (zatvaranje stare) koriste poseban ključ iz `panel.json` / `panel.token`, koji stranica panela nikad ne dobija; od 0.10.31 nova verzija taj ključ šalje i kad pita koja verzija radi, pa zatvara staru i kad panel ima lozinku.

## Uređivač formi (0.10.28)

Kartica „Forme“ → „Uređivač formi“: forma se slaže od polja (naziv, vrsta, obavezno, redosled; vrste: kratak i duži tekst, mejl, telefon, broj, datum, vreme, padajući izbor, jedan od ponuđenih, kvačica), sa polaznim oblicima Kontakt, Porudžbina (sa kodom), Prijava, Upit za ponudu i prazna. Pregled se crta u izolovanom okviru (bez skripti) dok vlasnik kuca. Imena polja nastaju iz naziva (`Šta želite?` → `sta_zelite`, ponovljeno ime dobija `_2`). Sav tekst se ubacuje kao tekst, nikad kao HTML.

- „Sačuvaj formu“: forma ostaje u podešavanjima Mobe (do 20) za kasnije izmene; „Porudžbina sa kodom“ odmah upisuje ili briše formu u pravilima kapije.
- „Napravi stranicu“: `<ime>.html` u folderu sajta sa formom i jednostavnim stilom; postojeći fajl se nikad ne prepisuje, a ime stranice ne može da izađe iz foldera.
- „Kopiraj HTML“: samo forma (`<form class="moba-forma" action="_forms/<ime>">`, sa `_gotcha` i po želji `_next`), za ubacivanje u svoju stranicu.

Forma iz uređivača šalje na `_forms/<ime>` kao i ručno napisana, pa poruke, kod porudžbine, neželjene poruke i ograničenja rade isto.

## Sopstveni domen

Vlasnik u Mobi (kartica „Sopstveni domen“) upiše npr. `www.mojafirma.rs`. Moba pokaže tačne zapise za DNS kod registra domena:

- `CNAME www → domeni.mobaweb.rs` (za domen bez www: `A @ → adresa servera`);
- `TXT _moba.www → moba=<id sajta>`: dokaz da se vlasnik domena slaže.

Kapija poveže domen kad su oba ispunjena: TXT zapis postoji i domen zaista stiže do kapije (odgovara nasumičnim kodom). Caddy pravi sertifikat sam, na prvu posetu, ali tek pošto kapija potvrdi da je domen povezan (`on_demand_tls` sa `ask`), pa niko ne može da natera server da traži sertifikate za tuđe domene. Druga varijanta (`mojafirma.rs` ↔ `www.mojafirma.rs`) preusmerava na izabranu ako i ona pokazuje na server. Po izboru i adresa na kapiji preusmerava na domen. Zahtev je potpisan ključem sajta, uključujući i sam domen. Tuđi sajt ne može da preuzme povezan domen. TXT zapis se proverava svaki dan; ako nestane na duže od 3 dana, domen se isključuje (možda je promenio vlasnika).

Na serveru: zapis `domeni.mobaweb.rs` mora da pokazuje direktno na server (Cloudflare „DNS only“, sivi oblak), a Caddy dobija `on_demand_tls` i blok `https://` pri nadogradnji (`sudo bash instaliraj.sh caddy`).

**Pomoć pri podešavanju (0.10.17).** Kapija iz NS zapisa nađe zonu domena (i za `mojafirma.co.rs`) i provajdera DNS-a (Cloudflare, Loopia, GoDaddy, Namecheap, Hostinger, Hetzner, Route 53, OVHcloud, DigitalOcean, Contabo, Wix, Squarespace). Moba pokaže gde se kod tog provajdera dodaju zapisi i imena kako se upisuju u panel (`www`, `_moba.www`, `@`). Kad domen nije povezan, poruka kaže tačan razlog: TXT zapis pod imenom sa duplom zonom, TXT na pogrešnom imenu, pogrešna vrednost, CNAME koji pokazuje na stari hosting, adresa koja nije adresa kapije, Cloudflare proxy (narandžasti oblak) koji treba prebaciti na „DNS only“. Poruke su na srpskom i engleskom.

**Kupovina, mejl i www (0.10.19).** Pre upisivanja domena postoji dugme „Kupi domen“, a kad upisani domen još niko nije registrovao (DNS kaže da ne postoji), Moba to kaže i ponudi „Kupi domen …“. Kupovina kroz Mobu je zasad u pripremi (poruka „U pripremi…“). Ako na domenu radi mejl (MX zapisi), Moba podseti da se mejl zapisi i serveri imena ne diraju. Za domen bez www Moba predloži da se poveže www (CNAME ne zavisi od adrese servera).

**Drugi domeni za isti sajt (0.10.20).** Kad je glavni domen povezan, vlasnik dodaje do 5 drugih (npr. `mojafirma.com`, staro ime firme). Svaki traži svoj TXT zapis `_moba.<domen>` i CNAME na kapiju, proverava se isto kao glavni (poruke o grešci, slobodan domen, dnevna provera TXT zapisa, 3 dana do isključenja) i preusmerava (301) na glavni domen, kao i njegova druga varijanta (sa i bez www). Isti domen ne može biti kod dva sajta, a uklanjanje glavnog domena uklanja i druge.

**Jedna adresa za Google (0.10.22).** Kad je domen povezan, a adresa na kapiji ne preusmerava na njega, svaka stranica otvorena preko adrese na kapiji šalje HTTP zaglavlje `Link: <https://domen/stranica>; rel="canonical"` (fajlovi sajta ostaju onakvi kakve je vlasnik potpisao), a sitemap.xml uvek navodi adrese na domenu. Na samom domenu zaglavlja nema.

**Domen bez www po imenu (0.10.22).** Kod provajdera koji dozvoljavaju da i domen bez www pokazuje po imenu (Cloudflare: CNAME koji sam pretvara u adresu; Namecheap: ALIAS), tabela umesto A zapisa sa IP adresom servera nudi CNAME/ALIAS `@ → domeni.mobaweb.rs`, pa promena servera ne traži izmenu kod korisnika.

**sitemap.xml i robots.txt.** Za javan sajt koji ih nema, kapija ih pravi sama iz potpisanog spiska stranica (bez 404.html, stranica koje počinju sa `_` i isteklih stranica), sa adresama na hostu preko kog je zahtev stigao, pa na povezanom domenu pokazuju domen. Sopstveni fajlovi sajta imaju prednost.

**Praćenje povezanog domena.** Kapija svakog dana (i kad vlasnik otvori karticu, najviše na 6 sati) proverava da li domen stiže do nje i koji https sertifikat posetioci dobijaju (do kada važi, ko ga je izdao). Problem (domen više ne pokazuje na kapiju, sertifikat ne radi ili ističe za manje od 14 dana bez obnove, TXT zapis nestao) ne isključuje domen, nego ga Moba prikaže u kartici i javi jednom: dnevnik, obaveštenje pored sata i mejl (ako je obaveštenje mejlom uključeno). Kad problem prođe, Moba to upiše u dnevnik. Isključuje ga samo TXT zapis koji nedostaje duže od 3 dana.

Sva polja za lozinke (Moba, upravljanje kapijom, stranica privatnog sajta) imaju dugme za prikaz lozinke.

## Cloudflare (narandžasti oblak)

Kapija radi i kad domen ide preko Cloudflare proxy-ja. Kapija adresu posetioca uzima iz `CF-Connecting-IP`, ali samo kad je zahtev zaista stigao sa Cloudflare adrese (spisak sa cloudflare.com/ips). Inače bi sva ograničenja po adresi (probni nalozi, forme, prijava u upravljanje) važila za Cloudflare servere umesto za posetioce. Fajlovi sajtova idu sa `Cache-Control: no-cache` i ETag-om, pa ni Cloudflare ni pregledač ne prikazuju staru verziju posle objave (ponovna provera je kratak odgovor 304). Ograničenje Cloudflare-a na besplatnom planu: jedan zahtev najviše 100 MB, pa objava sajta preko 100 MB ne prolazi.

DNS zapisi oba domena su kod (OpenTofu, `server/infra/cloudflare`): `sudo bash instaliraj.sh dns` pokazuje razliku između koda i Cloudflare-a, `dns primeni` je ispravlja uz potvrdu. Postojeći zapisi se uvoze, zapisi van koda se ne diraju, a menja ih samo server na koji `mobaweb.net` pokazuje. `dns caa` dodaje CAA zapise, a `dns zastita` za vreme napada pušta samo `*.mobaweb.rs` kroz Cloudflare proxy (tuneli i upravljanje ostaju direktno). GitHub Actions to proverava pravim OpenTofu-om i Cloudflare providerom protiv lažnog Cloudflare-a (`infra-proba/`).

## Ključ izdavača

Serverski paket (`mobaweb-server.zip`) je potpisan ključem Ed25519. Server pri nadogradnji proverava potpis ključem koji je već kod njega (`/etc/moba/paket.pub`). Pri **prvoj instalaciji** ključ dolazi iz samog paketa, pa ga `instaliraj.sh` prihvata tek kad prepišeš njegov otisak odavde (dovoljna su prva dva bloka), ili unapred: `sudo MOBA_PAKET_OTISAK='…' bash instaliraj.sh …`.

Otisak ključa izdavača: **`ca0e 7c0e 86b1 7a2b fea4 50ce c9b7 0e56`**

Ako se otisak koji ispiše instalacija ne slaže sa ovim, paket ne potiče od izdavača: ne instaliraj ga. Ako izdavač ikad promeni ključ, ovde piše novi otisak, a server ga prihvata komandom `sudo moba-paket novi-kljuc FOLDER`.

## Provera servera i funkcija

```
sudo moba-provera          instalacija + sve funkcije (oko 10 s)
sudo moba-provera --brzo   samo instalacija
moba selftest              samo funkcije (radi i na računaru, bez servera)
```

`moba selftest` pravi privremenu kapiju na 127.0.0.1 sa praznim folderom, privremenu Mobu vlasnika i komšije, i prolazi kroz 80 koraka: nalog na sajtu kapije, nagli prekid usred upisa, proba opterećenja, dva domena, objava, poddomeni, 404, veliki fajlovi, opterećenje (10/50/100 posetilaca odjednom, memorija, zagušen sajt, spori zahtevi, ograničene objave), odbijanje izmenjenih fajlova (kod vlasnika i kod komšije), imena i rezervisana imena, šifrovane forme, javne i privatne kolekcije, kopije kod komšija i prikaz kad je vlasnik van mreže, statistika i potpisani zahtevi, istorija i vraćanje, provera sajta, upravljanje (ključ, zaštita od tuđih stranica, blokiranje, dodela imena), ograničenje probnih naloga i izuzeci, šifrovana rezervna kopija, zakazana objava, privatni sajtovi i linkovi za ulaz, sopstveni domen (i poruke o greškama u DNS-u, praćenje sertifikata i obaveštenja), stranice koje ističu, zakazano uklanjanje, rezervacije termina (pauza, ručni termini, potvrda mejlom, stranica zakazi.html), porudžbine sa kodom, neželjene poruke i dnevno ograničenje, podsetnik, uređivač formi, prijava na panel (lozinka, dva koraka, zaključavanje, oporavak), trajni upis rezervacija i porudžbina kad disk ne radi, optimizacija slika i manje kopije za telefone (srcset), cilj za broj kopija (puna komšija ustupa mesto), znak pri pokretanju, kartice panela i vodič, uklanjanje i ponovna objava. Na kraju sve briše; prava kapija se ne dira. Izlazni kod je 0 samo ako sve prođe.

`moba-provera` uz to proverava instalaciju: servise, HTTPS i sertifikate (i za poddomene), preusmeravanje na https, 404 za nepostojeći poddomen, zaštitu stranice za upravljanje, DNS, firewall, SSH, sat, bezbednosne ispravke, prava na tajnim fajlovima, dvostepenu prijavu, noćnu kopiju (da li se otvara lozinkom), kopiju u oblaku, disk i padove u dnevniku. Samo čita, ništa ne menja.

## Opterećenje i dnevni nadzor (0.10.37)

- Kapija fajlove sajta šalje direktno sa diska, u malim delovima: memorija ne raste sa veličinom fajla ni sa brojem posetilaca.
- Najviše 3 objave se proveravaju odjednom (najviše 2 sa jedne adrese); ostale posle 10 s čekanja dobiju 503 sa `Retry-After`, a Moba kaže „pokušaj ponovo za minut“.
- Svaki sajt ima najviše 48 istovremenih zahteva; preko toga posetioci tog sajta čekaju do 3 s, pa dobiju 503. Drugi sajtovi i kapija rade normalno.
- Rokovi: zaglavlje zahteva za 15 s, telo za minut (paket objave za 10 minuta), neaktivna veza se zatvara posle 2 minuta. Tuneli računara i dugačka preuzimanja nemaju opšti rok.
- Na serveru: `moba-nadzor` (tajmer svakog jutra) pokrene `moba-provera --brzo` i pošalje mejl operateru kad nađe problem (✗) ili novo upozorenje (npr. nov SSH ključ), i kad se sve popravi. Mejl ide preko podešavanja iz Upravljanja kapijom → „Obaveštenja mejlom“ (`moba gateway-notify`, `-check` samo proverava podešavanje). Za slučaj da je ceo server ugašen preporuka je spoljni nadzor (npr. provera adrese `/_moba/api/public` na 5 minuta). Isti izveštaj (`moba gateway-health`) ostaje i za upravljanje: Pregled → „Zdravlje servera“, uz noćnu kopiju, mesečnu probu oporavka, disk, odbijene posete i verziju. Posle nadogradnje servera `instaliraj.sh` pokreće `moba selftest -brzo` i `moba gateway-smoke` i vraća prethodnu verziju ako nešto ne radi.

## Nalog na sajtu kapije (0.12.0)

Korisnik može da vidi stanje svog sajta i kad nije za računarom sa Mobom: `https://mobaweb.net/nalog/`: prijava je u gornjem desnom uglu sajta o Mobi („Prijava“, posle prijave „Moj nalog“), a nalog je stranica sajta, u njegovom izgledu, koju vide samo prijavljeni.

- **Otvaranje iz Mobe:** kartica „Nalog na sajtu kapije“ (Ovaj računar). Mejl i lozinka (bar 10 znakova) idu kapiji u zahtevu potpisanom ključem sajta, pa niko ne može da otvori nalog za tuđi sajt. Kapija pošalje mejl za potvrdu (link važi 48 sati); prijava radi tek posle potvrde. Jedan mejl može imati više sajtova; za postojeći mejl treba njegova lozinka.
- **Zaglavlje sajta:** posle prijave umesto „Prijava“ stoji mejl korisnika (vodi na `/nalog`) i dugme „Odjava“; poziv „Budi online već danas!“ se tada skriva. Mejl daje `/nalog/ja` (kolačić sesije je HttpOnly).
- **Samo pregled:** verzija povezane Mobe i link „Otvori Mobu“ (127.0.0.1:7777, radi na računaru gde je Moba), najposećenije stranice sa naslovom iz `<title>` i brojem poseta; stanje naloga (probni/odobren, rok, prostor), sajt (Moba povezana, poslednja objava, kopije kod komšija), poruke koje čekaju računar (broj; sadržaj je šifrovan), obaveštenja (rok, ugašen, čeka odobrenje, sopstveni domen), posete za 30 dana i najposećenije stranice, najnovija verzija Mobe. Sva podešavanja ostaju u Mobi; ukradena lozinka ne može ništa da promeni na sajtu.
- **Lozinka:** promena iz Mobe ili linkom na mejl („Zaboravljena lozinka“, link važi sat vremena i radi jednom). Posle promene sve prijave prestaju. „Odjavi me sa svih uređaja“ na stranici naloga.
- **Zaštita:** PBKDF2 otisak lozinke; kolačić `__Host-moba_nalog` (HttpOnly, SameSite=Lax, 30 dana); stranice bez skripti, sa strogim CSP-om; forme samo sa istog sajta; ograničenje pokušaja po adresi i po mejlu; isti odgovor za nepostojeći i postojeći nalog. Podaci: `nalozi.json` u folderu kapije.
- **Mejlovi** idu preko podešavanja „Obaveštenja mejlom“ u upravljanju kapijom; bez njih nalog ne može da se otvori.
- **Prijava preko Google-a i GitHub-a (0.13.19):** dugmad „Nastavi preko Google-a / GitHub-a“ u kartici naloga i u prvom koraku na početnoj, i „Prijavi se preko …“ na `mobaweb.net/nalog/` i u prozoru za prijavu u zaglavlju sajta (od 0.13.20; statične strane pitaju `/nalog/oauth/dostupno` koji su servisi uključeni). Moba traži jednokratni link od kapije (radnja `oauth`, potpisana ključem sajta, važi 10 minuta) i otvara ga u novom prozoru pregledača; kartica se sama osveži kad se korisnik vrati. Kapija je OAuth klijent (kod + PKCE, stanje vezano kolačićem za pregledač) i traži samo mejl; prihvata samo mejl koji je servis potvrdio (GitHub: glavni potvrđeni), pa nalog odmah važi. Nalog i dalje ima ključ mejl: lozinka i Google na istom mejlu su jedan nalog. Nalog otvoren ovako nema lozinku (može da se doda); brisanje potvrđuje ponovnom prijavom preko servisa. Ključeve upisuje operater u upravljanju (`oauth.json`, van rezervnih kopija); bez njih dugmad se ne pokazuju. Probni period ostaje jedan po mejlu, a Gmail se računa bez tačaka i bez dela posle „+“. Prijava na sajtu bez naloga ne pravi nalog: stranica „Za ovaj mejl još nema naloga“ vodi na preuzimanje Mobe. Kad servis odbije ključeve kapije (`invalid_client`, `redirect_uri_mismatch`), posetilac dobija poruku da prijava trenutno ne radi, a uzrok i savet stoje u upravljanju dok se ne upišu novi ključevi. Kod: `oauth.go`.
- **Održavanje servera (0.13.27, `maint.go`):** u upravljanju (Pregled → „Održavanje servera“) operater uključuje održavanje sa procenom trajanja i napomenom (`/_moba/admin/odrzavanje`). Svi sajtovi tada odgovaraju 503 + `Retry-After` sa stranicom „Održavanje servera u toku“ i očekivanim povratkom; forme i ostale `/_moba/` adrese sajtova 503 JSON; kapija, nalozi i Mobe rade, a Moba vlasnika to prikazuje (polja `maint*` u stanju naloga). Ne isključuje se samo.
- **Spisak obrisanih (0.13.26, `obrisano.go`):** brisanje naloga ili sajta se beleži (oznaka sajta ili jednosmerni otisak mejla, i vreme) u `obrisano.json`; server ga odmah šalje šifrovanog u R2. Obnova iz kopije spaja spisak sa servera, iz kopije i iz oblaka (`gateway-restore -obrisano`), a kapija pri pokretanju ponovo briše ono što se vratilo, ali ne i ono što je otvoreno posle brisanja.
- **Kartica „Nalozi“ u upravljanju (0.13.25):** svi nalozi, i bez objavljenog sajta (`GET /_moba/admin/nalozi`): mejl, potvrda, način prijave, aktivne prijave, otvoren, poslednja prijava na sajtu (`last`, upisuje se pri svakoj prijavi), sajtovi sa stanjem na kapiji ili „nije objavljen“. Samo prikaz, bez lozinki.
- **Brisanje naloga (0.13.18):** u kartici „Nalog na sajtu kapije“, posle upozorenja, lozinke naloga, kvačice „Razumem“ i poslednje potvrde. Briše nalog i sve sajtove na njemu sa kapije i mreže (ime, kopije kod kapije i komšija, poruke na čekanju, zakazani termini, rok, statistika), i kad postoji plaćeno vreme; novac se ne vraća. Fajlovi na računaru ostaju, a Moba pamti da je sajt skinut i briše svoje ime. Ostaju samo oznake ključeva i jednosmerni otisak mejla, da isti mejl ne dobije nov probni period. Dugme „Ukloni ovaj sajt sa naloga“ više ne postoji (radnja `unlink` na kapiji ostaje za starije Mobe i za „Odustani“ dok mejl nije potvrđen); sajt se skida sa mreže iz kartice „Tvoj sajt“.

## Više sajtova (0.13.33)

**U jednoj Mobi** može do 5 sajtova. U meniju naloga (gore desno) je spisak „Sajtovi u ovoj Mobi“ i „Dodaj sajt“. Nov sajt dobija svoj ključ, ime, folder sa fajlovima, istoriju, poruke i rezervacije, u `%AppData%\moba\sajtovi\2` … `5`; prvi sajt ostaje u `node`. Svi sajtovi su na mreži istovremeno (svaki ima svoju vezu sa kapijom), a panel pokazuje izabrani (kolačić ovog pregledača). Prijava na panel, zatvaranje programa, jezik i prostor za komšije pripadaju računaru, pa važe za sve sajtove (prostor za komšije nudi samo prvi sajt). Rezervna kopija i ključ za oporavak su po sajtu.

**Na jednom nalogu** (mejlu) na mobaweb.net može najviše 5 sajtova; broj se menja u upravljanju (Pravila → „Najviše sajtova na jednom nalogu“). Šesti se odbija i kod prijave lozinkom i preko Google-a i GitHub-a. Svaki sajt se i dalje posebno odobrava (i plaća). Koliko sajtova jednog naloga dobija probni period bez odobrenja određuje „Probnih sajtova na jednom nalogu“ u Pravilima (podrazumevano 1; od 0.13.34 na mobaweb.net 2); ostali čekaju odobrenje operatera.

**Uklanjanje sajta iz Mobe (0.13.40).** Meni gore desno → „Ukloni ovaj sajt iz Mobe“ (za svaki sajt osim prvog). Kapija sajt briše za stalno, potpisom ključa tog sajta (`/_moba/api/ukloni-sajt`): sajt nestaje sa mreže, ime se oslobađa, sajt se skida sa korisničkog naloga, a brišu se i nalog sajta, statistika, kopija za oporavak, poruke koje čekaju i sopstveni domen (kao kad operater obriše sajt). Folder sa stranicama na računaru ostaje. Podaci sajta u Mobi se označe (`UKLONJEN`) i pri sledećem pokretanju premeste u `sajtovi/uklonjeni/`; Moba se odmah ponovo pokrene bez tog sajta, a panel se vrati na prvi sajt. Nov sajt posle toga dobija nov ključ, kao da je prvi put dodat.

**Isti nalog bez nove prijave (0.13.38).** Nov sajt u istoj Mobi sam ulazi u nalog prvog sajta: Moba pošalje kapiji zahtev potpisan ključem novog sajta, uz potpis prvog sajta da novi sajt sme na njegov nalog (radnja `sibling` na `/_moba/api/nalog`). Kapija ga prihvata tek kad je mejl naloga prvog sajta potvrđen i dok nalog nije pun. Moba to pokušava čim kapija za nov sajt javi da objava čeka nalog i kad panel traži stanje naloga, najviše jednom u 2 minuta. Vlasnik ništa ne upisuje, a vodič za takav sajt to i kaže. Ko hoće drugi nalog za nov sajt, i dalje može da upiše drugi mejl i lozinku.

## Nagli prekid i proba opterećenja (0.11.1)

- Poruke vlasniku (i potvrde rezervacija u njima) upisuju se kao i rezervacije: preko privremenog fajla, na disk, pa zamena. Prekid usred upisa nikad ne ostavi pokvarenu poruku; kapija pri pokretanju obriše nedovršene upise. `moba selftest` proces koji rezerviše ubija sa `kill -9` dvanaest puta i proverava da nijedna potvrđena rezervacija ni poruka nije izgubljena.
- `moba loadtest -site https://ime.mobaweb.rs [-paths /,/slika.jpg] [-levels 10,50,100] [-duration 5s]`: kratka proba opterećenja preko interneta, samo za tvoj sajt. Za svaki nivo: broj zahteva, uspešni, „zauzeto“ (503, granica od 48 zahteva odjednom po sajtu), greške, brzina odgovora sajta i, u isto vreme, brzina same kapije. Posete se ne broje u statistici sajta.

## Dva domena (0.11.0)

Kapija radi na dva domena: `-public https://mobaweb.net` je njen domen (sajt o Mobi, upravljanje, veze programa, preuzimanje), a `-domain mobaweb.rs` je domen sajtova korisnika (`ime.mobaweb.rs`). Sadržaj korisnika se nikad ne prikazuje na glavnom domenu (`mobaweb.net/s/ime/…` preusmerava na `ime.mobaweb.rs`), pa sajt koji napravi problem može da naškodi samo domenu sajtova. Domen sajtova bez imena (`mobaweb.rs`) i dalje prima ono što koriste starije Mobe (`/_moba/tunnel`, `/_moba/api/…`, `/s/…`), a sve ostalo preusmerava na glavni domen. Nijedan od ova dva domena ne može da se poveže kao sopstveni domen korisnika. Moba.exe za mobaweb ima ugrađenu adresu `https://mobaweb.net` i na nju sama prelazi. Sa jednim domenom (kao ranije) ništa se ne menja.

## Potpisan serverski paket, proveren Caddy, firewall (0.10.38)

- `SHA256SUMS.txt` serverskog paketa navodi svaki fajl i potpisan je ključem Ed25519 (`SHA256SUMS.txt.sig`, javni ključ `paket.pub`). Na serveru `moba-paket` proverava paket ključem koji server već ima (`/etc/moba/paket.pub`): `sudo moba-paket nadogradi FOLDER`.
- Od 0.29.2 Caddy dolazi u potpisanom serverskom paketu (napravljen pri izdanju, vidi „Kako nastaje izdanje“); sa caddyserver.com se preuzima samo ako ga u paketu nema.
- Caddy se pre postavljanja proveri iz `caddy build-info`: mora biti napravljen od proverenih verzija (0.10.39: Caddy v2.11.9, Cloudflare modul v0.2.4) (verzije i h1 otisci kao u go.sum, bez zamenjenih modula). `instaliraj.sh caddy-program` menja postojeći Caddy sa vraćanjem ako HTTPS ne radi.
- Prva instalacija uključuje ufw: SSH na portu na kom stvarno radi, 80, 443 i 443/udp. Za postojeći server: `instaliraj.sh firewall`.

## Poruke sa sajta (0.14.0)

Kartica Poruke pokazuje jedan red po poruci: ko je poslao, vrsta forme, kratak početak, vreme i, kod porudžbine, status u boji. Klik otvara poruku (polja u dva stuba, status porudžbine, Neželjeno, Obriši) i označava je pročitanom (`action: read`). Filteri na vrhu: **Za obradu** (nepročitane i porudžbine koje nisu poslate, isporučene ni otkazane), **Porudžbine**, **Poruke**, **Sve**, **Neželjeno**. Rezervacije termina se ne prikazuju među porukama: kartica Rezervacije ima svoj broj novih (`unread_book` u `/api/status` i `/api/messages`), u Porukama stoji traka „Stigle su N nove rezervacije“ sa dugmetom, a otvaranje Rezervacija ih označava pročitanim (`action: read_bookings`). Broj na kartici Poruke i na početnoj više ne broji rezervacije ni neželjene poruke. Polja za mejl nalog u kartici Ovaj računar imaju `autocomplete="off"`, da pregledač u njih ne upisuje zapamćen mejl.

Od 0.15.0:
- **Rok porudžbine:** iz polja kao `dan`/`datum` i `vreme` (npr. „2026-11-28“ i „7–9 h“) panel izračuna kada je porudžbina tražena i piše ga u zatvorenom redu („rok: sutra 7–9 h“; crveno „kasni“ kad je prošao, a porudžbina još nije poslata, isporučena ni otkazana). U „Za obradu“ i „Porudžbine“ porudžbine sa rokom idu prve, najskorija gore; ostale po vremenu prijema.
- **Odgovor iz panela:** u otvorenoj poruci sa mejlom posetioca (polje sa „mail“ u imenu, ili bilo koje polje u kom je adresa, npr. „kontakt“) dugme **Odgovori**. Uz podešen mejl nalog (Ovaj računar) Moba šalje odgovor sama (`action: reply`): sa vlasnikovog naloga na mejl posetioca, sa Reply-To na vlasnika i citatom poruke; odgovor se čuva uz poruku („Odgovoreno … na …“). Bez mejl naloga, isto dugme otvara odgovor u mejl programu računara (mailto, sa popunjenim primaocem, naslovom i citatom).
- Otvorena poruka ostaje u spisku dok se ne izabere drugi filter (ne nestaje iz „Za obradu“ čim postane pročitana), a panel je ne precrtava dok se kuca odgovor ili napomena.
- **Rezervacije:** predstojeći termini po redu, sa oznakom „danas“, „sutra“, „u toku“, a posle kraja termina još sat vremena „prošao, čeka se do …“ (kašnjenje); tek onda prelaze u sklopljen deo „Prošli termini“.
- **Podaci:** klik na otvorenu kolekciju je zatvara.

## Kad vlasnikov računar ne odgovara (0.19.0)

Kapija fajl koji ima u proverenoj kopiji prvo traži od vlasnikove Mobe (pa od komšija), ali čeka najviše 5 sekundi. Računar koji nije odgovorio na vreme preskače se sledećih 30 sekundi, pa posetioci odmah dobijaju kopiju kapije (ili komšije); prvi odgovor tog računara to briše. Ranije se čekalo do 20 sekundi za svaki fajl, pa su slike i CSS kasnili kad bi vlasniku pukao internet.

## Telefon vlasnika (0.18.0)

Poruke, porudžbine i rezervacije sa sajtova stižu na telefon vlasnika čim ih kapija primi, i kad je računar ugašen.

- **Na telefonu:** `mobaweb.net/telefon` ima samo dugme „Dodaj na početni ekran“ (web aplikacija, bez prodavnice aplikacija; Android i iPhone od iOS 16.4). Sve ostalo je u aplikaciji sa početnog ekrana: uparivanje, spisak poruka (filteri Porudžbine, Rezervacije, Poruke), poruka sa svim poljima i dugmadima Pozovi, SMS, Viber, Mejl, podešavanja (sadržaj u obaveštenju ili samo „Nova poruka“ na zaključanom ekranu, brisanje, odvezivanje). Fajlovi: `sajt/telefon/` (index.html, telefon.js, sw.js, manifest.json).
- **Uparivanje:** u panelu Ovaj računar → Telefon → „Poveži telefon“: kod od 8 znakova i QR kod, važi 10 minuta i za jedan telefon. Zahtev potpisuje ključ svakog sajta u Mobi, pa jedno uparivanje važi za sve sajtove. Na telefonu: skeniranje (gde pregledač ume) ili upis koda, pa dozvola obaveštenja. Najviše 10 telefona po sajtu; 10 pogrešnih kodova sa jedne adrese za 10 minuta.
- **Slanje:** kapija u trenutku prijema (forma, porudžbina, rezervacija, otkazivanje, unos u kolekciju) šalje poruku kao Web Push: šifrovanu za taj telefon (RFC 8291, aes128gcm) i potpisanu svojim VAPID ključem (RFC 8292, `telefoni-vapid.pem` u folderu podataka), samo ka poznatim uslugama za obaveštenja (Google FCM, Apple, Mozilla, Microsoft). Usluga je prenosi, ali je ne može pročitati. Do 3000 bajtova; duža se skraćuje (piše da je cela u Mobi). Ako usluga kaže da telefona više nema (404/410), uparivanje se briše.
- **Na kapiji** (`telefoni.json`): adresa za obaveštenja, javni ključevi telefona, ime, sajtovi, otisak tokena telefona, broj poslatih i poslednja greška. Poruke se ne čuvaju. Brisanje sajta skida ga sa telefona.
- Panel: spisak telefona, „Odveži“, „Pošalji probno obaveštenje“. Moba poruke dobija kao i do sada.

**Faza 2 (0.21.0):**

- **Jezik:** u podešavanjima aplikacije „Kao na telefonu“, Srpski ili English (i za obaveštenja).
- **Ključevi telefona:** pri uparivanju telefon (WebCrypto) napravi dva para ključeva P-256 čije privatne polovine ne mogu da se pročitaju ni sa stranice: jedan potpisuje naloge vlasnika (ECDSA), drugi otvara zapečaćene poruke (ECDH). Kapija čuva javne ključeve; telefon uparen pre 0.21.0 ih pošalje jednom, pri sledećem otvaranju.
- **Stanje porudžbine i odgovor sa telefona, i kad je računar ugašen:** telefon šalje potpisan nalog (`/_moba/telefon/radnja`): sajt, poruka, radnja, vreme i jednokratan broj. Kapija proverava token, potpis, sajt telefona, vreme (±10 minuta) i da isti nalog nije već primljen, i čuva ga 7 dana (`telefon-nalozi.json`). Novo stanje porudžbine kapija upisuje odmah (kupac ga vidi svojim kodom). Moba svakog minuta preuzima naloge svog sajta, proverava potpis ključem koji je zakucala kad je prvi put videla telefon (`telefoni-kljucevi.json`; drugi ključ za isti telefon se odbija), izvršava nalog kao iz panela (stanje i mejl kupcu; odgovor sa mejl naloga vlasnika, zapisan uz poruku sa imenom telefona) i javlja kapiji ishod, koji telefon pokazuje uz poruku. Već izvršen nalog se ne ponavlja ni kad se odgovor kapiji izgubi.
- **Propuštene poruke:** svaka poruka za telefon se na kapiji čuva i zapečaćena ključem telefona (ECDH P-256, HKDF-SHA256, AES-256-GCM; `telefon-sanduce.json`, 30 dana, najviše 300 po telefonu). Kapija je posle pečaćenja ne može otvoriti. Telefon pri otvaranju preuzima ono što još nema (`/_moba/telefon/sinhro`). Odvezivanje briše i sanduče i naloge telefona.
- **Odgovor samo uz mejl nalog (0.21.1):** Moba pri svakom preuzimanju naloga javlja kapiji da li ima podešen mejl nalog; telefon to dobija uz spisak sajtova i bez mejl naloga „Pošalji odgovor“ nije aktivan (piše gde se podešava), a kapija takav odgovor ni ne prima.
- **Odgovor šifrovan za Mobu (0.23.0):** Moba napravi svoj par ključeva P-256 (`telefon-odgovor.key` u folderu podataka) i javni deo pošalje telefonu kao zapečaćenu poruku. Telefon tekst odgovora pečati tim ključem (isti format kao poruke za telefon: ECDH P-256, HKDF-SHA256, AES-256-GCM), pa ga kapija čuva samo šifrovanog i ne može da ga pročita; nalog sa odgovorom u čitljivom tekstu kapija odbija (piše da treba osvežiti aplikaciju).
- **Izgled aplikacije (0.24.0):** isti kao Moba na računaru (tamnoplava traka sa znakom Mobe, bele kartice, plava dugmad). U zaglavlju je mejl Moba naloga kome sajtovi pripadaju (kapija ga šalje uz spisak sajtova: `account`). Dole su kartice Sve, Porudžbine, Rezervacije i Poruke sa ikonicom, imenom ispod i brojem novih; „Označi pročitano“. Poruka ima dugmad Pozovi, SMS, Viber i Mejl. Podešavanja su u grupama: nalog, sajtovi (da li odgovor sa telefona može), obaveštenja i jezik, aplikacija. Dugme ✕ zatvara aplikaciju gde telefon to dozvoljava, a inače objasni da obaveštenja stižu i kad je zatvorena. Dugme Nazad na telefonu vraća unutar aplikacije.
- **Poruke od pre uparivanja:** kad Moba prvi put vidi nov telefon, zapečati mu poslednjih 50 poruka sajta (bez neželjenih); na telefonu su označene kao pročitane.

## Demo na kapiji (0.13.41)

Na sajtu kapije, `/_moba/demo/` je primer cvećare „Latica“ (do 0.20.1 izmišljena pekara „Pekara Mrvica“), a `/_moba/demo/moba/` pravi panel ove verzije Mobe sa primer podacima (nalog `demo@mobaweb.rs`, izmišljena statistika). Oba učitavaju prvo `demo/moba-demo.js`, koji u pregledaču posetioca glumi kapiju (forme, porudžbine sa kodom i statusom, termini, podaci, utisci uz odobrenje) i Mobu (`/api/...` panela). Sve se čuva u `localStorage` tog pregledača: poruka poslata sa sajta odmah je u demo panelu, status promenjen u panelu vidi se na stranici Status, a ništa ne ide na kapiju ni do vlasnika. Radnje koje bi menjale sajt, računar ili nalog (objava, ime, domen, mejl, ključ za oporavak, kopije, brisanje) daju poruku da u demonstraciji nisu omogućene. Traka na dnu ima „Vrati demo na početak“. Kapija za demo ništa ne upisuje; služi samo ugrađene fajlove (`demo/sajt`, izvor u `demo/build_demo.py`) i pregled forme iz uređivača (čista funkcija). Caddy ne treba menjati, jer `/_moba/*` već ide kapiji. Na mobaweb.net vode dugmad „Isprobaj demo“ (Početna, Mogućnosti), u novoj kartici. Od 0.14.0 i sajt i panel na vrhu imaju zalepljenu traku dema (u panelu žuta, sa linkom na sajt), naslov kartice u pregledaču počinje sa „Demo“, a linkovi između sajta i panela otvaraju svaki u svojoj kartici.

## Rezervna kopija

Na Početnoj je kartica **Rezervna kopija**: upišeš lozinku (bar 8 znakova) i preuzmeš jedan `.moba` fajl, sa datumom i vremenom u imenu (npr. `moba-latica-2026-11-17_11-58-12.moba`), pa više kopija istog dana ne zamenjuje jedna drugu. U njemu su:
- **ključ sajta**, odnosno vlasništvo nad sajtom i imenom (bez njega niko, pa ni ti, ne može ponovo da objavi sajt pod tim imenom),
- ključ za poruke, podešavanja, podaci (kolekcije), poruke,
- poslednja objavljena verzija sajta.

Fajl je šifrovan (PBKDF2-SHA256, 600.000 rundi + AES-256-GCM). Bez lozinke je neupotrebljiv, a zaboravljena lozinka se ne može vratiti. Čuvaj ga van računara (USB, oblak, mejl sebi). Dok kopija ne postoji, panel upozorava.

**Vraćanje** (npr. na novom računaru): „Vrati sajt sa drugog računara“ (na prvom ekranu nove Mobe i uvek u „Ovaj računar“), pa izabereš fajl i upišeš lozinku. Postojeći podaci se ne brišu, nego ostaju u folderu `node-pre-restore-<datum>`. Moba se sama ponovo pokrene sa vraćenim identitetom, podacima i porukama. Ako originalni folder sajta ne postoji na novom računaru, sajt i dalje radi, a izmene podataka se objavljuju iz sačuvane verzije. Za izmenu samog sajta ponovo izabereš folder.

### Ključ za oporavak (kopija na kapiji, od 0.13.0)

**Jedan ključ za celu Mobu (0.13.39).** Ključ napravljen na bilo kom sajtu važi za sve sajtove u istoj Mobi: ostali sajtovi preuzimaju isti javni ključ, svaki sa svojom adresom kopije na kapiji (izvedena iz adrese ključa i mesta sajta u Mobi: 1 za prvi, 2…5 za ostale), i svaki to prikazuje u svojoj kartici. Nov ključ i isključivanje važe za sve. Na novom računaru isti ključ (ili dva dela ključa u tri dela) vraća sve sajtove odjednom, svaki na svoje mesto; kapija pri tome broji samo prvi upit, a upite za ostale sajtove istog ključa ne. Ključ napravljen pre 0.13.39 na jednom sajtu ostali sajtovi preuzmu sami u roku od 10 minuta (ili čim se otvori kartica).

Kartica **Ključ za oporavak** (Ovaj računar) uključuje šifrovanu kopiju na kapiji, za slučaj da računar propadne, a fajla rezervne kopije nema.
- **Ključ:** „Napravi ključ za oporavak“ pokaže ključ od 9 grupa po 4 znaka (npr. `6JC7-HE78-…-3Z80`) i QR kod. „Odštampaj ključ“ štampa list sa ključem i uputstvom. Ključ se prikazuje samo tada: Moba ga ne čuva, a kapija ga nikad ne vidi. Uključuje se tek kad upišeš poslednja 4 znaka (potvrda da je sačuvan). Ključ ima proveru, pa se pogrešno prepisan znak primeti; crtice, mala slova, O umesto 0 i I/L umesto 1 nisu bitni.
- **Šta je u kopiji:** ključ sajta, ključ za poruke, podešavanja, podaci i poruke (kao u fajlu rezervne kopije, bez fajlova sajta: objavljenu verziju kapija već ima). Najviše 20 MB.
- **Šifrovanje:** iz ključa nastaju X25519 par ključeva i adresa kopije na kapiji (128 bita). Moba čuva samo javni deo i adresu (`recovery.json`), pa ni ovaj računar ni kapija ne mogu da otvore kopiju (X25519 + HKDF-SHA256 + AES-256-GCM, nov privremeni ključ za svako slanje).
- **Slanje:** odmah po uključivanju, posle svake objave i na 10 minuta ako se nešto promenilo (bar jednom nedeljno i bez promena). Kapija prima kopiju samo uz potpis ključem sajta i samo za sajt koji ima nalog; čuva jednu, najnoviju. U kopiji kapije u oblaku su samo kopije odobrenih naloga, kao i fajlovi sajtova.
- **Vraćanje:** na novom računaru, „Vrati sajt sa drugog računara“ → „Nemaš fajl? Vrati sa kapije ključem za oporavak“. Moba ključem nađe i otvori kopiju, ponovo se pokrene sa identitetom sajta, a objavljenu verziju sajta preuzme sa kapije (potpisanim zahtevom, i za privatan ili ugašen sajt). Postojeći podaci ostaju u `node-pre-restore-<datum>`.
- **Zamena bez praznine (0.23.0):** svaka nova kopija ide u nov fajl (`oporavak/<sajt>.<oznaka>.moba`); tek kad je zapisana i indeks sačuvan, briše se stara. Ako upis ne uspe, stara kopija ostaje važeća.
- **Novi ključ** zamenjuje kopiju na kapiji, pa stari odštampani ključ više ništa ne otvara. **Isključi** briše kopiju sa kapije. Brisanje naloga u upravljanju briše i kopiju.
- Ko ima odštampani ključ, može da preuzme sajt: čuva se kao ključ od kuće.

### Ključ u tri dela, dva od tri (od 0.13.24)

Druga mogućnost u istoj kartici: **Ključ u tri dela**. Isti ključ (20 bajtova) se deli Šamirovom šemom nad GF(256), bajt po bajt, f(x) = s + a·x sa nasumičnim a: deo x je f(x) za x = 1, 2, 3. Bilo koja dva dela vraćaju ključ, a jedan deo sam ne otkriva ništa. Delovi se pišu kao ključ, sa `D1-`, `D2-` ili `D3-` napred i sopstvenom proverom, pa se primeti i greška u prepisu i deo drugog ključa (kod: `recovery.go`).
- **Deo 1** se štampa (list „deo 1 od 3“), **deo 2** se skenira QR kodom u menadžer lozinki na telefonu, a **deo 3** ide na kapiju (potpisano ključem sajta, `POST /_moba/api/oporavak/deo`). Uključuje se tek kad upišeš poslednja 4 znaka dela 1 i dela 2. Delovi 1 i 2 se prikazuju samo tada; Moba ne čuva nijedan deo, u panel ne stiže deo 3.
- Za ovaj način sajt mora imati **potvrđen nalog na sajtu kapije**: deo 3 se vidi samo na `mobaweb.net/nalog/`, posle prijave, dugmetom „Prikaži deo 3“, i tada na mejl naloga stiže obaveštenje.
- **Vraćanje:** u istom polju „Vrati sa kapije ključem za oporavak“ upiše se jedan deo, pojavi se polje za drugi. Bilo koji par (1+2, 1+3, 2+3).
- Šta to znači za bezbednost: kapija (i operater) ima deo 3 i šifrovanu kopiju, ali bez papira ili telefona ne može da je otvori. Ko nađe papir, ne može ništa bez telefona ili prijave na nalog. Gubitak jednog dela ne gubi sajt.
- Prelazak između načina: „Novi ključ“ pravi ključ istog načina; za drugi način isključi, pa napravi. Ključ u jednom delu briše deo 3 sa kapije. Isključivanje i brisanje naloga brišu i deo 3.

## Trajan upis i oštećeni fajlovi (0.23.0)

- **Upis:** svaki JSON fajl (podaci, poruke, rezervacije, podešavanja, nalozi i telefoni na kapiji) se piše u privremeni fajl, zapiše na disk (fsync), zameni stari i zapiše se i folder. Struja koja nestane usred upisa ostavlja stari ili novi fajl, nikad pola.
- **Prvo disk, pa memorija:** izmena se pravi na kopiji, upiše, pa tek onda važi u programu. Kad upis ne uspe (pun disk, prava), u memoriji ostaje staro stanje, a posetilac ili panel dobija grešku.
- **Ništa se ne gubi:** poruku ili stavku koju Moba ne uspe da sačuva ne potvrđuje kapiji; kapija je čuva i šalje ponovo (pri povezivanju, a dok je vlasnik online na 5 minuta one koje čekaju duže od minut; Moba istu poruku ne obrađuje dvaput istovremeno). Telefon i kapija rade isto: uparivanje, brisanje i sanduče telefona se vraćaju na staro kad upis ne uspe, a obaveštenje ide tek posle upisa.
- **Oštećen fajl:** ako se JSON ne može pročitati, ostaje kakav jeste i ništa ga ne prepisuje; pored njega se pravi kopija `ime.json.ostecen-<datum>`, a panel pokazuje upozorenje sa dugmadima „Vrati rezervnu kopiju“ i „Počni taj deo ispočetka“ (stari fajl ostaje sačuvan u kopiji). Upravljanje na kapiji pokazuje spisak oštećenih fajlova kapije.

## Provere pre izdanja

`provere.sh` pokreće `izdanje.sh` pre pravljenja paketa: gofmt, go vet, testovi, shellcheck za skripte servera, potraga za tajnama (privatni ključevi, poznati tokeni, fajlovi sa ključevima) i provera da oznake `#nosec` budu komentari. Ako bilo šta ne prođe, izdanja nema. Na GitHub-u (`.github/workflows/provere.yml`) iste provere rade na svaki push i ponedeljkom, uz staticcheck, govulncheck (poznate ranjivosti u kodu i verziji Go-a), gosec, gitleaks (i u istoriji) i ceo selftest na čistoj mašini. Izuzeci su zapisani uz razlog: `staticcheck.conf` (poruke grešaka su srpske rečenice), `.gitleaks.toml` (izmišljene lozinke u testovima), a za gosec pravila o putanjama fajlova u `provere.sh` i `// #nosec … -- razlog` u kodu.

Dokumentacija prati kod (od 0.13.12): `provere.sh` ne pušta izdanje ako neki Go fajl, mod `instaliraj.sh` ili systemd jedinica servera nije opisan u `docs/arhitektura/README.md` (modovi mogu i u UPUTSTVU), ili ako arhitektura pominje fajl kog više nema. Izuzeci se navode u `DOK_IZUZECI` u `provere.sh`. Verziju i datum u arhitekturi i izveštaju upisuje `izdanje.sh`.

## Kako nastaje izdanje i kako ga proveriti (0.28.1)

Oba paketa (`moba-x.y.z.zip` sa kodom i `mobaweb-server.zip`) pravi jedna skripta, `izdanje/izdanje.sh` (kopija je u repou i u paketu sa kodom), iz istog stabla:
1. `provere.sh` (gofmt, vet, testovi, shellcheck, tajne, dokumentacija). Kad bilo šta ne prođe, izdanja nema.
2. Programi za sve sisteme: `go build -trimpath -buildvcs=false`, Go iz `GOROOT` (najmanja verzija je u `go.mod`; izdanja se prave sa Go 1.27.4, i upravljanje kapije je pokazuje), sa `-ldflags "-X main.defaultGateway=https://mobaweb.net"` za programe sa stranice Preuzimanje.
3. `moba selftest` i provera JavaScript-a panela, upravljanja, demoa i telefona (`izdanje/proba-js.sh`).
4. `izdanje.json`: spisak programa za automatsku nadogradnju. Potpisuje ga izdavač na svom računaru (`potpisi-izdanje`).
5. Caddy za server (0.29.2): `caddy/napravi.sh` ga pravi od verzija iz `caddy/go.mod` i `caddy/go.sum` (Caddy v2.11.9, Cloudflare modul v0.2.4), `-trimpath -buildvcs=false -ldflags "-s -w"`. Ide u serverski paket kao `caddy/caddy-linux-amd64`, a `proba-caddy.sh` pre toga proveri da ga server prihvata. Isti Go daje isti program, bajt po bajt.
6. `SHA256SUMS.txt` za svaki fajl paketa sa kodom i serverskog paketa, potpisan ključem paketa (Ed25519; javni deo je `paket.pub`).

**Provera paketa sa kodom:**
```
openssl pkeyutl -verify -pubin -inkey paket.pub -rawin -in SHA256SUMS.txt -sigfile SHA256SUMS.txt.sig
sha256sum -c SHA256SUMS.txt
```

**Isti kod daje isti program.** Iz `src/` sa istom verzijom Go-a, istom komandom (korak 2) i `CGO_ENABLED=0` dobija se program sa istim SHA-256 kao u `bin/` i `izdanje-mobaweb/`. Tako se proverava da je objavljeni program napravljen iz objavljenog koda.

## Licenca

Moba je pod licencom **FSL-1.1-ALv2** (Functional Source License, fajl `LICENSE`). Kod je javan, na [github.com/Janja76/mobaweb](https://github.com/Janja76/mobaweb); tu je ista stvar koja je u paketu sa kodom svakog izdanja. Kod sme slobodno da se čita, menja i koristi za sebe, za svoju firmu ili školu i za sopstvenu kapiju. Zabranjeno je samo da se od njega napravi konkurentska usluga. Svaka verzija dve godine posle objave sama prelazi na Apache 2.0. Slova Inter su pod licencom SIL Open Font License (`fonts/OFL-Inter.txt`).

## Ograničenja opterećenja

Kapija ograničava samo posete sajtovima (`loadshed.go`). Ograničenja su: po adresi posetioca (token bucket, strana 1, slika, stil, skripta ili font 0.1; 20 u sekundi, odjednom do 200; višak 429), po sajtu (300 u sekundi, odjednom do 3000; višak 503) i ukupno (600 poseta istovremeno; višak odmah 503). Uz to ostaju ranija ograničenja: 48 zahteva istog sajta odjednom i 3 objave odjednom. Tuneli, API vlasnika, objave, forme i upravljanje ne idu kroz ova ograničenja, pa imaju prednost. Adresa 127.0.0.1 (kapija bez `-trust-proxy`) se ne ograničava kao jedan posetilac. Kad na disku ostane manje od 512 MB ili 2 %, objave, linkovi za pregled, zakazane verzije i kopije za oporavak se odbijaju sa 507, a operater dobija mejl. Moba to prikazuje vlasniku kao odbijenu objavu. Stanje se vidi u upravljanju („Bezbednost“).

## Kad server otkaže

`STA-KAD.md` (u paketu za server) opisuje svaki otkaz: šta vide korisnici, šta radi operater, koliko traje (RTO) i koliko podataka može da se izgubi (RPO). Za gubitak servera postoji `bash instaliraj.sh prelazak [DATUM]` na novom serveru: poslednja dnevna kopija iz R2 za podatke, a iz nedeljne samo fajlovi sajtova odobrenih naloga (`moba gateway-restore -sites-only`, bez sajtova uklonjenih posle te kopije). Zatim ide obična instalacija, a uz potvrdu prebacivanje A zapisa u Cloudflare-u API-jem. Kopije u oblak šalje samo server čija je oznaka u `r2:BUCKET/glavni-server`.

`TAJNE.md` (u paketu za server) je spisak tajni servera bez vrednosti: šta je gde, šta mora u menadžer lozinki, minimalna prava ključeva, promena i šta kad tajna procuri ili se izgubi. `sudo bash instaliraj.sh tajne` pokazuje prava i starost, a `nov-cloudflare-token`, `nova-lozinka-kopija` i `nov-kljuc-upravljanja` menjaju tajnu uz proveru i vraćanje stare ako nova ne radi. `moba-provera` traži vrednosti tajni u dnevniku sistema (30 dana) i javi samo vrstu tajne.

## Graditelj sajta (0.31.0)

**0.40.0 (kapija i Moba):** brojanje računara. Moba šalje kapiji nasumičnu oznaku instalacije (`Hello.Install`, `instalacija.id` u folderu prvog sajta; isti za sve sajtove te Mobe; `install.go`). Kapija broji računare kao različite instalacije (sajt bez oznake, iz starije Mobe, računa se kao jedan računar): upravljanje pokazuje „Povezanih računara · sajtova · upisanih sajtova (na N računara)“, a javni brojač na sajtu „računara je u mreži“. Iz ukupnog broja ispada sajt obrisan sa kapije (`purgeSite` → `Totals.Forget`), a pri pokretanju i sajt bez naloga i bez kopije (`Totals.Prune`; onaj koji radi ponovo se upiše kad se poveže). Politika privatnosti pominje oznaku instalacije. Provera servera: „PROMENA u odnosu na stanje prihvaćeno 30. 11. 2026. u 13:47“, a uz novu SSH adresu i vreme prve prijave sa nje.

**0.39.1:** SEO analiza: stranica bez ijednog nalaza je imala `issues: null`, pa su PDF izveštaj i deo analize u panelu (Brzina stranica, spisak stranica) pucali. Sada je to prazan spisak (`seoNoNull`), a panel podnosi i `null` iz starije Mobe.

**0.39.0:** graditelj i objavljen sajt. `gPubState`: kad je na sajtu objavljen sajt iz drugog foldera, graditelj ne nudi šablone (i `{start}` vraća 409), nego „Napravi nov sajt u Mobi“ (`/api/sajtovi/novi`, pa se graditelj otvori na novom sajtu); kad je objavljen iz graditelja, promena šablona i brisanje su zaključani (i na serveru), a uređivanje radi. Posle „Ukloni sajt sa mreže“ sve se otključa. Graditelj pamti šta je napravio (`GSite.Made`, `Tracked`; panel ih ne može menjati): u prozoru za brisanje je unapred označeno samo to, ostalo nosi napomenu. Kolekcija ili forma istog imena koja nije njegova ostaje netaknuta, a graditelj pravi svoju (`usluge-2`, `upit-2`; `gFreeName`). U Podacima i Formama oznaka „iz graditelja“. Objava pita kad folder iz graditelja zamenjuje sajt objavljen iz drugog foldera. PDF izveštaj SEO analize: greška se sada prikaže umesto da se ništa ne desi.

**0.38.0 (kapija i Moba):** telefon: kapija preskače sajt iste Mobe koji još nije objavljen (ranije je jedan neobjavljen sajt na nalogu blokirao telefon za sve, „sajt još nije objavljen na kapiji“), a Moba u zahtev stavlja samo objavljene sajtove (radi i sa starijom kapijom). Kapija odgovara na `/.well-known/traffic-advice` (Chrome-ov privatni prefetch iz Google pretrage sme da učita stranicu unapred; ranije je to bila greška 404). Statistika: grafikon se crta u veličini svog okvira (visina 140–220 px) i ponovo pri promeni širine prozora. Poruke: na početku nijedan filter nije izabran (vide se sve), klik na izabran filter ga poništava; dugme „Sve“ je uklonjeno.

**0.37.1:** prazan sajt nije mogao da se obriše niti da se izabere druga delatnost: spisak za brisanje je bio `null` (sajt ne koristi ništa), pa je prozor pucao. Sada je prazan spisak `[]`, a panel podnosi i `null`; selftest proverava brisanje praznog sajta.

**0.37.0:** blog (`graditelj_blog.go`): deo **Blog** iz kolekcije `blog` (naslov, datum, uvod, tekst, slika, adresa i engleska polja) i delatnost „Blog / lični sajt“ (stil Čitko, forma „poruka“). Na početnoj su najnoviji tekstovi (`broj`: 3–12, „Svi tekstovi“ kad ih ima više), svaki tekst dobija `blog/<adresa>/` (adresa od naslova, ili polje `adresa`; iste adrese dobiju -2, -3…), `blog/` je spisak svih; sve na latinici, ćirilici i engleskom, sa `BlogPosting` za Google, `og:type=article` i vezama na prethodni i sledeći tekst. Datum kao 2026-12-04 ili 4.12.2026. U tekstu: prazan red pasus, „## “ podnaslov, „- “ spisak. Povezani folder briše stranice tekstova kojih više nema. Pregled u panelu prati veze unutar sajta (otvara stranice tekstova).

**0.36.1:** delatnost „Portfolio“ se zove **Atelje (slikar, fotograf)** (ID ostaje `portfolio`, pa sajtovi iz 0.36.0 rade i dalje); primeri radova i cena za slikara i fotografa; deo se u panelu zove „Radovi“.

**0.36.0:** portfolio: delatnost „Portfolio“ (stil Čisto, radovi, paketi, forma „saradnja“, `ProfessionalService` za Google) i deo **Radovi** iz kolekcije `radovi` (naslov, opis, slika, kategorija, godina, link, i engleska polja); tri primera rada pri pravljenju kolekcije. Dugmad za filter kad radovi imaju bar dve kategorije, link samo `http(s)://`, slika samo iz foldera sajta. U Podacima dugme „Izaberi sliku…“ za kolekciju koju sajt iz graditelja koristi bira i dodaje fotografije graditelja (`gbOwns`).

**0.35.1:** isto što i 0.35.0; gosec je tražio obrazloženje za slanje ugrađenog slova panelu.

**0.35.0:** 20 stilova (16 novih: Čisto, Mirno, Časopis, Čitko, Tipografija, Sirovo, Sport, Sveže, Pastel, Toplo, Priroda, Butik, Izlog i tamni Noć, Ekran, Luksuz; `gStyle.Dark` daje `color-scheme:dark`), svaki sa svojim pravilima u `gStyleCSS` (u `sajt.css` ide samo pravilo izabranog stila); test proverava kontrast teksta (≥7) i sivog teksta (≥4,5) na podlozi za svaki stil. Stil i paleta se biraju iz padajuće liste koja pokazuje boje (`gbDD`; stil sa „Aa“ u svom slovu, slova za panel sa `/graditelj/pregled/slova/`). „Obriši ovaj sajt“ je crveno dugme u traci, pored „Pregled sajta“.

**0.34.0:** sajt se objavljuje samo preko izvezenog foldera (dugme „Objavi sajt“ u graditelju je uklonjeno, `/api/graditelj/objavi` takođe): izvoz ostavlja oznaku `.moba-graditelj` sa spiskom napisanih fajlova, i dok je folder povezan, svaka objava tog foldera (i objava posle izmene Podataka) prvo ponovo izveze stranice; ponovni izvoz u isti folder je dozvoljen, fajlovi koji više ne nastaju se brišu. **Obriši ovaj sajt** (`/api/graditelj/obrisi`, `graditelj_brisanje.go`): opis, folder graditelja i označeno od onoga što sajt koristi (kolekcije, forme, kalendari termina; kalendar se uklanja i sa kapije, `BookingReq.Remove`); nova delatnost ide kroz isto brisanje. Izbor slova (`GSite.Font`, `gFonts`; dodati Montserrat, EB Garamond i Nunito, OFL), „Resetuj stil“ (stil, slova i boje delatnosti; tekst ostaje), 16 paleta sa imenima i pravilo 60-30-10 (`--soft` i podnožje iz druge boje, tekst u drugoj boji kroz `--acc2-t` zbog kontrasta). Meni ima link samo za deo koji je na stranici (galerija bez slika nema link), Zakazivanje bez postojećeg kalendara nije na sajtu (ni u meniju ni na dugmetu). Potpis „Moba Website“. Panel: kartice graditelja kao harmonika, bez dugmeta Sačuvaj (sve se čuva samo), izbor fotografije samo na dugme, pregled se osvežava bez skoka na vrh (nova stranica se učita iza stare).

**0.33.1:** Google mapa se na sajtu prikazuje odmah (slika sa ovog računara je ispod dok se učitava; dugme „Prikaži Google mapu“ je uklonjeno). Panel posle čuvanja više ne menja `GB.site` kopijom sa servera, pa prekidač i polja otvorenog dela ne ostaju vezani za stare objekte.

**0.33.0:** delovi Tim, Recenzije (samo prave, uz dozvolu; tekst ostaje kako je napisan, bez AggregateRating) i Česta pitanja (FAQPage), svaki iz svoje kolekcije u Podacima; engleska verzija `/en/` (polja `_en` pored svakog teksta, `_en` polja u kolekcijama; reči stranice i formi iz `graditelj_en.go`), prekidač LAT / ЋИР / EN sa `hreflang`; ručna ćirilica po delu (čuva se samo ono što se razlikuje od automatske); **Izvezi u folder** (prazan folder, obični fajlovi i PROCITAJ.txt; kao objava, traži nalog).

**0.32.0:** radno vreme po danima (prozor sa predlozima, pauzom i non-stop 0–24; isto i u kartici „Podaci o firmi za Google“), mesto na mapi se čuva odmah, dve boje (`--acc` na dugmadima, `--acc2` na detaljima) sa paletama i predlogom druge boje, oblik slike (`slika_odnos`) i tačka koja mora da se vidi (`slika_poz`, CSS `object-position`), traka komandi i otvoren deo zalepljeni na vrhu, pregled ide na deo koji se uređuje, „Pregled sajta“ (`/graditelj/pregled/?kao=objava`).

Panel → **Napravi sajt**: sajt od delova, bez pisanja koda. Vlasnik izabere delatnost (frizer/salon, restoran/kafić, radnja/cvećara, majstor, škola, smeštaj, prostor za proslave, iznajmljivanje opreme ili prazan sajt), a Moba napravi celu stranicu sa primerom teksta, kolekcijom cena u Podacima i formom. Delovi: naslovni deo, o nama, usluge/cenovnik ili katalog (iz Podataka), galerija, zakazivanje termina, slobodni datumi (kolekcija `zauzeto`), upit (forma, šifrovana u pregledaču) i kontakt sa mapom. Četiri stila (Klasika, Moderno, Gostoprimstvo, Proslava), sopstvena boja i logo; pregled uživo za računar i telefon.

- **Jedna stranica**, meni vodi na delove. **Latinica i ćirilica**: `/` i `/cir/`, ćirilica se pravi iz latinice (`toCyr`; strane reči i adrese ostaju), sa `hreflang`.
- **Kontakt, radno vreme i mesto na mapi** su isti podaci kao „Podaci o firmi za Google“ (jedno mesto). Na sajtu: „Otvoreno do …“ po vremenu u Srbiji, današnji dan istaknut, traka sa Pozovi/Viber/Mapa na telefonu.
- **Mapa:** slika `mapa.png` koju Moba napravi od OpenStreetMap pločica (bez učitavanja sa drugih sajtova), dugmad „Uputstva do nas“ i „Otvori u Google mapama“, a Google mapa se učitava tek na klik posetioca.
- **Za Google:** schema.org po delatnosti (HairSalon, Restaurant, LodgingBusiness…), adresa, radno vreme i cenovnik kao OfferCatalog.
- Stranice se prave u folderu `graditelj-sajt` u folderu podataka Mobe (fotografije u `slike/`) **pri svakoj objavi**, pa izmena cene u Podacima sama stigne na sajt. „Objavi sajt“ stavlja ovaj folder umesto dotadašnjeg (koji ostaje i pamti se). Graditelj se može probati bez naloga; objava (i kasnije izvoz) traži nalog sa potvrđenim mejlom (0.31.1): dugme vodi na otvaranje naloga i vraća u graditelj. `moba graditelj-primer VRSTA STIL FOLDER` napravi primer za pregled.

## Forme šifrovane u pregledaču, čarobnjak za mejl, razlike između objava (0.30.0)

- **Šifrovanje u pregledaču posetioca.** Stranica sa `<script src="_forma.js" defer></script>` (uređivač formi ga dodaje sam) šalje forme šifrovane već u pregledaču: ključem sajta iz potpisanog manifesta, istim postupkom kao kapija (X25519, HKDF-SHA256, AES-256-GCM), i posebno za svaki telefon vlasnika (P-256). Kapija dobija samo šifrovanu poruku, šifruje je još jednom i stavlja u red; telefon dobija obaveštenje bez sadržaja, a sadržaj iz svoje kutije. Ključ dobija samo skripta sajta čija Moba (poslednji put viđena) ume da otvori takvu poruku. Bez skripte, u pregledaču bez X25519 i za forme sa fajlovima sve radi kao pre. Iz svog JavaScript-a: `await mobaForma.posalji('kontakt', {ime: 'Ana'})`. U panelu i na telefonu poruka ima oznaku 🔒.
- **Čarobnjak za mejl.** U „Mejl nalog i obaveštenja“ upišeš adresu i klikneš „Podesi“: Moba prepozna provajdera (spisak, pa MX zapisi domena: Google Workspace, Microsoft 365, Zoho, pa proba `mail.domen` / `smtp.domen` na 587 sa STARTTLS i 465 sa TLS-om), popuni server, port i korisnika i kaže koja lozinka treba (sa linkom za lozinku aplikacije). Za Outlook/Hotmail i Proton kaže odmah da slanje lozinkom nije moguće. Greška probnog mejla je objašnjena rečima (pogrešna lozinka, traži se lozinka aplikacije, port, sertifikat).
- **Razlike između dve objave.** U „Istorija objava“: „Uporedi #a ↔ #b“ pokazuje dodate, izmenjene i obrisane fajlove, a klik na fajl pokazuje promenjene redove (Myers, sa 3 reda okoline; slike i drugi fajlovi koji nisu tekst samo po veličini). Isto i za svaku objavu u odnosu na prethodnu.

## macOS i Linux kao prava aplikacija (0.29.0)

- **macOS:** `Moba-macos-apple.zip` i `Moba-macos-intel.zip` sa `Moba.app` (pravi ga `moba napravi-mac-app` pri izdanju: Info.plist, program u `Contents/MacOS/moba` sa pravom izvršavanja, ikonica `.icns` nacrtana iz znaka Mobe, `LSUIElement`, pa nema ikonice u Dock-u, a panel je u pregledaču). Korisnik prevuče `Moba.app` u Aplikacije i otvori je dvoklikom. Prvi put, dok program nema Apple potpis, ide „System Settings → Privacy & Security → Open Anyway“ (Apple-ov predviđen put; `xattr` se više ne pominje). Pokrenuta iz Preuzimanja (App Translocation), Moba to kaže u panelu i ne dozvoljava pokretanje sa računarom ni nadogradnju dok se ne premesti.
- **Pokretanje sa računarom** (Ovaj računar → „Moba na ovom računaru“): na macOS-u LaunchAgent `~/Library/LaunchAgents/net.mobaweb.moba.plist`, na Linuxu `~/.config/autostart/moba.desktop` i stavka u meniju aplikacija. Na istom mestu je i „Zatvori Mobu“ (na Windowsu to radi ikonica pored sata). Unos prati program kad se premesti.
- **Linux bez ekrana:** `moba linux-servis` upiše `~/.config/systemd/user/moba.service` i ispiše komande (`systemctl --user enable --now moba`, `loginctl enable-linger`).
- **Nadogradnja** menja program unutar `.app` (`Contents/MacOS/moba`), isti fajl kao `moba-macos-*`.

## Fuzz testovi i trke (0.29.0)

`fuzz_test.go` pokriva ono što prelazi granicu poverenja: objavu (`FuzzReadBundle`: šta god se prihvati, potpisano je i celo), manifest i preusmerenja, šifrovanu poruku forme, vreme u stranici i spisak izdanja. Lokalno se vrte kao obični testovi sa semenima, a CI svaki fuzzuje po 20 s. CI pokreće i `go test -race` (ceo selftest pod detektorom trka). Ograničenja objave koja selftest menja dok zahtevi rade su atomična.

`<meta name="robots" content="unavailable_after: …">`: stranica sa `moba-expires` pri objavi dobija i ovu oznaku, pa Google unapred zna kad da je izbaci iz rezultata.

## Zdravlje za spoljni nadzor (0.28.0)

`/_moba/zdravlje` vraća samo `ok` (200) ili `problem` (503), bez razloga, za monitor sa ključnom reči (UptimeRobot, na 5 minuta). Problem je: disk sa manje od 15% slobodnog, sertifikat glavnog domena koji ističe za manje od 7 dana (kapija ga čita od Caddy-ja na 127.0.0.1:443, jednom na sat; red „Sertifikat glavnog domena“ na kartici Zdravlje) i kopija koja nije uspela, nije stigla u oblak ili je starija od 30 sati. Razlozi su na kartici Zdravlje u upravljanju.

## Google Search Console (0.27.0)

- **Sajtovi na `*.mobaweb.rs`:** operater jednom potvrdi ceo domen u Search Console-u i u upravljanje upiše JSON ključ servisnog naloga (`gsc-kljuc.json`, 0600, ne prikazuje se i ne ulazi u kopije). Kapija jednom dnevno (JWT RS256 → token) preuzima dane koji nedostaju (do 7 unazad; Google kasni 3 dana): zbir po stranici (`dimensions: page`) i pretrage (`page, query`) za svojstvo `sc-domain:<domen>`. Deli ih po sajtu prema adresi stranice i čuva 40 dana (`gsc.json`, najviše 200 pretraga i 100 stranica po danu). Sitemap svakog objavljenog javnog sajta šalje jednom u 30 dana (najviše 50 po danu).
- **Sopstveni domen:** vlasnik u Mobi (Sopstveni domen → Google Search Console) poveže svoj Google nalog. Koristi se Google prijava kapije sa dozvolom `webmasters`, `access_type=offline`, PKCE. Kapija čuva samo refresh token (`gsc-vlasnici.json`, 0600, ne ulazi u kopije), sama nalazi svojstvo za domen sajta (`sc-domain:` ili adresa) i čita samo stranice tog svojstva. „Odveži“ briše token i podatke i opoziva ga kod Google-a.
- **Statistika:** kartica „Google pretraga“ za 28 dana: klikovi, prikazi, procenat klikova, prosečna pozicija, pretrage i stranice. Kapija je šalje uz statistiku vlasnika (`google`); svaki sajt vidi samo svoje.

## Automatska nadogradnja (0.26.0)

- **Izdanje:** paket servera nosi `preuzimanje/izdanje.json` (verzija, i za svaki sistem ime programa, veličina i SHA-256). Izdavač ga potpisuje na svom računaru ključem izdanja (Ed25519, fajl zaključan lozinkom: PBKDF2-SHA256 600.000 + AES-GCM): `moba kljuc-izdanja novi|javni`, `moba potpisi-izdanje mobaweb-server.zip` (potpisuje tek kad je svaki program u paketu isti kao u spisku). Potpis (`izdanje.json.sig`) nije u `SHA256SUMS.txt` paketa; `moba-paket` ga propušta, a instalacija ga postavlja u `/preuzmi/`. Ključ nije na serveru.
- **Moba:** na 3 minuta posle pokretanja, pa svakog sata, čita `/preuzmi/izdanje.json(.sig)` sa kapije. Prihvata samo noviju verziju potpisanu ključem ugrađenim u program (`releaseKeys`; bez ključa nema automatske nadogradnje). Program za svoj sistem preuzme, proveri veličinu i SHA-256 i pokrene ga sa `verzija` (mora da kaže tu verziju), pa ga stavi umesto sebe; prethodni ostaje kao `<program>.stara`.
- **Kada:** noću (2–5 h) ili u prvih 20 minuta posle pokretanja (računar je bio ugašen), nikad usred objave. „Nadogradi sada“ u panelu odmah. Isključuje se u Ovaj računar → Nadogradnja Mobe.
- **Povratak:** nova verzija beleži pokretanja (`nadogradnja.json`); kad se za 10 minuta ne poveže sa kapijom, ili se više od 3 puta pokrene a ne potvrdi, vraća se prethodni program, a ta verzija se preskače 24 sata.
- **Novosti za Mobu** (Pregled): verzija i nadogradnja, pa šta donose novije verzije (`novosti.json` sa mobaweb.net, isti tekstovi kao Vesti, bez datuma).

## Verzije i ažuriranje

**Brojevi verzija (od 26. 11. 2026):** VELIKI.SREDNJI.MALI.
- **mali** (0.14.1, 0.14.2…): ispravke i sitnice, bez nove funkcije;
- **srednji** (0.14.0, 0.15.0…; mali se vraća na 0): nova funkcija koju korisnik vidi, ili promena posle koje treba nadograditi i kapiju i Mobu;
- **veliki**: promena posle koje stara verzija ne radi sa novom, ili izlazak iz probnog izdanja. 1.0.0 dolazi kad Moba izađe iz probnog izdanja (potpisan program, uslovi korišćenja, cena posle 2027, proba prelaska na drugi VPS).

Verzije do 0.13.41 su numerisane samo malim brojem i ne prepravljaju se. Moba verzije poredi kao brojeve (`newerVersion`), pa je 0.14.0 novija od 0.13.41.

- Čvor i kapija razmenjuju **verziju protokola**. Kapija sa `-min-protocol N` odbija starije čvorove, a panel tada jasno piše „Ova verzija Mobe je zastarela“ i daje link za preuzimanje, umesto da veza nestane bez objašnjenja.
- Kapija sa `-latest 0.8.0 -download https://…` javlja novu verziju: panel kod starijih čvorova prikaže „Dostupna je Moba 0.8.0“ sa linkom.
- Format paketa (`format: 1`) i podataka su označeni verzijom, pa buduće izmene ostaju čitljive.

## Imena

Kapija uz svako ime čuva i **potpisani zahtev** vlasnika, pa bilo koja druga kapija može sama da proveri ko je vlasnik imena. Ovo je priprema za više kapija koje dele imena. Spisak sa potpisima je na `/_moba/api/names`. Imena zauzeta pre 0.7 dobiju potpis sama, pri sledećem povezivanju vlasnika.

Operater može sajtu da **dodeli ime** u upravljanju (Sajtovi → Izmeni → Ime), i rezervisano ime (npr. za školu ili firmu). Moba vlasnika ga sama preuzme pri sledećem povezivanju. Dodatna rezervisana imena upisuju se u `reserved.txt` u folderu podataka kapije, po jedno u redu.

## Nalozi: ko sme da objavljuje, do kada i koliko

Program se od 0.13.16 preuzima javno sa `mobaweb.net/pristup.html` (Windows, macOS Apple/Intel, Linux x86-64/ARM64); pravo na objavu i dalje daje samo kapija.

Program može da ima svako. Pravo na objavu vodi **kapija**, po identitetu (ključu) korisnika, pa prosleđen instalacioni fajl ne donosi ništa.

- **Nalog obavezan (od 0.13.15).** Objava i izbor imena tek kad je sajt vezan za nalog na mobaweb.net sa potvrđenim mejlom. Moba to pokazuje kao prvi korak na početnoj (mejl, lozinka, čekanje potvrde; „Vrati iz kopije ili ključem“ ostaje dostupno), a sajt se i bez naloga pregleda na računaru. Probni sajtovi po mejlu: koliko piše u Pravilima (podrazumevano 1); sledeći sajt na istom mejlu čeka odobrenje, a mejl čiji je nalog obrisan računa se kao da već ima jedan. Sajtovi koji su postojali pre uključivanja objavljuju bez naloga još 30 dana, uz upozorenje u panelu. Prekidač je u upravljanju, „Pravila“; lokalna kapija za probu ga nema.
- **Probni period.** Novi korisnik prvom objavom (posle potvrde mejla) dobija probni nalog: podrazumevano 30 dana i sajt do 10 MB. Od 0.13.34 Pravila imaju i „Probni period traje do“ (datum): dok je u budućnosti, probni nalozi traju do tog dana umesto broja dana, a čuvanje pravila produžava i probne naloge koji već rade (i podiže im veličinu na novu, osim kad je operater nekom posebno podesio veličinu). Odobreni nalozi se ne menjaju. Panel tada piše „Besplatno do …“.
- **Istek.** Kad rok prođe, sajt radi još 5 dana (poček), a zatim se gasi dok ga operater ne produži. Ugašen sajt posetiocima prikazuje „Sajt je trenutno ugašen“, a objava i forme se odbijaju.
- **Korisnik sve vidi u panelu:** koliko je dana ostalo, upozorenje poslednjih 7 dana, kada se sajt gasi i kontakt operatera. Odbijena objava (prevelik sajt, istekao rok) ispiše razlog.
- **Zaštita od ponavljanja probe:** sa iste IP adrese najviše 3 nova probna naloga za 30 dana (podesivo). Za pojedine adrese (škola, firma iza jedne adrese) operater upisuje izuzetak u Pravila → „Izuzeci po adresi“, npr. `93.87.12.34 = 40`. Odbijen probni nalog stiže operateru kao poruka u upravljanju (i mejlom, ako je uključen).
- **Bez probnog perioda:** ako ga isključiš, novi korisnik ne može da objavi dok ga ne odobriš.
- Sajtovi koji su postojali pre uvođenja naloga ostaju aktivni, bez roka.

### Stranica za upravljanje

`https://tvoj-domen/_moba/admin`. Prijava je ključem iz fajla `admin.key` u folderu podataka kapije (na serveru: `sudo cat /var/lib/moba/admin.key`). Ko ima ključ, upravlja kapijom, pa ga čuvaj kao lozinku. Posle 8 pogrešnih pokušaja prijava je zaključana 10 minuta za tu adresu.

- pregled: broj sajtova, probnih, u počeku, ugašenih, na čekanju;
- **pravila:** nalog obavezan, probni period (uključen, dana, MB), poček, broj proba po adresi, kontakt koji korisnici vide;
- **po sajtu:** Odobri (+1, +3, +12 meseci ili bez roka; produženje se nadovezuje na preostalo vreme), Blokiraj i Odblokiraj, Izmeni (tačan datum, najviše MB, napomena: ime, telefon, da li je platio), Obriši (nalog, kopija sajta i ime);
- pretraga i filter „samo oni koji traže pažnju“;
- **obaveštenja mejlom:** poruke sa sajta (pristup, pitanja, zloupotrebe), novi nalozi i odbijeni probni nalozi, preko SMTP-a (npr. Gmail sa „App password“). Lozinka ostaje samo na serveru i ne ulazi u rezervne kopije.

Podaci su u `accounts.json` i `policy.json` u folderu podataka kapije. `blocklist.txt` i dalje radi.

## Distribucija: jedan program, tvoj domen

Korisnicima ne treba posebna aplikacija ni podešavanje kapije. Isti program dobija **ugrađenu kapiju** na jedan od dva načina:

1. **Fajl pored programa** `moba-config.json` (primer je u `deploy/moba-config.primer.json`):
   ```json
   { "gateway": "https://tvoj-domen.rs", "product": "Moba", "support": "https://tvoj-domen.rs/pomoc" }
   ```
2. **Pri prevođenju**, pa fajl nije potreban:
   ```
   go build -ldflags "-X main.defaultGateway=https://tvoj-domen.rs -X main.defaultProduct=Moba"
   ```
   Ako postoje oba, važi fajl.

Kad je kapija ugrađena:
- korisnik samo pokrene program, izabere folder, klikne „Objavi“ i zauzme ime;
- probna kapija na računaru se ne pokreće;
- polje za adresu kapije je sklonjeno pod „Napredno: druga kapija“, uz dugme „Vrati podrazumevanu kapiju“;
- ako kasnije promeniš adresu u fajlu ili novoj verziji, korisnici je prate sami, osim onih koji su ručno izabrali drugu kapiju;
- `product` menja ime u panelu, naslovu i ikonici u traci, a `support` dodaje link „Pomoć i podrška“.

Za drugu firmu sa sopstvenim domenom: ista skripta za kapiju na njihovom VPS-u i isti program sa njihovim `moba-config.json`.

## Kapija na VPS-u

Serverske skripte su u `server/` (u izdanju to je paket `mobaweb-server.zip`, potpisan). Uputstvo je `server/UPUTSTVO.md`. Ukratko: domen na Cloudflare DNS, pa na Debianu `bash instaliraj.sh`, a skripta postavlja Caddy iz paketa sa wildcard HTTPS-om, kapiju, sajt mobaweb.net, kopije i systemd servise. Šta se radi kad nešto otkaže: `server/STA-KAD.md`.

## Testirano

Kapija i dva čvora (vlasnik i komšija), lokalno:
1. vlasnik online → `X-Moba-Served-By: owner`
2. vlasnik ugašen → `neighbour:<id>`
3. svi ugašeni → `gateway-cache`
4. komšija sa ručno izmenjenim `index.html` → odbijen (`UPOZORENJE` u logu kapije), servira keš
5. nova verzija → komšija sa starom verzijom se ne koristi dok ne preuzme novu
6. ime: provera dostupnosti, zauzimanje, odbijanje zauzetog, rezervisanog i neispravnog imena, oslobađanje starog imena pri promeni
7. sajt čiji je vlasnik offline i nema kopiju → `503` + `Retry-After: 600`; nepostojeće ime → `404`
8. režim sa domenom: `cvecara-latica.moba.test` → servira vlasnik, pa keš kad je vlasnik ugašen
9. forme: vlasnik online → poruka odmah u panelu; vlasnik offline → poruka šifrovana u redu kapije, isporučena kad se vrati, zatim obrisana sa kapije; `_next` preusmerenje; root `/_forms/` preko Referer-a; honeypot; rate limit (429); GET → 405; loše ime forme → 400
10. blocklist: sajt i forma → 410, katalog prazan, objava odbijena
11. ceo tok (tunel, sajt, forma, imena, `-trust-proxy`) kroz reverse proxy sa poddomenom
12. jedinični testovi: šifrovanje poruka (pogrešan ključ i izmenjena poruka se odbijaju), provera putanja
13. promena kapije iz panela bez restarta (pogrešna adresa se odbija), sajt odmah radi na novoj kapiji
14. mejl: probni mejl, mejl za novu poruku sa `Reply-To` pošiljaoca, lozinka se ne vraća u panel, prazno polje zadržava sačuvanu lozinku
15. CSV izvoz sa zaglavljem, svim poljima i zaštitom od formula
16. drugi dupli klik dok Moba radi samo otvara panel
17. podaci: javna kolekcija objavljena i vidljiva na `_data/…` (i `.json`); izmena cene se objavi sama; privatna se nikad ne objavljuje (404); posetilac ne može da piše u javnu (404); porudžbina formom (303 na `_next`) i recenzija JSON-om (202); recenzija nevidljiva do odobrenja; CSV; vlasnik offline → komšija služi najnovije podatke (`neighbour:`), a porudžbina čeka u redu i stiže kad se vrati
18. jedinični test: privatno i neodobreno se ne objavljuje, ponovna isporuka se ne upisuje dvaput, polja sa `_` se odbacuju
19. pregled starog sajta (Formspree forma, PHP forma u podfolderu, lista iz `js/app.js`): predlozi tačni; povezivanje jednim klikom; objavljena kopija ima prepisan `action` (sa `../` za podfolder), a original je netaknut; prava forma poslata iz pretraživača stiže u Poruke, odnosno u kolekciju; „Napravi kolekciju“ iz JS predloga; uvoz CSV-a sa BOM-om i `;` (kolona viška preskočena); sajt odmah prikazuje uvezene podatke
20. jedinični testovi: pregled (forme, polja, JS polja, komentari se preskaču, naslov iznad forme), prepisivanje forme, prepoznavanje sopstvenog gotovog HTML-a, uvoz CSV/JSON/XLSX
21. rezervna kopija u pretraživaču: kratka lozinka odbijena; preuzet `.moba` fajl (šifrovan); vraćanje na drugom „računaru“: pogrešna lozinka odbijena, pa sa ispravnom Moba se sama ponovo pokrene sa istim identitetom, imenom, podacima i porukama, a stari podaci su sačuvani sa strane
22. jedinični test: rezervna kopija → vraćanje → objava izmene bez originalnog foldera sajta
23. verzije: kapija sa `-latest` → obaveštenje u panelu; kapija sa `-min-protocol 2` → čvor odbijen uz poruku i link, bez stalnog ponovnog pokušavanja
24. potpisana imena: potpis se čuva i proverava, izmenjen zahtev se odbija, čuva se posle restarta
25. „Dostupno u kućnoj mreži“: uključeno → sajt dostupan preko IP adrese računara, a adrese u panelu i na statusnoj strani se menjaju; isključeno → dostupan samo lokalno; pamti se posle restarta; tunel ostaje povezan pri prebacivanju
26. ugrađena kapija: iz `moba-config.json` i iz prevođenja; probna kapija se ne pokreće; ime proizvoda i link za podršku u panelu; druga kapija pod „Napredno“ ostaje posle restarta; vraćanje podrazumevane; promena adrese u fajlu se prati; obična kopija bez podešavanja radi kao ranije
27. nalozi: zatečeni sajt ostaje bez roka; nova objava otvara probni nalog; sajt preko ograničenja se odbija, a stara verzija ostaje; poček (sajt radi), pa gašenje (sajt i forma 503, van kataloga, objava odbijena); odobrenje vraća sajt i diže ograničenje; blokiranje (410) i odblokiranje; brisanje oslobađa ime; četvrti probni nalog sa iste adrese odbijen; isključen probni period → nalog čeka odobrenje
28. upravljanje: bez prijave 401, pogrešan ključ 403, POST bez zaglavlja 403; stranica i panel korisnika provereni u pretraživaču
29. panel odbija POST bez `X-Moba-Panel` zaglavlja i zahteve sa tuđim `Host`

## Šta još nedostaje (sledeći koraci)

- **Više kapija:** čvor drži tunele ka 2–3 kapije, a kapije razmenjuju katalog.
- **Kapije bez punog keša:** sada kapija čuva sve. Kasnije samo manifest, a sadržaj iz komšija.
- **Domen za kapiju** (biramo kasnije) i automatski wildcard HTTPS.
- **Ime na više kapija:** sada registar imena vodi jedna kapija. Kasnije se usklađuje između kapija.
- **Zaštita od zloupotrebe:** prijava sajta, liste blokiranja po kapiji, ograničenje po identitetu.
- **Ikonica programa u Exploreru i digitalni potpis** (da Windows ne upozorava).
- Putanje oblika `/s/<sajt>/` traže relativne linkove u sajtu. Režim sa poddomenom nema to ograničenje.

## Kod

Čist Go bez spoljnih zavisnosti (`go build` je dovoljan).

Arhitektura po C4 modelu (kontekst, kontejneri, komponente kapije i Mobe, tokovi, raspored na serveru, ključne odluke): [`docs/arhitektura/README.md`](docs/arhitektura/README.md). Stanje, brojke, rizici i plan: [`docs/arhitektura/izvestaj.md`](docs/arhitektura/izvestaj.md). Dijagrami su u Mermaid-u.

| fajl | sadržaj |
|---|---|
| `identity.go` | ključevi i ime sajta |
| `bundle.go` | pakovanje, potpis i provera paketa |
| `store.go` | skladište sajtova na disku i serviranje fajlova |
| `names.go` | registar čitljivih imena |
| `inbox.go` | šifrovanje poruka sa formi, sanduče u panelu |
| `gateway_extra.go` | forme na kapiji, red poruka, blocklist, rate limit |
| `data.go` | kolekcije podataka, javni snimak, API za panel |
| `scan.go` | pregled sajta (forme, JS), povezivanje formi pri objavi |
| `import.go` | uvoz iz CSV / Excel / JSON |
| `accounts.go`, `admin_html.go` | nalozi, pravila, stranica za upravljanje |
| `brand.go` | ugrađena kapija, ime proizvoda (`moba-config.json`) |
| `backup.go` | rezervna kopija i vraćanje |
| `mail.go` | mejl obaveštenja, CSV izvoz |
| `tray_*.go` | ikonica u traci, skrivanje konzole, start sa Windowsom (Win32, bez zavisnosti) |
| `pickdir_*.go` | prozor za izbor foldera (Windows / macOS / Linux) |
| `server/` | kapija na VPS-u: `instaliraj.sh`, uputstva, provere (`deploy/` ima samo primer `moba-config.json`) |
| `tunnel.go` | protokol okvira preko tunela |
| `gateway.go` | kapija: tuneli, rutiranje, provera kopija, API, status strana |
| `node.go` | čvor: tunel, objava, replikacija |
| `panel.go` | lokalni panel |
| `main.go` | komande |
