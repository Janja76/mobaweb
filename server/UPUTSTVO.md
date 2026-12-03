# Postavljanje Mobe (mobaweb.net i mobaweb.rs) na VPS

Server: `144.91.84.65`, Debian 12, 64-bit.
Rezultat: sajt o Mobi i upravljanje kapijom na `https://mobaweb.net/`, sajtovi korisnika na `https://ime.mobaweb.rs/`.

Od 0.11.0 su to dva domena: `mobaweb.net` je tvoj (sajt o Mobi, upravljanje, veze programa, preuzimanje), a `mobaweb.rs` služi samo za sajtove korisnika. Ako neki sajt korisnika napravi problem (prevara, prijava, crna lista), stradaće samo `mobaweb.rs`, a kapija, programi korisnika i tvoj sajt rade dalje.

Ceo posao traje oko 15 minuta. Radi redom, ne preskači korake.

## Šta je u paketu

| | |
|---|---|
| `instaliraj.sh` | skripta koja sve postavlja |
| `bin/moba` | program kapije za server |
| `sajt/` | sajt za mobaweb.net (program za korisnike nije na sajtu, deliš ga lično) |
| `UPUTSTVO.md` | ovaj fajl |
| `STA-KAD.md` | šta raditi kad nešto otkaže, i prelazak na novi server |
| `TAJNE.md` | spisak tajni servera, šta čuvati u menadžeru lozinki, kako se menjaju |
| `PROBA-PRELASKA.md` | proba prelaska na drugi server, korak po korak, sa očekivanim ishodima |
| `infra/cloudflare/` | DNS zapisi u Cloudflare-u kao kod (OpenTofu), za `instaliraj.sh dns` |
| `SHA256SUMS.txt`, `SHA256SUMS.txt.sig` | otisak svakog fajla paketa i potpis izdavača (Ed25519) |
| `paket.sh`, `paket.pub` | provera potpisa i javni ključ izdavača |

## Korak 1: Cloudflare (pre servera)

1. Proveri da su `mobaweb.rs` i `mobaweb.net` u Cloudflare-u **Active**; `mobaweb.net` ima A zapis `@` na adresu servera, siv oblak (DNS only), i `www` (CNAME na `mobaweb.net`, siv oblak). Ako još piše „Pending“, sačekaj mejl o aktivaciji.
2. Otvori **DNS → Records** i podesi dva zapisa tipa **A** na novu adresu:

   | Type | Name | IPv4 address | Proxy status |
   |---|---|---|---|
   | A | `@` | `144.91.84.65` | DNS only (siv oblak) |
   | A | `*` | `144.91.84.65` | DNS only (siv oblak) |

   Ako zapisi već postoje sa starom adresom `77.46.239.25`, samo im promeni adresu. Oblak mora biti siv.
3. **Token.** Ako si pri pravljenju tokena u „Client IP address filtering“ upisao `77.46.239.25`, token sa novog servera neće raditi. Otvori **My Profile → API Tokens**, klikni na token, pa **Edit** i zameni adresu sa `144.91.84.65` (ili obriši filter). Sam token ostaje isti.

## Korak 2: prebaci paket na server

Na svom računaru otvori PowerShell u folderu u kom je `mobaweb-server.zip` i ukucaj:

```
scp mobaweb-server.zip root@144.91.84.65:/root/
```

Prvi put pita da li veruješ serveru: ukucaj `yes`. Zatim upiši root lozinku servera (ne vidi se dok kucaš).

## Korak 3: prijavi se i raspakuj

```
ssh root@144.91.84.65
```

Na serveru:

```
apt-get update && apt-get install -y unzip
cd /root
unzip -o mobaweb-server.zip
cd mobaweb-server
```

## Korak 4: pokreni instalaciju

```
bash instaliraj.sh
```

Skripta redom:

1. **Proverava** da su portovi 80, 443 i 8080 slobodni i da DNS pokazuje na ovaj server. Ako DNS još ne pokazuje, upozori te i pita da li da nastavi. Najbolje je da sačekaš par minuta i pokreneš je ponovo.
2. **Pita za e-mail** (za obaveštenja o sertifikatu). Upiši svoj ili pritisni Enter.
3. **Pita za Cloudflare token.** Nalepi ga (desni klik u PowerShellu) i pritisni Enter. Ne prikazuje se.
4. Postavlja kapiju, Caddy, sajt i dva servisa koji se sami pale posle restarta servera.
5. Čeka sertifikat do dva minuta i na kraju ispiše šta radi.

Očekivan kraj:

```
kapija:  radi
caddy:   radi
HTTPS:   radi, sertifikat je izdat

Gotovo. Otvori https://mobaweb.net/ (sajt) i https://mobaweb.net/_moba/admin (upravljanje). Sajtovi korisnika: https://ime.mobaweb.rs/
```

Skriptu možeš da pokreneš više puta. Ništa ne kvari, a token pita samo ako ga nema ili ako tražiš novi.

## Korak 5: provera iz pretraživača

- `https://mobaweb.net/` prikazuje sajt sa selom, a `https://mobaweb.rs/` preusmerava na njega.
- `https://mobaweb.net/_moba/admin` prikazuje prijavu u upravljanje.
- **Preuzimanje (od 0.13.16):** stranica `https://mobaweb.net/pristup.html` (u meniju „Preuzimanje“) nudi Mobu za Windows, macOS (Apple čip i Intel) i Linux (x86-64 i ARM64), sa otiscima u `/preuzmi/moba-sha256.txt`. Fajlovi su na stalnim adresama `/preuzmi/Moba.exe`, `/preuzmi/moba-macos-apple`, `/preuzmi/moba-macos-intel`, `/preuzmi/moba-linux-x64`, `/preuzmi/moba-linux-arm64`, i menjaju se sa svakom nadogradnjom servera. Tajni link za panele starijih Moba (vidi „Nova verzija Mobe za korisnike“) radi i dalje. Program može da preuzme svako; objavu i dalje dozvoljava samo kapija, uz nalog sa potvrđenim mejlom.
- `https://bilo-sta.mobaweb.rs/` prikazuje „Ovaj sajt ne postoji“. To je ispravno i znači da poddomeni stižu do kapije.

## Korak 6: objavi prvi sajt

1. Na svom računaru ugasi staru Mobu (desni klik na ikonicu pored sata → Izlaz).
2. Pokreni `Moba.exe` koji si dobio posebno (izdanje za mobaweb.net). U njemu je adresa `https://mobaweb.net` već ugrađena.
3. U panelu, u kartici „Kapija“, treba da piše **Povezano · https://mobaweb.net**.

   Ako piše stara adresa (`http://127.0.0.1:8080` ili adresa iz kućne mreže), otvori „Napredno: druga kapija“ i klikni **Vrati podrazumevanu kapiju**.
4. Izaberi folder, klikni **Objavi**, pa zauzmi ime. Sajt je na `https://ime.mobaweb.rs/`.
5. Probaj sa telefona preko mobilnih podataka, pa ugasi Mobu i probaj ponovo. Sajt treba da radi i dalje, iz kopije na kapiji.

Imena koja si zauzimao tokom proba kod kuće važila su na probnoj kapiji. Na `mobaweb.rs` se zauzimaju ispočetka.

## Nadogradnja na novu verziju (već instaliran server)

**Pre slanja na server, potpiši izdanje (od 0.26.1)** na svom računaru, u PowerShell-u, iz foldera gde je ključ izdanja:

```
cd $HOME\moba-kljuc
& "$env:LOCALAPPDATA\Programs\Moba\Moba.exe" potpisi-izdanje "$HOME\Downloads\mobaweb-server.zip"
```

Pita lozinku ključa izdanja i doda potpis programa u zip. Tek potpisano izdanje Moba korisnika preuzme sama (noću, ili pri paljenju računara ako je bio ugašen). Bez potpisa server se nadograđuje normalno, ali Mobe korisnika ostaju na staroj verziji, a `sudo moba-provera` kaže „izdanje nije potpisano“. Detalji: „Ključ izdanja“ ispod.

Prebaci novi `mobaweb-server.zip` na server (Korak 2), pa:

```
cd /root && rm -rf mobaweb-server && unzip -q mobaweb-server.zip
sudo moba-paket nadogradi /root/mobaweb-server
```

