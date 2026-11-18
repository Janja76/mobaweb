# Moba: lista zadataka

Poslednja izmena: 18. 11. 2026, uz verziju **0.11.1**

Ovde je sve o čemu smo razgovarali, a što još nije urađeno. Novi zadaci se upisuju ovde ako se ne urade odmah. Lista se ažurira i isporučuje uz svaku novu verziju.

Oznake: **[MJ]** radiš ti ili odlučuješ ti · **[C]** radim ja, kad kažeš „kreni"

---

## 0. Stabilizacija do 0.11.0 (posle revizije 0.10.34, 17. 11.) [C]

Pre novih velikih funkcija: pouzdan upis, nadogradnja koja se cela vraća, proverene kopije, ograničenja resursa. Redosled:

- [ ] **Proba opterećenja preko interneta [MJ]:** sa virtuelne mašine `/opt/mobaweb-server/bin/moba loadtest -site https://TVOJ-SAJT.mobaweb.rs` (ili `Moba.exe loadtest -site …` u komandnoj liniji na računaru) i pošalji mi rezultat. Ako prođe, 0.11.x je spremna za kontrolisani pilot.

## 1. Bezbednost servera


## 2. Pravno i poslovno [MJ]

- [ ] **Podaci operatera** za politiku privatnosti: ime ili naziv, adresa, kontakt. Pošalji mi ih, ja ih upisujem na sajt.
- [ ] **Kontakt za korisnike** u upravljanju (Pravila → „Kontakt koji korisnici vide"). Prikazuje se u Mobi kad korisniku ističe rok.
- [ ] **Pravnik:** uslovi korišćenja (nacrt postoji: `Moba-uslovi-koriscenja-NACRT.docx`) i pregled politike privatnosti. Pitati i kako se tretiraju delovi koda i tekstova koje je pisao AI.
- [ ] Objaviti uslove korišćenja na sajtu kad ih pravnik odobri (stranica sada kaže „U pripremi"). **[C]**
- [ ] **Cene i naplata.** Predlog: probni 30 dana/10 MB besplatno · osnovni 1.200 din/god do 25 MB · veći 2.000 din/god do 100 MB · škole besplatno ili simbolično.
- [ ] **Domen mobaweb.rs:** proveriti datum isteka kod registra i uključiti automatsko obnavljanje (ili podsetnik mesec dana pre isteka).
- [ ] **Kupovina domena kroz Mobu** (dugme „Kupi domen“ sada samo kaže „U pripremi…“): izbor registra ili prodavca sa API-jem (npr. preko partnera za .rs domene), cena, plaćanje, ko je vlasnik domena (mora biti kupac). Poslovna odluka pre programiranja.
- [ ] **Sopstveni domen u paketima?** Da li je sopstveni domen samo u plaćenom paketu (predlog „MOBA Advanced“: najveći izvor zarade).
- [ ] **Cilj za broj kopija u paketima?** Sada svako može da traži 2–5 kopija. Odluka: da li veći cilj (npr. 4–5) bude samo u plaćenom paketu.
- [ ] **Knjigovođa:** kako fakturisati, da li se ulazi u PDV.
- [ ] **Trajni besplatan paket?** Predlog „MOBA Advanced" savetuje trajni besplatni paket (jedan sajt, mali prostor, poddomen, ručno objavljivanje) i plaćeni napredni paket (sopstveni domen, automatsko objavljivanje, poslovne funkcije). Ti si ranije odlučio: bez besplatnog paketa, samo probni period. Odluka ostaje tvoja.
- [ ] **Depozit autorskog dela** (Zavod za intelektualnu svojinu).
- [ ] Oznake verzija (`v0.8.1` … `v0.10.5`) na GitHub: veza ne dozvoljava slanje oznaka, pa ih šalješ ti jednom (komanda u razgovoru od 15. 11.). Nije obavezno, svaki commit ionako nosi ime verzije. **[MJ]**
- [ ] Stari javni repozitorijumi (7, kursevi 2023–2025): odluka MJ da se obrišu. Veza sa GitHubom ne dozvoljava brisanje, pa ih brišeš ti: u svakom Settings → Danger Zone → Delete this repository. **[MJ]**
- [ ] **Žig** na „mobaweb" i na logo, kad logo bude konačan.
- [ ] **Digitalni potpis programa** (Authenticode sertifikat, plaća se godišnje). Uklanja upozorenje Windowsa; stranica Pristup sada savetuje „Run anyway". *(revizija)*

## 3. Izgled i sadržaj sajta

- [ ] Nov snimak panela na sajtu mobaweb.net (sadašnji je iz 0.9.7: stari znak, tri kartice). **[C]**
- [ ] Na sajtu (mogućnosti, cene ili uslovi) napomenuti kao prednost odobrenih naloga: **samo sajtovi odobrenih naloga imaju rezervnu kopiju** u oblaku (nedeljno). Sajtovi probnih naloga se ne kopiraju (odluka MJ, 18. 11.: ne trošiti R2 na probne naloge); vrate se tek kad se vlasnik poveže. **[C]**
- [ ] Linkovi ka društvenim mrežama kad otvoriš naloge (ikonice već stoje, bez linkova). **[MJ → C]**

## 4. Posle nadogradnje na 0.11.0 [MJ]

- [ ] **Spoljni nadzor** (preporuka): besplatan UptimeRobot ili sličan, provera na 5 minuta adrese `https://mobaweb.net/_moba/api/public`. Dnevni nadzor na serveru ne može da javi kad je ceo server ugašen; spoljni može, za par minuta.
- [ ] Probaj uređivač formi: Forme → „Uređivač formi“ → „+ Nova forma…“ → Kontakt ili Porudžbina → promeni polja → „Sačuvaj formu“ → „Napravi stranicu“ → dodaj link u meni → objavi → pošalji formu sa sajta.
- [ ] Probaj porudžbine sa kodom: Forme → „Pravila za poruke i porudžbine“ → upiši ime forme (npr. porudzbina) → sačuvaj → objavi sajt sa tom formom → pošalji porudžbinu → proveri status linkom → promeni status u Mobi → osveži stranicu statusa. Probaj i „Neželjeno“ (upiši neku reč pa pošalji poruku sa njom).
- [ ] Probaj rezervacije: Rezervacije → podesi radno vreme (po želji i pauzu) → „Uključi rezervacije“ → „Napravi stranicu zakazi.html“ → dodaj link u meni → objavi → na sajtu rezerviši termin sa svojim mejlom (uključi „Pošalji posetiocu potvrdu mejlom“; mejl nalog mora biti podešen u Ovaj računar → „Mejl nalog i obaveštenja“) → stiže potvrda sa kodom i linkom → otkaži linkom. Probaj i „Upiši termin ručno“.

## 4a. Moba: manje stvari za kasnije [C]

- [ ] Kod za razred (učenici se prijavljuju kodom umesto izuzetka po adresi), ako izuzetak po adresi ne bude dovoljan.
- [ ] Veoma veliki sajtovi: kapija fajlove preko 1 MB sada daje iz svoje kopije (ne čita ih sa vlasnikovog računara u memoriju), ali sam paket pri objavi i dalje prolazi kroz memoriju. Strimovanje paketa traži izmenu protokola; vredi tek kad dozvolimo sajtove veće od 100 MB.
- [ ] Ključ za potpis serverskog paketa čuva se u okruženju u kom pravim izdanja. Ako se izgubi (novo okruženje), novi ključ se na serveru prihvata sa `sudo moba-paket novi-kljuc FOLDER`, uz otisak koji ti javim u razgovoru.
- [ ] Imena srpskih gradova na engleskom ostaju ista (Niš, Čačak); strani gradovi imaju engleska imena.

## 5. Napredne opcije (iz predloga „MOBA Advanced", 15. 11. 2026) [C]

Načelo: osnovni rad ostaje jednostavan kao sada, a sve ovo je u posebnom delu „Napredno" i potpuno dobrovoljno. Redosled je moj predlog prioriteta.

- [ ] **Oporavak identiteta (Recovery), prvi deo.** Šifrovana rezervna kopija sajta se po izboru čuva i na kapiji, a otvara se ključem za oporavak koji vlasnik odštampa. Kapija sama ne može da je otvori. Drugi deo, „dva od tri dela ključa" (računar, telefon, odštampani ključ): tek posle prvog dela. *Težina: srednja, drugi deo visoka.*

- [ ] **Slike u WebP/AVIF formatu** i više veličina iste slike za telefone (`srcset`): nastavak optimizacije slika iz 0.10.13. Go bez dodatnih biblioteka ih ne pravi dobro. *Težina: srednja.*

- [ ] **Nalog na mobaweb.rs (drugi deo prijave).** Odluka MJ (17. 11.): na sajtu su samo osnovne stvari za pregled, a **sva stvarna podešavanja ostaju isključivo u aplikaciji Moba**. Predlog sadržaja naloga: stanje naloga (probni/odobren, rok, prostor u MB), moji sajtovi sa stanjem (na mreži, poslednja objava, kopije kod komšija), statistika (posete po danima, najposećenije stranice), obaveštenja kapije (rok ističe, sertifikat domena, sajt uklonjen), PIN za podršku i kontakt, računi i plaćanje (kad bude naplate), preuzimanje najnovije Mobe, bezbednost samog naloga (lozinka, dva koraka, prijavljeni uređaji). Poruke: najviše broj novih i „otvori u Mobi“, jer su šifrovane ključem sa računara vlasnika i kapija ne može da ih pročita. Prijava na nalog bez lozinke kapiji: potvrda iz Mobe (vlasnik je već dokazao ključem sajta) ili link na mejl. Menja i server; pre početka dogovor o podacima koje nalog čuva i o politici privatnosti. **[MJ odlučuje → C]** *Težina: visoka.*

## 6. Veći poslovi, kasnije [C]

- [ ] **Public Suffix List** (pregledači tretiraju poddomene kao odvojene sajtove, kao kod GitHub Pages). Odloženo do prvih stvarnih korisnika (odluka MJ, 15. 11.). Tada: produžiti mobaweb.rs na bar 2 godine do isteka, pull request na `publicsuffix/list` (opis priprema C), TXT zapis `_psl.mobaweb.rs` sa adresom pull request-a, ostaviti ga zauvek. Besplatno, odobrenje traje nedeljama. **[MJ + C]**
- [ ] **Moba na tuđem domenu** (prodaja podešene Mobe, „opcija 2"): paket i postupak.
- [ ] Ograničenja po korisniku: broj fajlova i protok (istovremeni zahtevi po sajtu i objave su ograničeni od 0.10.37). *(revizija)*
- [ ] Nadzor češći od dnevnog (npr. na 15 minuta, samo ključne stavke: kapija odgovara, disk, sertifikat), ako dnevni i spoljni nadzor ne budu dovoljni. *(revizija)*
- [ ] Automatsko, potpisano ažuriranje programa kod korisnika. *(revizija)*
- [ ] Testovi otpornosti: prekidi, opterećenje, neispravni paketi, istek naloga, vraćanje iz kopije. *(revizija, faza 3)*
- [ ] Druga kapija, deljenje imena između kapija i automatsko prebacivanje. *(revizija, faza 4)*
- [ ] Kapija bez pune kopije svih sajtova (za veliki broj korisnika).
- [ ] SQLite umesto JSON fajlova na kapiji, kad bude više korisnika.

## 7. Odlučeno da se ne radi sada

- Cloudflare proxy (narandžasti oblak): Mobin tunel nije WebSocket, pa bi prestao da radi. Vredi tek ako počnu napadi.
- Upravljanje na drugom domenu: ostaje na mobaweb.rs, zaštićeno prijavom u dva koraka i proverom porekla zahteva.
- Uvredljive reči na spisku rezervisanih imena: takvi sajtovi se rešavaju dugmetom „Blokiraj".
- Trenutni automatski odgovor mejlom posetiocu dok je vlasnik ugašen: kapija ne može da pročita šifrovanu poruku, pa ne zna kome da odgovori. Umesto toga: stranica zahvalnice posle slanja (`_next`, već postoji) i odgovor kad se Moba poveže.
- Proizvoljan kod na serveru (funkcije kao kod Netlify-ja i Vercel-a): višestruko veći bezbednosni i operativni rizik. Moba ostaje za statičke sajtove sa formama i podacima.

---

## Urađeno po verzijama

- **0.11.1** Pred pilot: poruke vlasniku (i uz rezervacije) upisuju se trajno i celo, kao rezervacije (do sada su mogle da ostanu nedovršene pri naglom prekidu); kapija pri pokretanju briše nedovršene upise · test naglog prekida: proces koji rezerviše ubija se `kill -9` 12 puta, nijedna potvrđena rezervacija ni poruka se ne gubi, ništa nije oštećeno · `moba loadtest`: proba opterećenja tvog sajta preko interneta (10/50/100 posetilaca, brzina sajta i kapije u isto vreme, posete se ne broje u statistici) · `moba selftest` 70 koraka.
- **18. 11.** Probni oporavak iz nedeljne kopije sa sajtovima (odobren nalog, VM sa Debianom 13): uspeo.
- **0.11.0** Dva domena: `mobaweb.net` za kapiju, sajt o Mobi, upravljanje, veze programa i preuzimanje; `*.mobaweb.rs` samo za sajtove korisnika. Sadržaj korisnika se ne prikazuje na glavnom domenu, `mobaweb.rs` preusmerava na `mobaweb.net`, a starije Mobe se i dalje povezuju preko `mobaweb.rs`. Glavni domen ne može da se poveže kao sopstveni domen korisnika. Nadogradnja sama prelazi (proveri DNS i HTTPS pre izmene, vraća staro ako ne radi), `instaliraj.sh dva-domena` za ručni prelazak. Moba.exe za mobaweb: ugrađena adresa `https://mobaweb.net`. Sajt o Mobi: kanonske adrese i politika privatnosti na `mobaweb.net`. `moba-provera` proverava oba domena. `moba selftest` 68 koraka.
- **0.10.39** Ispravka za Caddy: caddyserver.com ne nudi preuzimanje zadate verzije (zahtev sa verzijom vraćao je grešku 400), pa se preuzme ono što daje i proveri da je od proverenih verzija; spisak proverenih može imati više verzija; provereno: Caddy v2.11.9, Cloudflare modul v0.2.4 · jasnija poruka kad se otisak ne slaže.
- **0.10.38** Stabilizacija, četvrti deo: serverski paket je potpisan (Ed25519); `SHA256SUMS.txt` pokriva svaki fajl, a `moba-paket` na serveru odbija paket koji nije potpisao izdavač, u kom je fajl izmenjen, dodat ili nedostaje (`moba-paket nadogradi`, `proveri`, `novi-kljuc`) · Caddy tačno zadatih verzija (v2.10.2, Cloudflare modul v0.2.4), proveren iz samog programa (`caddy build-info`, otisci izvornog koda kao u go.sum) pre postavljanja; `instaliraj.sh caddy-program` menja postojeći sa vraćanjem ako HTTPS ne radi · firewall (ufw) se uključuje pri prvoj instalaciji (SSH na stvarnom portu, 80, 443, 443/udp), `instaliraj.sh firewall` za postojeći server · `moba-provera` pokazuje proverenu verziju Caddy-ja i ključ za pakete.
- **0.10.37** Stabilizacija, treći deo: kapija fajlove sajta šalje direktno sa diska (memorija ne raste sa veličinom fajla ni brojem posetilaca) · najviše 3 objave odjednom, najviše 2 sa jedne adrese, ostale dobiju „pokušaj za minut“ (503) · svaki sajt najviše 48 istovremenih zahteva: zagušen sajt ne koči druge · rokovi: telo zahteva za minut (objava za 10 minuta), neaktivne veze se zatvaraju posle 2 minuta, tuneli računara bez roka · test opterećenja u `moba selftest` (10/50/100 posetilaca odjednom, memorija, zagušen sajt, spori zahtevi, objave) · dnevni nadzor na serveru: `moba-nadzor` svakog jutra pokrene `moba-provera --brzo` i pošalje mejl operateru kad nađe problem ili novo upozorenje, i kad se popravi (`moba gateway-notify`, mejl iz Upravljanja kapijom) · `moba selftest` 67 koraka.
- **0.10.36** (dopuna) Probni oporavak na drugoj mašini uspeo (17. 11.): kopija iz R2 se otvara lozinkom zapisanom van servera i kapija se iz nje pokreće · `proba-oporavka` radi i iz zatvorenog kućnog foldera (Debian 13).
- **0.10.36** Stabilizacija, drugi deo: nadogradnja prvo proveri ceo paket i tek onda menja; ako nova kapija ne radi, vraća i prethodni sajt (sa otiscima), ne samo program · lokalne noćne kopije u istom formatu kao kopije u oblaku (AES-256-GCM, izmena se otkrije), sa svim podacima · `moba gateway-check-backup`: kopija se otvori, raspakuje i iz nje se pokrene privremena kapija samo na 127.0.0.1, otvori se svaki sajt · mesečna proba oporavka iz R2 (`moba-proba-kopije`, rezultat u `moba-provera`) · `instaliraj.sh proba-oporavka FAJL` za drugu mašinu · starije `.tar.gz.enc` kopije se otvaraju i vraćaju istim komandama.
- **0.10.35** Stabilizacija, prvi deo: rezervacije, otkazivanja, ručni termini, izmene kalendara i porudžbine sa kodom upisuju se na disk sa `fsync` i potvrđuju tek posle uspešnog upisa (ako disk ne radi: greška i ništa se ne menja) · kopija podataka kapije ne uspeva ako neki fajl ne može da se pročita (pre ga je tiho preskakala) · `/_moba/admin/logout-all` samo POST · datum bez vremena znači kraj tog dana po kalendaru (i na dan promene sata) · napomena u pomoći i politici privatnosti: lozinka privatnog sajta nije šifrovanje sadržaja od operatera kapije · UPUTSTVO usklađeno · `moba selftest` 66 koraka.
- **0.10.34** Znak pri pokretanju nestaje i kad se otvori stranica za prijavu na panel (pre je ostajao preko polja za lozinku).
- **0.10.33** Server: `instaliraj.sh samo-kljuc` / `lozinka-ponovo` (SSH samo ključem, uz proveru da ova prijava jeste ključem); `moba-provera` ima deo „Bezbednost servera“ (otisak svakog fajla sajta, Moba.exe i programa kapije prema paketu, ključevi za SSH, korisnici, sudo, cron i tajmeri, portovi, SSH prijave sa novih adresa, prijave preko konzole, restart; `--prihvati`), instalacija proverava paket (`SHA256SUMS.txt`) i zapisuje otiske.
- **0.10.32** Kartice preuređene: Poruke (samo poruke), nova kartica Forme (uređivač, predlozi sa sajta, ručno napisana forma, pravila), nova kartica Rezervacije, Podaci (samo baza), kopije kod komšija i mejl nalog u „Ovaj računar“ · Pomoć: celine i teme zatvorene dok se ne otvore · klik na ikonicu pored sata više ne otvara novu karticu svaki put.
- **0.10.31** Nova verzija zatvara staru i kad panel stare ima lozinku (0.10.30 to nije mogla: ostajala je stara 0.10.29) · server: sajt u izradi se ne kešira u pregledaču (`no-store`, `Vary: Cookie`), a ponovno `u-izradi` osvežava podešavanje.
- **0.10.30** Kartica Sajt: bočna kartica u visini pozdrava, pločica i kapije, ostale kartice preko cele širine · server: `instaliraj.sh u-izradi` / `javno` (sajt mobaweb.rs vidi samo vlasnik sa tajnim linkom, ostali „Uskoro“; kapija i sajtovi korisnika rade) i stavka u `moba-provera`.
- **0.10.29** Novi izgled panela (tamna traka, meni sa inicijalima, početna sa pozdravom i pločicama, kartice sa ikonicama) i prijava na panel: lozinka, prijava u dva koraka (kod iz aplikacije), zaključavanje posle neaktivnosti, „zapamti me 30 dana“, kod za oporavak, zaštita od pogađanja · `moba selftest` 65 koraka.
- **0.10.28** Vizuelni uređivač formi: polja, vrste, obavezno, redosled, polazni oblici, pregled uživo, čuvanje formi, „Napravi stranicu“ i „Kopiraj HTML“, veza sa porudžbinama sa kodom · provera sajta zna za `_status` · `moba selftest` 64 koraka.
- **0.10.27** Poslovno: porudžbine sa kodom i statusom (`/_status`), neželjene poruke (reči, broj linkova → „Neželjeno“), dnevno ograničenje poruka sa jedne adrese, podsetnik mejlom dan pre termina · politika privatnosti dopunjena · `moba selftest` 63 koraka.
- **0.10.26** U imenu rezervnih kopija su datum i vreme (npr. `moba-kapija-2026-11-17_11-58-12`): kopija iz Mobe, kopija sa stranice za upravljanje kapijom i noćna kopija na serveru i u oblaku. Više kopija u istom danu ostaje; na serveru se čuvaju sve iz poslednjih 14 dana, a najmanje 14 poslednjih.
- **0.10.25** Provera sajta više ne prijavljuje `_book.js` kao fajl koji ne postoji (daje ga kapija).
- **0.10.24** Rezervacije, nadogradnja: uputstvo „Kako da dodam zakazivanje na sajt?“ i dugme „Napravi stranicu zakazi.html“, pauza u radnom vremenu, termin koji vlasnik upiše ručno (podaci ostaju kod vlasnika), potvrda mejlom posetiocu sa kodom i linkom za otkazivanje, dve nove stavke u Pomoći · `moba selftest` 62 koraka.
- **0.10.23** Rezervacije termina: kalendar u Mobi (radni dani i vreme, trajanje, mesta u terminu, unapred/najkasnije, neradni dani), blok za sajt `/_book.js`, kapija zauzima termin pod bravom i nikad ne da isti termin dvojici (i dok je vlasnik ugašen), ime i kontakt šifrovani samo vlasniku, kod za proveru i otkazivanje, otkazivanje iz Mobe, spisak zakazanih termina · politika privatnosti dopunjena · `moba selftest` 61 korak.
- **0.10.22** Sopstveni domen i Google: stranice otvorene preko adrese na kapiji šalju `rel="canonical"` zaglavlje sa adresom na domenu (kad preusmeravanje nije uključeno), sitemap.xml uvek navodi adrese na domenu · domen bez www: kod Cloudflare-a (CNAME) i Namecheap-a (ALIAS) tabela nudi zapis po imenu umesto IP adrese servera · **17. 11. (MJ)** 0.10.21: nova verzija sama zamenila staru, sve u redu.
- **0.10.21** Popravka (javio MJ): nova Moba nije zatvarala staru jer verzije pre 0.10.20 ne znaju za zahtev za zatvaranje, pa se samo otvarao panel stare Mobe sa istim upozorenjem. Sada nova na Windowsu zatvori stariju sama (samo proces Mobe koji drži adresu panela), a ako ne može, kaže kako da se stara zatvori · otvoren panel se sam osveži kad nova verzija preuzme.
- **0.10.20** Obaveštenje o novoj verziji u panelu ima dugme „Preuzmi novu verziju“ · serverski paket nosi `preuzimanje/Moba.exe`; instalacija ga stavlja na tajnu adresu `https://mobaweb.rs/preuzmi/<ključ>/<verzija>/Moba.exe` i taj link daje kapiji; `moba-provera` proverava da se preuzima · novija Moba zatvara stariju koja radi (ključem panela iz foldera podataka), a „Pokreni sa Windowsom“ prelazi na novi program · drugi domeni za isti sajt (do 5, svaki sa svojim TXT zapisom, preusmeravaju na glavni) · `moba selftest` 60 koraka.
- **0.10.19** Kartica „Izbor imena za sajt (poddomen)“ je iznad „Tvoj sajt“, a vodič ima 4 koraka (prvi je izbor imena, može da se preskoči) · dugme „Kupi domen“ pored „Poveži“ (zasad poruka „U pripremi…“) · kapija prepozna domen koji još niko nije registrovao i Moba ponudi „Kupi domen …“ · podsetnik da se MX zapisi ne diraju kad na domenu radi mejl · savet da se poveže www kad se upiše domen bez www · automatski sitemap.xml i robots.txt za sajtove koji ih nemaju, sa adresama na povezanom domenu · `moba selftest` 58 koraka.
- **Sajt 1004** Mapa mreže na mobaweb.rs prikazuje državne granice (Natural Earth 1:10m); Kosovo je prikazano kao deo Srbije, bez linije između njih (odluka MJ).
- **0.10.18** Vodič za prvu objavu čeka „Dalje“ na svakom koraku (ranije je sam preskakao prvi korak kad je folder već upisan i čekao objavu na drugom) · dugme „Nazad“ · „Preskoči vodič“ levo, „Dalje“ desno · Esc zatvara vodič · treći korak ima odgovarajući tekst i kad sajt još nije objavljen.
- **0.10.17 (dopuna)** `moba-provera` čita Cloudflare sertifikat preko IPv4 adrese (openssl je pokušavao IPv6, koji server nema), a ako openssl ne uspe, preko curl-a; kad ipak ne može, piše razlog.
- **0.10.17** Sopstveni domen: kapija pronađe zonu i provajdera DNS-a i Moba pokaže gde se kod njega upisuju zapisi i tačna imena (`www`, `_moba.www`, `@`) · poruke o grešci kažu tačan razlog (TXT pod imenom sa duplom zonom ili na pogrešnom mestu, pogrešna vrednost, CNAME na stari hosting, pogrešna adresa, Cloudflare proxy) · praćenje povezanog domena: da li stiže do kapije, https sertifikat (do kada važi, ko ga je izdao, upozorenje 14 dana pre isteka) · Moba javi problem jednom (dnevnik, obaveštenje pored sata, mejl) i kad prođe · `moba selftest` 57 koraka.
- **16. 11. (MJ)** Odluka: kartica „Sopstveni domen“ dobija stanje sertifikata, uputstvo po provajderu i Cloudflare proveru; ostale ideje za domen upisane u deo 5.
- **0.10.16** Znak Mobe u zaglavlju panela i ikonica kartice u pregledaču posive i stanu kad Moba ne odgovara ili nije povezana sa kapijom; naslov kartice „(ne radi)“ · ime sajta (poddomen) i pristup sajtu vraćeni na prvu karticu, druga kartica je „Sopstveni domen“ (odluka MJ) · znak pri pokretanju se pojavljuje ranije (prva stvar u programu, prvi kadar oko 4 puta brži, kraće pojavljivanje).
- **16. 11. (MJ)** 0.10.15 na Windowsu: znak pri pokretanju radi (sa kašnjenjem); vodič se nije pokrenuo jer sajt već postoji (tako je zamišljeno, pokreće se iz Pomoći).
- **0.10.15** Animirani znak Mobe na sredini ekrana dok se Moba pokreće na Windowsu (nestaje kad se otvori panel) · kartice panela: Sajt (Kapija na vrhu) · Adresa i pristup · Statistika · Podaci · Poruke i mejl · Ovaj računar (komšije, rezervna kopija, dnevnik; „!“ dok nema rezervne kopije) · Pomoć (opis svake funkcije SR/EN, pretraga) · vodič za prvu objavu u tri klika i poruka „Istraži sam ostale napredne opcije Mobe“ · uputstvo na sajtu prati nove kartice · `moba selftest` 55 koraka.
- **16. 11. (MJ)** 0.10.14 na serveru: selftest 53/53; optimizacija slika uključena za sve (odluka MJ).
- **0.10.14** Cilj za broj kopija („Najmanje kopija na mreži“ 2–5 u Statistici): kapija nudi takav sajt komšijama prvog, a puna komšija mu ustupa mesto kopije sajta sa viškom kopija · optimizacija slika uključena za sve (odluka MJ), može da se isključi · provera sajta upozorava na nerazumljivo ili prošlo vreme u `moba-expires` · `moba selftest` 53 koraka.
- **16. 11. (MJ)** Kapija na 0.10.13: selftest 52/52, sve provere u redu.
- **0.10.13** Stranice koje ističu (`<meta name="moba-expires">`, kapija posle toga vraća 410, i kad je računar ugašen) · zakazano uklanjanje celog sajta (može se otkazati) · link za ulaz u privatan sajt bez lozinke, važi 1–90 dana, „Poništi sve linkove“ · optimizacija slika pri objavi (do 2000 px, okretanje po EXIF-u, bez EXIF/GPS podataka, originali netaknuti, keš) · politika privatnosti dopunjena (link za ulaz, EXIF) · `moba selftest` 52 koraka.
- **16. 11. (MJ)** Kapija na 0.10.12: `moba-provera` 44/0/0, selftest 48/48.
- **0.10.12** Sopstveni domen (www.mojafirma.rs): TXT zapis + provera da domen stiže do kapije, sertifikat na zahtev uz dozvolu kapije, druga varijanta i adresa na kapiji preusmeravaju na domen, dnevna provera TXT zapisa · dugme za prikaz lozinke u svim poljima za lozinke (Moba, upravljanje, stranica privatnog sajta) · u Mobi kartice Ime sajta, Sopstveni domen i Pristup sajtu iznad istorije objava · `moba selftest` 48 koraka.
- **0.10.11** Zakazana objava (verzija čeka na kapiji i objavljuje se u zadato vreme, i kad je računar ugašen; može se otkazati) · privatan sajt sa lozinkom (na kapiji samo otisak lozinke, kolačić 30 dana, zaštita od pogađanja, ne kopira se kod komšija) · politika privatnosti dopunjena (kolačić `moba_pristup`) · datumi u Mobi latinicom · `moba selftest` 43 koraka.
- **16. 11. (odluke MJ)** `sudo moba-provera` na serveru: 41 u redu, 0 upozorenja, 0 problema · Cloudflare ostaje narandžasti oblak; uslov za sajtove veće od 100 MB je objava samo izmenjenih fajlova (urađeno u 0.10.10), a prva objava takvog sajta i dalje ide u jednom komadu.
- **0.10.10** Objava šalje samo izmenjene fajlove (kapija ostale uzima iz svoje kopije i proverava ih po potpisu; ista verzija se ne šalje ponovo) · link za pregled `pregled-….mobaweb.rs` (1–14 dana, bez indeksiranja, forme ne šalju, komšije ga ne dobijaju, uklanja se jednim klikom) · `moba selftest` ima 37 koraka i pokreće se i uz `go test`.
- **16. 11. (instaliraj.sh)** Greška iz 0.10.3: `kopija-r2` je folderu /etc/moba dao prava 0700, pa Caddy nije mogao da pročita Caddyfile; videlo se tek pri restartu Caddy-ja (sajt je bio ugašen nekoliko minuta). Popravljeno: folder 0755 pri svakoj nadogradnji, Caddy izmene proveravaju da li Caddy može da pročita fajl, `moba-provera` to proverava.
- **0.10.9** (posle `moba-provera` na serveru, 16. 11.) Kapija iza Cloudflare-a koristi stvarne adrese posetilaca (ograničenja po adresi su ranije važila za Cloudflare servere) · fajlovi sajtova sa `no-cache` i ETag-om, da Cloudflare i pregledači ne prikazuju staru verziju posle objave · HSTS u Caddy-ju (dodaje se pri nadogradnji, sa vraćanjem ako Caddy odbije) · `moba-provera` proverava sertifikat na samom serveru i prepoznaje Cloudflare u DNS-u.
- **0.10.8** `sudo moba-provera`: provera instalacije (servisi, sertifikati, DNS, firewall, SSH, kopije, disk, dnevnik) i `moba selftest`, 31 korak svih funkcija na privremenoj kapiji; testovi provereni namerno ubačenim greškama.
- **0.10.7** Kartica Statistika u Mobi: posete po danima, najčitanije stranice, odakle dolaze (samo domen), adrese koje ne postoje (404), preneti podaci; bez podataka o posetiocu, vidi samo vlasnik · kopije kod komšija: koliko ih ima, ko je na mreži, da li je kopija ispravna (kapija proverava na zahtev) · dopunjena politika privatnosti (16. 11. 2026) · ispravka: u srpskom režimu delovi provere sajta i istorije su se prikazivali na engleskom.
- **0.10.6** Dugme „Ukloni sajt sa mreže“ u crvenom · automatsko objavljivanje (5 s, 15 s ili 1 min posle izmene u folderu; sa greškama u proveri ne objavljuje) · komandna linija: `moba status`, `check`, `publish` (sa proverom, preko Mobe koja radi), `history`, `rollback`, uputstvo za objavu posle Git commit-a.
- **GitHub (15. 11. 2026)** Privatni repozitorijum `Janja76/mobaweb` sa istorijom svih verzija od 0.8.1 (bez primera cvećare); uz svaku novu verziju ide commit.
- **0.10.5** Provera sajta pre objave (linkovi, slike, velika i mala slova, putanje sa računara, http://, tajni ključevi uključujući Supabase service_role, javni .sql/.bak fajlovi, naslov i opis, velike slike), uz pitanje „Objavi ipak“ kad ima problema · lokalni pregled sajta pre objave · istorija poslednjih 20 objava sa spiskom izmena, pregledom i vraćanjem stare verzije.
- **0.10.4** Operater dodeljuje ime sajtu (i rezervisano), Moba vlasnika ga sama preuzme · obaveštenja mejlom (poruke sa sajta, prijave zloupotrebe, novi i odbijeni probni nalozi) · izuzeci po adresi za probne naloge (škole), odbijen probni nalog stiže kao poruka · roboti se ne broje u posetama · veliki fajlovi (preko 1 MB) se daju iz kopije na kapiji · 258 gradova na mapi (Srbija, region, dijaspora), strani gradovi na engleskom · noćna kopija na serveru šifrovana · ostatak prevoda Mobe na engleski (meni pored sata, dnevnik, poruke o greškama, primeri koda, izbor jezika se pamti) · stranice za posetioce na kapiji (ugašen, uklonjen, ne postoji) na srpskom i engleskom · na sajtu engleski primeri koda u uputstvu i engleska imena gradova na mapi.
- **0.10.3** Ikonica aplikacije: `Moba.exe` ima Mobin znak (Explorer, traka zadataka), isti znak je ikonica panela na 127.0.0.1:7777 i stranice za upravljanje · boje i logo potvrđeni (MJ).
- **0.10.2** Provera imena u Mobi prepoznaje vlasnikovo trenutno ime („✓ to je tvoje trenutno ime" umesto „zauzeto"). Potvrdio MJ na sajtu `greendecornm`; prijava „ime sa 1 objavljeno bez 1" se posle toga nije ponovila (otvoriti ponovo ako se javi).
- **Server (MJ, 15. 11. 2026)** Kapija na 0.10.1 · kopija u oblaku podešena (Cloudflare R2, bucket `moba-kopije`, Account API token samo za taj bucket), prva kopija u bucket-u.
- **0.10.1** Šifrovana noćna kopija na Cloudflare R2 (dnevno 30 dana, nedeljno sa sajtovima 4 kopije; sadržaj samo odobrenih naloga koji rade ili su u počeku, bez probnih, ugašenih i blokiranih), `instaliraj.sh kopija-r2`, `moba gateway-backup` · stanje poslednje kopije u upravljanju (Bezbednost → Server), znak „!" kad kopija ne uspe ili je starija od 2 dana.
- **Server (MJ, 15. 11. 2026)** SSH prijava samo ključem (`/etc/ssh/sshd_config.d/00-moba-samo-kljuc.conf`), lozinka isključena · firewall `ufw`: otvoreni samo 22, 80, 443 (tcp) i 443 (udp).
- **0.10.0 na serveru (MJ, 15. 11. 2026)** Nadogradnja urađena, kapija i Caddy otisak u redu · prijava u dva koraka uključena, rezervni kodovi odštampani · noćna kopija postoji · prva šifrovana kopija preuzeta · stranica 404 na mobaweb.rs radi · Moba.exe 0.10.0 na računaru, proverena na Windowsu (ikonica, fontovi, jezik, „Po lokaciji") · stara probna kapija obrisana.
- **0.10.0** Prijava u dva koraka, nasumični token po prijavi, odjava svih, zaključavanje, dnevnik upravljanja, kartica Server · lokalni panel: provera porekla i token po pokretanju · šifrovana kopija kapije bez ključa, `moba gateway-restore` · nadogradnja sa automatskim vraćanjem, sajt se menja u celini, otisak Caddy-ja · Go 1.27.4, SHA256SUMS · prijava zloupotrebe na sajtu.
- **0.9.10** Politika privatnosti (SR/EN) · preuzimanje kopije kapije, noćna kopija na serveru (14 dana) · brisanje poruka sa sajta posle 12 meseci · popravke izgleda na telefonu.
- **0.9.9** Stranica 404 na mobaweb.rs (Caddy) · mapa komšija i izbor grada u Mobi · novi logo i plava ikonica pored sata · manja animacija sa legendom, tačkice od kapije ka komšijama · tamnija forma · sadržaj strane u uputstvu.
- **0.9.8** Proširen spisak rezervisanih imena (178) i `reserved.txt` za dodatna.
- **0.9.7** Moba u stilu sajta, srpski i engleski u Mobi, nov snimak panela na sajtu.
- **0.9.6** Nov dvojezični sajt sa više stranica, brojači, kontakt forma → upravljanje, stranica za nepostojeću adresu sajta.
- **0.9.5** Upravljanje sa grafikonima, brojanje prikaza.
- **0.9.4** Brisanje kopija sajtova koje kapija ne poznaje.
- **0.9.3** Nema drugog probnog perioda posle brisanja · poruke u prozorima umesto poruka pregledača.
- **0.9.2** Kapija proverava i sadržaj sa vlasnikovog računara.
- **0.9.1** „Ukloni sajt sa mreže" · komšije brišu uklonjene sajtove · stare kopije ne mogu da vrate sajt.
