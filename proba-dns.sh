#!/usr/bin/env bash
# Proba DNS prelaska (instaliraj.sh prelazak-zavrsi → prebaci_dns) protiv lažnog Cloudflare-a.
# Pokreće je provere.sh:  bash proba-dns.sh PUTANJA/instaliraj.sh
# Slučajevi: sve prođe; jedna izmena padne; Cloudflare kaže „uspeh“ a ne promeni zapis;
# ponovno pokretanje posle delimičnog prelaska nastavlja i završava.
set -uo pipefail
INST=${1:?putanja do instaliraj.sh}
command -v jq >/dev/null || { echo "proba-dns: treba jq"; exit 2; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
# samo funkcija prebaci_dns iz instaliraj.sh
sed -n '/^prebaci_dns() {/,/^}/p' "$INST" > "$T/f.sh"
[[ -s $T/f.sh ]] || { echo "proba-dns: prebaci_dns nije nađena"; exit 2; }
# shellcheck disable=SC1091
. "$T/f.sh"

MAIN=mobaweb.net DOMAIN=mobaweb.rs PRDIR=$T/prelazak CF_ENV=$T/cf.env
export MAIN DOMAIN PRDIR CF_ENV
echo "CF_API_TOKEN=lazni" > "$CF_ENV"
OLD=1.1.1.1 NEW=2.2.2.2
# zapisi: id zona ime adresa proxied
reset() {
  printf '%s\t%s\t%s\t%s\t%s\n' r1 zn mobaweb.net $OLD false r2 zn www.mobaweb.net $OLD true \
    r3 zr mobaweb.rs $OLD false r4 zr '*.mobaweb.rs' $OLD false r5 zr drugi.mobaweb.rs 9.9.9.9 false > "$T/db"
  rm -rf "$PRDIR"; FAIL="" LIE=""
}
# lažni Cloudflare: cf METODA PUTANJA [JSON]
cf() {
  local p=$2 z id
  case "$1 $p" in
  "GET /zones?name="*) z=${p#*name=}; [[ $z == mobaweb.net ]] && echo '{"result":[{"id":"zn"}]}' || echo '{"result":[{"id":"zr"}]}' ;;
  "GET /zones/"*"/dns_records?"*)
    z=$(cut -d/ -f3 <<<"$p")
    awk -F'\t' -v z="$z" '$2==z' "$T/db" | jq -R -s 'split("\n")|map(select(length>0)|split("\t")|{id:.[0],name:.[2],content:.[3],proxied:(.[4]=="true")})|{success:true,result:.}' ;;
  "GET /zones/"*"/dns_records/"*)
    id=${p##*/}
    awk -F'\t' -v id="$id" '$1==id' "$T/db" | jq -R 'split("\t")|{success:true,result:{id:.[0],content:.[3]}}' ;;
  "PATCH /zones/"*)
    id=${p##*/}
    if [[ $id == "$FAIL" ]]; then echo '{"success":false}'; return 0; fi
    if [[ $id != "$LIE" ]]; then
      awk -F'\t' -v OFS='\t' -v id="$id" -v ip="$(jq -r .content <<<"$3")" '$1==id{$4=ip}1' "$T/db" > "$T/db2" && mv "$T/db2" "$T/db"
    fi
    echo '{"success":true}' ;;
  *) echo '{"success":false}'; return 1 ;;
  esac
}
export -f cf
nok=0
ok()   { echo "  ✓ $1"; }
pada() { echo "  ✗ $1"; nok=$((nok + 1)); }
adr() { awk -F'\t' -v id="$1" '$1==id{print $4}' "$T/db"; }
run() { echo d | MOBA_STARA_IP=${1:-} prebaci_dns $NEW > "$T/out" 2>&1; echo $?; }

reset
rc=$(run $OLD)
[[ $rc == 0 && $(adr r1) == "$NEW" && $(adr r4) == "$NEW" && $(adr r5) == 9.9.9.9 ]] && ok "svi zapisi prebačeni i provereni, tuđ zapis netaknut" || pada "sve prolazi: rc=$rc $(cat "$T/out")"

reset; FAIL=r3
rc=$(run $OLD)
[[ $rc == 3 ]] && grep -q "mobaweb.rs i dalje ne pokazuje" "$T/out" && ok "jedna izmena padne: delimično (3), zapis je naveden" || pada "izmena pala: rc=$rc $(cat "$T/out")"

reset; LIE=r2
rc=$(run $OLD)
[[ $rc == 3 ]] && grep -q "www.mobaweb.net i dalje ne pokazuje" "$T/out" && ok "Cloudflare kaže uspeh a ne promeni zapis: provera to vidi (3)" || pada "lažan uspeh: rc=$rc $(cat "$T/out")"

# nastavak: glavni zapis je već na novoj adresi, stara se čita iz $PRDIR/stara-ip
FAIL=""; LIE=""
rc=$(run)
[[ $rc == 0 && $(adr r2) == "$NEW" ]] && ok "ponovno pokretanje nastavlja i završava" || pada "nastavak: rc=$rc $(cat "$T/out")"
rc=$(run)
[[ $rc == 0 ]] && grep -q "više ne pokazuje na stari" "$T/out" && ok "treće pokretanje: ništa ne ostaje" || pada "posle završenog: rc=$rc $(cat "$T/out")"

reset
rc=$(echo n | MOBA_STARA_IP=$OLD prebaci_dns $NEW > "$T/out" 2>&1; echo $?)
[[ $rc == 2 && $(adr r1) == "$OLD" ]] && ok "odustajanje ne menja ništa" || pada "odustajanje: rc=$rc"

(( nok == 0 )) && echo "proba-dns: sve prolazi" || { echo "proba-dns: $nok ne prolazi"; exit 1; }
