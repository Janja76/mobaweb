# Moba kapija na VPS-u

Za ovo ti trebaju jedan VPS sa Debianom ili Ubuntuom (dovoljan je najmanji), domen i besplatan Cloudflare nalog.

## 1. Domen na Cloudflare

1. Na cloudflare.com dodaj domen (Add a site, Free plan).
2. Kod registra domena promeni nameservere u one koje ti Cloudflare da.
3. U Cloudflare → DNS dodaj dva **A** zapisa sa IP adresom VPS-a. Proxy isključi (siva ikonica oblaka):
   - `@` → IP servera
   - `*` → IP servera

## 2. Cloudflare API token

My Profile → API Tokens → Create Token → šablon **Edit zone DNS**, pa za Zone Resources izaberi samo svoj domen. Kopiraj token, jer Caddy njime dobija wildcard HTTPS sertifikat i sam ga obnavlja.

## 3. Instalacija

Prebaci folder `moba-0.9` na server (npr. `scp -r moba-0.9 root@IP:`), pa:

```
cd moba-0.9
sudo ./deploy/install-gateway.sh tvoj-domen.rs tvoj@email.rs CLOUDFLARE_TOKEN
```

Skripta:
- instalira `moba` i Caddy sa Cloudflare modulom,
- pravi korisnike `moba` i `caddy` bez prava logovanja,
- podiže dva systemd servisa koji se sami pokreću posle restarta servera,
- otvara portove 80 i 443 ako je uključen ufw.

## 4. Povezivanje čvora

Na svom računaru pokreni čvor sa novom kapijom:

```
moba-windows-amd64.exe node -gateway https://tvoj-domen.rs
```

U panelu izaberi ime, i sajt je na `https://ime.tvoj-domen.rs`.

## Održavanje

- **Status:** `https://tvoj-domen.rs/`
- **Logovi:** `journalctl -u moba-gateway -f`
- **Uklanjanje sajta:** dodaj ime ili ID u `/var/lib/moba/blocklist.txt`. Kapija ga učitava sama za 15 sekundi i sajt vraća „410 uklonjen“.
- **Nova verzija kapije:** zameni `/usr/local/bin/moba`, pa `systemctl restart moba-gateway`.
- **Obaveštenje korisnicima o novoj Mobi:** u `/etc/systemd/system/moba-gateway.service` dodaj na kraj `ExecStart` linije `-latest 0.8.0 -download https://tvoj-domen.rs/preuzmi`, pa `systemctl daemon-reload && systemctl restart moba-gateway`. Sa `-min-protocol` odbijaš zastarele verzije.
- **Rezervna kopija:** `/var/lib/moba` (imena, keš sajtova, poruke u redu, koje su šifrovane i kapija ne može da ih pročita).
