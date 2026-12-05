# Arhitektura Mobe (C4 model)

Stanje: Moba 0.40.0, 6. 12. 2026.

C4 model opisuje sistem u četiri nivoa, od najšireg ka najužem: **kontekst** (ko koristi sistem i sa kojim spoljnim sistemima radi), **kontejneri** (programi i skladišta koji rade odvojeno), **komponente** (delovi unutar jednog kontejnera) i **kod**. Četvrti nivo je sam kod; ovde su prva tri, uz tokove za najvažnije radnje i raspored na serveru.

Dijagrami su u Mermaid-u, pa ih GitHub prikazuje kao slike. Ko menja kod, menja i ovaj fajl u istom izdanju.

Povezano: [`izvestaj.md`](izvestaj.md) (stanje, brojke, rizici, plan), `server/STA-KAD.md` (otkazi), `server/TAJNE.md` (tajne), `server/UPUTSTVO.md` (rad sa serverom).

## Nivo 1: kontekst

```mermaid
flowchart TB
  vlasnik["<b>Vlasnik sajta</b><br/>pravi sajt i objavljuje ga<br/>sa svog računara"]
  posetilac["<b>Posetilac</b><br/>čita sajt, šalje formu,<br/>rezerviše termin"]
  operater["<b>Operater</b> (MJ)<br/>odobrava naloge, održava server"]

  moba["<b>Moba</b><br/>hosting sajtova sa sopstvenog računara:<br/>program kod vlasnika + kapija na serveru"]

  cf["<b>Cloudflare</b><br/>DNS za mobaweb.net i mobaweb.rs,<br/>R2 skladište"]
  le["<b>Let's Encrypt</b><br/>HTTPS sertifikati"]
  smtp["<b>Mejl servisi</b><br/>SMTP operatera i SMTP vlasnika"]
  gh["<b>GitHub</b><br/>kod i provere pre izdanja"]
  uptime["<b>UptimeRobot</b><br/>spoljni nadzor"]
  idp["<b>Google i GitHub</b><br/>prijava korisnika (OAuth),<br/>samo potvrđen mejl"]

  vlasnik -- "objavljuje, čita poruke<br/>(panel na svom računaru)" --> moba
  posetilac -- "HTTPS" --> moba
  operater -- "stranica za upravljanje,<br/>SSH" --> moba
  moba -- "DNS zapisi, kopije" --> cf
  moba -- "sertifikati (ACME)" --> le
  moba -- "mejlovi" --> smtp
  uptime -- "na 5 minuta" --> moba
  moba -- "kod za mejl (OAuth)" --> idp
  operater -- "izdanja" --> gh
```

| Ko ili šta | Uloga |
|---|---|
| Vlasnik sajta | Ima Mobu na svom računaru (Windows, Linux, macOS). Sajt je fajl-folder na njegovom disku; identitet je ključ na tom računaru. |
| Posetilac | Vidi `ime.mobaweb.rs` ili sopstveni domen vlasnika. Ne zna i ne treba da zna gde sajt fizički živi. |
| Operater | Jedan čovek. Odobrava naloge, odlučuje o pravilima, radi nadogradnje paketom za server. |
| Cloudflare | Samo DNS (sivi oblak, bez proxija) i R2 za šifrovane rezervne kopije. Token ima prava samo na DNS dva domena. |
| Let's Encrypt | Wildcard sertifikat za `*.mobaweb.rs` preko DNS provere; sertifikati za sopstvene domene na zahtev. |
| Google i GitHub | Druga mogućnost za nalog na mobaweb.net (od 0.13.19): kapija je OAuth klijent i od njih dobija samo potvrđen mejl i oznaku korisnika. Uključeno tek kad operater upiše ključeve. |
| Mejl servisi | SMTP operatera šalje mejlove naloga i obaveštenja operateru. SMTP vlasnika (npr. Gmail) šalje vlasniku obaveštenje o poruci sa sajta, sa njegovog računara. |

## Nivo 2: kontejneri

