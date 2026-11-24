#!/usr/bin/env bash
# Proba provere Cloudflare tokena (instaliraj.sh → cf_token_proveri) protiv lažnog Cloudflare-a.
# Pokreće je provere.sh:  bash proba-token.sh PUTANJA/instaliraj.sh
# Slučajevi: korisnički token; token naloga (cfat_, /user/tokens/verify ga ne zna); neaktivan;
# ne vidi jednu zonu; ne može da čita DNS.
set -uo pipefail
INST=${1:?putanja do instaliraj.sh}
command -v jq >/dev/null || { echo "proba-token: treba jq"; exit 2; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
sed -n '/^cf_token_proveri() {/,/^}/p' "$INST" > "$T/f.sh"
[[ -s $T/f.sh ]] || { echo "proba-token: cf_token_proveri nije nađena"; exit 2; }
# shellcheck disable=SC1091
. "$T/f.sh"
CF_API=https://api.test MAIN=mobaweb.net DOMAIN=mobaweb.rs
export CF_API MAIN DOMAIN
# lažni curl: odgovara po putanji; VRSTA = korisnicki | nalog | neaktivan, BEZ_ZONE, BEZ_DNS
curl() {
  local u=${*: -1} p
  p=${u#https://api.test}
  case "$p" in
  /zones\?name=*) z=${p#*name=}; [[ $z == "${BEZ_ZONE:-}" ]] && { echo '{"result":[]}'; return 0; }; echo '{"result":[{"id":"z-'"$z"'","account":{"id":"acc1"}}]}' ;;
  /zones/*/dns_records*) [[ -n ${BEZ_DNS:-} ]] && return 22; echo '{"result":[]}' ;;
  /user/tokens/verify) [[ $VRSTA == korisnicki ]] && echo '{"result":{"status":"active"}}' || echo '{"success":false,"errors":[{"code":1000,"message":"Invalid API Token"}]}' ;;
  /accounts/acc1/tokens/verify) [[ $VRSTA == nalog ]] && echo '{"result":{"status":"active"}}' || { [[ $VRSTA == neaktivan ]] && echo '{"result":{"status":"disabled"}}' || echo '{"success":false}'; } ;;
  *) return 22 ;;
  esac
}
los=0
proba() { # $1 opis, $2 kod, $3 tekst
  local out rc; out=$(cf_token_proveri lazni 2>&1); rc=$?
  if [[ $rc != "$2" ]] || ! grep -qF -- "$3" <<<"$out"; then echo "✗ $1: kod $rc: $out"; los=1; else echo "✓ $1"; fi
}
VRSTA=korisnicki proba "korisnički token" 0 "aktivan, vidi mobaweb.net i mobaweb.rs"
VRSTA=nalog proba "token naloga (cfat_)" 0 "aktivan, vidi mobaweb.net i mobaweb.rs"
VRSTA=neaktivan proba "neaktivan token" 1 "nije aktivan (disabled)"
VRSTA=nalog BEZ_ZONE=mobaweb.rs proba "ne vidi jednu zonu" 1 "ne vidi zonu mobaweb.rs"
VRSTA=nalog BEZ_DNS=1 proba "ne može da čita DNS" 1 "ne može da čita DNS zapise zone mobaweb.net"
exit $los
