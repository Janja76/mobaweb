#!/usr/bin/env bash
# Proba postavljanja Caddy-ja (instaliraj.sh → preuzmi_caddy, proveri_caddy), 0.29.2:
# program iz potpisanog paketa (caddy/caddy-linux-amd64) se postavlja bez interneta,
# ali samo ako je napravljen od proverenih verzija; bez njega u paketu ide preuzimanje.
# Pokreće je provere.sh:  bash proba-caddy.sh PUTANJA/instaliraj.sh [PRAVI-CADDY]
# Sa pravim programom (izdanje.sh i CI, posle caddy/napravi.sh) proverava i da ga server prihvata.
set -uo pipefail
INST=${1:?putanja do instaliraj.sh}
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
{ sed -n '/^CADDY_PIN="/,/"$/p' "$INST"
  for f in proveri_caddy preuzmi_caddy; do sed -n "/^$f() {/,/^}/p" "$INST"; done
  sed -n '/^caddy_url() {/p' "$INST"
} > "$T/f.sh"
grep -q '^preuzmi_caddy() {' "$T/f.sh" && grep -q '^CADDY_PIN=' "$T/f.sh" || { echo "proba-caddy: funkcije nisu nađene u $INST"; exit 1; }
# lažni Caddy: build-info prema CADDY_PIN (ili izmenjen), Cloudflare modul, verzija
lazni() { # lazni FAJL [ver-umesto-v2.11.9] [=>]
  local pin; pin=$(bash -c ". '$T/f.sh'; printf '%s\n' \"\$CADDY_PIN\"")
  { echo '#!/usr/bin/env bash'
    echo 'case $1 in'
    printf 'build-info) printf "path\\tmobaweb.net/caddy\\n"\n'
    while read -r m v h; do
      [[ -n $m ]] || continue
      [[ -n ${2:-} && $m == github.com/caddyserver/caddy/v2 ]] && v=$2
      printf '  printf "dep\\t%s\\t%s\\t%s\\n"\n' "$m" "$v" "$h"
    done <<<"$pin"
    [[ ${3:-} == "=>" ]] && printf '  printf "=>\\tgithub.com/x/y\\tv1\\n"\n'
    echo '  ;;'
    echo 'list-modules) echo dns.providers.cloudflare ;;'
    echo 'version) echo "v2.11.9 h1:lazni" ;;'
    echo 'esac'
  } > "$1"; chmod 755 "$1"
}
nok=0
ok()   { echo "  ✓ $1"; }
pada() { echo "  ✗ $1"; nok=$((nok + 1)); }
# shellcheck disable=SC2034  # HERE i ARCH čita preuzmi_caddy iz f.sh
run() { # run HERE OUT → izlaz u $T/out; curl uvek pada (nema interneta), pa se vidi da li je pokušan
  (HERE=$1 ARCH=amd64; . "$T/f.sh"; curl() { echo "curl pozvan" >&2; return 7; }; preuzmi_caddy "$2") >"$T/out" 2>&1
}
mkdir -p "$T/pk/caddy" "$T/bez"
lazni "$T/pk/caddy/caddy-linux-amd64"
run "$T/pk" "$T/c1" && [[ -x $T/c1 ]] && grep -q "iz paketa" "$T/out" && ! grep -q "curl pozvan" "$T/out" \
  && ok "Caddy iz paketa: postavljen bez preuzimanja" || pada "Caddy iz paketa nije postavljen: $(cat "$T/out")"
lazni "$T/pk/caddy/caddy-linux-amd64" v2.99.0
run "$T/pk" "$T/c2" && pada "program druge verzije iz paketa je postavljen" || { [[ -e $T/c2 ]] && pada "odbijen program je ostao na disku" || ok "druga verzija u paketu: odbijena, ništa ne ostaje"; }
lazni "$T/pk/caddy/caddy-linux-amd64" "" "=>"
run "$T/pk" "$T/c3" && pada "program sa zamenjenim modulima je postavljen" || ok "zamenjeni moduli: odbijeno"
run "$T/bez" "$T/c4"; grep -q "curl pozvan" "$T/out" && [[ ! -e $T/c4 ]] && ok "bez Caddy-ja u paketu: preuzimanje (rezerva)" || pada "bez Caddy-ja u paketu nije pokušano preuzimanje: $(cat "$T/out")"
if [[ -n ${2:-} ]]; then
  (. "$T/f.sh"; proveri_caddy "$2") >"$T/out" 2>&1 && ok "pravi Caddy ($("$2" version | cut -d' ' -f1)) prolazi proveru servera" || pada "pravi Caddy ne prolazi proveru servera: $(cat "$T/out")"
fi
(( nok == 0 )) && echo "proba-caddy: sve prolazi" || { echo "proba-caddy: $nok ne prolazi"; exit 1; }
