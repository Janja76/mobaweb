#!/usr/bin/env bash
# Proba „Cloudflare kao kod“ (instaliraj.sh dns) protiv lažnog Cloudflare-a, sa pravim
# OpenTofu-om i pravim Cloudflare providerom. Radi je GitHub Actions (treba internet i root):
#   sudo bash infra-proba/proba.sh server
# Ništa ne dira pravi Cloudflare: token je lažan, a adresa API-ja je 127.0.0.1.
# shellcheck disable=SC1111,SC2034  # „…“ su srpski navodnici; promenljive koriste funkcije iz instaliraj.sh
set -euo pipefail
SRV=$(cd "$1" && pwd); OVDE=$(cd "$(dirname "$0")" && pwd)
T=$(mktemp -d); PORT=18787; ST=$T/cf.json
export MOBA_INFRA=$T/infra MOBA_TOFU=$T/bin/tofu
export CLOUDFLARE_BASE_URL=http://127.0.0.1:$PORT/client/v4
mkdir -p "$T/bin" /etc/moba
[[ -e /etc/moba/cloudflare.env ]] && { echo "proba: /etc/moba/cloudflare.env već postoji, ovde se ne radi"; exit 1; }
printf 'CF_API_TOKEN=lazni-token-za-probu\n' > /etc/moba/cloudflare.env; chmod 600 /etc/moba/cloudflare.env
IP=203.0.113.10; NET=zzzznet0000000000000000000000001; RS=zzzzrs00000000000000000000000002
python3 - "$ST" "$IP" "$NET" "$RS" <<'PY'
import json, sys
st, ip, net, rs = sys.argv[1:]
z = lambda i, n, t, c, **k: dict(id=i, name=n, type=t, content=c, proxied=False, ttl=1,
                                 created_on="2026-01-01T00:00:00Z", modified_on="2026-01-01T00:00:00Z", **k)
json.dump({net: [z("a1", "mobaweb.net", "A", ip), z("a2", "www.mobaweb.net", "CNAME", "mobaweb.net"),
                 z("mx", "mobaweb.net", "MX", "mail.primer.rs", priority=10),
                 z("tx", "mobaweb.net", "TXT", "v=spf1 -all")],
           rs: [z("b1", "mobaweb.rs", "A", ip), z("b2", "*.mobaweb.rs", "A", ip)]}, open(st, "w"))
PY
python3 "$OVDE/lazni_cloudflare.py" $PORT "$ST" 2> "$T/cf.log" & CFPID=$!
trap 'kill $CFPID 2>/dev/null; rm -f /etc/moba/cloudflare.env; rmdir /etc/moba 2>/dev/null || true; rm -rf "$T"' EXIT
sleep 1

# funkcije iz instaliraj.sh (bez pokretanja instalacije)
MAIN=mobaweb.net; DOMAIN=mobaweb.rs; HERE=$SRV; CF_API=$CLOUDFLARE_BASE_URL
die() { echo "DIE: $*" >&2; exit 1; }; korak() { echo "==> $*"; }
eval "$(awk '/^cf\(\) \{/{p=1} p{print} p && /^}/{exit}' "$SRV/instaliraj.sh")"
eval "$(awk '/^# =+ Cloudflare kao kod/{p=1} /^if \[\[ "\$MODE" == "dns" \]\]/{exit} p' "$SRV/instaliraj.sh")"

U=0; L=0
uspeh() { echo "  ✓ $*"; U=$((U+1)); }
pad()   { echo "  ✗ $*"; L=$((L+1)); }
broj()  { python3 -c "import json,sys;s=json.load(open('$ST'));print(sum(1 for z in s.values() for r in z if eval(sys.argv[1])))" "$1"; }
pokreni() { local R=0; ( set -e; export MOBA_NOVA_IP=${IPN:-$IP} MOBA_DNS_SADA=${SADA:-$IP}; dns_kod "$@" ) > "$T/izlaz" 2>&1 || R=$?; sed 's/^/      /' "$T/izlaz"; return $R; }
ima() { grep -qF -- "$1" "$T/izlaz"; }

echo "1) prvi plan: zapisi napravljeni ručno se uvoze, ništa se ne menja"
pokreni plan || true
ima "4 postojećih zapisa se samo uvozi" && uspeh "uvoz 4 postojeća zapisa" || pad "uvoz nije prepoznat"
ima "Ništa nije promenjeno" && uspeh "plan ne menja ništa" || pad "plan bez poruke"
[[ $(broj "r.get('comment')") == 0 ]] && uspeh "posle plana Cloudflare nije menjan" || pad "plan je menjao Cloudflare"

cp "$MOBA_TOFU" /tmp/proba-tofu 2>/dev/null || true

echo "2) primena (odgovor d)"
pokreni primeni <<<"d" || true
ima "primenjeno" && uspeh "primenjeno" || pad "primena"
[[ $(broj "r.get('comment')=='Moba (OpenTofu)'") == 4 ]] && uspeh "4 zapisa označena" || pad "oznake: $(broj "r.get('comment')=='Moba (OpenTofu)'")"
[[ $(broj "r['type'] in ('MX','TXT')") == 2 ]] && uspeh "MX i TXT (van koda) netaknuti" || pad "zapisi van koda su menjani"
[[ $(broj "True") == 6 ]] && uspeh "nijedan zapis nije dodat ni obrisan" || pad "broj zapisa: $(broj True)"

