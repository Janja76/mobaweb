# Proba prelaska na drugi server

Ovo je proba za slučaj kad sadašnji server (Contabo) otkaže ili bude izgubljen. Na privremenom serveru se iz kopija u oblaku podigne cela kapija, proveri se da radi, pa se privremeni server obriše. **DNS se ne menja**, pa korisnici i posetioci ništa ne primete, a sadašnji server radi kao i do sada.

Proba odgovara na tri pitanja:

1. Da li tvoje tajne iz menadžera lozinki stvarno otvaraju kopije?
2. Da li se iz kopija u oblaku podiže kapija sa istim nalozima, imenima i sajtovima?
3. Koliko vremena to traje? Cilj je oko sat vremena; tačnu brojku daje tek ova proba.

Predviđeno vreme: 1 do 1,5 sat. Preporuka je da se proba ponavlja jednom u 3 do 6 meseci.

---

## Sve komande redom (podsetnik)

Mesta gde nešto upisuješ su u `< >`. Zagrade ne kucaš, samo vrednost.

**1. Na sadašnjem serveru (Contabo), pre probe**
```
ssh root@<IP_SADAŠNJEG_SERVERA>
sudo bash instaliraj.sh tajne                      # sve ✓
moba gateway-smoke -main mobaweb.net -sites mobaweb.rs   # zapiši broj sajtova
exit
```

**2. Na svom računaru (PowerShell), kad je privremeni server napravljen**
```
cd <FOLDER_GDE_JE_mobaweb-server.zip>
scp mobaweb-server.zip root@<IP_PRIVREMENOG_SERVERA>:/root/
ssh root@<IP_PRIVREMENOG_SERVERA>
```
(ako pita lozinku: `<LOZINKA_ROOT_OD_PROVAJDERA>`; na prvo „Are you sure…“ upiši `yes`)

**3. Na privremenom serveru**
```
apt-get update && apt-get install -y unzip
cd /root && rm -rf mobaweb-server && unzip -q mobaweb-server.zip
cd mobaweb-server && bash instaliraj.sh prelazak
```
Program redom pita:
```
Otisak ključa izdavača:              <ca0e 7c0e 86b1 7a2b fea4 50ce c9b7 0e56>
Account ID:                          <R2_ACCOUNT_ID>
Ime bucket-a [moba-kopije]:          <IME_BUCKET-A>   (ili Enter)
Access Key ID:                       <REZERVNI_R2_ACCESS_KEY_ID>
Secret Access Key:                   <REZERVNI_R2_SECRET>        (ne vidi se)
Lozinka rezervnih kopija:            <LOZINKA_KOPIJA>            (ne vidi se)
Nastaviti instalaciju sa ovim podacima? [d/N]   d   (ako su datumi kopija dobri)
(ako pita za SSH ključeve)           ne
E-mail za obaveštenja o sertifikatu: <TVOJ_MEJL>   (ili Enter)
Cloudflare API token:                <REZERVNI_DNS_TOKEN>        (ne vidi se)
Prebaciti DNS na ovaj server? [d/N]  N   ← obavezno N
```
Posle „DNS nije menjan“, na istom serveru:
```
moba gateway-smoke -main mobaweb.net -sites mobaweb.rs   # isti broj sajtova kao u koraku 1
moba-provera --brzo                                      # ✗ samo za DNS
cat /var/lib/moba/admin.key                              # samo ako radiš korak 4
```

**4. Po želji: upravljanje u pretraživaču (Windows)**
- Notepad kao administrator → `C:\Windows\System32\drivers\etc\hosts` → na kraj dodaj:
  ```
  <IP_PRIVREMENOG_SERVERA> mobaweb.net
  ```
- Otvori `https://mobaweb.net/_moba/admin`, ključ: `<KLJUČ_IZ_admin.key>`; samo gledaj, ništa ne menjaj.
- **Obriši taj red iz `hosts` i sačuvaj.**

**5. Kraj**
```
exit
```
- Kod provajdera: **Delete** privremeni server.
- Na sadašnjem serveru:
  ```
  ssh root@<IP_SADAŠNJEG_SERVERA>
  sudo moba-provera --brzo     # isto kao pre probe
  exit
  ```
- Meni pošalji: vreme od pravljenja servera do „DNS nije menjan“, datume kopija i ispis iz koraka 3 (bez tajni).

---

## A. Pre probe (jednom, mirno)

### A1. Tajne u menadžeru lozinki