```mermaid
flowchart LR
  subgraph racunar["Računar vlasnika"]
    panel["<b>Panel</b><br/>pregledač, 127.0.0.1:7777"]
    cvor["<b>Moba</b> (čvor)<br/>Go, jedan program"]
    folder[("<b>Folder sajta</b><br/>HTML, CSS, slike")]
    podaci[("<b>Podaci Mobe</b><br/>ključ, podešavanja, poruke,<br/>kolekcije, istorija")]
    panel --> cvor
    cvor --> folder
    cvor --> podaci
  end

  subgraph komsija["Računar komšije"]
    cvor2["<b>Moba</b> (čvor)<br/>čuva potpisane kopije<br/>tuđih sajtova"]
  end

  subgraph vps["VPS (Contabo, Debian 12)"]
    caddy["<b>Caddy</b><br/>HTTPS, sertifikati,<br/>sajt mobaweb.net"]
    kapija["<b>Kapija</b><br/>moba gateway, 127.0.0.1:8080"]
    gwdata[("<b>Podaci kapije</b><br/>/var/lib/moba: paketi sajtova,<br/>imena, nalozi, red poruka")]
    www[("<b>/var/www/mobaweb</b><br/>statički sajt")]
    kopija["<b>moba-kopija</b><br/>noćna kopija (tajmer)"]
    nadzor["<b>moba-nadzor</b><br/>dnevna provera (tajmer)"]
    caddy -- "/_moba/*, /nalog, *.mobaweb.rs,<br/>sopstveni domeni" --> kapija
    caddy --> www
    kapija --> gwdata
    kopija --> gwdata
    nadzor --> kapija
  end

  posetilac(["Posetilac"]) -- "HTTPS 443" --> caddy
  cvor -- "tunel: jedna TCP veza<br/>koju otvara Moba" --> caddy
  cvor -- "objava potpisanog paketa" --> caddy
  cvor2 -- "tunel" --> caddy
  kopija -- "šifrovano (rclone)" --> r2[("Cloudflare R2")]
  nadzor -- "mejl kad nešto ne valja" --> smtp(["SMTP operatera"])
```

| Kontejner | Tehnologija | Odgovornost |
|---|---|---|
| Moba (čvor) | Go, samo standardna biblioteka; jedan izvršni fajl za Windows, Linux i macOS | Panel, provera i objava sajta, tunel ka kapiji, služenje sajta kroz tunel, prijem i dešifrovanje poruka, kolekcije, rezervacije, kopije tuđih sajtova (komšije), rezervna kopija i ključ za oporavak. |
| Panel | HTML i JS koje služi Moba, samo na `127.0.0.1` | Sve što vlasnik radi. Prijava lozinkom je opciona; POST zahtevi traže zaglavlje koje drugi sajt ne može da pošalje. |
| Kapija | Isti program (`moba gateway`) pod korisnikom `moba` | Javni ulaz: imena, nalozi, provera potpisa, keš prihvaćenih verzija, izbor izvora (vlasnik, komšija, keš), forme, rezervacije, statistika, ograničenja opterećenja, stranica za upravljanje. |
| Caddy | Caddy sa Cloudflare DNS modulom, proverena verzija; od 0.29.2 napravljen pri izdanju iz `caddy/` (`napravi.sh`, verzije u `caddy/go.sum`) i u potpisanom serverskom paketu | TLS za sve domene, HSTS, kompresija, statički sajt `mobaweb.net`, prosleđivanje kapiji. |
| Sajt mobaweb.net | Statički HTML/CSS/JS, font Inter u paketu | Predstavljanje, cene, uputstva, nalozi korisnika (`/nalog`, preko API-ja kapije). |
| Noćna kopija, nadzor, proba oporavka | Bash skripte + systemd tajmeri | Šifrovana kopija u R2 (dnevna, nedeljna sa sajtovima), dnevna provera sa mejlom, mesečna proba vraćanja. |

Granice poverenja:
- **Kapija ne veruje računarima.** Ni vlasnikovom ni komšijinom: prihvata samo bajtove čiji se SHA-256 slaže sa potpisanim manifestom verzije koju je sama prihvatila.
- **Kapija ne može da pročita poruke.** Šifruje ih javnim ključem vlasnika (X25519 + AES-256-GCM) i čuva dok se Moba ne poveže.
- **Panel ne izlazi sa računara.** Sluša samo na `127.0.0.1`.
- **Ključ izdavača ne postoji na serveru.** Server ima samo javni deo i proverava njim svaki paket za nadogradnju.

