# Izveštaj o projektu Moba

Stanje: 2. 12. 2026, verzija 0.27.0. Arhitektura: [`README.md`](README.md).

## Ukratko

Moba radi u produkciji na jednom serveru (`mobaweb.net` i `*.mobaweb.rs`), sa programom za Windows, macOS i Linux koji se preuzima sa sajta (objava traži nalog sa potvrđenim mejlom). Osnovno je završeno: objava sa računara, sajt dok je vlasnik ugašen, forme, podaci, rezervacije, sopstveni domeni, nalozi, rezervne kopije i oporavak. Poslednjih nedelja težište je bilo na pouzdanosti i bezbednosti: provere pre izdanja, putanje otkaza i prelazak na novi server, ograničenja opterećenja i tajne.

Najveći rizici nisu tehnički nego organizacioni: jedan operater i jedan izdavač, pravni i poslovni deo (uslovi, cene) još nije gotov, a domeni i tajne zavise od toga da su sačuvani i van servera.

## Brojke

| | |
|---|---|
| Kod programa | 161 Go fajlova, oko 47.700 redova, od toga oko 11.400 redova provera |
| Spoljne Go biblioteke | 0 (samo standardna biblioteka, Go 1.27) |
| Skripte servera | 4 skripte, oko 2.200 redova (instalacija, provera, paket, nadzor) i OpenTofu kod za Cloudflare |
| Program | jedan izvršni fajl oko 20 MB; Windows, Linux (amd64, arm64), macOS (Apple i Intel) |
| Selftest | 110 koraka, uključuje nagli prekid (kill -9), pun disk, oštećene fajlove, opterećenje, dva domena, oporavak |
| Go testovi | 27 |
| Provere pre izdanja | gofmt, go vet, testovi, shellcheck, traženje tajni u kodu; na GitHub-u još staticcheck, govulncheck, gosec, gitleaks i selftest |
| Izdanja | od 0.10.0 do 0.27.0; svako je u repou (`Janja76/mobaweb`) |
| Panel | 9 kartica, srpski i engleski |

Brojke o korisnicima (broj naloga, sajtova, poseta, zauzeće diska) su na stranici za upravljanje i u `sudo moba-provera`. Ovde se ne prepisuju, jer zastarevaju za jedan dan.

## Šta je urađeno

| Oblast | Stanje |
|---|---|
| Objava i služenje | potpisani paketi, objava samo izmena, zakazano objavljivanje, istorija, link za pregled, privatni sajtovi, isticanje strana, slike za telefone (srcset) |
| Dostupnost kad je vlasnik ugašen | komšije sa proverenim kopijama, keš kapije, cilj za broj kopija, 503 umesto 404 za pretraživače |
| Poslovno | forme sa uređivačem, šifrovan red poruka, porudžbine sa kodom i statusom, rezervacije bez dvostrukog zauzimanja, kolekcije podataka, uvoz iz CSV-a |
| Domeni | `ime.mobaweb.rs`, sopstveni domeni sa sertifikatom na zahtev i pomoći pri podešavanju, više domena za jedan sajt |
| Nalozi | nalozi na `mobaweb.net` sa potvrdom mejlom, odobravanje, rokovi i prostor po nalogu |
| Server | instalacija i nadogradnja jednom komandom, potpisan paket, proverena verzija Caddy-ja, firewall, SSH samo ključem, prijava u dva koraka za upravljanje |
| Kopije i oporavak | noćna šifrovana kopija u R2, nedeljna sa sajtovima, mesečna proba vraćanja, rezervna kopija kod vlasnika, ključ za oporavak |
| Otkazi | `STA-KAD.md` sa RTO i RPO za svaki otkaz, prelazak na novi server jednom komandom, zaštita od dva glavna servera |
| Opterećenje | ograničenja po adresi, sajtu i ukupno; čuvar diska; za vreme napada sajtovi kroz Cloudflare (`dns zastita`) |
| Infrastruktura kao kod | DNS zapisi u OpenTofu-u (`instaliraj.sh dns`), uvoz postojećih, CAA po izboru, proba protiv lažnog Cloudflare-a na GitHub-u |
| Bezbednost razvoja | provere pre izdanja lokalno i na GitHub-u; nijedan nalaz bez obrazloženja |
| Tajne | spisak, minimalna prava, promena jednom komandom, provera curenja (`TAJNE.md`) |