`moba-paket` je već na serveru (od 0.10.38): prvo proveri potpis paketa ključem koji server već ima (`/etc/moba/paket.pub`) i otisak svakog fajla, pa tek onda pokrene nadogradnju. Paket koji nije potpisao izdavač, ili u kom je neki fajl izmenjen, dodat ili nedostaje, ne prolazi i ništa se ne menja. Zato se stari folder briše pre raspakivanja: `unzip -o` preko starog foldera ostavlja fajlove kojih u novoj verziji više nema, i provera ih odbija. Sama provera bez nadogradnje: `sudo moba-paket proveri /root/mobaweb-server`.

Prvi put (nadogradnja na 0.10.38, dok `moba-paket` još nema na serveru) i dalje: `cd mobaweb-server && bash instaliraj.sh nadogradnja`. Tada se ključ uzima iz paketa i ispiše se njegov otisak. **Od 0.13.23 skripta ne nastavlja dok ga ne prepišeš** (dovoljna su prva dva bloka) sa nezavisnog mesta: README repozitorijuma na GitHubu, odeljak „Ključ izdavača“ (`ca0e 7c0e …`). Isto važi za svaku prvu instalaciju, i na novom serveru pri prelasku. Bez terminala (skripta, cloud-init): `sudo MOBA_PAKET_OTISAK='ca0e 7c0e' bash instaliraj.sh …`. Od tada server prima samo pakete potpisane tim ključem.

Ako izdavač promeni ključ (npr. izgubljen ključ za potpis), nadogradnja kaže da potpis ne važi i ispiše otisak novog ključa. Tek kad se otisak slaže sa onim koji ti je izdavač javio: `sudo moba-paket novi-kljuc /root/mobaweb-server`.

Menja se program kapije, sajt i broj verzije koji se javlja korisnicima. Stari instalacioni fajl se briše sa sajta. Sertifikat, token, imena, sajtovi korisnika i poruke ostaju. Prekid traje par sekundi, a programi korisnika se sami ponovo povežu.

## Ključ izdanja (automatska nadogradnja Mobe, od 0.26.0)

Moba korisnika prima novu verziju samo ako je spisak programa potpisan ključem izdanja koji je ugrađen u nju. Taj ključ je samo kod tebe, na tvom računaru, nikad na serveru: ni provaljen server ne može da pošalje lažni program.

**Jednom (urađeno 1. 12. 2026):** na svom računaru, u PowerShell-u:

```
mkdir $HOME\moba-kljuc
cd $HOME\moba-kljuc
& "$env:LOCALAPPDATA\Programs\Moba\Moba.exe" kljuc-izdanja novi
```

(`%LOCALAPPDATA%\Programs\Moba` je mesto gde je Moba instalirana preko `MobaSetup.exe`; ako je pokrećeš iz drugog foldera, stavi tu putanju.)

Izaberi lozinku (bar 12 znakova; ne prikazuje se dok kucaš). Nastaje fajl `moba-izdanje.kljuc`, zaključan tom lozinkom. Fajl i lozinku čuvaj kao ostale tajne (menadžer lozinki, i kopija fajla na USB-u). Program ispiše **javni deo** ključa (nije tajna): pošalji ga, pa se ugradi u sledeću verziju Mobe. Javni deo kasnije: isto, sa `kljuc-izdanja javni`. Ugrađeni javni deo: `UPcLSw8Gm53xvep3mjQ633ddqIl7I4FYMWhxz2HoqQo=`.

**Pri svakom izdanju:** komanda `potpisi-izdanje` iznad (fajl sa ključem u folderu iz kog je pokrećeš, ili kao drugi argument: `… mobaweb-server.zip D:\kljucevi\moba-izdanje.kljuc`). Program proveri da je svaki program u paketu isti kao u spisku izdanja, pa tek onda potpiše.

**Ako izgubiš ključ ili lozinku:** Mobe korisnika se više ne nadograđuju same. Napravi nov ključ i pošalji javni deo; nova verzija sa novim ključem se tada jednom preuzima ručno, a posle opet sama.

## Google Search Console (od 0.27.0)

Vlasnici u Statistici vide šta su ljudi tražili na Google-u, koliko puta je sajt prikazan i kliknut i na kojoj poziciji. Kapija jednom dnevno preuzima podatke (Google kasni 2–3 dana) i Google-u šalje sitemap svakog sajta.

### A) Sajtovi na mobaweb.rs: servisni nalog (jednom, oko 20 minuta)

1. **Potvrdi domen u Search Console-u.** Otvori search.google.com/search-console (Google nalog koji ćeš koristiti za Mobu) → **Dodaj svojstvo** → levo **Domen** → upiši `mobaweb.rs` → Nastavi. Google pokaže TXT zapis (`google-site-verification=…`).
   - U Cloudflare-u, zona **mobaweb.rs** → DNS → **Add record**: Type `TXT`, Name `@`, Content: ceo tekst od Google-a, Proxy nema. Sačuvaj.
   - Vrati se u Search Console i klikni **Potvrdi** (ako ne prođe odmah, sačekaj 5–10 minuta). Zapis ostavi zauvek. OpenTofu (`instaliraj.sh dns`) ga ne dira, jer upravlja samo svojim zapisima.
2. **Napravi servisni nalog.** console.cloud.google.com, isti projekat u kome je prijava preko Google-a (ili nov):
   - **APIs & Services → Library** → potraži **Google Search Console API** → **Enable**.
   - **IAM & Admin → Service accounts → Create service account**: ime npr. `moba-search-console`, bez uloga (Skip), **Done**.
   - Otvori ga → **Keys → Add key → Create new key → JSON**. Preuzme se fajl `….json`. To je tajna: ne šalji ga nikome i ne lepi ga u čet.
   - Prepiši **mejl servisnog naloga** (`moba-search-console@….iam.gserviceaccount.com`).
3. **Dodaj servisni nalog u Search Console.** search.google.com/search-console → svojstvo `mobaweb.rs` → **Podešavanja → Korisnici i dozvole → Dodaj korisnika**: mejl servisnog naloga, dozvola **Potpuna** (Full; potrebna za slanje sitemap-a).
4. **Upiši ključ u upravljanje.** mobaweb.net/_moba/admin → Pravila → **Google Search Console**: otvori JSON fajl u Notepad-u, kopiraj ceo sadržaj i nalepi ga u polje, svojstvo ostavi prazno (podrazumevano `sc-domain:mobaweb.rs`) → **Sačuvaj** → **Proveri ključ** (treba da kaže „Ključ radi i servisni nalog vidi sc-domain:mobaweb.rs“) → **Preuzmi sada**.
5. Preuzeti JSON fajl posle toga obriši sa računara (ili ga čuvaj u menadžeru lozinki). Ključ je samo na serveru (`gsc-kljuc.json`, 0600) i ne ulazi u rezervne kopije. Posle prelaska na novi server upiši ga ponovo.

Prvi podaci se pojavljuju za 2–3 dana, a kod sajtova sa malo poseta ih je malo ili nimalo. Retke pretrage Google ne pokazuje pojedinačno.

### B) Sajtovi na sopstvenim domenima: vlasnikov Google nalog

Vlasnik u Mobi (Sopstveni domen → Google Search Console) klikne **Poveži Google nalog** i dozvoli pristup. Koristi se prijava preko Google-a iz upravljanja (isti Client ID), pa ona mora biti uključena. Jednom, u Google Cloud-u:

1. **APIs & Services → OAuth consent screen** (ili **Google Auth Platform → Data access**) → **Add or remove scopes** → dodaj `https://www.googleapis.com/auth/webmasters` (Search Console API) → Sačuvaj. Search Console API mora biti uključen (korak A2).
2. To je „osetljiva“ dozvola. Dok Google ne proveri aplikaciju, vlasnik pri povezivanju vidi upozorenje „Google nije potvrdio ovu aplikaciju“ (nastavlja preko „Napredno“), a najviše 100 korisnika može da je poveže. Kad bude više takvih vlasnika: **Verification center → Prepare for verification** (početna strana, politika privatnosti mobaweb.net/privatnost.html, potvrđen domen, kratak video kako se dozvola koristi). Provera traje od nekoliko dana do nekoliko nedelja.
3. Vlasnik mora sam da doda svoj domen u Search Console (svojstvo „Domen“, TXT zapis kod svog DNS-a), istim Google nalogom. Moba mu to piše u kartici.

