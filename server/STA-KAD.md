# Šta kad… (putanje otkaza)

Za svaki otkaz: šta se dešava, šta vide korisnici, šta radiš ti, koliko traje dok ne proradi (RTO) i koliko podataka može da se izgubi (RPO).

Važi od Mobe 0.13.8. Vremena su procena za jednog operatera i server kakav je sada (jedan VPS, Cloudflare, R2).

## Ukratko

| Otkaz | Korisnici vide | Tvoj posao | RTO | RPO |
|---|---|---|---|---|
| Ugašen računar vlasnika sajta | ništa, sajt radi iz kopije na kapiji | ništa | 0 | 0 |
| Pao program kapije ili Caddy | par sekundi greške | ništa (systemd ga podiže) | sekunde | 0 |
| Loša nadogradnja | ništa ili kratak prekid | ništa (vraća se sama) | 1 min | 0 |
| Nagli saobraćaj ili napad na jedan sajt | posetioci tog sajta ponekad „pokušaj ponovo“ | ništa (kapija ograničava sama) | – | 0 |
| Pun disk | nove objave se odbijaju, sajtovi rade | očisti ili povećaj disk | do 1 h | 0 |
| R2 ne radi | ništa | ništa, prati nadzor | – | 0 (lokalne kopije rade) |
| Cloudflare ne radi | ništa ne radi | čekaš | koliko traje kod njih | 0 |
| **Server ne odgovara ili je izgubljen** | ništa ne radi | **prelazak na novi server** | **≈ 1 h** | **do 24 h podataka** |
| Server provaljen | zavisi | prelazak + nove tajne | ≈ 2 h | do 24 h |

## Kako saznaješ da nešto ne radi

- **Spoljni nadzor (UptimeRobot):** proverava `https://mobaweb.net/_moba/api/public` svakih 5 minuta. Jedini javlja i kad je ceo server ugašen. Drugi monitor (od 0.28.0) proverava `https://mobaweb.net/_moba/zdravlje` (reč `ok`): javlja disk skoro pun, sertifikat pred istekom i neuspelu ili staru kopiju. Razlog piše u upravljanju → Zdravlje.
- **Dnevni nadzor na serveru** (`moba-nadzor`, svako jutro, i mejlom): disk, sertifikati, kopije (i da li je ova kopija iz oblaka glavna), firewall, nepoznate promene.
- **Mesečna proba oporavka** (`moba-proba-kopije`): poslednja nedeljna kopija iz oblaka se otvori i proveri.
- **Upravljanje → Pregled → „Zdravlje servera“** (od 0.13.29): sve ovo na jednom mestu, uz disk, odbijene posete i verziju; zelena, žuta ili crvena tačka po stavci. Podaci sa servera stižu jednom dnevno (dnevni nadzor) i odmah posle nadogradnje.

## Ugašen računar vlasnika sajta

- **Šta se dešava:** kapija daje sajt iz svoje kopije (poslednja objava). Poruke sa formi čekaju šifrovane u sanduku na kapiji. Odobreni sajtovi imaju i kopije kod komšija.
- **Korisnici vide:** sajt radi normalno. Vlasnik dobija poruke kad upali Mobu.
- **Ti:** ništa.

## Pao program kapije ili Caddy

- **Šta se dešava:** systemd ih ponovo pokreće za 3 sekunde (`Restart=always`).
- **Ako se ponavlja:** `journalctl -u moba-gateway -n 50` ili `journalctl -u moba-caddy -n 50`, pa javi poruke.

## Loša nadogradnja

`moba-paket nadogradi` posle nadogradnje proveri da li kapija radi, a od 0.13.29 i više: da li kapiju pokreće novi program, da li njegove funkcije rade na ovom serveru (`moba selftest -brzo`: objava, prikaz, istorija, forma, rezervacija i nalog, u privremenom folderu, pravu kapiju ne dira) i da li prava kapija odgovara spolja kroz Caddy sa pravim sertifikatima (`moba gateway-smoke`: sajt o Mobi, stranica naloga, upravljanje, nepostojeći i stvarni objavljeni sajtovi). Ako bilo šta od toga ne prođe, sama vraća prethodni program, sajt i podešavanja, i ispiše zašto. U nuždi (npr. ispravka koja mora odmah, a provera pada zbog nečeg drugog) proveru preskače `MOBA_BEZ_PROVERE=1 sudo -E moba-paket nadogradi FOLDER`. Ručno vraćanje je opisano u UPUTSTVO.md, odeljak „Nadogradnja i vraćanje“.