## Nivo 3: komponente kapije

```mermaid
flowchart TB
  ulaz["<b>Usmeravanje</b><br/>gateway.go: ServeHTTP,<br/>domeni, ograničenja tela"]

  subgraph javno["Za posetioce"]
    sluzi["<b>Služenje sajta</b><br/>serveSite: vlasnik → komšija → keš"]
    forme["<b>Forme i red poruka</b><br/>inbox.go, gateway_extra.go"]
    rez["<b>Rezervacije</b><br/>booking.go"]
    posao["<b>Porudžbine sa kodom</b><br/>business.go"]
    telefon["<b>Telefon vlasnika</b><br/>phones.go: Web Push"]
    privatni["<b>Privatni sajtovi,<br/>link za pregled, isticanje</b>"]
  end

  subgraph moba_api["Za Mobe"]
    tunel["<b>Tunel</b><br/>tunnel.go: okviri tip|id|dužina"]
    objava["<b>Objava i zakazivanje</b><br/>bundle.go, scheduled.go"]
    imena["<b>Imena</b><br/>names.go"]
    domeni["<b>Sopstveni domeni</b><br/>domains.go, domaincheck.go,<br/>domainextra.go"]
    mreza["<b>Mreža kopija</b><br/>mesh.go, ownerstats.go"]
    oporavak["<b>Sef za oporavak</b><br/>recovery_gw.go"]
  end

  subgraph operater_k["Za operatera i sajt"]
    nalozi["<b>Nalozi i rokovi</b><br/>accounts.go"]
    korisnici["<b>Nalozi na mobaweb.net</b><br/>useraccount*.go"]
    admin["<b>Upravljanje</b><br/>admin_html.go, adminsec*.go (2FA)"]
    javni["<b>Javni podaci sajta</b><br/>public.go, cities.go"]
    mejl["<b>Mejl operateru</b><br/>notify.go"]
    uklanjanje["<b>Blokiranje i uklanjanje</b><br/>removal.go"]
  end

  zastita["<b>Opterećenje</b><br/>loadshed.go (posete), limits.go (objave),<br/>čuvar diska"]
  skladiste[("<b>Skladište</b><br/>store.go: proverene verzije")]

  ulaz --> zastita
  zastita --> javno
  ulaz --> moba_api
  ulaz --> operater_k
  sluzi -- "fajl od vlasnika ili komšije" --> tunel
  forme -- "poruke vlasniku" --> tunel
  sluzi -- "provera hash-a, keš" --> skladiste
  objava --> skladiste
  admin --> nalozi
```