## Rizici

Ocena: verovatnoća i posledica, od 1 (mala) do 3 (velika).

| Rizik | V | P | Šta smanjuje rizik sada | Šta je sledeće |
|---|---|---|---|---|
| Server otkaže ili provajder ugasi nalog | 2 | 3 | prelazak jednom komandom (RTO oko 1 h, RPO do 1 dan), kopije van servera | proba prelaska na privremenom serveru (MJ) |
| Domen istekne | 1 | 3 | podsetnik u to-do | automatsko produženje kod registra (MJ) |
| Izgubljena lozinka kopija ili R2 podaci | 1 | 3 | spisak u `TAJNE.md`, provera u `moba-provera` | upis u menadžer lozinki (MJ) |
| Jedan operater i jedan izdavač (ako MJ nije dostupan, niko ne održava) | 2 | 2 | dokumentacija (`UPUTSTVO`, `STA-KAD`, `TAJNE`, ova arhitektura), sve u repou | drugi čovek sa pristupom menadžeru lozinki i uputstvima |
| Ključ za potpis paketa izgubljen | 2 | 1 | postupak `moba-paket novi-kljuc` sa proverom otiska | kopija ključa van radnog okruženja |
| Napad preopterećenjem na `*.mobaweb.rs` | 1 | 2 | ograničenja u kapiji; `dns zastita` pušta sajtove kroz Cloudflare | narandžast oblak za `mobaweb.net` kad bude više korisnika |
| Vlasnik izgubi računar bez kopije | 2 | 2 | rezervna kopija, ključ za oporavak, keš kapije čuva poslednju verziju | „dva od tri dela ključa“ (tačka 5) |
| Zloupotreba (sajt sa nedozvoljenim sadržajem) | 2 | 2 | odobravanje naloga, blokiranje, 410 | uslovi korišćenja (pravnik) |
| Pravni i poslovni deo nije gotov (uslovi, privatnost, cene, fakture) | 3 | 2 | nacrti postoje | tačka 2 u to-do (MJ) |
| Rast: JSON fajlovi i puna kopija svih sajtova na kapiji | 1 | 2 | ograničenja prostora po nalogu, čuvar diska | SQLite, kapija bez pune kopije (tačka 6), kad zatreba |
| Windows upozorenje pri pokretanju programa | 3 | 1 | uputstvo „Run anyway“ | Authenticode sertifikat (tačka 2) |

## Plan

Redosled je predlog. Pojedinosti su u `to-do-list.md`.

1. **Odmah (MJ):** tajne u menadžer lozinki, automatsko produženje domena, proba ključa za oporavak, proba prelaska na privremenom serveru, `instaliraj.sh dns` pa `dns primeni` (i CAA).
2. **Sledeće u razvoju:** ono što MJ izabere iz tačaka 4a i 5 (5a je završena).
3. **Pre prvih plaćenih korisnika:** uslovi korišćenja i politika privatnosti, cene, način naplate i fakture (tačka 2).
4. **Napredne opcije (tačka 5):** po potrebi korisnika, uvek dobrovoljne.
5. **Kad bude više korisnika (tačka 6):** narandžast oblak za `mobaweb.net`, Public Suffix List, SQLite, češći nadzor, druga kapija.

## Kako se ovaj izveštaj održava

Pri većoj promeni arhitekture menja se `README.md` u istom izdanju. Izveštaj se osvežava jednom mesečno ili posle veće celine: brojke iz koda, tabela rizika (šta je rešeno, šta je novo) i plan. Brojke se dobijaju ovako:

```
ls *.go | wc -l; cat *.go | wc -l       # kod
./moba selftest | tail -1              # selftest
```