Kapija čuva samo dozvolu (refresh token) u `gsc-vlasnici.json` (0600, ne ulazi u kopije). Kad vlasnik klikne **Odveži**, kapija je briše, a Google povlači pristup.

## Prelazak na dva domena (nadogradnja na 0.11.0)

Pre nadogradnje u Cloudflare-u mora postojati `mobaweb.net` sa A zapisom `@` na adresu servera (siv oblak) i `www` (CNAME na `mobaweb.net`, siv oblak). Cloudflare token se ne menja: `mobaweb.net` dobija sertifikat preko porta 80.

Nadogradnja na 0.11.0 sama prelazi na dva domena, i to pre bilo kakve druge izmene:

1. proveri da `mobaweb.net` pokazuje na server; ako ne pokazuje, staje i ništa ne menja;
2. napiše novo podešavanje Caddy-ja (email i „sajt u izradi“ ostaju), proveri ga i sačeka da `https://mobaweb.net/` proradi; ako ne proradi, vraća staro i staje;
3. kapija dobija adresu `https://mobaweb.net`, a link za novu Mobu ide na `mobaweb.net`.

Posle toga:

- **Upravljanje** je na `https://mobaweb.net/_moba/admin`; prijavi se ponovo (prijava sa `mobaweb.rs` ne važi na novom domenu). Prijava u dva koraka ostaje ista.
- **„Sajt u izradi“**: otvori ponovo tajni link, sada na `https://mobaweb.net/_pregled/…` (`sudo bash instaliraj.sh u-izradi` ga ispiše).
- **`https://mobaweb.rs/…`** preusmerava na isto mesto na `mobaweb.net`. Starije Mobe i dalje rade preko `mobaweb.rs` (povezivanje i objave), a nova Moba.exe se povezuje na `mobaweb.net`.
- **Sajtovi korisnika** i njihovi sopstveni domeni rade kao i do sada (`ime.mobaweb.rs`, `domeni.mobaweb.rs`).

Prelazak bez ostatka nadogradnje: `sudo bash instaliraj.sh dva-domena`. Staro podešavanje ostaje kao `/etc/moba/Caddyfile.pre-dva-domena`.

## Upravljanje korisnicima

Otvori `https://mobaweb.net/_moba/admin` i prijavi se ključem koji prikazuje komanda:

```
sudo cat /var/lib/moba/admin.key
```

Ključ čuvaj kao lozinku: ko ga ima, upravlja kapijom.

Na toj strani:

- **Pravila za nove korisnike.** Posle nove instalacije: probni period 30 dana, sajt do 10 MB, poček 5 dana posle isteka, najviše 3 probna naloga sa iste adrese, do 5 sajtova na nalogu, 1 bez odobrenja.
  - **Za probno izdanje upiši ono što piše na strani Cene:** „Probni period do“ 31. 12. 2027, sajt do **25 MB**, sajtova bez odobrenja **2**, sajtova na nalogu **5**. Čuvanje pravila produžava i postojeće probne naloge do tog dana.
  - Kad menjaš Cene na sajtu, promeni i ovde (i obrnuto): korisnik vidi ono što piše na sajtu, a kapija primenjuje ono što piše ovde.
  - Upiši i **kontakt** (mejl ili telefon), jer ga korisnici vide u svom panelu kad im rok ističe.
- **Sajtovi.** Za svaki vidiš stanje, do kada važi, veličinu i napomenu.
  - **Odobri…** produžava za 1, 3 ili 12 meseci ili skida rok. Produženje se nadovezuje na preostalo vreme.
  - **Izmeni** postavlja tačan datum, najveću veličinu sajta i napomenu (ime, telefon, da li je platio).
  - **Blokiraj** odmah gasi sajt. **Obriši** uklanja nalog, kopiju sajta i oslobađa ime.
- „Samo oni koji traže pažnju“ prikazuje naloge u počeku, ugašene i one koji čekaju odobrenje.

Tok naplate: korisnik ti se javi i plati, a ti klikneš „Odobri… + 12 meseci“ i po potrebi povećaš MB. Sajt koji si objavio pre ove verzije ostaje aktivan, bez roka.

Program se preuzima sa sajta, ali bez naloga sa potvrđenim mejlom sajt se ne objavljuje. Bez tvog odobrenja sajt radi samo do kraja probnog perioda (sada 31. 12. 2027) i 5 dana počeka.

## Održavanje

Sve komande se kucaju na serveru.

| Šta | Komanda |
|---|---|
| Da li sve radi | `systemctl status moba-gateway moba-caddy` |
| Šta kapija radi | `journalctl -u moba-gateway -f` (izlaz: Ctrl+C) |
| Šta Caddy radi | `journalctl -u moba-caddy -n 50 --no-pager` |
| Ponovno pokretanje | `systemctl restart moba-gateway moba-caddy` |

**Izmena sajta.** Fajlovi su u `/var/www/mobaweb`. Izmenu vidiš odmah, bez restarta. Ceo sajt menjaš tako što prebaciš novi paket i pokreneš `bash instaliraj.sh sajt`.

**Nova verzija Mobe za korisnike.** Serverski paket od 0.10.20 nosi i `preuzimanje/Moba.exe` (izdanje za mobaweb.net). Pri nadogradnji ga instalacija stavi na `https://mobaweb.ns/preuzmi/<tajni-ključ>/<verzija>/Moba.exe` (ključ se napravi jednom i čuva u `/etc/moba/preuzimanje-kljuc`) i taj link prosledi kapiji. Korisnicima sa starijom verzijom panel javi da postoji nova, uz dugme „Preuzmi novu verziju“. Kad korisnik pokrene novi Moba.exe, stara Moba se sama zatvori, a sajt, podaci i podešavanja ostaju (i „Pokreni sa Windowsom“ pokazuje na novi program). Link nije na sajtu i ne može da se pogodi; ko ga dobije, može da ga podeli, kao i sam fajl.

**Nova verzija kapije.** Prebaci novi paket, pa `bash instaliraj.sh program`.

**Uklanjanje sajta.** Upiši ime ili ID sajta u `/var/lib/moba/blocklist.txt`, svako u svom redu. Kapija to učita sama za 15 sekundi i sajt vraća „uklonjen“.

```
echo "ime-sajta" >> /var/lib/moba/blocklist.txt
```

**Rezervna kopija kapije.** U `/var/lib/moba` su nalozi, imena, pravila, poruke sa sajta, brojači, kopije sajtova i poruke koje čekaju (šifrovane). Postoje dve kopije:

- **Noćna, na serveru.** Svake noći oko 03:30 server sam napravi kopiju u `/var/backups/moba` i čuva sve kopije iz poslednjih 14 dana (a najmanje 14 poslednjih). U imenu fajla su datum i vreme (npr. `moba-kapija-2026-11-17_03-30-01.mobakapija`), pa ručno napravljene kopije ne zamenjuju noćnu. Kopija je šifrovana lozinkom iz `/etc/moba/kopija.lozinka` (ista lozinka kao za kopije u oblaku). Od 0.10.36 je u istom formatu kao kopije u oblaku (AES-256-GCM: izmenjen ili oštećen fajl se otkrije pri otvaranju) i sadrži sve, i ključ za upravljanje, jer ostaje na serveru. Starije kopije (`.tar.gz.enc`, do 0.10.35) i dalje se otvaraju istim komandama. Pomaže kod greške ili oštećenog fajla, ali ne i ako otkaže ceo server. Ručno je pokrećeš sa `moba-kopija`, a spisak vidiš sa `ls -lh /var/backups/moba`.
- **Na tvom računaru.** U upravljanju, pod „Pravila“, upiši lozinku i klikni „Preuzmi kopiju podataka“ (mali fajl) ili „Preuzmi kopiju sa sajtovima“. Radi to bar jednom nedeljno. Fajl je šifrovan tom lozinkom i u njemu nema ključa za upravljanje. Bez lozinke kopija ne može da se vrati.

- **U oblaku (Cloudflare R2).** Posle podešavanja (`bash instaliraj.sh kopija-r2`) server svake noći šalje šifrovanu kopiju podataka u `dnevno/` (čuva se 30 dana), a jednom nedeljno i kopiju sa sajtovima u `nedeljno/` (čuvaju se poslednje 4). U kopiju sa sajtovima ide sadržaj samo odobrenih naloga koji rade ili su u počeku; probni, ugašeni i blokirani nalozi su u kopiji samo kao nalog i ime, a njihov sadržaj ponovo pošalje Moba vlasnika kad se poveže. Ključ za upravljanje i tajna za prijavu u dva koraka ne idu u oblak. Stanje poslednje kopije vidiš u upravljanju, pod „Bezbednost“ → „Server“.

