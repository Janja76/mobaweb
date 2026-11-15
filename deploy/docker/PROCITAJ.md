# Kapija pored postojećeg Caddy-ja u Dockeru

Za server na kome portove 80 i 443 već drži Caddy u Dockeru (npr. Matrix u `/opt/matrix-server`).
Postojeći servisi se ne menjaju: Moba dobija svoj kontejner i jedan blok na kraju Caddyfile-a.

## Pre pokretanja

- Domen je aktivan na Cloudflare-u, sa A zapisima `@` i `*` na IP servera (siva ikonica oblaka).
- Imaš Cloudflare API token (DNS Write za zonu).
- Ako Caddyfile ili compose fajl pravi neki tvoj alat (skripta koja ih ponovo generiše), javi pre pokretanja: taj alat bi mogao da obriše Mobin blok.

## Postavljanje

Prebaci ceo folder `moba-0.9` na server, pa:

```
cd moba-0.9/deploy/docker
sudo ./postavi-kapiju.sh mobaweb.rs
```

Skripta pita za token (ne prikazuje se), a pre bilo kakve izmene ispiše šta je našla. Redom:

1. pravi isti Caddy (ista verzija) sa Cloudflare modulom; Caddy koji radi se još ne dira;
2. pravi kopiju Caddyfile-a (`Caddyfile.pre-moba-<vreme>`) i dodaje blok `# BEGIN moba … # END moba`;
3. proverava novi Caddyfile novom slikom; ako provera ne prođe, vraća staro i staje;
4. pokreće kontejner `moba` i ponovo pokreće Caddy (prekid oko 10 sekundi).

Sve novo je u `/opt/matrix-server/moba/` i u `docker-compose.override.yml`. Osnovni `docker-compose.yml` ostaje netaknut.

## Provera

```
cd /opt/matrix-server
sudo docker compose logs --tail 40 caddy      # "certificate obtained successfully"
sudo docker compose logs --tail 20 moba       # "Moba kapija sluša na 0.0.0.0:8787"
```
Zatim otvori `https://mobaweb.rs/` (statusna strana kapije) i proveri da chat radi kao i pre.

## Povratak na staro

```
sudo ./ukloni-kapiju.sh
```
Briše Mobin blok, vraća originalni Caddy i gasi kapiju. Podaci kapije ostaju u `/opt/matrix-server/moba/data`.

## Održavanje

- Uklanjanje sajta: dodaj ime u `/opt/matrix-server/moba/data/blocklist.txt`.
- Nova verzija kapije: zameni `/opt/matrix-server/moba/bin/moba`, pa `sudo docker compose restart moba`.
- Rezervna kopija: folder `/opt/matrix-server/moba/data` (imena, keš sajtova, poruke u redu).
