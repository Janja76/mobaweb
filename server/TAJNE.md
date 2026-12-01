# Tajne servera: gde su, kako se čuvaju i menjaju

U ovom fajlu nema nijedne vrednosti. Samo spisak, šta uraditi i kojom komandom.

Pregled na samom serveru (prava, starost, komanda za promenu; vrednosti se ne ispisuju):

```
sudo bash instaliraj.sh tajne
```

`sudo moba-provera` u delu „Tajne“ svaki dan proverava prava fajlova, starost ključeva, ostatke prekinute zamene i da li se neka tajna pojavila u dnevniku sistema (`journalctl`, poslednjih 30 dana).

## Spisak

| Fajl | Šta je | Ima li ga u kopiji u oblaku | Promena |
|---|---|---|---|
| `/etc/moba/cloudflare.env` | Cloudflare token (DNS za sertifikate i prelazak) i tajni ključ „u izradi“ | ne | `sudo bash instaliraj.sh nov-cloudflare-token` |
| `/etc/moba/rclone.conf` | R2 ključ (kopije u oblaku) | ne | nov ključ u Cloudflare-u, pa `sudo bash instaliraj.sh kopija-r2` |
| `/etc/moba/kopija.lozinka` | lozinka rezervnih kopija | ne | `sudo bash instaliraj.sh nova-lozinka-kopija` |
| `/etc/moba/preuzimanje-kljuc` | tajni deo linka za preuzimanje Mobe | da, šifrovano | obriši ga (i u `/var/lib/moba`), pa nadogradnja: dobiješ nov link |
| `/var/lib/moba/admin.key` | ključ za upravljanje kapijom | ne | `sudo bash instaliraj.sh nov-kljuc-upravljanja` |
| `/var/lib/moba/admin-2fa.json` | tajna za prijavu u dva koraka | ne | upravljanje → Bezbednost: isključi, pa uključi |
| `/var/lib/moba/notify.json` | SMTP lozinka za obaveštenja | ne | nova lozinka kod mejl servisa, pa upravljanje → Obaveštenja mejlom |
| `/var/lib/moba/oauth.json` | Google i GitHub: Client ID i Client secret (prijava korisnika) | ne | nova tajna u Google Cloud Console, odnosno na GitHub-u, pa upravljanje → Pravila → „Prijava preko Google-a i GitHub-a“ |
| `/var/lib/moba/gsc-kljuc.json` | Google Search Console: JSON ključ servisnog naloga (od 0.27.0) | ne | nov ključ u Google Cloud-u (IAM → Service accounts → Keys), stari obriši, pa upravljanje → Pravila → „Google Search Console“ |
| `/var/lib/moba/gsc-vlasnici.json` | dozvole vlasnika za Search Console sopstvenih domena (refresh token) | ne | ne menja se ručno; posle selidbe vlasnici ponovo kliknu „Poveži Google nalog“ |
| `/var/lib/moba/private.key` | ključ kapije (potpisuje odgovore kapije) | da, šifrovano | ne menja se: Mobe korisnika ga poznaju |

Van servera:

| Šta | Gde je | Napomena |
|---|---|---|
| SSH ključ za server | tvoj računar | lozinka na ključu; rezerva u menadžeru lozinki |
| Ključ za potpis paketa | samo kod izdavača | server ima samo javni deo (`/etc/moba/paket.pub`) |
| Nalog Cloudflare, registar domena, Contabo | menadžer lozinki | uključena prijava u dva koraka na sva tri |
| Google Cloud projekat i GitHub OAuth aplikacija | tvoj Google i GitHub nalog | prijava u dva koraka; posle selidbe servera tajne se upisuju ponovo (nisu u kopiji) |

Svi fajlovi u `/etc/moba` su `600`, vlasnik `root`. Fajlovi u `/var/lib/moba` pripadaju korisniku `moba` (pod njim radi kapija).

## Šta mora da bude u menadžeru lozinki

Ako server nestane, ovo ne može da se vrati iz kopije, jer kopija bez njih ne može ni da se otvori ili preuzme:

- [ ] **lozinka rezervnih kopija** (`sudo cat /etc/moba/kopija.lozinka`). Najvažnija: bez nje nijedna kopija ne može da se otvori.
- [ ] **R2 podaci**: Account ID, Access Key ID, Secret Access Key, ime bucket-a.
- [ ] **Cloudflare token** (ili samo zapis kako se pravi novi, vidi dole: može uvek da se napravi nov).
- [ ] **ključ za upravljanje kapijom** (`sudo cat /var/lib/moba/admin.key`).
- [ ] lozinka za SMTP (obaveštenja).
- [ ] rezervni kodovi za prijavu u dva koraka (dobiješ ih kad je uključiš).

Posle promene lozinke kopija **čuvaj i staru 35 dana**: starije kopije u oblaku su šifrovane njom. Server je i sam čuva toliko (`kopija.lozinka.stara-DATUM`) i posle briše.

Proba: jednom u par meseci otvori menadžer lozinki i proveri da su vrednosti iste kao na serveru (`sudo bash instaliraj.sh tajne` kaže koliko je koja stara; ako je novija od zapisa, zapis nije ažuran).

## Koliko prava daje koji ključ

Što manje prava, to manja šteta ako ključ procuri.