| Komponenta | Fajlovi | Šta radi |
|---|---|---|
| Usmeravanje | `gateway.go`, `maindomain.go`, `cloudflare.go`, `guard.go` (greška u pozadinskom poslu ne gasi program) | Razlikuje glavni domen, `ime.mobaweb.rs` i sopstvene domene; ograničava veličinu tela zahteva; tunel nema rok. |
| Služenje sajta | `gateway.go` (`serveSite`), `store.go` | Izvori redom: vlasnikov računar, nasumična komšija (ne za privatne sajtove), keš kapije. Fajlovi preko 1 MB idu direktno iz keša. Ako sajt postoji, a niko ne može da ga da: 503 + Retry-After. |
| Tunel | `tunnel.go` | Jedna TCP veza koju otvara Moba (radi iza NAT-a i CGNAT-a). Kapija kroz nju šalje HTTP zahteve, Moba odgovara. Nije WebSocket. |
| Objava | `bundle.go`, `scheduled.go`, `previewlink.go` | Prima `tar.gz` sa `manifest.json` i potpisom, proverava potpis, svaki hash, nalog, prostor i disk; tek tada menja verziju. |
| Forme i red poruka | `inbox.go`, `gateway_extra.go`, `formeditor.go`, `formseal.go` (`/_forma.js`) | Šifruje poruku ključem vlasnika, upisuje je trajno (fsync), isporučuje kroz tunel; zaštita od botova i do 1000 poruka u redu po sajtu. Od 0.30.0 poruku može da šifruje već pregledač posetioca (`/_forma.js`), uz kopiju za svaki telefon vlasnika; kapija tada ne vidi tekst ni pri prijemu. |
| Rezervacije, porudžbine | `booking.go`, `bookwidget.go` (`/_book.js`), `business.go` | Bez dvostrukog zauzimanja termina; potvrda i otkazivanje kodom; status porudžbine kodom. |
| Telefon vlasnika | `phones.go`, `phones2.go` (kapija), `phonenode.go`, `phonecmd.go` (Moba), `selftest_phone2.go` | Kod iz panela (potpisan ključem svakog sajta Mobe), uparivanje telefona (web aplikacija `sajt/telefon/`), Web Push svake nove poruke čim stigne: šifrovano za telefon (RFC 8291, aes128gcm), potpisano VAPID ključem kapije (RFC 8292), samo ka poznatim uslugama (Google, Apple, Mozilla, Microsoft); 404/410 briše telefon. Kapija čuva adresu i ključeve telefona i otisak njegovog tokena; od 0.21.0 i naloge vlasnika sa telefona (potpisane ključem telefona, Moba proverava zakucan ključ) i poruke zapečaćene za telefon (ECDH+HKDF+AES-GCM, 30 dana). |
| Nalozi i rokovi | `accounts.go`, `expiry.go` | Ko sme da objavljuje, do kada i koliko prostora; „nalog obavezan“: objava i ime tek uz potvrđen mejl, jedan probni sajt po mejlu. |
| Nalozi na mobaweb.net | `useraccount.go`, `useraccount_http.go` | Prijava mejlom i lozinkom, potvrda mejlom, veza naloga i sajta (potpisano ključem sajta). |
| Prijava preko Google-a i GitHub-a | `oauth.go` | OAuth klijent (kod + PKCE, stanje vezano kolačićem): jednokratni link iz Mobe, prijava na sajtu, potvrda brisanja naloga bez lozinke; ključevi iz upravljanja (`oauth.json`, van kopija). |
| Upravljanje | `admin_html.go`, `adminsec.go`, `adminsec_http.go`, `backupcheck.go` i `backupsel.go` (provera i sadržaj kopije kapije) | Stranica operatera: ključ + prijava u dva koraka, provera porekla zahteva, odobravanje, rokovi, blokiranje, kopija i vraćanje kapije. |
| Mreža kopija | `mesh.go`, `ownerstats.go` | Koje Mobe čuvaju čije kopije; cilj za broj kopija. |
| Privatni sajtovi | `private.go` | Lozinka (u manifestu samo PBKDF2 otisak), kolačić posle tačne lozinke, linkovi za ulaz koji ističu. |
| Sef za oporavak | `recovery_gw.go` | Čuva jednu šifrovanu kopiju po sajtu; otvara se samo ključem za oporavak, koji kapija nema. |
| Spisak obrisanih | `obrisano.go` | Posle brisanja naloga ili sajta beleži oznaku (sajt, ili jednosmerni otisak mejla) i vreme; pri pokretanju ponovo briše ono što se vratilo iz starije kopije, a ne dira ono što je ponovo otvoreno posle brisanja. |
| Održavanje servera | `maint.go` | Kad operater uključi održavanje, svi sajtovi (poddomeni, sopstveni domeni, linkovi za pregled) odgovaraju 503 sa stranicom „Održavanje servera u toku“ i očekivanim povratkom; upravljanje, nalozi i veze sa Mobama rade; Moba vlasnika to vidi preko stanja naloga. |
| Demo na kapiji | `demo.go` | `/_moba/demo/`: primer cvećare Latica (dizajn, forme za porudžbinu, upit i radionicu, termini, utisci, ponuda iz Mobe) i pravi panel ove verzije; `demo/moba-demo.js` u pregledaču glumi kapiju i Mobu, sve ostaje u `localStorage`. |
| Više sajtova u jednoj Mobi | `multisite.go`, `siteremove.go`, `install.go` | Do 5 sajtova (od 0.40.0 svi šalju kapiji istu nasumičnu oznaku instalacije, `instalacija.id`, pa kapija broji računare, a ne samo sajtove): prvi u `node`, ostali u `sajtovi/2…5`, svaki sa svojim ključem i vezom sa kapijom. Panel (jedan, na 7777) pokazuje sajt iz kolačića `moba_sajt`; prijava na panel, zatvaranje i jezik su računarski (prvi sajt), prostor za komšije nudi samo prvi. Na kapiji `Policy.SitesPerUser` (podrazumevano 5) ograničava sajtove na jednom nalogu. |
| Instalacija na Windowsu | `setup.go`, `setup_windows.go`, `setup_other.go`, `lnk.go` | `MobaSetup.exe` (isti program kao `Moba.exe`) otvara stranicu za instalaciju na 127.0.0.1 sa jednokratnim ključem; instalira za korisnika u `%LOCALAPPDATA%\Programs\Moba`, prečice (PowerShell, ili `lnk.go` bez ljuske), „Pokreni sa Windowsom“, upis u Aplikacije; `Moba.exe uninstall` uklanja. Na macOS-u i Linuxu ostaje jedan program. |
| Zdravlje servera | `health.go`, `zdravlje.go` | `/_moba/zdravlje` (samo ok / problem) za spoljni nadzor. Jedna kartica u upravljanju: dnevna provera servera (zbir koji ostavlja `moba-nadzor` preko `moba gateway-health` u `zdravlje.json`), noćna kopija, mesečna proba oporavka, DNS, sertifikati, disk, odbijene posete i verzija; najgora stavka daje boju. |
| Provera posle nadogradnje | `smoke.go` | `moba gateway-smoke`: posle nadogradnje kroz Caddy i sa pravim sertifikatima pita kapiju, sajt o Mobi, stranicu naloga, upravljanje, nepostojeći i stvarne objavljene sajtove; ništa ne upisuje. Uz `moba selftest -brzo` (novi program, privremeni folder) odlučuje da li `instaliraj.sh` vraća prethodnu verziju. |
| Opterećenje | `loadshed.go`, `limits.go` | Token-kofe po adresi i sajtu, gornja granica istovremenih poseta, ograničene objave; pun disk odbija objave (507), a sajtovi rade. |

