#!/usr/bin/env bash
# Provere pre izdanja (security gates). izdanje.sh ih pokreće pre pravljenja
# paketa i ne pravi izdanje ako bilo koja ne prođe. Iste provere, uz alate
# kojima treba internet (staticcheck, govulncheck, gosec, gitleaks), radi i
# GitHub Actions na svaki push (.github/workflows/provere.yml).
#
#   bash provere.sh [FOLDER_SA_KODOM] [FOLDER_SERVERSKIH_SKRIPTI]
set -uo pipefail
SRC=$(cd "${1:-.}" && pwd)
SRV=${2:-$SRC/server}
[[ -d $SRV ]] && SRV=$(cd "$SRV" && pwd)
nok=0
ok()   { printf '  ✓ %s\n' "$1"; }
pada() { printf '  ✗ %s\n' "$1"; [[ -n ${2:-} ]] && printf '%s\n' "$2" | sed 's/^/      /' | head -${PROVERE_REDOVA:-60}; nok=$((nok + 1)); }
cd "$SRC" || exit 2
echo "provere: $SRC"

# 1. formatiranje i vet
out=$(gofmt -l . 2>&1); [[ -z $out ]] && ok "gofmt" || pada "gofmt: neformatirani fajlovi" "$out"
out=$(go vet ./... 2>&1) && ok "go vet" || pada "go vet" "$out"

# 2. testovi (selftest pokreće izdanje.sh posebno)
out=$(go test ./... 2>&1) && ok "go test" || pada "go test" "$(grep -A4 -E '✗|--- FAIL|panic:' <<<"$out" | head -40; tail -3 <<<"$out")"

# 3. skripte za server
if command -v shellcheck >/dev/null; then
  mapfile -t sh < <(find "$SRV" -maxdepth 1 -name '*.sh' 2>/dev/null; ls "$SRC"/*.sh 2>/dev/null)
  out=$(shellcheck -S warning -f gcc "${sh[@]}" 2>&1) && ok "shellcheck (${#sh[@]} skripti)" || pada "shellcheck" "$out"
else
  pada "shellcheck nije instaliran (apt-get install shellcheck)"
fi

# 4. tajne u kodu: privatni ključevi, poznati oblici tokena, fajlovi koji su tajne po imenu
pat='-----BEGIN ([A-Z]+ )?PRIVATE KEY-----|AKIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{40,}|xox[baprs]-[A-Za-z0-9-]{10,}|sk-ant-[A-Za-z0-9_-]{20,}|AIza[0-9A-Za-z_-]{35}'
out=$(grep -rIEn --exclude-dir=.git --exclude=provere.sh -e "$pat" "$SRC" "$SRV" 2>/dev/null | sort -u | cut -c1-160)
[[ -z $out ]] && ok "tajne: nema ključeva ni tokena u kodu" || pada "tajne: pronađeno nešto što liči na ključ ili token" "$out"
out=$(find "$SRC" "$SRV" -path '*/.git' -prune -o -type f \( -name '*.key' -o -name '*.pem' -o -name '*.p12' -o -name '.env' -o -name 'rclone.conf' -o -name 'admin-2fa.json' -o -name 'notify.json' \) -print 2>/dev/null | sort -u)
[[ -z $out ]] && ok "tajne: nema fajlova sa ključevima" || pada "tajne: fajlovi koji ne smeju u paket ili repo" "$out"

# 4a. oznake za gosec (#nosec) moraju biti komentari, a ne deo teksta (npr. HTML-a u `…` stringu)
out=$(for f in "$SRC"/*.go; do awk -v F="$(basename "$f")" '/#nosec/ { n=gsub(/`/,"`"); if (n%2==1) print F":"NR }' "$f"; done)
[[ -z $out ]] && ok "#nosec oznake su komentari" || pada "#nosec oznaka je unutar teksta (ušla bi u stranicu)" "$out"

# 5. alati kojima treba internet: ovde ako su instalirani, inače ih radi GitHub Actions
for t in staticcheck govulncheck gosec gitleaks; do
  command -v $t >/dev/null || { printf '  · %s nije instaliran ovde (radi ga GitHub Actions)\n' $t; continue; }
  case $t in
    staticcheck) out=$(staticcheck ./... 2>&1) ;;
    govulncheck) out=$(govulncheck ./... 2>&1) ;;
    # G104: neproverene greške (puno šuma); G304/G703: putanje fajlova. Moba čita i piše samo u svom
    # folderu podataka i u folderu sajta, a imena koja stižu spolja prolaze validPath (selftest proverava „..“).
    gosec)       out=$(gosec -quiet -fmt=golint -severity medium -confidence medium -exclude=G104,G304,G703 ./... 2>&1) ;;
    gitleaks)    out=$(gitleaks detect --no-banner --redact -v --config "$SRC/.gitleaks.toml" --source "$SRC" 2>&1) ;; # --redact: ni nađena tajna se ne ispisuje
  esac && ok $t || pada $t "$out"
done

if (( nok )); then echo "provere: NE PROLAZI ($nok)"; exit 1; fi
echo "provere: sve prolazi"
