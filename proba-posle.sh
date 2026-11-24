#!/usr/bin/env bash
# Proba provere posle nadogradnje (instaliraj.sh → provera_posle_nadogradnje) sa lažnim programom.
# Pokreće je provere.sh:  bash proba-posle.sh PUTANJA/instaliraj.sh
# Slučajevi: sve prođe; kapiju pokreće stari program; funkcije padnu; prava kapija ne odgovara.
set -uo pipefail
INST=${1:?putanja do instaliraj.sh}
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
sed -n '/^provera_posle_nadogradnje() {/,/^}/p' "$INST" > "$T/f.sh"
[[ -s $T/f.sh ]] || { echo "proba-posle: provera_posle_nadogradnje nije nađena"; exit 2; }
# shellcheck disable=SC1091
. "$T/f.sh"

MOBA_BIN=$T/moba VERSION=9.9.9 GL=mobaweb.net DOMAIN=mobaweb.rs
export VERSION GL DOMAIN
export MOBA_BIN
cat > "$MOBA_BIN" <<'LAZNI'
#!/usr/bin/env bash
case "$1" in
selftest) [[ -z ${PADA_SELFTEST:-} ]] && { echo "✓ objava"; exit 0; }; printf '✓ objava\n✗ rezervacije: bez duplih termina\n    dupli termin primljen\n'; exit 1 ;;
gateway-smoke) [[ -z ${PADA_SPOLJA:-} ]] && { echo "  ✓ kapija odgovara preko HTTPS-a"; exit 0; }; echo "  ✗ kapija (mobaweb.net/_moba/api/public): connection refused"; exit 1 ;;
esac
LAZNI
chmod 755 "$MOBA_BIN"
korak() { :; }
systemctl() { echo 4242; }
readlink() { echo "${EXE:-$MOBA_BIN}"; }
chown() { :; }
# runuser se zove preko timeout-a, pa mora da bude program, ne funkcija
mkdir -p "$T/bin"; printf '#!/usr/bin/env bash\nshift 3; exec "$@"\n' > "$T/bin/runuser"; chmod 755 "$T/bin/runuser"
PATH=$T/bin:$PATH

los=0
proba() { # $1 opis, $2 očekivani kod, $3 tekst koji mora da se vidi
  local out rc
  out=$(provera_posle_nadogradnje 2>&1); rc=$?
  if [[ $rc != "$2" ]] || ! grep -qF -- "$3" <<<"$out"; then echo "✗ $1: kod $rc"; printf '%s\n' "$out" | sed 's/^/    /'; los=1
  else echo "✓ $1"; fi
}
proba "sve radi" 0 "✓ objava, prikaz, istorija, forma, rezervacija i nalog rade"
EXE=/usr/local/bin/moba.prethodna proba "kapiju pokreće stari program" 1 "✗ kapiju ne pokreće novi program (/usr/local/bin/moba.prethodna)"
PADA_SELFTEST=1 proba "funkcije padaju" 1 "✗ rezervacije: bez duplih termina"
PADA_SELFTEST=1 proba "vidi se i zašto" 1 "dupli termin primljen"
PADA_SPOLJA=1 proba "prava kapija ne odgovara" 1 "connection refused"
exit $los