**Podešavanje kopije u oblaku (jednom):**

1. Cloudflare → R2 → **Create bucket**, ime `moba-kopije`, lokacija automatska.
2. R2 → **Manage API tokens** → **Create API token**: dozvola **Object Read & Write**, samo za bucket `moba-kopije`, bez isteka.
3. Sa te stranice prepiši **Access Key ID** i **Secret Access Key** (secret se prikazuje samo jednom), a sa R2 → Overview **Account ID**.
4. Na serveru: `bash instaliraj.sh kopija-r2` i upiši ta tri podatka i ime bucket-a.
5. Skripta proveri vezu, napravi prvu kopiju i ispiše **lozinku za kopije u oblaku**. Zapiši je odvojeno od servera (password manager). Bez nje kopija iz oblaka ne može da se vrati.

**Vraćanje iz kopije u oblaku:** u Cloudflare-u otvori bucket, preuzmi željeni fajl iz `dnevno/` ili `nedeljno/`, prebaci ga na server i vrati ga kao kopiju sa računara (ispod), sa lozinkom za kopije u oblaku.

**Vraćanje iz kopije sa računara** (fajl `.mobakapija`, na istom ili novom serveru, posle instalacije):

```
systemctl stop moba-gateway
moba gateway-restore -in moba-kapija-2026-11-15_03-30-01.mobakapija -data /var/lib/moba
chown -R moba:moba /var/lib/moba
systemctl start moba-gateway
```

Program pita za lozinku kopije. Ključ za upravljanje ostaje onaj koji je na serveru.

**Vraćanje iz noćne kopije na serveru** (`.mobakapija`, ili starije `.tar.gz.enc`):

```
systemctl stop moba-gateway
MOBA_BACKUP_PASSWORD="$(cat /etc/moba/kopija.lozinka)" moba gateway-restore \
  -in /var/backups/moba/moba-kapija-2026-11-15_03-30-01.mobakapija -data /var/lib/moba
chown -R moba:moba /var/lib/moba
systemctl start moba-gateway
```

**Provera kopije bez vraćanja** (bilo koje: noćne, iz oblaka, sa računara):

```
moba gateway-check-backup -in FAJL -password-file /etc/moba/kopija.lozinka
```

Kopija se otvori lozinkom, raspakuje u privremeni folder i iz nje se pokrene privremena kapija samo na 127.0.0.1; otvori se svaki sajt iz kopije. Prava kapija se ne dira. Na kraju piše „kopija je ispravna i kapija se iz nje pokreće“ ili šta nije u redu.

**Mesečna proba oporavka (sama).** Prvog u mesecu ujutru server preuzme poslednju nedeljnu kopiju iz oblaka (bez R2: poslednju lokalnu) i proveri je na isti način. Rezultat pokazuje `sudo moba-provera` („mesečna proba oporavka pre N dana: uspela“). Ručno: `sudo moba-proba-kopije`.

## Proba oporavka na drugoj mašini (npr. virtuelnoj, kod kuće)

Prava proba da se kapija može vratiti i ako ovaj server nestane. Ne treba ni stalna adresa ni domen: proverava se kopija i pokretanje kapije iz nje, na toj mašini, bez veze sa pravom kapijom.

**Šta ti treba van servera** (to je i suština probe): lozinka rezervnih kopija (zapisana van servera), prijava u Cloudflare (R2) i ovaj paket.

1. Virtuelna mašina sa **Debianom 12** (VirtualBox, Hyper-V, Proxmox…), 1 GB RAM, 10 GB diska, običan izlaz na internet.
2. U Cloudflare-u: R2 → `moba-kopije` → `nedeljno/` → preuzmi najnoviji fajl (kopija sa sajtovima). Ništa se ne preuzima sa servera.
3. Prebaci na VM paket (`mobaweb-server.zip`) i taj fajl, npr. u `/root`, pa:
   ```
   apt-get install -y unzip
   unzip mobaweb-server.zip && cd mobaweb-server
   sudo bash instaliraj.sh proba-oporavka /root/moba-kapija-….mobakapija
   ```
4. Upiši lozinku rezervnih kopija (ne vidi se dok kucaš). Komanda ništa ne instalira i ništa ne šalje.
5. Rezultat: format kopije, šta je u njoj, koliko sajtova se otvara na privremenoj kapiji, i „Proba je uspela“ ili šta nije u redu.

Ključ za upravljanje namerno nije u kopijama iz oblaka: pri pravom oporavku na novom serveru instalacija napravi nov. Sajtovi probnih i ugašenih naloga nisu u nedeljnoj kopiji; vrate se kad se vlasnici povežu. Posle probe obriši fajl kopije sa VM-a.

Ako kopija nema sajtove, oni se vrate sami kad se vlasnici sledeći put povežu. Do tada ti sajtovi nisu dostupni.

## Ograničenja opterećenja (od 0.13.8)

Kapija sama ograničava posete, da jedan sajt ili jedna adresa ne mogu da uspore ostale:

- **Po adresi posetioca** (svi sajtovi zajedno): 20 strana u sekundi, odjednom do 200. Slika, stil, skripta ili font broje se kao desetina strane, pa i ceo razred ili kancelarija iza jedne adrese (30 ljudi, strana sa 40 slika) prolazi. Višak dobija 429 („Previše zahteva sa tvoje adrese“).
- **Po sajtu:** 300 zahteva u sekundi, odjednom do 3000, i najviše 48 zahteva koji se istovremeno obrađuju. Višak dobija 503, a ostali sajtovi rade normalno.
- **Cela kapija:** najviše 600 poseta istovremeno. Višak odmah dobija 503, a tuneli, Moba vlasnika, objave, forme i upravljanje i dalje rade, jer ne idu kroz ova ograničenja.
- **Disk:** kad ostane manje od 512 MB ili 2 % diska, nove objave se odbijaju (507), a vlasnik u Mobi vidi „Kapija nije prihvatila objavu: kapija trenutno nema mesta…“. Sajtovi, poruke i upravljanje rade. Tebi stiže mejl (najviše jednom dnevno).

Broj odbijenih poseta i stanje diska su u upravljanju, na kartici „Bezbednost“.

**Cloudflare za vreme napada:** zapisi su sivi oblak (DNS only), pa saobraćaj ne prolazi kroz Cloudflare i njegova pravila (Rate limiting, Under Attack Mode) **ne deluju** (preporuka iz 0.13.8 da se doda pravilo bila je pogrešna i uklonjena je). Ako napad nadjača ograničenja kapije, sajtove privremeno pusti kroz Cloudflare: `sudo bash instaliraj.sh dns zastita`, pa `sudo bash instaliraj.sh dns primeni` (odeljak „Cloudflare kao kod“). Tada kroz Cloudflare idu samo `*.mobaweb.rs`; tuneli, Moba vlasnika i upravljanje ostaju direktno, a kapija i dalje vidi pravu adresu posetioca. Tek tada deluju i pravila u Cloudflare-u. Kad prođe: `dns bez-zastite`, pa `dns primeni`.

## Tajne servera (od 0.13.9)

Spisak, prava i starost svih tajni (vrednosti se ne ispisuju): `sudo bash instaliraj.sh tajne`. Promena jednom komandom, uz proveru i vraćanje stare ako nova ne radi:

| | |
|---|---|
| `sudo bash instaliraj.sh nov-cloudflare-token` | nov Cloudflare token (pa obriši stari u Cloudflare-u) |
| `sudo bash instaliraj.sh nova-lozinka-kopija` | nova lozinka kopija; stara se čuva 35 dana |
| `sudo bash instaliraj.sh nov-kljuc-upravljanja` | nov ključ za stranicu za upravljanje |
| `sudo bash instaliraj.sh kopija-r2` | nov R2 ključ |

Šta mora da bude u menadžeru lozinki, koja prava da imaju ključevi i šta raditi kad tajna procuri ili se izgubi: `TAJNE.md`.

## Cloudflare kao kod (OpenTofu, od 0.13.11)

DNS zapisi oba domena su zapisani u kodu (`infra/cloudflare`), a ne samo ručno u Cloudflare-u. Jedna komanda pokaže razliku između koda i Cloudflare-a, druga je ispravi:

```
sudo bash instaliraj.sh dns            # plan: šta bi se promenilo (ništa ne menja)
sudo bash instaliraj.sh dns primeni    # isti plan, pa primena posle „d“
```

| Zapis | Vrednost | Oblak |
|---|---|---|
| `mobaweb.net` | A, adresa ovog servera | siv |
| `www.mobaweb.net` | CNAME na `mobaweb.net` | siv |
| `mobaweb.rs` | A, adresa ovog servera | siv |
| `*.mobaweb.rs` | A, adresa ovog servera | siv (narandžast samo uz `dns zastita`) |

- **Prvi put** skripta instalira OpenTofu (proverena verzija, otisak se proverava), pronađe postojeće zapise i **uveze** ih, umesto da ih pravi ponovo. Plan tada kaže „4 postojećih zapisa se samo uvozi“ i, ako zapisi nemaju oznaku, dodaje im komentar „Moba (OpenTofu)“. Ništa se ne briše.
- **Ostali zapisi** (npr. MX ili TXT za mejl) nisu u kodu i OpenTofu ih ne dira.
- **Ako neko ručno promeni zapis** (adresu ili oblak), `dns` to pokaže, a `dns primeni` vrati kako piše u kodu.
- **Token** je isti koji Caddy već ima (Zone: Read, DNS: Edit); nova prava ne trebaju i nijedna tajna nije u kodu.
- **Stanje** (koji zapis u Cloudflare-u odgovara kom delu koda) je u `/var/lib/moba-infra`. Ako se izgubi (npr. nov server), sledeći `dns` ga sam vrati uvozom.
- **Samo glavni server** menja DNS: ako `mobaweb.net` pokazuje na drugu adresu, komanda odbija rad (zaštita za probu prelaska). Pri prelasku DNS prebacuje `prelazak-zavrsi`, a posle toga `dns` na novom serveru više nema razlike.
- **CAA** (preporuka): `sudo bash instaliraj.sh dns caa`, pa `dns primeni`. Tada sertifikate za `mobaweb.net` i `mobaweb.rs` smeju da izdaju samo Let's Encrypt i ZeroSSL (koje Caddy koristi), a ne bilo koji izdavač. Sopstveni domeni korisnika nisu pogođeni. Isključenje: `dns bez-caa`.
- **Zaštita za vreme napada:** `dns zastita` / `dns bez-zastite` (odeljak „Ograničenja opterećenja“). Pre prve upotrebe proveri u Cloudflare-u za `mobaweb.rs`: SSL/TLS → Overview → **Full (strict)**. Sa „Flexible“ sajtovi bi upali u petlju preusmeravanja.

Šta nije u kodu i zašto: R2 bucket (pravi se jednom, a upravljanje njime traži širi token na serveru; brisanje starih kopija radi noćna kopija) i podešavanja zone (traže dodatna prava tokena). Kad zatreba, dodaju se u isti folder.

## Prelazak na novi server (kad ovaj otkaže)

Jedna komanda na novom, praznom serveru (Debian 12):

```
apt-get update && apt-get install -y unzip
cd /root && rm -rf mobaweb-server && unzip -q mobaweb-server.zip
cd mobaweb-server && bash instaliraj.sh prelazak
```

Pita za R2 i lozinku kopija, preuzme poslednju dnevnu i nedeljnu kopiju i proveri ih, instalira sve kao obično, a podatke kapije vrati iz kopija. Na kraju, uz tvoju potvrdu, prebaci A zapise u Cloudflare-u sa starog servera na novi. Dok to ne potvrdiš, korisnici ništa ne primete, pa je ista komanda i proba (odgovori „N“ na pitanje o DNS-u, pa obriši privremeni server). Detalji, šta se gubi i koliko traje: `STA-KAD.md`.

**Drži van servera (menadžer lozinki):** Cloudflare token, R2 podatke (Account ID, bucket, Access Key ID, Secret Access Key) i lozinku kopija. Bez njih prelazak nije moguć.

## Pristup serveru

Prijava na server ide samo SSH ključem; prijava lozinkom je isključena (`/etc/ssh/sshd_config.d/00-moba-samo-kljuc.conf`). Privatni ključ je na tvom računaru u `C:\Users\janja\.ssh\id_ed25519`, sa rezervnom kopijom van računara.

- **Novi uređaj:** na njemu napravi svoj ključ (`ssh-keygen -t ed25519`) i dodaj njegov javni ključ u `/root/.ssh/authorized_keys` sa uređaja koji već ima pristup.
- **Izgubljen ključ:** prijavi se preko konzole u kontrolnom panelu provajdera i dodaj novi javni ključ u isti fajl.
- **Firewall** (`ufw status verbose`): otvoreni su samo SSH (22), 80 i 443 (443 i preko UDP-a, za HTTP/3). Kapija na portu 8080 sluša samo lokalno. Instalacija ga uključuje sama (od 0.10.38); na serveru koji ga nema: `sudo bash instaliraj.sh firewall` (prvo doda pravilo za port na kom SSH stvarno radi, pa tek onda uključi, da veza ne pukne).

## Nalozi korisnika na sajtu (od 0.12.0)

Korisnik u Mobi otvori nalog (mejl i lozinka) i posle vidi stanje sajta i statistiku na `https://mobaweb.net/nalog/` sa bilo kog uređaja (prijava je gore desno na sajtu o Mobi). Nalog služi samo za pregled.

- Mejlove za potvrdu i novu lozinku kapija šalje preko „Obaveštenja mejlom“ u upravljanju. Dok to nije podešeno, Moba javlja da nalog ne može da se otvori.
- **Pošiljalac** tih mejlova je SMTP nalog iz tog podešavanja i korisnici ga vide. Za to koristi posebnu adresu, ne privatnu. Adresa na koju tebi stižu obaveštenja se ne vidi.
- Podaci su u `/var/lib/moba/nalozi.json` (mejl, otisak lozinke, sajtovi), pa ulaze i u rezervne kopije, šifrovano.
- Kad obrišeš sajt u upravljanju, skida se i sa naloga; nalog bez sajtova se briše.
- **Korisnik sam briše nalog (od 0.13.18)** u Mobi, karticom „Nalog na sajtu kapije“, lozinkom naloga. Kapija tada briše nalog i sve sajtove na njemu, isto kao brisanje u upravljanju, i kad ima plaćeno vreme (novac se ne vraća, to piše u upozorenju). U dnevniku kapije ostaje red „nalog obrisan na zahtev vlasnika (N sajtova)“, bez mejla. Ostaju samo oznake ključeva i jednosmerni otisak mejla, pa isti mejl posle toga stiže kao nalog na čekanju.

### Održavanje servera (od 0.13.27)

U upravljanju, na „Pregledu“, kartica „Održavanje servera“: izaberi procenu trajanja (15 minuta do 1 dan, ili tačno vreme završetka), po želji napiši napomenu za posetioce i klikni „Uključi održavanje“. Od tada:
- svi sajtovi na kapiji (poddomeni, sopstveni domeni, `/s/…`, linkovi za pregled) pokazuju stranicu „Održavanje servera u toku“ sa očekivanim vremenom povratka (po beogradskom vremenu) i napomenom, na srpskom i engleskom; odgovor je 503 sa `Retry-After`, pa pretraživači ne brišu sajtove iz rezultata;
- forme, rezervacije i porudžbine na sajtovima odgovaraju „server je na održavanju“;
- upravljanje, `mobaweb.net/nalog`, objave i veze sa Mobama rade normalno; vlasnici u Mobi (kartica „Tvoj sajt“) vide da je kapija na održavanju i do kada;
- na vrhu upravljanja stoji žuta traka sa dugmetom „Isključi održavanje“.

Održavanje se **ne isključuje samo**: kad prođe procenjeno vreme, stranica kaže da traje duže od očekivanog. Nova procena (isto dugme, sada „Promeni procenu“) menja kraj, a početak ostaje. Stanje je u `/var/lib/moba/odrzavanje.json`, pa ostaje i posle ponovnog pokretanja kapije. Uključivanje i isključivanje se beleže u dnevnik upravljanja.

Napomena: spoljni nadzor (UptimeRobot) za to vreme javlja da sajtovi ne rade; to je očekivano.

### Spisak obrisanih (od 0.13.26)