## Nagli saobraćaj ili napad

- **Šta se dešava:** kapija ograničava posete po adresi posetioca, po sajtu i ukupno (UPUTSTVO.md, „Ograničenja opterećenja“). Višak dobija 429 ili 503 sa „pokušaj ponovo“, a ostali sajtovi, Moba vlasnika, objave i upravljanje rade.
- **Ti:** u upravljanju, na kartici „Bezbednost“, vidiš broj odbijenih poseta. Ako napad traje i usporava server: `sudo bash instaliraj.sh dns zastita`, pa `dns primeni`. Sajtovi tada idu kroz Cloudflare, pa po potrebi u Cloudflare-u za `mobaweb.rs` uključi „Under Attack Mode“. Kad prođe: `dns bez-zastite`, pa `dns primeni`. Bez toga Cloudflare pravila ne deluju, jer su zapisi siv oblak.

## Pun disk

- **Šta se dešava:** kad ostane manje od 512 MB ili 2 % diska, kapija odbija nove objave (507), tebi šalje mejl (najviše jednom dnevno), a vlasnik u Mobi vidi „kapija trenutno nema mesta“. Sajtovi, poruke i upravljanje rade, pa se disk ne napuni do kraja. Dnevni nadzor upozorava ranije, kad je disk 85 % pun.
- **Ti:**
  - `sudo du -sh /var/lib/moba/* /var/backups/moba | sort -h`;
  - stare lokalne kopije se brišu same posle 14 dana; ako treba odmah, obriši najstarije u `/var/backups/moba`;
  - trajno rešenje je veći disk kod Contaba.
- Kad se mesto oslobodi, objave prolaze same (proverava se svakih 10 sekundi); vlasnici samo ponovo kliknu „Objavi“.

## R2 (kopije u oblaku) ne radi

Lokalna kopija na serveru se pravi i dalje. Slanje u oblak pokušava ponovo sledeće noći, a nadzor javlja grešku. Ništa hitno: proveri da li R2 ključ važi i ima li prostora.

## Cloudflare ne radi

DNS za oba domena je kod Cloudflare-a, pa ništa ne radi dok oni ne prorade. Nema šta da se uradi na serveru. Ako bi trajalo danima, rešenje je prenos DNS-a kod drugog provajdera, što je veći posao.

## Server ne odgovara ili je izgubljen (prelazak na novi server)

Kapija je jedina tačka otkaza: kad ona ne radi, ne radi nijedan sajt. Zato je prelazak na novi server pripremljen kao jedna komanda.

**Kad prelaziš:** ako server ne odgovara duže od sat vremena, a Contabo ne javlja da je to kratak prekid, ili odmah ako je server izgubljen (disk, nalog, provala).

**Šta ti treba (čuvaj u menadžeru lozinki, ne na serveru):**

- rezervni Cloudflare API token (DNS Edit i Zone Read za oba domena; `PROBA-PRELASKA.md`, A3);
- R2: Account ID, ime bucket-a i rezervni R2 ključ (Access Key ID i Secret Access Key);
- lozinka rezervnih kopija (`sudo cat /etc/moba/kopija.lozinka` na sadašnjem serveru);
- poslednji `mobaweb-server.zip`.

**Koraci:**

1. Kupi nov VPS (Debian 12), prijavi se kao root i prebaci paket (UPUTSTVO.md, korak 2).
2. Pokreni:
   ```
   apt-get update && apt-get install -y unzip
   cd /root && rm -rf mobaweb-server && unzip -q mobaweb-server.zip
   cd mobaweb-server && bash instaliraj.sh prelazak
   ```