Proba radi samo sa onim što je **van servera**. Zato sve uzimaš iz menadžera lozinki, ne sa sadašnjeg servera. Ako nešto od ovoga nemaš, ovo je pravi trenutak da to sredite.

| Šta | Gde se nalazi | Može li se napraviti novo? |
|---|---|---|
| **Lozinka rezervnih kopija** | sadašnji server: `sudo cat /etc/moba/kopija.lozinka` | **Ne.** Bez nje se nijedna kopija ne otvara. |
| **R2: Account ID i ime bucket-a** | Cloudflare → R2 → Overview (Account ID) i ime bucket-a (npr. `moba-kopije`) | Account ID i ime se samo prepišu. |
| **Prijava na Cloudflare** (mejl, lozinka, rezervni kodovi za prijavu u dva koraka) | tvoj nalog | Bez naloga nema ni novih tokena. |
| **Pristup GitHub-u** (stranica repozitorijuma, README, odeljak „Ključ izdavača“) | github.com/Janja76/mobaweb | Otisak ključa: `ca0e 7c0e 86b1 7a2b fea4 50ce c9b7 0e56`. |
| **Poslednji `mobaweb-server.zip`** | tvoj računar | Ista verzija koja je na serveru (vidi se na vrhu upravljanja; ovo uputstvo je provereno za 0.23.0). |

Ceo spisak tajni je u `TAJNE.md`, u odeljku „Šta mora da bude u menadžeru lozinki“.

### A2. Provera na sadašnjem serveru

```
sudo bash instaliraj.sh tajne
```
Sve stavke treba da budu ✓.

U upravljanju (Pregled → „Zdravlje servera“) proveri:
- **Rezervna kopija:** zeleno, „na serveru i u oblaku“, od prethodne noći;
- **Proba oporavka iz kopije:** zeleno.

Ako je nešto žuto ili crveno, prvo to reši. Proba prelaska nema smisla sa kopijom koja ne valja.

### A3. Rezervni tokeni (za probu i za pravi prelazak)

Napravi **posebne, rezervne** tokene, ne iste kao na serveru, i čuvaj ih u menadžeru lozinki. Koristiš ih u probi, pa proba proverava baš njih. Pri pravom prelasku ne gubiš vreme na pravljenje tokena. Odvojeni su od tokena sa servera: ako je server provaljen, njegove tokene obrišeš, a rezervni ostaju čisti jer nikad nisu bili na njemu.

1. **R2 token:** Cloudflare → R2 → Manage API tokens → Create API token.
   - Permissions: **Object Read & Write**.
   - „Apply to specific buckets only“: samo bucket za kopije.
   - Ime: npr. `moba-rezerva-r2`.
   - Sačuvaj **Access Key ID** i **Secret Access Key**; Cloudflare ih pokaže samo jednom.
   - Upis je potreban jer program na početku proverava vezu tako što upiše i obriše jedan probni fajl.
2. **DNS token:** My Profile → API Tokens → Create Token.
   - „Edit zone DNS“ (`Zone · DNS · Edit`), pa „+ Add more“: `Zone · Zone · Read`.
   - Za zone **mobaweb.net** i **mobaweb.rs**.
   - Ime: npr. `moba-rezerva-dns`.
   - Server ga koristi za sertifikate.

Za oba tokena: bez IP ograničenja (adresa budućeg servera se ne zna) i bez roka važenja, jer token koji istekne baš kad zatreba pravi štetu. U menadžer lozinki upiši datum pravljenja; jednom godišnje ih zameni novim (napraviš nove, obrišeš stare).

### A4. Privremeni server

Uzmi server koji se **naplaćuje po satu**, npr. Hetzner Cloud, DigitalOcean ili Vultr. Najmanji je dovoljan: 2 GB RAM i 20 GB diska. Proba košta nekoliko centi.

Contabo se naplaćuje mesečno, pa nije za probu, osim ako baš hoćeš da probaš i njihovu kupovinu.

Pri pravljenju servera:
- **sistem:** Debian 12;
- **prijava:** SSH ključ (isti kao za sadašnji server) ili lozinka koju ti provajder pošalje;
- **zapiši adresu (IP)** novog servera.

**Zapiši vreme početka.** Od tog trenutka meriš koliko traje prelazak.

---

## B. Proba, korak po korak

### B1. Prebaci paket i pokreni prelazak

Sa svog računara (PowerShell ili terminal), umesto `NOVA_IP` upiši adresu privremenog servera:

```
scp mobaweb-server.zip root@NOVA_IP:/root/
ssh root@NOVA_IP
```

Na privremenom serveru:

```
apt-get update && apt-get install -y unzip
cd /root && rm -rf mobaweb-server && unzip -q mobaweb-server.zip
cd mobaweb-server && bash instaliraj.sh prelazak
```

### B2. Pitanja koja dolaze, redom

| Pitanje | Šta odgovaraš |
|---|---|
| Otisak ključa izdavača | prepiši sa GitHub-a: `ca0e 7c0e 86b1 7a2b fea4 50ce c9b7 0e56` (razmaci nisu bitni) |
| Account ID | iz menadžera lozinki |
| Ime bucket-a | iz menadžera lozinki (Enter ako je `moba-kopije`) |
| Access Key ID / Secret Access Key | **rezervni** R2 token iz A3 |
| Lozinka rezervnih kopija | iz menadžera lozinki |
| „Nastaviti instalaciju sa ovim podacima? [d/N]“ | **d**, ako su datumi kopija kakve očekuješ (vidi B3) |
| (nije pitanje) „Prelazak: DNS još pokazuje na stari server; prebacuje se na kraju…“ | ništa, to je očekivano: DNS i dalje vodi na Contabo |
| (ako ima SSH ključeva) „isključiš SSH prijavu lozinkom?“ | kako hoćeš; server se ionako briše |
| E-mail za obaveštenja o sertifikatu | Enter ili tvoj mejl |
| Cloudflare API token | **rezervni** DNS token iz A3 |
| **„Prebaciti DNS na ovaj server? … [d/N]“** | **N** (najvažniji odgovor u probi) |

### B3. Šta treba da vidiš (očekivani ishodi)

1. **Otisak paketa:** „potpis važi“. Ako ne važi, paket nije ispravan; preuzmi ga ponovo.
2. **R2:** „veza radi, bucket …“.
3. **Kopije:** program pokaže dva datuma:
   - `podaci (nalozi, imena, poruke u redu): moba-kapija-<datum>`: **od prethodne noći** (03:30);
   - `sajtovi odobrenih naloga: …`: **od poslednje nedelje**.

   Obe kopije se otvore lozinkom. Ako piše „kopija se ne otvara (pogrešna lozinka…)“, lozinka u menadžeru nije ista kao na serveru. To je **najvažniji nalaz probe**; prekini i javi mi.
4. **Instalacija:** oko 10 minuta. Na kraju „HTTPS: radi“, jer sertifikat stiže preko Cloudflare DNS-a i bez prebacivanja DNS-a.
5. **DNS:** program pokaže spisak A zapisa koji vode na stari server i pita. Na „N“ ispiše: `DNS nije menjan. Kad budeš spreman: sudo bash instaliraj.sh prelazak-zavrsi`. **Tu se prelazak u probi završava.** Ovaj server nije postao glavni i ne šalje kopije u oblak.

**Zapiši vreme.** Razlika od početka je tvoje vreme oporavka.

### B4. Provera da privremeni server radi

Na privremenom serveru:

```
moba gateway-smoke -main mobaweb.net -sites mobaweb.rs
```
Očekuje se:
- `✓ kapija odgovara preko HTTPS-a (N sajtova)`: N treba da bude isti broj kao na pravoj kapiji;
- `✓ sajt o Mobi`, `✓ stranica naloga (prijava)`, `✓ upravljanje (prijava)`, `✓ nepostojeći sajt dobija stranicu kapije`;
- za sajtove:
  - `✓ objavljeni sajt se prikazuje (ime.mobaweb.rs)` ako je bar jedan nalog **odobren** (njegov sajt je u nedeljnoj kopiji);
  - ili napomena `· na kapiji još nema objavljenog sajta sa imenom` ako su svi nalozi u probnom periodu. To je u redu: njihove sajtove Moba korisnika šalje ponovo kad se poveže na novu kapiju.

```
sudo moba-provera --brzo
```
Očekuje se uglavnom ✓. **Očekivano** je i nekoliko ✗ ili ! zato što DNS još vodi na Contabo:
- DNS zapisi ne pokazuju na ovaj server;
- kopija u oblaku „nije sa ovog servera“ ili nije poslata.

Sve ostalo (program, Caddy, sertifikati, tajne, disk) treba da bude ✓.

### B5. Upravljanje u pretraživaču (po želji, najubedljivije)

Pošto DNS vodi na Contabo, svom računaru privremeno kažeš da je mobaweb.net na novoj adresi:

