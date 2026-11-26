#!/usr/bin/env bash
# Proba izbora formata noćne kopije (instaliraj.sh → moba-kopija → napravi_lokalnu).
# Pokreće je provere.sh:  bash proba-kopija.sh PUTANJA/instaliraj.sh
# 26. 11. 2026: uz pipefail je „moba -h | grep -q -- -all“ ponekad padala (SIGPIPE),
# pa je kopija na serveru sa 0.13.31 napravljena u starom formatu .tar.gz.enc.
# Lažni program ispisuje dugu pomoć malo-pomalo; kopija mora uvek biti .mobakapija,
# a program bez -all (vraćena starija verzija) i dalje daje stari format.
set -uo pipefail
INST=${1:?putanja do instaliraj.sh}
command -v openssl >/dev/null || { echo "proba-kopija: treba openssl"; exit 2; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
sed -n '/^napravi_lokalnu() {/,/^}/p' "$INST" | sed "s#/usr/local/bin/moba#$T/moba#g" > "$T/f.sh"
[[ -s $T/f.sh ]] || { echo "proba-kopija: napravi_lokalnu nije nađena u $INST"; exit 1; }
cat > "$T/moba" <<'EOF'
#!/usr/bin/env bash
if [[ " $* " == *" -h "* ]]; then
  echo "Usage of gateway-backup:"
  [[ -n ${BEZ_ALL:-} ]] || printf '  -all\n    \tsve\n'
  for i in $(seq 300); do echo "  -opcija$i"; done
  exit 0
fi
while [[ $# -gt 0 ]]; do [[ $1 == -out ]] && { echo kopija > "$2"; exit 0; }; shift; done
exit 1
EOF
chmod +x "$T/moba"
mkdir -p "$T/data"; echo x > "$T/data/a"; echo lozinka > "$T/pw"
nok=0
ok()   { echo "  ✓ $1"; }
pada() { echo "  ✗ $1"; nok=$((nok + 1)); }
jednom() { # $1 = ime; ispisuje putanju napravljene kopije
  ( set -uo pipefail; export DATA=$T/data PW=$T/pw; F="$T/out/moba-kapija-$1.mobakapija"
    source "$T/f.sh"; napravi_lokalnu >/dev/null 2>&1 && echo "$F" )
}
mkdir "$T/out"
staro=0
for i in $(seq 50); do
  f=$(jednom "$i"); [[ $f == *.mobakapija && -s $f ]] || staro=$((staro + 1))
done
(( staro == 0 )) && ok "50 noćnih kopija: sve u formatu .mobakapija" || pada "$staro od 50 kopija nije .mobakapija (pomoć programa | grep uz pipefail?)"
f=$(BEZ_ALL=1 jednom stari)
[[ $f == *.tar.gz.enc && -s $f ]] && ok "program bez -all: stari format .tar.gz.enc" || pada "program bez -all: '$f'"
(( nok == 0 )) && echo "proba-kopija: sve prolazi" || { echo "proba-kopija: $nok ne prolazi"; exit 1; }