3. Novi server još nema ključ izdavača, pa program prvo traži da prepišeš otisak ključa sa GitHub-a (README, odeljak „Ključ izdavača“, `ca0e 7c0e …`). Zato je dobro da GitHub bude dostupan i kad padne sve ostalo. Program zatim pita za R2 i lozinku kopija, preuzme poslednju dnevnu i nedeljnu kopiju, proveri ih i pokaže datume. Posle potvrde ide obična instalacija (pita i za Cloudflare token). Podaci kapije dolaze iz kopija. Sertifikat stiže preko Cloudflare DNS-a, pa novi server radi i pre nego što se DNS prebaci.
4. Na kraju pokaže sve A zapise koji pokazuju na stari server i pita da li da ih prebaci. Narandžasti ili sivi oblak ostaje kakav je bio, a ostali zapisi (npr. za mejl) se ne diraju. Posle izmena svaki zapis ponovo pročita iz Cloudflare-a (od 0.13.23). Ako neki nije prebačen, ispiše koji, i ovaj server **ne** postaje glavni za kopije; ponovno `sudo bash instaliraj.sh prelazak-zavrsi` nastavlja gde je stalo (stara adresa je zapamćena). Uz kopije se preuzima i najnoviji spisak obrisanih (`obrisano.mobakapija`), pa nalozi i sajtovi obrisani posle poslednje kopije ne oživljavaju (od 0.13.26).
5. Posle prebacivanja ovaj server postaje glavni za kopije u oblaku. Ako se stari server ikad ponovo upali, on više ne šalje kopije, a nadzor na njemu to javlja. Ugasi ga:
   ```
   sudo systemctl disable --now moba-gateway moba-caddy moba-kopija.timer moba-proba-kopije.timer
   ```
6. Na novom serveru ponovo podesi prijavu u dva koraka i „Obaveštenja mejlom“ u upravljanju. Oni se namerno ne čuvaju u oblaku. Ključ za upravljanje je nov: `sudo cat /var/lib/moba/admin.key`. Rezervni tokeni su sada u upotrebi na ovom serveru: napravi nove rezervne i sačuvaj ih u menadžeru lozinki.

**Šta se gubi (RPO):**

- **Podaci** (nalozi, imena, domeni, poruke koje čekaju u sanduku): sve posle poslednje dnevne kopije (03:30), znači najviše jedan dan.
- **Sajtovi odobrenih naloga:** iz nedeljne kopije, u verziji od te nedelje. Moba korisnika pošalje novu verziju čim se poveže na novu kapiju. Sajt koji je uklonjen posle nedeljne kopije se ne vraća.
- **Probni nalozi:** njihovi sajtovi nisu u kopijama (tvoja odluka), pa se vraćaju kad se Moba korisnika poveže.
- **Isto ostaje:** link za preuzimanje Mobe, spoljni nadzor, sertifikati.

**Koliko traje (RTO):** kupovina servera (od par minuta do sat, zavisi od provajdera), instalacija oko 10 minuta, DNS par minuta. Ukupno oko sat vremena.

**Proba (preporuka: jednom u 3 do 6 meseci):** isti koraci na privremenom serveru (npr. kod provajdera koji naplaćuje po satu), ali na pitanje o DNS-u odgovori „N“. Korisnici ništa ne primete, a vidiš da sve radi. Dok se DNS ne prebaci, privremeni server ne šalje kopije u oblak. Posle probe obriši server. Detaljno, korak po korak, sa očekivanim ishodima: `PROBA-PRELASKA.md`.

## Server provaljen

1. Prelazak na novi server (iznad), sa kopijama iz vremena pre provale: `bash instaliraj.sh prelazak 2026-11-15` uzima najnovije kopije do tog dana. Kopije se ne brišu odmah: dnevne se čuvaju 30 dana, nedeljne 4 nedelje.
2. Promeni sve tajne, jer ih je napadač mogao videti:
   - Cloudflare token (napravi nov, stari obriši);
   - R2 ključ;
   - lozinka kopija (nove kopije sa novom lozinkom; stare ostaju sa starom);
   - SMTP lozinka za obaveštenja;
   - SSH ključ.

   Komande i redosled su u `TAJNE.md`.
3. Ako postoji sumnja da je menjan i ključ za potpis paketa, javi: pravi se nov ključ, a server ga prihvata sa `moba-paket novi-kljuc` uz proveru otiska.

## Izgubljena lozinka kopija ili ključ za potpis

- **Lozinka kopija:** postojeće kopije ne mogu da se otvore (spisak svega što mora u menadžer lozinki: `TAJNE.md`). Dok server radi, vidi je sa `sudo cat /etc/moba/kopija.lozinka`. Zato mora da bude i u menadžeru lozinki.
- **Ključ za potpis paketa:** pravi se nov, a server ga prihvata sa `sudo moba-paket novi-kljuc FOLDER` uz poređenje otiska.

## Domeni

`mobaweb.rs` i `mobaweb.net` moraju da se produžavaju na vreme. Ako domen istekne, ništa ne radi, a vraćanje može da traje danima. Uključi automatsko produženje kod registra i podsetnik mesec dana ranije.