Kad korisnik obriše nalog ili ti obrišeš sajt, kapija to zapiše u `/var/lib/moba/obrisano.json`: samo oznaku sajta, a za nalog jednosmerni otisak mejla (adresa se iz njega ne čita), i vreme. Odmah posle toga server šalje taj spisak, šifrovan lozinkom kopija, u R2 kao `obrisano.mobakapija` (`moba-obrisano.path` → `moba-kopija obrisano`), a i svake noći uz kopiju.

Zašto: ako se kapija ikad vrati iz kopije napravljene pre nekog brisanja, obrisani nalog bi se vratio. Pri obnovi (`moba gateway-restore`, i pri prelasku na novi server) spisak se zato ne vraća na stariji: spajaju se spisak sa servera, onaj iz kopije i najnoviji iz oblaka, a kapija pri pokretanju ponovo briše sve što je na spisku. Ono što je posle brisanja ponovo otvoreno (isti mejl kao nov nalog, isti sajt ponovo objavljen) ostaje. U dnevniku kapije tada stoji „spisak obrisanih: ponovo obrisano naloga N, sajtova M“.

Ručna obnova na istom serveru: isto kao do sada; spisak sa servera ostaje. Ručna obnova na drugom serveru: preuzmi i `obrisano.mobakapija` iz R2 i dodaj `-obrisano obrisano.mobakapija` komandi `moba gateway-restore` (prelazak to radi sam).

### Kartica „Nalozi“ u upravljanju (od 0.13.25)

Spisak svih naloga na sajtu kapije, i onih čiji sajt još nije objavljen: mejl, da li je potvrđen, način prijave (lozinka, Google, GitHub), na koliko uređaja je prijavljen, kad je otvoren i kad se poslednji put prijavio na mobaweb.net, i sajtovi naloga sa stanjem (Aktivan, Probni, Ističe, Ugašen, Čeka odobrenje) ili „nije objavljen“. Pretraga po mejlu ili adresi sajta. Kartica samo prikazuje: nalog briše vlasnik u Mobi, a brisanje sajta u kartici „Sajtovi“ briše i nalog bez sajtova. Lozinke se ne prikazuju (kapija ih i ne zna, čuva samo otisak).

### Prijava preko Google-a i GitHub-a (od 0.13.19)

Korisnik može da otvori nalog i da se prijavljuje jednim klikom, preko Google ili GitHub naloga. Mejl i lozinka ostaju kao druga mogućnost. Kapija od servisa traži samo mejl i prihvata samo mejl koji je servis potvrdio, pa mejl za potvrdu ne treba. Isti mejl sa lozinkom i preko Google-a je jedan nalog.

Dugmad se pokazuju tek kad upišeš ključeve. Jednom, oko 15 minuta:

**Google**
1. Otvori [console.cloud.google.com](https://console.cloud.google.com), napravi projekat „Moba“.
2. „Google Auth Platform“ (ranije „OAuth consent screen“): naziv aplikacije „Moba“, mejl za podršku (posebna adresa, ne privatna), logo po želji, početna strana `https://mobaweb.net`, politika privatnosti `https://mobaweb.net/privatnost.html`, ovlašćeni domen `mobaweb.net`. Publika: „External“. Kad je sve upisano, objavi aplikaciju („Publish app“ / „In production“), inače mogu da se prijave samo test korisnici.
3. „Clients“ → „Create client“ → „Web application“. U „Authorized redirect URIs“ upiši `https://mobaweb.net/nalog/oauth/cb/google` (tačna adresa piše i u upravljanju). Sačuvaj, pa kopiraj Client ID i Client secret.

Kapija traži samo `openid` i `email`. To nisu osetljiva ovlašćenja, pa Google za njih ne traži posebnu proveru aplikacije. Ako želiš da se na ekranu za prijavu vide naziv i logo, Google može da zatraži potvrdu brenda (domen i politika privatnosti).

**GitHub**
1. github.com → Settings → Developer settings → OAuth Apps → New OAuth App.
2. Naziv „Moba“, Homepage URL `https://mobaweb.net`, Authorization callback URL `https://mobaweb.net/nalog/oauth/cb/github`. Register application.
3. „Generate a new client secret“, pa kopiraj Client ID i tajnu (tajna se vidi samo tada).

**Na kapiji:** upravljanje → Pravila → „Prijava preko Google-a i GitHub-a“: upiši ID i tajnu i sačuvaj. Tajne ostaju u `/var/lib/moba/oauth.json` (600) i ne ulaze u rezervne kopije; posle selidbe na nov server upisuješ ih ponovo (vidi TAJNE.md). Kvačica „isključi“ briše ključeve za taj servis i dugme nestaje.

- **Kako radi:** Moba traži od kapije jednokratni link (potpisan ključem sajta, važi 10 minuta) i otvara ga u pregledaču. Posle prijave kod servisa kapija veže sajt za taj mejl i odmah ga potvrđuje. Prijava je vezana za pregledač kolačićem i zaštićena PKCE-om, pa tuđ odgovor servisa ne može da poveže sajt.
- **Na sajtu:** stranica prijave `mobaweb.net/nalog/` ima dugmad „Prijavi se preko Google-a“ i „Prijavi se preko GitHub-a“. Nalog se i dalje otvara samo iz Mobe.
- **GitHub:** važi glavni mejl naloga, samo ako je na GitHub-u potvrđen.
- **Ako ne radi:** kad servis odbije ključeve (najčešće pogrešno kopirana tajna), u kartici u upravljanju piše „Poslednja greška“ sa uzrokom. Napravi novu tajnu kod servisa, upiši je i sačuvaj; greška tada nestaje. Posetilac u međuvremenu vidi da prijava preko tog servisa trenutno ne radi i da se prijavi mejlom i lozinkom.
- **Prijava bez naloga:** ko na sajtu klikne „Prijavi se preko Google-a“ a nema nalog, dobija stranicu „Za ovaj mejl još nema naloga“ sa koracima i dugmetom „Preuzmi Mobu“. Ništa se ne čuva.
- **Nalog bez lozinke:** ko je nalog otvorio preko Google-a ili GitHub-a nema lozinku. Može da je doda u Mobi ili preko „Zaboravljene lozinke“. Brisanje takvog naloga potvrđuje prijavom preko istog servisa (važi 10 minuta), pa tek onda „Obriši nalog zauvek“.
- **Probni period:** i dalje jedan po mejlu. Gmail adrese se za to računaju bez tačaka i bez dela posle „+“.

### Nalog obavezan (od 0.13.15)

Posle nadogradnje kapija traži nalog sa potvrđenim mejlom pre **objave i izbora imena**. U Mobi je to prvi korak na početnoj; bez naloga korisnik i dalje priprema i pregleda sajt na svom računaru.

- **Probni period** počinje prvom objavom posle potvrde. Jedan probni sajt po mejlu: drugi sajt na istom mejlu, ili isti mejl posle brisanja naloga, stiže ti kao nalog na čekanju.
- **Sajtovi koji već postoje** objavljuju bez naloga još 30 dana od nadogradnje, a vlasnik u panelu vidi do kada. Posle toga objava čeka nalog; sajt radi i dalje.
- **Mejl mora da radi** („Obaveštenja mejlom“ u upravljanju), inače niko ne može da potvrdi nalog.
- **Isključivanje:** upravljanje → Pravila → „Nalog obavezan pre objave“. Tada je kao pre 0.13.15.
- Sa jedne adrese najviše 10 novih naloga za 10 minuta (zaštita od slanja mejlova na tuđe adrese).

## Prijava u dva koraka

U upravljanju, pod „Bezbednost“, klikni „Uključi“, skeniraj kod aplikacijom na telefonu (Google Authenticator, Aegis, Microsoft Authenticator) i potvrdi kodom. Od tada se uz ključ traži i kod sa telefona.

- **Rezervni kodovi.** Pri uključivanju dobijaš deset kodova. Svaki važi jednom i zamenjuje kod sa telefona. Odštampaj ih.
- **Izgubljen telefon i rezervni kodovi.** Prijavi se na server i isključi drugi korak:

```
rm /var/lib/moba/admin-2fa.json
systemctl restart moba-gateway
```

- **Prijava traje** najduže 12 sati, a bez aktivnosti 60 minuta. Posle ponovnog pokretanja kapije prijavljuješ se ponovo.
- **Pogrešan kod** osam puta za 15 minuta zaključava prijavu na 15 minuta.
- **Dnevnik** svih radnji u upravljanju je na istoj stranici i u `/var/lib/moba/admin-log.jsonl`.

## Nadogradnja i vraćanje

Nadogradnja prvo proveri ceo paket (potpis, otisak svakog fajla iz `SHA256SUMS.txt` i da novi program može da se pokrene) i tek onda menja bilo šta. Prethodni program čuva kao `/usr/local/bin/moba.prethodna`, a prethodni sajt kao `/var/www/mobaweb.prethodni`. Posle zamene proverava da kapija odgovara, da je pokreće novi program, da njegove funkcije rade na ovom serveru (`moba selftest -brzo`, u privremenom folderu, kao korisnik `nobody`) i da prava kapija odgovara kroz Caddy sa pravim sertifikatima (`moba gateway-smoke`; samo čita). Ako bilo šta ne prođe, sama vraća prethodni program, njegov servis i prethodni sajt (sa otiscima) i ispisuje poruke o grešci. Dopune Caddy-ja (stranica 404, HSTS, domeni) svaka za sebe proveravaju podešavanje i vraćaju se ako Caddy ne prihvati izmenu. Ako je vraćen stariji program, noćna kopija se pravi njegovim načinom (`.tar.gz.enc`) dok ponovo ne prođe nadogradnja. Ručno vraćanje:

```
cp -p /usr/local/bin/moba.prethodna /usr/local/bin/moba
systemctl restart moba-gateway
```

Iste provere ručno, kad god zatreba:

```
sudo moba gateway-smoke -main mobaweb.net -sites mobaweb.rs
cd /tmp && moba selftest -brzo
```

U nuždi proveru preskače `MOBA_BEZ_PROVERE=1 sudo -E moba-paket nadogradi FOLDER` (vraća se samo ako kapija uopšte ne odgovara).

## Caddy: proverena verzija

Od 0.29.2 Caddy dolazi u potpisanom serverskom paketu (`caddy/caddy-linux-amd64`), napravljen pri izdanju iz `caddy/` u kodu (`napravi.sh`), tačno od proverenih verzija; isti kod i isti Go daju isti program, bajt po bajt. Instalacija i `caddy-program` uzimaju taj program, a sa caddyserver.com preuzimaju samo ako ga u paketu nema (caddyserver.com ne nudi zadatu verziju, pa se preuzme ono što daje). U oba slučaja se pre postavljanja iz samog programa (`caddy build-info`) proveri da je napravljen od jedne od proverenih verzija (u `instaliraj.sh`: Caddy v2.11.9, Cloudflare modul v0.2.4), sa otiscima izvornog koda kao u Go-ovoj bazi otisaka. Drugačiji program se ne postavlja; kad izađe novi Caddy, ulazi tek sa novim paketom Mobe. Otisak postavljenog programa je u `/etc/moba/caddy.sha256`, a `moba-provera` kaže da li je Caddy proverena verzija.

Zamena postojećeg Caddy-ja proverenom verzijom (npr. na serveru instaliranom pre 0.10.38):

```
sudo bash instaliraj.sh caddy-program
```

Novi program prvo prođe proveru i proveru podešavanja (`caddy validate`), stari se čuva kao `/usr/local/bin/caddy.prethodni`, a ako posle zamene HTTPS ne odgovara, stari se sam vraća. Ako preuzimanje ili provera ne uspe, ništa se ne menja.

## Ako nešto ne radi

Prvo pogledaj šta kaže Caddy: `journalctl -u moba-caddy -n 60 --no-pager`

| Poruka ili pojava | Uzrok i rešenje |
|---|---|
| U logu `Invalid access token` ili `403` | Token je pogrešno nalepljen ili mu IP filter ne dozvoljava ovaj server (Korak 1, tačka 3). Ispravi, pa pokreni `bash instaliraj.sh` i izaberi upis novog tokena. |
| U logu `expected 1 zone, got 0` ili slično o zoni | Tokenu fali dozvola **Zone → Zone → Read**. Dodaj je u Cloudflare-u (Edit token), pa `systemctl restart moba-caddy`. |
| U logu `timed out waiting for record to fully propagate` | DNS provera kasni. Sačekaj pet minuta, pa `systemctl restart moba-caddy`. |
| Skripta kaže „HTTPS još ne odgovara“, a u logu nema greške | Sertifikat još stiže. Sačekaj minut-dva i otvori `https://mobaweb.net/_moba/admin`. |
| Pretraživač ne nalazi `mobaweb.net` ili `mobaweb.rs` | DNS se još nije raširio ili A zapisi nemaju novu adresu. Proveri Korak 1. |
| Sajt radi, a Moba na računaru piše „Nije povezano“ | U panelu je ostala stara adresa kapije: „Napredno“ → „Vrati podrazumevanu kapiju“. |
| `kapija: NE RADI` | `journalctl -u moba-gateway -n 30 --no-pager` i pošalji mi ispis. |
| Skripta stane na „portove 80 ili 443 već drži drugi program“ | Na serveru već radi neki web server (npr. `apache2` ili `nginx` iz početne slike). Pošalji mi ispis koji skripta prikaže. |

Ako zapne, pošalji mi poslednjih 40 redova: `journalctl -u moba-caddy -n 40 --no-pager`. U tom ispisu nema tokena.

## Osnovna zaštita servera

Ovo nije deo instalacije, ali uradi u prvih par dana:

1. **Jaka root lozinka**, različita od svih ostalih: `passwd`
2. **Automatske bezbednosne zakrpe:**
   ```
   apt-get install -y unattended-upgrades
   dpkg-reconfigure -plow unattended-upgrades
   ```
3. **Zaštita od pogađanja lozinke:** `apt-get install -y fail2ban`
4. Prijava SSH ključem umesto lozinkom: urađeno (vidi „SSH prijava samo ključem“ niže).

## Gde je šta na serveru

| Putanja | Sadržaj |
|---|---|
| `/usr/local/bin/moba` | program kapije |
| `/usr/local/bin/caddy` | Caddy sa Cloudflare modulom |
| `/etc/moba/Caddyfile` | podešavanje domena i HTTPS-a |
| `/etc/moba/cloudflare.env` | Cloudflare token (čita ga samo Caddy) |
| `/var/www/mobaweb` | sajt mobaweb.net |
| `/etc/moba/glavni-domen` | glavni domen kapije (mobaweb.net) |
| `/var/lib/moba` | podaci kapije |
| `/var/lib/caddy` | sertifikati |
| `/etc/systemd/system/moba-*.service` | servisi |
| `/usr/local/bin/moba-nadzor` | dnevni nadzor (mejl kad provera nađe problem) |
| `/usr/local/bin/moba-paket`, `/etc/moba/paket.pub` | provera potpisa paketa i ključ izdavača |
| `/etc/moba/caddy.verzije` | proverene verzije Caddy-ja |

## Provera servera jednom komandom

```
sudo moba-provera
```

Proverava instalaciju (servisi, sertifikati, DNS, firewall, SSH, rezervne kopije, disk, dnevnik) i sve funkcije kapije na privremenoj kapiji koja se posle briše. Prava kapija i nalozi se ne diraju. Na kraju piše koliko je stavki u redu, koliko upozorenja i koliko problema; uz svaki problem stoji šta da se proveri.

- `sudo moba-provera --brzo` preskače funkcije (samo instalacija, par sekundi).
- `sudo moba-provera -v` uz funkcije prikazuje i dnevnik, ako nešto ne prođe.

Dobro je pokrenuti je posle svake nadogradnje.

### Dnevni nadzor (od 0.10.37)

Svakog jutra (oko 6:40) tajmer `moba-nadzor.timer` pokrene `moba-provera --brzo`. Mejl operateru stiže:

- kad provera nađe problem (✗): svakog dana dok se ne popravi,
- kad se pojavi novo upozorenje (!), npr. nov SSH ključ ili nova prijava sa nepoznate adrese: jednom,
- kad se posle problema sve popravi: jednom („opet u redu“).

Mejl ide preko podešavanja iz Upravljanja kapijom → „Obaveštenja mejlom“ (uključi „Šalji mi mejl“ i upiši nalog). Ručno: `sudo moba-nadzor`. Da li je slanje podešeno: `sudo moba gateway-notify -check`. Prvo pokretanje pošalje sva trenutna upozorenja, posle samo nova.

Dnevni nadzor ne može da javi kad je ceo server ugašen. Za to: besplatan spoljni nadzor (npr. UptimeRobot) koji na 5 minuta proverava `https://mobaweb.net/_moba/api/public`.

**Zdravlje kapije za spoljni nadzor (od 0.28.0).** `https://mobaweb.net/_moba/zdravlje` odgovara samo `ok`, ili `problem` sa greškom 503. Problem je:
- disk skoro pun (manje od 15% slobodno; objave se odbijaju tek kasnije);
- sertifikat glavnog domena ističe za manje od 7 dana;
- noćna kopija nije uspela, nije stigla u oblak ili je starija od 30 sati.

Razlog se javno ne vidi; piše u upravljanju, na kartici Zdravlje (red „Sertifikat glavnog domena“ i ostali).

U UptimeRobot-u, jednom: **+ New monitor** → tip **Keyword** → URL `https://mobaweb.net/_moba/zdravlje` → Keyword `ok`, „Alert when keyword **not exists**“ → interval 5 minuta → obaveštenja kao za postojeći monitor → **Create**. Tako za 5 minuta saznaš ono što bi jutarnja provera javila tek sutradan. Postojeći monitor (`/_moba/api/public`) ostaje: on javlja kad server uopšte ne odgovara.

### Proba opterećenja preko interneta (od 0.11.1)

Sa druge mašine (npr. virtuelne kod kuće), samo za svoj sajt:

```
/opt/mobaweb-server/bin/moba loadtest -site https://ime.mobaweb.rs
```

Na Windowsu isto radi `Moba.exe loadtest -site https://ime.mobaweb.rs` u komandnoj liniji. Proba traje oko 20 sekundi: po 5 sekundi 10, 50 i 100 posetilaca odjednom, a u isto vreme meri koliko brzo odgovara sama kapija (`mobaweb.net`). Posete se ne broje u statistici sajta. „Zauzeto (503)“ nije greška: sajt prima najviše 48 zahteva odjednom, ostali posle kratkog čekanja dobiju „pokušaj ponovo“. Greške i spora kapija se označe sa ✗. Male stranice idu sa računara vlasnika, pa i on mora biti uključen; veće fajlove dodaj sa `-paths /,/slika.jpg`.

### Opterećenje (od 0.10.37)

Kapija prima najviše 3 objave odjednom (2 sa iste adrese), a jedan sajt najviše 48 istovremenih zahteva; preko toga dobija se „pokušaj ponovo“ (503), a ostali sajtovi rade normalno. Fajlovi se šalju direktno sa diska, pa veliki fajlovi i mnogo posetilaca ne troše memoriju.

## SSH prijava samo ključem

Kad se root prijavljuje ključem, prijava lozinkom preko SSH-a je samo dodatna meta za pogađanje. Isključuje se jednom komandom, **dok si prijavljen ključem**:

```
sudo bash instaliraj.sh samo-kljuc
```

Komanda pre bilo kakve izmene proveri: da root ima bar jedan ispravan ključ (ispiše ih sa otiskom da potvrdiš da su tvoji), da je ova prijava ključem (ako je lozinkom, odbije) i da sshd prihvata novo podešavanje. Posle potvrde (`da`) upiše `/etc/ssh/sshd_config.d/00-moba-samo-kljuc.conf` (lozinka i „keyboard-interactive“ isključeni, root samo ključem) i ponovo učita SSH. Postojeće veze ostaju otvorene.

Zatim:

1. **Ne zatvaraj** prozor u kom si pokrenuo komandu.
2. Otvori **nov** terminal i prijavi se kao i obično (`ssh root@144.91.84.65`).
3. Radi → gotovo; `sudo moba-provera --brzo` pokazuje „SSH: prijava lozinkom isključena“.
4. Ne radi → u starom prozoru: `sudo bash instaliraj.sh lozinka-ponovo` (vraća sve kako je bilo).

Rezervni ulaz ostaje konzola (VNC) u Contabo panelu: ona nije SSH i prima root lozinku, zato je čuvaj (i promeni je ako je stara: `passwd`). Ako izgubiš ključ (nov računar), uđi preko te konzole, dodaj nov ključ u `/root/.ssh/authorized_keys` ili privremeno pokreni `lozinka-ponovo`.

## Bezbednost servera (deo `sudo moba-provera`)

Od 0.10.33 `sudo moba-provera` ima i deo „Bezbednost servera“, umesto ručnog pregleda posle sumnje na neovlašćen pristup:

- **Sajt, Moba.exe za preuzimanje i program kapije**: otisak (sha256) svakog fajla se poredi sa otiskom iz paketa, zapisanim pri instalaciji (`/etc/moba/sajt.sha256`, `/etc/moba/preuzimanje.sha256`, `/etc/moba/program.sha256`). Izmenjen, nestao ili dodat fajl bilo gde na sajtu je greška, kao i svaki drugi fajl u tajnom folderu za preuzimanje. Izmena se ne „prihvata“: ispravan fajl vraćaš iz paketa (`sudo bash instaliraj.sh sajt` ili `program`). Instalacija pre postavljanja proverava i sam paket (`SHA256SUMS.txt`); to otkriva oštećen paket, a izmene posle instalacije otkriva provera.
- **Ključevi za SSH** (`authorized_keys` kod svih korisnika), **korisnici koji mogu da se prijave** (uid 0 ili od 1000, sa ljuskom), **ko ima sudo**: svaka promena je greška (✗).
- **Cron i systemd tajmeri**, **programi koji slušaju na portovima** (i posebno: spolja dostupno nešto osim sshd, caddy i moba), **SSH prijave sa novih adresa** i **prijave preko konzole** (tty, npr. VNC u Contabo panelu; iz dnevnika sistema, 60 dana), **restart servera**: upozorenje (!).

Prva provera zapiše stanje u `/var/lib/moba-provera` (samo root) i ispiše ga da ga pregledaš (ključevi sa otiskom i imenom, korisnici, adrese SSH prijava). Sledeće provere porede sa njim. Promena ostaje prijavljena dok je ne prihvatiš, kad proveriš da je tvoja (novi ključ, restart koji si uradio, nova adresa):

```
sudo moba-provera --prihvati
```

Nadogradnja sama prihvata samo svoje izmene (cron i tajmeri `moba*`, portovi kapije i Caddy-ja), pa posle nje nema lažnih upozorenja.

## Sajt u izradi (vidiš ga samo ti)

Dok projekat nije spreman, glavni sajt https://mobaweb.net/ može da bude skriven: svi ostali vide samo stranicu „Uskoro“ (sa oznakom da je pretraživači ne indeksiraju), a ti vidiš pravi sajt.

```
sudo bash instaliraj.sh u-izradi
```

Komanda ispiše tajni link oblika `https://mobaweb.net/_pregled/…`. Otvori ga **jednom u svakom svom pregledaču** (računar, telefon): pregledač dobije kolačić i godinu dana vidi pravi sajt. Link ne šalji nikome i ne kopiraj ga u ćaskanje; ako ti zatreba ponovo, ista komanda ga ponovo ispiše. Odjava pregledača: `https://mobaweb.rs/_pregled/odjava`.

Šta i dalje radi za sve, bez promene: kapija (`/_moba/…`, Moba se povezuje i objavljuje), sajtovi korisnika (`ime.mobaweb.rs`, `/s/…`, sopstveni domeni), preuzimanje nove Mobe iz panela i stranica za upravljanje kapijom.

Kad sajt bude spreman za sve:

```
sudo bash instaliraj.sh javno
```

Ključ je u `/etc/moba/cloudflare.env` (`MOBA_PREGLED`, čita ga samo root i Caddy pri pokretanju). Nov ključ (npr. ako je link procureo): obriši taj red i ponovo pokreni `u-izradi`, pa otvori novi link (stari prestaje da važi). `sudo moba-provera` pokazuje da li je sajt u izradi.

## Sopstveni domeni korisnika

Da bi korisnici mogli da povežu svoj domen (npr. www.mojafirma.rs), u Cloudflare-u za mobaweb.rs dodaj jedan zapis:

- Type `A`, Name `domeni`, IPv4 adresa servera (144.91.84.65), Proxy status **DNS only** (sivi oblak).

Mora biti sivi oblak, jer Cloudflare ne propušta tuđe domene preko svog proxy-ja. Caddy se za sopstvene domene podešava sam pri nadogradnji (ili `sudo bash instaliraj.sh caddy`). `sudo moba-provera` proverava oba.