- **Cloudflare token:** šablon „Edit zone DNS“, pa Permissions: `Zone · Zone · Read` i `Zone · DNS · Edit`. Zone Resources: `Include · Specific zone · mobaweb.net` i još jedan red za `mobaweb.rs`. Ne „All zones“, ne Global API Key. Može i Client IP Address Filtering na IP servera (ali onda prelazak na novi server traži nov token).
- **R2 ključ:** R2 → Manage API tokens → Create: `Object Read & Write`, „Apply to specific buckets only“: samo bucket za kopije. Ne „Admin Read & Write“.
- **Ključ za upravljanje** daje pristup samo stranici za upravljanje, i to tek uz prijavu u dva koraka ako je uključena.

## Promena (rotacija)

Kad: kad neko ko ga je video više ne treba da ga zna, posle sumnje na curenje, i redovno jednom godišnje (provera upozori posle 365 dana za Cloudflare i R2).

**Cloudflare token**
1. U Cloudflare-u napravi nov token (prava iznad). Stari još ne briši.
2. `sudo bash instaliraj.sh nov-cloudflare-token` i nalepi ga (ne vidi se dok kucaš).
   Skripta proveri da je aktivan i da vidi oba domena, zameni ga, proveri Caddy i da `mobaweb.net` odgovara. Ako nešto ne prođe, vrati stari i ništa se ne menja.
3. Tek kad kaže da je gotovo: obriši stari token u Cloudflare-u.
4. Upiši novi u menadžer lozinki.

**R2 ključ**
1. U Cloudflare-u napravi nov R2 token (prava iznad).
2. `sudo bash instaliraj.sh kopija-r2` i unesi nove podatke. Skripta odmah pravi probnu kopiju.
3. Kad `sudo moba-provera` pokaže da je kopija u oblaku sveža, obriši stari R2 token.

**Lozinka rezervnih kopija**
1. `sudo bash instaliraj.sh nova-lozinka-kopija`
   Pravi novu lozinku i odmah dnevnu i nedeljnu kopiju njom. Ako kopija ne uspe, vraća staru lozinku. Novu ispiše jednom.
2. Upiši novu u menadžer lozinki, a staru ostavi još 35 dana (označi je „stara, do DATUM“).

**Ključ za upravljanje**
1. `sudo bash instaliraj.sh nov-kljuc-upravljanja`
   Pravi nov ključ i ponovo pokreće kapiju. Ako kapija ne odgovori, vraća stari.
2. Upiši ga u menadžer lozinki i prijavi se ponovo na stranicu za upravljanje.

Ako je zamena prekinuta (npr. pukla veza), ostaje `cloudflare.env.staro` ili `admin.key.staro`. Provera to javi: proveri da nova vrednost radi, pa obriši `.staro`.

## Tajna je procurela

Znaci: provera javi „u dnevniku sistema se pojavljuje …“, tajna je ušla u poruku, snimak ekrana, git ili je videla osoba koja ne treba.

1. Promeni tu tajnu (iznad). Za Cloudflare i R2: obavezno **obriši stari** token u Cloudflare-u, tek tada više ne važi.
2. Ako je procurela u dnevnik sistema: `sudo journalctl --rotate && sudo journalctl --vacuum-time=1s` briše stare zapise. Pre toga nađi koja komanda ju je ispisala, da se ne ponovi.
3. Lozinka kopija: nova važi za nove kopije. Stare kopije (šifrovane starom) se same brišu za najviše 35 dana. Ako ne želiš da čekaš, obriši ih ručno u R2 posle prve uspešne kopije novom lozinkom.
4. Proveri u Cloudflare-u (Audit Log) i R2 da li je neko koristio ključ.

## Server provaljen

Vidi `STA-KAD.md`, „Server provaljen“: prelazak na nov server iz kopije pre provale, pa promena **svih** tajni iz spiska, uključujući SSH ključ. Novi server dobija nove tajne, stare se brišu u Cloudflare-u.

## Tajna je izgubljena

| Šta | Posledica | Šta uraditi |
|---|---|---|
| lozinka kopija (a server radi) | ništa još | `sudo cat /etc/moba/kopija.lozinka` i upiši je |
| lozinka kopija (a server nestao) | postojeće kopije ne mogu da se otvore | nema vraćanja; zato menadžer lozinki |
| R2 ili Cloudflare ključ | ništa ne gubiš | napravi nov u Cloudflare-u |
| ključ za upravljanje | ne možeš na stranicu za upravljanje | `sudo bash instaliraj.sh nov-kljuc-upravljanja` |
| ključ za potpis paketa | nove verzije ne prolaze proveru | izdavač pravi nov; server ga prima sa `sudo moba-paket novi-kljuc FOLDER` uz poređenje otiska |

## Zašto ne poseban sef za tajne

Razmotreni su systemd-creds, HashiCorp Vault / OpenBao i AWS Secrets Manager. Na jednom VPS-u bez TPM čipa ključ kojim bi se tajne šifrovale stoji na istom disku, pa ko pročita disk kao root pročita i njega. Vault traži još jedan servis koji mora da radi da bi se kapija pokrenula. Zato: tajne su u fajlovima `600 root`, van git-a i van kopija u oblaku (osim dva koja su i tamo šifrovana), sa proverom i komandama za promenu. Cloudflare kao kod (`instaliraj.sh dns`, od 0.13.11) ne uvodi nove tajne: koristi isti token, a stanje OpenTofu-a (`/var/lib/moba-infra`) sadrži samo DNS zapise, koji su ionako javni. Zato SOPS + age za sada nije potreban.
