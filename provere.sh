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
  mapfile -t sh < <(find "$SRV" -maxdepth 1 -name '*.sh' 2>/dev/null; ls "$SRC"/*.sh "$SRC"/caddy/*.sh 2>/dev/null)
  out=$(shellcheck -S warning -f gcc "${sh[@]}" 2>&1) && ok "shellcheck (${#sh[@]} skripti)" || pada "shellcheck" "$out"
else
  pada "shellcheck nije instaliran (apt-get install shellcheck)"
fi

# 3a. DNS prelazak (prebaci_dns) protiv lažnog Cloudflare-a
if [[ -f $SRV/instaliraj.sh && -f $SRC/proba-dns.sh ]]; then
  out=$(bash "$SRC/proba-dns.sh" "$SRV/instaliraj.sh" 2>&1) && ok "DNS prelazak (proba-dns.sh)" || pada "DNS prelazak" "$out"
fi

# 3a2. provera posle nadogradnje (provera_posle_nadogradnje) sa lažnim programom
if [[ -f $SRV/instaliraj.sh && -f $SRC/proba-posle.sh ]]; then
  out=$(bash "$SRC/proba-posle.sh" "$SRV/instaliraj.sh" 2>&1) && ok "provera posle nadogradnje (proba-posle.sh)" || pada "provera posle nadogradnje" "$out"
fi

# 3a3. provera Cloudflare tokena (korisnički i token naloga) protiv lažnog Cloudflare-a
if [[ -f $SRV/instaliraj.sh && -f $SRC/proba-token.sh ]]; then
  out=$(bash "$SRC/proba-token.sh" "$SRV/instaliraj.sh" 2>&1) && ok "provera Cloudflare tokena (proba-token.sh)" || pada "provera Cloudflare tokena" "$out"
fi

# 3b. prva instalacija potpisanog paketa: otisak ključa mora da se potvrdi; README nosi tačan otisak
if [[ -f $SRV/instaliraj.sh && -f $SRC/proba-kopija.sh ]]; then
  out=$(bash "$SRC/proba-kopija.sh" "$SRV/instaliraj.sh" 2>&1) && ok "format noćne kopije (proba-kopija.sh)" || pada "format noćne kopije" "$out"
fi
if [[ -f $SRV/instaliraj.sh && -f $SRC/proba-caddy.sh ]]; then
  out=$(bash "$SRC/proba-caddy.sh" "$SRV/instaliraj.sh" 2>&1) && ok "Caddy iz paketa (proba-caddy.sh)" || pada "Caddy iz paketa" "$out"
fi
if [[ -f $SRV/paket.sh && -f $SRC/proba-paket.sh ]]; then
  out=$(bash "$SRC/proba-paket.sh" "$SRV/paket.sh" 2>&1) && ok "prva instalacija paketa (proba-paket.sh)" || pada "prva instalacija paketa" "$out"
  if [[ -f $SRV/paket.pub ]]; then
    ot=$(bash "$SRV/paket.sh" otisak "$SRV/paket.pub")
    grep -qF "$ot" "$SRC/README.md" && ok "README nosi otisak ključa izdavača ($ot)" || pada "README nema otisak ključa izdavača" "$ot"
  fi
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

# 6. dokumentacija prati kod: svaki Go fajl, mod instaliraj.sh i systemd jedinica servera mora biti
#    opisan u arhitekturi (ili u UPUTSTVU), a arhitektura ne sme da pominje fajlove kojih više nema.
#    Fajl se računa kao opisan ako je naveden tačno ili ga pokriva oznaka tipa `tray_*.go`.
ARH=$SRC/docs/arhitektura/README.md
DOK_IZUZECI=""   # imena Go fajlova koja namerno nisu u arhitekturi, odvojena razmakom
if [[ -f $ARH ]]; then
  mapfile -t glob < <(grep -oE '[a-z0-9_]*\*[a-z0-9_]*\.go' "$ARH" | sort -u)
  fali=()
  for f in "$SRC"/*.go; do
    f=$(basename "$f"); [[ $f == *_test.go ]] && continue
    [[ " $DOK_IZUZECI " == *" $f "* ]] && continue
    grep -qF -- "$f" "$ARH" && continue
    pokriven=0
    # shellcheck disable=SC2053  # $g je namerno obrazac (tray_*.go)
    for g in "${glob[@]}"; do [[ $f == $g ]] && { pokriven=1; break; }; done
    (( pokriven )) || fali+=("$f")
  done
  [[ ${#fali[@]} == 0 ]] && ok "arhitektura opisuje sve Go fajlove" || pada "arhitektura (docs/arhitektura/README.md) ne pominje ove fajlove; dodaj ih u tabelu komponenti" "${fali[*]}"
  out=$(grep -oE '[a-z0-9_]+\.go' "$ARH" | sort -u | while read -r g; do [[ -f $SRC/$g ]] || echo "$g"; done)
  [[ -z $out ]] && ok "arhitektura ne pominje obrisane fajlove" || pada "arhitektura pominje fajlove kojih nema" "$out"
  if [[ -f $SRV/instaliraj.sh ]]; then
    out=$(grep -oE '"\$MODE" == "[a-z0-9-]+"' "$SRV/instaliraj.sh" | cut -d'"' -f4 | sort -u | while read -r m; do
      grep -qF -- "$m" "$ARH" "$SRV/UPUTSTVO.md" 2>/dev/null || echo "instaliraj.sh $m"; done
      grep -oE 'moba-[a-z-]+\.(service|timer)' "$SRV/instaliraj.sh" | sort -u | while read -r u; do grep -qF -- "$u" "$ARH" || echo "$u"; done)
    [[ -z $out ]] && ok "modovi instaliraj.sh i servisi su opisani" || pada "nisu opisani u arhitekturi ili UPUTSTVU" "$out"
  fi
else
  pada "nema docs/arhitektura/README.md"
fi

if (( nok )); then echo "provere: NE PROLAZI ($nok)"; exit 1; fi
echo "provere: sve prolazi"