## Nivo 3: komponente Mobe (čvor)

```mermaid
flowchart TB
  panelk["<b>Panel</b><br/>panel.go, panel_publishing.go,<br/>panelauth.go"]
  proverak["<b>Provera i čitanje sajta</b><br/>sitecheck.go, scan.go, seo.go, osmmap.go"]
  paket["<b>Pravljenje paketa</b><br/>bundle.go, images.go, responsive.go,<br/>sitemap.go"]
  objavak["<b>Objava</b><br/>node.go, autopublish.go, scheduled.go"]
  tunelk["<b>Tunel</b><br/>tunnel.go, node.go"]
  porukek["<b>Poruke</b><br/>inbox.go, mail.go, biznode.go"]
  podacik["<b>Kolekcije i rezervacije</b><br/>data.go, sitephotos.go, import.go, bookingnode.go"]
  komsijek["<b>Komšije</b><br/>node.go, mesh.go"]
  kopijak["<b>Rezervna kopija i oporavak</b><br/>backup.go, recovery*.go, history.go"]
  identitet[("<b>Identitet</b><br/>identity.go: ed25519 + X25519")]
  trakak["<b>Ikonica i pokretanje</b><br/>tray_*.go, splash*.go, update*.go"]

  panelk --> proverak --> paket --> objavak
  objavak --> tunelk
  tunelk --> porukek
  tunelk --> komsijek
  panelk --> podacik & porukek & kopijak
  paket --> identitet
  porukek --> identitet
  kopijak --> identitet
  trakak --> panelk
```