1. Otvori Notepad **kao administrator**, pa otvori `C:\Windows\System32\drivers\etc\hosts`.
2. Na kraj dodaj red (sa adresom privremenog servera):
   ```
   NOVA_IP mobaweb.net
   ```
3. Sačuvaj, pa u pretraživaču otvori `https://mobaweb.net/_moba/admin`. Ako pretraživač i dalje otvara stari server, zatvori ga potpuno i otvori ponovo.
4. Ključ za upravljanje je **nov** (na privremenom serveru: `sudo cat /var/lib/moba/admin.key`).
5. Uporedi sa pravim upravljanjem:
   - **Nalozi:** isti nalozi i mejlovi;
   - **Sajtovi:** ista imena;
   - **Pravila:** ista podešavanja.

   Razlika smeju da budu samo izmene posle 03:30 te noći.
6. **Ništa ne menjaj i ne briši** u ovom upravljanju (to je kopija; izmene se ionako gube).
7. **Obavezno vrati `hosts`:** obriši dodati red i sačuvaj. Inače tvoj računar i dalje ide na privremeni server, koji uskoro brišeš.

Prijava u dva koraka i „Obaveštenja mejlom“ ovde nisu podešeni, i to je očekivano: namerno se ne čuvaju u oblaku. Pri pravom prelasku ih ponovo podešavaš.

---

## C. Kraj probe (sve od ovoga je obavezno)

1. **Obriši privremeni server** kod provajdera (Delete / Destroy, ne samo Power off, jer se ugašen i dalje naplaćuje).
2. **Rezervni tokeni:** brisanjem servera nestaju i njihove kopije sa njega, pa ostaju u menadžeru lozinki za pravi prelazak. U menadžer upiši da su probani (datum). Ako ti je sigurnije, posle probe ih zameni novim: napraviš nove pod istim imenom, stare obrišeš u Cloudflare-u.
3. Proveri da je `hosts` vraćen (ako si radio B5).
4. Na pravom serveru, za svaki slučaj:
   ```
   sudo moba-provera --brzo
   ```
   Sve treba da bude kao i pre probe. Proba ništa nije dirala na pravom serveru ni u DNS-u.
5. **Javi mi rezultat:**
   - ukupno vreme (od pravljenja servera do „DNS nije menjan“);
   - datumi kopija iz B3;
   - ispis `moba gateway-smoke`;
   - ✗ i ! iz `moba-provera --brzo` koji **nisu** vezani za DNS;
   - sve što je zbunjivalo ili je trajalo duže od očekivanog.

   Ja to upisujem u to-do i ispravljam uputstvo i program gde treba.

---

## D. Šta proba ne proverava (namerno)

- **Prebacivanje DNS-a i prvu kopiju sa novog servera** (`instaliraj.sh prelazak-zavrsi`). To bi stvarno prebacilo korisnike i proglasilo privremeni server glavnim. Taj deo ima svoje provere (svaki zapis se posle izmene ponovo čita iz Cloudflare-a), a radi se samo pri pravom prelasku.
- **Povezivanje Moba korisnika na novu kapiju.** Mobe idu preko DNS-a, pa se povezuju tek posle pravog prebacivanja.

## E. Ako nešto ne prođe

| Šta vidiš | Šta znači | Šta radiš |
|---|---|---|
| Otisak paketa se ne slaže | pogrešan ili oštećen paket | preuzmi `mobaweb-server.zip` ponovo |
| R2 „veza NE RADI“ | pogrešan Account ID, ključ ili bucket, ili token nema „Object Read & Write“ | proveri podatke, napravi rezervni token ponovo (A3) i sačuvaj novi |
| „u bucket-u nema kopija“ | pogrešno ime bucket-a | proveri ime u Cloudflare-u → R2 |
| „kopija se ne otvara“ | lozinka u menadžeru nije ista kao na serveru | na pravom serveru `sudo cat /etc/moba/kopija.lozinka`, ispravi menadžer lozinki, ponovi probu |
| HTTPS posle 10 minuta ne radi | sertifikat nije stigao | `journalctl -u moba-caddy -n 40 --no-pager`; najčešće DNS token bez „Zone Read“ ili bez obe zone |
| gateway-smoke ✗ | nešto u kapiji ili Caddy-ju | pošalji mi ispis |

Pri svakoj grešci pošalji mi poruku sa ekrana, ali **bez tajni** (tokena, lozinki i ključeva).
