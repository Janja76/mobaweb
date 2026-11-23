#!/usr/bin/env bash
# Proba prve instalacije potpisanog paketa (paket.sh proveri bez ključa na serveru):
# ključ iz paketa važi tek kad se njegov otisak potvrdi (revizija 0.13.21, 3.4).
# Pokreće je provere.sh:  bash proba-paket.sh PUTANJA/paket.sh
set -uo pipefail
PK=${1:?putanja do paket.sh}
command -v openssl >/dev/null || { echo "proba-paket: treba openssl"; exit 2; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
mkdir "$T/p"
openssl genpkey -algorithm ed25519 -out "$T/k.key" 2>/dev/null
openssl pkey -in "$T/k.key" -pubout -out "$T/p/paket.pub" 2>/dev/null
echo "sadržaj" > "$T/p/a.txt"
(cd "$T/p" && sha256sum a.txt paket.pub > SHA256SUMS.txt)
openssl pkeyutl -sign -inkey "$T/k.key" -rawin -in "$T/p/SHA256SUMS.txt" -out "$T/p/SHA256SUMS.txt.sig" 2>/dev/null
OT=$(bash "$PK" otisak "$T/p/paket.pub")
nok=0
ok()   { echo "  ✓ $1"; }
pada() { echo "  ✗ $1"; nok=$((nok + 1)); }
first() { MOBA_PAKET_KLJUC=$T/nema.pub MOBA_PAKET_OTISAK=${1-} bash "$PK" proveri "$T/p" </dev/null >"$T/out" 2>&1; }

first "" && pada "prva instalacija bez potvrde otiska je prošla" || ok "bez potvrde otiska: odbijeno"
grep -q "MOBA_PAKET_OTISAK" "$T/out" && ok "poruka kaže kako da se potvrdi" || pada "poruka bez uputstva: $(cat "$T/out")"
first "${OT:0:9}" && ok "prva dva bloka otiska: prihvaćeno" || pada "tačan otisak odbijen: $(cat "$T/out")"
first "$OT" && ok "ceo otisak: prihvaćeno" || pada "ceo otisak odbijen"
first "$(tr '0-9a-f' 'f0-9a-e' <<<"$OT")" && pada "pogrešan otisak je prihvaćen" || ok "pogrešan otisak: odbijeno"
first "${OT:0:4}" && pada "prekratak otisak je prihvaćen" || ok "prekratak otisak (4 znaka): odbijeno"
MOBA_PAKET_KLJUC=$T/p/paket.pub bash "$PK" proveri "$T/p" </dev/null >"$T/out" 2>&1 && ok "ključ već na serveru: bez pitanja" || pada "sa ključem na serveru: $(cat "$T/out")"
(( nok == 0 )) && echo "proba-paket: sve prolazi" || { echo "proba-paket: $nok ne prolazi"; exit 1; }