| Komponenta | Fajlovi | Šta radi |
|---|---|---|
| Panel | `panel.go`, `panel_publishing.go`, `panelauth.go`, `loginpage.go`, `pwtoggle.go`, `qr.go`, `i18n_panel.go`, `uilang.go` | Stranica na `127.0.0.1`, prijava lozinkom i kodom iz aplikacije (QR za povezivanje), fontovi u programu, jezik panela. |
| Provera i paket | `sitecheck.go`, `scan.go`, `bundle.go`, `images.go`, `responsive.go`, `sitemap.go`, `seo.go`, `osmmap.go`, `redirects.go`, `gsc.go` | Greške pre objave, forme i podaci koje sajt koristi, smanjene slike i `srcset`, sitemap; SEO pregled stranica (sadržaj, brzina, linkovi, predlog naslova i opisa), odloženo učitavanje slika, Open Graph i podaci o firmi (schema.org, sa mestom na mapi) u objavljenoj kopiji; mapa OpenStreetMap i pretraga adrese preko Mobe. Google Search Console: servisni nalog kapije za `*.mobaweb.rs`, vlasnikov Google nalog za sopstveni domen, dnevno preuzimanje po sajtu (`gsc.go`). Preusmerenja (301) su u potpisanom manifestu (`redirects`); kapija ih primenjuje i kad je vlasnik ugašen i odbija manifest sa adresom van sajta, lancem ili petljom. |
| Graditelj sajta (0.31.0) | `graditelj*.go`, `graditelj/slova` (Lora, Manrope, Playfair Display, Unbounded, Montserrat, EB Garamond, Nunito; OFL) | Sajt od delova za 9 delatnosti (i portfolio) i 20 stilova, bez pisanja koda: opis u `graditelj.json`, stranice (latinica `/`, ćirilica `/cir/` napravljena iz latinice) u folderu `graditelj-sajt`, pri svakoj objavi ponovo (cene iz Podataka). Kontakt, radno vreme i mesto su iz „Podataka o firmi za Google“; slika mape od OSM pločica na računaru vlasnika, Google mapa odmah. Pregled uživo u panelu (`/graditelj/pregled/`). Objava samo preko izvezenog foldera koji ostaje povezan (`.moba-graditelj`); brisanje sajta sa onim što koristi (`graditelj_brisanje.go`). |
| Objava | `node.go`, `autopublish.go`, `scheduled.go`, `history.go`, `histdiff.go`, `preview.go` | Objava, automatska i zakazana objava, istorija i vraćanje, razlike između dve objave red po red (0.30.0), pregled sajta pre objave na računaru. |
| Nalog i domen | `nalognode.go`, `domainextra.go` | Veza sa nalogom na mobaweb.net, sopstveni domeni iz panela. |
| Poruke, kolekcije, rezervacije | `inbox.go`, `mail.go`, `mailguess.go` (čarobnjak za mejl, 0.30.0), `biznode.go`, `data.go`, `sitephotos.go`, `import.go`, `bookingnode.go`, `corrupt.go` | Dešifrovanje poruka, mejl vlasnika, status porudžbina, podaci sajta, uvoz iz Excel/CSV/JSON. Upis je trajan (fsync, zamena, fsync foldera), a memorija se menja tek posle uspešnog upisa; stavka koja nije sačuvana se ne potvrđuje kapiji, pa je kapija šalje ponovo. Oštećen JSON se ne prepisuje: čuva se kopija `*.ostecen-…` i panel ga pokazuje (`corrupt.go`). |
| Kopija i oporavak | `backup.go`, `recovery.go`, `recovery_node.go`, `recovery_sites.go` | Rezervna kopija pod lozinkom, ključ za oporavak i kopija u sefu kapije. Od 0.13.39 jedan ključ važi za sve sajtove u Mobi: ostali sajtovi preuzimaju isti javni ključ, svaki sa svojom adresom (`siblingLookup(adresa ključa, mesto)`), a oporavak vraća sve na svoja mesta (`recoveryTarget`). |
| Pokretanje | `main.go`, `cli.go`, `localgw.go`, `brand.go`, `tray_*.go`, `splash*.go`, `update*.go`, `selfupdate.go`, `releasecli.go`, `pwprompt_*.go`, `autostart_unix.go`, `computer.go`, `macapp.go`, `pickdir_*.go`, `sysinfo_*.go`, `appicon.go`, `icon.go` | Dupli klik (sa lokalnom kapijom za probu), komandna linija, ime proizvoda i kapija za distribuciju, ikonica pored sata, izbor foldera, slobodan prostor na disku, znak Mobe. Automatska nadogradnja: potpisan spisak izdanja (ključ izdanja je kod izdavača, ne na serveru), provera otiska i pokretanja, zamena programa sa povratkom na prethodni. macOS i Linux: pokretanje sa računarom (LaunchAgent, XDG autostart, `linux-servis` za systemd --user) i „Zatvori Mobu“ u panelu; `Moba.app` se pravi pri izdanju (`napravi-mac-app`). |
| Probe | `selftest*.go`, `crashtest.go`, `loadtest.go`, `loadcmd.go` | `moba selftest`, nagli prekid (kill -9), proba opterećenja. |