echo "3) ponovo: isto kao kod"
pokreni plan || true
ima "isti kao kod" && uspeh "nema razlike" || pad "drugi plan ima razliku"

echo "4) izgubljeno stanje (novi server): uvoz, bez dupliranja"
rm -rf "$MOBA_INFRA"
pokreni primeni <<<"d" || true
[[ $(broj "True") == 6 ]] && uspeh "posle gubitka stanja nema duplih zapisa" || pad "broj zapisa: $(broj True)"
pokreni plan || true; ima "isti kao kod" && uspeh "stanje vraćeno" || pad "stanje nije vraćeno"

echo "5) neko je ručno promenio adresu i uključio narandžasti oblak"
python3 - "$ST" <<'PY'
import json, sys; s=json.load(open(sys.argv[1]))
for z in s.values():
    for r in z:
        if r["name"]=="*.mobaweb.rs": r["content"]="198.51.100.99"; r["proxied"]=True
json.dump(s, open(sys.argv[1],"w"))
PY
pokreni primeni <<<"d" || true
[[ $(broj "r['name']=='*.mobaweb.rs' and r['content']=='$IP' and not r['proxied']") == 1 ]] && uspeh "vraćeno na kod" || pad "nije vraćeno"

echo "6) CAA uključen, pa isključen"
pokreni caa || true
pokreni primeni <<<"d" || true
[[ $(broj "r['type']=='CAA'") == 8 ]] && uspeh "8 CAA zapisa" || pad "CAA: $(broj "r['type']=='CAA'")"
[[ $(broj "r['type']=='CAA' and r['data']['tag']=='issuewild' and r['name']=='mobaweb.rs'") == 2 ]] && uspeh "issuewild za mobaweb.rs" || pad "issuewild"
pokreni bez-caa || true
ima "PAŽNJA" && uspeh "upozorenje pre brisanja" || pad "nema upozorenja"
pokreni primeni <<<"d" || true
[[ $(broj "r['type']=='CAA'") == 0 ]] && uspeh "CAA obrisani" || pad "CAA: $(broj "r['type']=='CAA'")"

echo "6b) zaštita za vreme napada: samo *.mobaweb.rs kroz Cloudflare"
pokreni zastita || true
pokreni primeni <<<"d" || true
[[ $(broj "r['proxied']") == 1 && $(broj "r['name']=='*.mobaweb.rs' and r['proxied']") == 1 ]] && uspeh "samo sajtovi kroz proxy" || pad "proxy: $(broj "r['proxied']")"
pokreni bez-zastite || true
pokreni primeni <<<"d" || true
[[ $(broj "r['proxied']") == 0 ]] && uspeh "zaštita isključena" || pad "proxy ostao"

echo "7) odustajanje ne menja ništa"
IPN=203.0.113.20 SADA=203.0.113.10 MOBA_DNS_PREBACI=1 pokreni primeni <<<"n" || true
[[ $(broj "r['content']=='203.0.113.20'") == 0 ]] && uspeh "posle „n“ ništa nije promenjeno" || pad "promenjeno uprkos „n“"

echo "8) server koji nije glavni ne menja DNS"
IPN=203.0.113.20 SADA=203.0.113.10 pokreni primeni <<<"d" && pad "prošlo" || true
ima "Ovo nije glavni server" && uspeh "odbijeno" || pad "nije odbijeno"
[[ $(broj "r['content']=='203.0.113.20'") == 0 ]] && uspeh "DNS netaknut" || pad "DNS promenjen"

echo "9) prelazak: nova adresa uz MOBA_DNS_PREBACI=1"
IPN=203.0.113.20 SADA=203.0.113.10 MOBA_DNS_PREBACI=1 pokreni primeni <<<"d" || true
[[ $(broj "r['type']=='A' and r['content']=='203.0.113.20'") == 3 ]] && uspeh "3 A zapisa na novoj adresi" || pad "A: $(broj "r['type']=='A' and r['content']=='203.0.113.20'")"

echo "10) dupli zapis u Cloudflare-u: jasna poruka, bez promena"
rm -rf "$MOBA_INFRA"
python3 - "$ST" "$NET" <<'PY'
import json, sys; s=json.load(open(sys.argv[1]))
s[sys.argv[2]].append(dict(id="dup", name="mobaweb.net", type="A", content="192.0.2.1", proxied=False, ttl=1,
                           created_on="2026-01-01T00:00:00Z", modified_on="2026-01-01T00:00:00Z"))
json.dump(s, open(sys.argv[1],"w"))
PY
IPN=203.0.113.20 SADA=203.0.113.20 pokreni plan && pad "prošlo" || true
ima "ima 2 zapisa" && uspeh "prijavljen dupli zapis" || pad "dupli zapis nije prijavljen"

echo "OpenTofu: $("$MOBA_TOFU" version | head -1)"
echo "proba infra: uspešno $U, neuspešno $L"
[[ $L == 0 ]]