## Tokovi

### Objava

```mermaid
sequenceDiagram
  participant V as Vlasnik (panel)
  participant M as Moba
  participant K as Kapija
  participant S as Komšije
  V->>M: Objavi
  M->>M: provera foldera, slike, sitemap
  M->>M: manifest (SHA-256 svakog fajla) + potpis ed25519
  M->>K: POST /_moba/api/publish (tar.gz)
  K->>K: potpis, hash svakog fajla, nalog, prostor, disk
  alt sve u redu
    K->>K: nova verzija u skladištu
    K-->>M: 200 (adresa sajta)
    K-)S: kroz tunele: postoji nova verzija
  else odbijeno
    K-->>M: 4xx/507/503 sa razlogom (panel ga prikaže)
  end
```

### Poseta

```mermaid
sequenceDiagram
  participant P as Posetilac
  participant C as Caddy
  participant K as Kapija
  participant M as Moba vlasnika
  participant S as Komšija
  P->>C: GET https://ime.mobaweb.rs/
  C->>K: 127.0.0.1:8080
  K->>K: ograničenja (adresa, sajt, ukupno)
  alt vlasnik povezan
    K->>M: kroz tunel
    M-->>K: fajl
  else komšija ima kopiju
    K->>S: kroz tunel
    S-->>K: fajl
  end
  K->>K: SHA-256 = potpisani manifest?
  alt slaže se
    K-->>P: fajl (X-Moba-Served-By: owner / neighbour)
  else ne slaže se ili niko nije povezan
    K-->>P: fajl iz keša kapije (gateway-cache)
  end
```

### Poruka sa forme

```mermaid
sequenceDiagram
  participant P as Posetilac
  participant K as Kapija
  participant M as Moba vlasnika
  P->>K: POST /_forms/kontakt
  K->>K: zaštita od botova, ograničenje po adresi
  K->>K: šifruje ključem vlasnika, upiše trajno u red
  K-->>P: zahvalnica (ili _next stranica sajta)
  Note over K,M: vlasnik može biti ugašen danima
  M->>K: tunel se poveže
  K->>M: poruke iz reda
  M->>M: dešifruje, čuva, mejl vlasniku (njegov SMTP)
  M-->>K: potvrda prijema, kapija briše iz reda
```

### Rezervne kopije i oporavak

| Šta | Gde | Kada | Čime se otvara |
|---|---|---|---|
| Podaci kapije (bez sajtova) | R2 `dnevno/` | svake noći, čuva se 30 dana | lozinka kopija |
| Podaci kapije + sajtovi odobrenih naloga | R2 `nedeljno/` | nedeljom, čuva se 4 nedelje | lozinka kopija |
| Sve što čini sajt vlasnika (ključ, podešavanja, poruke, kolekcije) | fajl kod vlasnika | kad ga napravi | lozinka koju vlasnik izabere |
| Isto, na kapiji | sef za oporavak | kad se nešto promeni (Moba gleda na 10 minuta), bar jednom nedeljno, ako je uključeno | ključ za oporavak (20 bajtova, odštampan) |

Prelazak na novi server: `bash instaliraj.sh prelazak [DATUM]` (vidi `STA-KAD.md`). Kopije u oblak šalje samo server čija je oznaka u `r2:BUCKET/glavni-server`.

## Raspored na serveru

```mermaid
flowchart LR
  subgraph debian["VPS: Debian 12"]
    direction TB
    ufw["ufw: SSH, 80, 443 (i UDP za HTTP/3)"]
    subgraph servisi["systemd"]
      s1["moba-caddy.service<br/>(caddy)"]
      s2["moba-gateway.service<br/>(moba, 127.0.0.1:8080)"]
      t1["moba-kopija.timer → noću"]
      t2["moba-nadzor.timer → ujutru"]
      t3["moba-proba-kopije.timer → mesečno"]
    end
    subgraph diskovi["Disk"]
      d1["/var/lib/moba (moba)"]
      d2["/etc/moba (root, 600)"]
      d3["/var/www/mobaweb"]
      d4["/var/lib/caddy"]
    end
  end
  internet(["Internet"]) --> ufw --> s1 --> s2
  s2 --> d1
  s1 --> d3 & d4
  t1 --> d1
```

| systemd jedinica | Šta pokreće |
|---|---|
| `moba-caddy.service` | Caddy (HTTPS, statički sajt, prosleđivanje kapiji) |
| `moba-gateway.service` | kapija, korisnik `moba`, `127.0.0.1:8080` |
| `moba-kopija.timer` → `moba-kopija.service` | noćna šifrovana kopija u R2 |
| `moba-obrisano.path` → `moba-obrisano.service` | odmah posle brisanja naloga ili sajta: šifrovan spisak obrisanih u R2 (`obrisano.mobakapija`) |
| `moba-nadzor.timer` → `moba-nadzor.service` | dnevna provera (`moba-provera`), mejl operateru i zbir za „Zdravlje servera“ u upravljanju (`zdravlje.json`) |
| `moba-proba-kopije.timer` → `moba-proba-kopije.service` | mesečna proba vraćanja kopije |

DNS (Cloudflare, sivi oblak), zapisan kao kod u `server/infra/cloudflare` (OpenTofu, `instaliraj.sh dns`):

| Zapis | Vodi na | Zašto ne narandžast oblak |
|---|---|---|
| `mobaweb.net`, `www.mobaweb.net` | VPS | moguće kasnije; sada isti put kao ostalo |
| `mobaweb.rs` | VPS | stare Mobe tu otvaraju tunel, a tunel nije WebSocket |
| `*.mobaweb.rs` | VPS | samo sajtovi; za vreme napada može kroz proxy (`dns zastita`), kapija tada čita pravu adresu iz CF-Connecting-IP |
| sopstveni domeni | VPS (vlasnik ih podesi) | sertifikat na zahtev, samo za domene koje kapija odobri |

## Ključne odluke

| Odluka | Zašto | Cena |
|---|---|---|
| Sajt živi na računaru vlasnika, kapija samo prenosi i čuva proverenu kopiju | Vlasnik ima sve kod sebe; server ne treba velike resurse | Kad je vlasnik ugašen, služe komšije ili keš, a poruke čekaju u redu |
| Identitet je ključ, ne lozinka | Niko, ni operater, ne može da objavi tuđi sajt | Izgubljen ključ bez kopije znači izgubljen sajt; zato ključ za oporavak |
| Go, samo standardna biblioteka, jedan program za sve | Lako izdanje i provera, nema lanca zavisnosti | Neke stvari se pišu ručno (QR, WebP ne) |
| Tunel kao sopstveni protokol preko jedne TCP veze | Radi iza svakog rutera, bez podešavanja | Ne može kroz Cloudflare proxy |
| JSON fajlovi umesto baze na kapiji | Jednostavno, lako za kopiju i vraćanje | Za mnogo korisnika: SQLite (plan) |
| Jedan server + hladna rezerva (prelazak jednom komandom) | Srazmerno broju korisnika i ceni | RTO oko sat vremena, RPO do jednog dana |
| Potpisan paket za server, ključ samo kod izdavača | Ni napadač sa pristupom GitHub-u ne može da podmetne nadogradnju | Izgubljen ključ traži ručnu zamenu otiska |
| DNS kao kod (OpenTofu) na samom serveru, stanje lokalno, uvoz kad se izgubi | Isti token koji server već ima, nijedna tajna u repou; nov server sam vrati stanje | R2 i podešavanja zone ostaju ručna (traže šira prava tokena) |
| Tajne u fajlovima `600 root`, bez sefa | Bez TPM-a sef ne štiti od roota na istom disku | Disciplina: menadžer lozinki, provera curenja (`TAJNE.md`) |
