#!/usr/bin/env bash
# shellcheck disable=SC1111,SC1090  # „…“ su srpski navodnici u porukama; $TOKEN_FILE se pravi na serveru
# Moba kapija + sajt na praznom VPS-u (Debian 12 / Ubuntu 22.04+).
#
#   sudo ./instaliraj.sh            puna instalacija (pita za Cloudflare token)
#   sudo ./instaliraj.sh sajt       samo osveži sajt u /var/www/mobaweb
#   sudo ./instaliraj.sh program    samo zameni program kapije i ponovo je pokreni
#   sudo ./instaliraj.sh nadogradnja   nova verzija: program kapije + sajt + broj verzije za korisnike
#   sudo ./instaliraj.sh kopija-r2     šifrovana noćna kopija na Cloudflare R2 (pita za ključ)
#   sudo ./instaliraj.sh dva-domena    prelazak na dva domena (radi ga i nadogradnja na 0.11.0)
#   sudo ./instaliraj.sh caddy-program zameni Caddy proverenom verzijom (sa vraćanjem ako ne radi)
#   sudo ./instaliraj.sh firewall      uključi firewall (ufw): otvoreni samo SSH, 80 i 443
#   sudo ./instaliraj.sh caddy         samo dopune Caddy-ja (stranica 404, HSTS, sopstveni domeni), sa vraćanjem ako ne uspe
#   sudo ./instaliraj.sh u-izradi      sajt DOMEN vidi samo ko otvori tajni link; ostali vide „Uskoro“ (kapija i sajtovi korisnika rade)
#   sudo ./instaliraj.sh javno         sajt DOMEN ponovo vide svi
#   sudo ./instaliraj.sh samo-kljuc    SSH prijava samo ključem (lozinka isključena); proveri ključ pre toga
#   sudo ./instaliraj.sh lozinka-ponovo vrati SSH prijavu lozinkom (ako ključ ne radi)
#   sudo ./instaliraj.sh proba-oporavka FAJL  proba oporavka iz kopije (i na drugoj mašini, npr. virtuelnoj)
#   sudo ./instaliraj.sh prelazak [DATUM]  NOV SERVER umesto starog: instalacija + podaci i sajtovi iz kopija u R2
#                                       (najnovije, ili najnovije do DATUMA, npr. 2026-11-15, ako su novije sumnjive),
#                                       pa (uz potvrdu) DNS u Cloudflare-u na novu adresu. Na starom serveru se ništa ne radi.
#   sudo ./instaliraj.sh prelazak-zavrsi  samo poslednji korak prelaska: DNS na ovaj server i kopije u oblak odavde
#   sudo ./instaliraj.sh tajne         spisak tajni na serveru: gde su, prava, starost, kako se menjaju (bez vrednosti)
#   sudo ./instaliraj.sh nov-cloudflare-token   zameni Cloudflare token (proveri ga pre zamene, vrati stari ako ne radi)
#   sudo ./instaliraj.sh nova-lozinka-kopija    nova lozinka rezervnih kopija (stara ostaje za starije kopije 35 dana)
#   sudo ./instaliraj.sh nov-kljuc-upravljanja  nov ključ za upravljanje; sve prijave u upravljanje se odjavljuju
#   sudo ./instaliraj.sh dns [primeni]  DNS zapisi u Cloudflare-u kao kod (OpenTofu, infra/cloudflare): plan, pa primena uz potvrdu
#   sudo ./instaliraj.sh dns caa|bez-caa  uključi ili isključi CAA zapise (ko sme da izda sertifikat), pa plan
#   sudo ./instaliraj.sh dns zastita|bez-zastite  sajtovi kroz Cloudflare proxy za vreme napada (i nazad), pa plan
#
# Šta postavlja:
#   /usr/local/bin/moba        kapija (sluša samo lokalno, 127.0.0.1:8080)
#   /usr/local/bin/caddy       Caddy sa Cloudflare modulom (HTTPS, portovi 80 i 443)
#   /var/www/mobaweb           sajt na https://DOMEN/
#   /var/lib/moba              podaci kapije (imena, kopije sajtova, poruke u redu)
#   /etc/moba                  Caddyfile i token (čitljiv samo root-u i Caddy-ju)
set -euo pipefail

# Dva domena (0.11.0): MAIN je domen kapije i operatera (sajt o Mobi, upravljanje,
# veze programa, preuzimanje), DOMAIN je domen sajtova korisnika (ime.mobaweb.rs).
# Ako jedan sajt korisnika napravi problem (prevara, prijava), stradaće samo DOMAIN.
DOMAIN="mobaweb.rs"
MAIN="mobaweb.net"
EMAIL_DEFAULT="admin@$MAIN"
# GL: domen na kom kapija sada stvarno radi (pre prelaska na dva domena to je još DOMAIN)
GL=$DOMAIN
[[ -f /etc/moba/Caddyfile ]] && grep -q "^$MAIN {" /etc/moba/Caddyfile 2>/dev/null && GL=$MAIN
VERSION="0.36.0"
# Caddy: dozvoljene verzije i otisci izvornog koda (h1, kao u go.sum). Od 0.29.2 Caddy
# dolazi u potpisanom paketu (caddy/caddy-linux-amd64, napravljen pri izdanju od ovih
# verzija); samo paket bez njega preuzima sa caddyserver.com, koji ne nudi zadatu verziju.
# Pre upotrebe se svaki put proveri da je program napravljen baš od jedne od ovih
# verzija (caddy build-info).
# Drugačiji program se ne postavlja; nova verzija Caddy-ja ulazi tek sa novim paketom Mobe.
# Za isti modul može biti više redova (bilo koji od njih važi).
CADDY_PIN="github.com/caddyserver/caddy/v2 v2.11.9 h1:bhZtcRKQOq0fuLvEgCdPYvUxXyGn9kzjG4lh2332DTE=
github.com/caddy-dns/cloudflare v0.2.4 h1:h51SY6+JeevBcPtQ6xZxGRakYzbGiOXeJCFowQj/bGg=
github.com/libdns/cloudflare v0.2.2 h1:XWHv+C1dDcApqazlh08Q6pjytYLgR2a+Y3xrXFu0vsI="
MODE="${1:-sve}"
HERE="$(cd "$(dirname "$0")" && pwd)"

die() { echo; echo "GREŠKA: $*" >&2; exit 1; }
korak() { echo; echo "==> $*"; }
[[ $EUID -eq 0 ]] || die "pokreni kao root:  sudo ./instaliraj.sh"
[[ -f "$HERE/bin/moba" ]] || die "nema $HERE/bin/moba (pokreni iz raspakovanog foldera)"
case "$(uname -m)" in x86_64|amd64) ARCH=amd64 ;; *) die "ovaj paket je za x86_64 server, a ovo je $(uname -m)" ;; esac

# Sajt se postavlja kao celina: novi folder se pripremi sa strane i zameni stari
# u jednom potezu, pa ne ostaju fajlovi iz ranijih izdanja.
# Secret part of the download address: made once, kept in /etc/moba, so the
# program is not public on the site, only linked from the users' Moba panels.
kljuc_preuzimanja() {
  local f=/etc/moba/preuzimanje-kljuc d=/var/lib/moba/preuzimanje-kljuc
  install -d -m 0755 /etc/moba
  # posle prelaska na novi server ključ stiže sa podacima kapije, pa tajni link ostaje isti
  [[ ! -s $f && -s $d ]] && (umask 077; cp "$d" "$f")
  [[ -s $f ]] || (umask 077; tr -dc 'a-z0-9' </dev/urandom | head -c 20 > "$f")
  if [[ -d /var/lib/moba && ! -s $d ]] && id -u moba >/dev/null 2>&1; then install -m 0600 -o moba -g moba "$f" "$d" 2>/dev/null || true; fi
  cat "$f"
}

# -download in the gateway service: the panel of an older Moba links to the new one.
postavi_link_za_preuzimanje() {
  local svc=/etc/systemd/system/moba-gateway.service
  sed -i -E "s# -download [^ ]+##" "$svc"
  if [[ -f "$HERE/preuzimanje/Moba.exe" ]]; then
    local url k
    k=$(kljuc_preuzimanja); url="https://$GL/preuzmi/$k/$VERSION/Moba.exe"
    # od 0.13.30 link vodi na MobaSetup.exe: starije (portabl) Mobe tako dobiju stranicu sa izborom
    # „Instaliraj“ ili „Pokreni bez instalacije“; nova Moba sama bira Moba.exe ili MobaSetup.exe
    [[ -f "$HERE/preuzimanje/MobaSetup.exe" ]] && url="https://$GL/preuzmi/$k/$VERSION/MobaSetup.exe"
    sed -i -E "s#(-latest [0-9][0-9.]*)#\1 -download $url#" "$svc"
    echo "preuzimanje: Moba $VERSION za korisnike (link je u panelu starijih verzija)"
  fi
}

postavi_sajt() {
  korak "Sajt → /var/www/mobaweb"
  rm -rf /var/www/mobaweb.novi /var/www/mobaweb.stari
  [[ "$MODE" == "sajt" ]] && proveri_paket
  install -d -m 0755 /var/www/mobaweb.novi
  cp -r "$HERE/sajt/." /var/www/mobaweb.novi/
  chown -R root:root /var/www/mobaweb.novi
  find /var/www/mobaweb.novi -type d -exec chmod 0755 {} +
  find /var/www/mobaweb.novi -type f -exec chmod 0644 {} +
  [[ -f /var/www/mobaweb.novi/index.html ]] || die "u paketu nema sajt/index.html"
  # Moba.exe for users: on an address only Moba panels know (sent with -download)
  rm -f /etc/moba/preuzimanje.sha256.novo
  if [[ -f "$HERE/preuzimanje/Moba.exe" ]]; then
    local d k
    k=$(kljuc_preuzimanja); d="/var/www/mobaweb.novi/preuzmi/$k/$VERSION"
    install -d -m 0755 "$d"
    install -m 0644 "$HERE/preuzimanje/Moba.exe" "$d/Moba.exe"
    install -d -m 0755 /etc/moba
    (umask 077; echo "$(sha256sum "$d/Moba.exe" | cut -d' ' -f1) preuzmi/$(kljuc_preuzimanja)/$VERSION/Moba.exe" > /etc/moba/preuzimanje.sha256.novo)
    # instalirana Moba (0.13.30) se nadograđuje sa MobaSetup.exe iz istog foldera
    if [[ -f "$HERE/preuzimanje/MobaSetup.exe" ]]; then
      install -m 0644 "$HERE/preuzimanje/MobaSetup.exe" "$d/MobaSetup.exe"
      (umask 077; echo "$(sha256sum "$d/MobaSetup.exe" | cut -d' ' -f1) preuzmi/$(kljuc_preuzimanja)/$VERSION/MobaSetup.exe" >> /etc/moba/preuzimanje.sha256.novo)
    fi
  fi
  # javno preuzimanje (od 0.13.16, stranica Preuzimanje): sve verzije i otisci na
  # stalnim adresama /preuzmi/<fajl>; tajni link iznad ostaje za panele starijih Moba
  local f
  # izdanje.json(.sig): spisak izdanja i potpis izdavača za automatsku nadogradnju (0.26.0)
  for f in MobaSetup.exe Moba.exe Moba-macos-apple.zip Moba-macos-intel.zip moba-macos-apple moba-macos-intel moba-linux-x64 moba-linux-arm64 moba-sha256.txt izdanje.json izdanje.json.sig; do
    if [[ -f "$HERE/preuzimanje/$f" ]]; then install -D -m 0644 "$HERE/preuzimanje/$f" "/var/www/mobaweb.novi/preuzmi/$f"; fi
  done
  # prethodni sajt i njegovi otisci ostaju dok nadogradnja ne uspe (vrati_sajt)
  rm -rf /var/www/mobaweb.prethodni
  [[ -d /var/www/mobaweb ]] && mv /var/www/mobaweb /var/www/mobaweb.prethodni
  mv /var/www/mobaweb.novi /var/www/mobaweb
  for h in sajt preuzimanje; do [[ -f /etc/moba/$h.sha256 ]] && cp -p /etc/moba/$h.sha256 /etc/moba/$h.sha256.prethodni; done
  if [[ -f /etc/moba/preuzimanje.sha256.novo ]]; then mv /etc/moba/preuzimanje.sha256.novo /etc/moba/preuzimanje.sha256; else rm -f /etc/moba/preuzimanje.sha256; fi
  # otisak svakog fajla sajta: moba-provera prijavi izmenjen, nestao ili dodat fajl
  (umask 077; cd /var/www/mobaweb && find . -type f -print0 | sort -z | xargs -0 sha256sum > /etc/moba/sajt.sha256)
}
# Paket mora biti isti kao kad ga je izdavač napravio: SHA256SUMS.txt pokriva svaki
# fajl paketa i potpisan je ključem Ed25519 (SHA256SUMS.txt.sig). Proverava ga
# moba-paket koji je VEĆ na serveru (/usr/local/bin/moba-paket, ključ /etc/moba/paket.pub);
# samo prvi put, dok ga nema, skripta iz paketa i ključ iz paketa (otisak se ispiše).
# Otisci programa se zapisuju u /etc/moba, pa „sudo moba-provera“ primeti kasnije izmene.
PAKET_PROVEREN=""
proveri_paket() {
  [[ -n $PAKET_PROVEREN ]] && return 0
  if [[ -n ${MOBA_PAKET_PROVEREN:-} && -x /usr/local/bin/moba-paket ]]; then
    echo "paket:   proveren pre pokretanja (moba-paket nadogradi)"
  elif [[ -x /usr/local/bin/moba-paket ]]; then
    /usr/local/bin/moba-paket proveri "$HERE" || die "paket nije prošao proveru; preuzmi ga ponovo (ništa nije menjano)"
  else
    bash "$HERE/paket.sh" proveri "$HERE" || die "paket nije prošao proveru; preuzmi ga ponovo (ništa nije menjano)"
  fi
  PAKET_PROVEREN=1
}
# posle uspešne provere: proveravač i ključ izdavača ostaju na serveru za sledeće pakete
postavi_proveru_paketa() {
  install -m 0755 "$HERE/paket.sh" /usr/local/bin/moba-paket
  install -d -m 0755 /etc/moba
  if [[ ! -f /etc/moba/paket.pub ]]; then
    install -m 0644 "$HERE/paket.pub" /etc/moba/paket.pub
    echo "paket:   ključ izdavača zapisan (/etc/moba/paket.pub); sledeće nadogradnje:  sudo moba-paket nadogradi FOLDER"
  fi
}
# Ako nadogradnja ne uspe: prethodni sajt (i otisci) se vraćaju zajedno sa programom.
vrati_sajt() {
  [[ -d /var/www/mobaweb.prethodni ]] || return 0
  rm -rf /var/www/mobaweb.vracen; mv /var/www/mobaweb /var/www/mobaweb.vracen
  mv /var/www/mobaweb.prethodni /var/www/mobaweb; rm -rf /var/www/mobaweb.vracen
  for h in sajt preuzimanje; do
    if [[ -f /etc/moba/$h.sha256.prethodni ]]; then mv /etc/moba/$h.sha256.prethodni /etc/moba/$h.sha256; else rm -f /etc/moba/$h.sha256; fi
  done
  echo "sajt:    vraćen prethodni"
}
zaboravi_prethodni_sajt() { rm -rf /var/www/mobaweb.prethodni /etc/moba/sajt.sha256.prethodni /etc/moba/preuzimanje.sha256.prethodni; }
# Stari program se čuva kao moba.prethodna, da nadogradnja može da se vrati.
postavi_program() {
  korak "Program kapije → /usr/local/bin/moba"
  proveri_paket
  [[ -f /usr/local/bin/moba ]] && cp -p /usr/local/bin/moba /usr/local/bin/moba.prethodna
  install -m 0755 "$HERE/bin/moba" /usr/local/bin/moba.novo
  /usr/local/bin/moba.novo help >/dev/null 2>&1 || { rm -f /usr/local/bin/moba.novo; die "novi program ne može da se pokrene na ovom serveru"; }
  mv /usr/local/bin/moba.novo /usr/local/bin/moba
  install -d -m 0755 /etc/moba
  sha256sum /usr/local/bin/moba | cut -d' ' -f1 > /etc/moba/program.sha256
  install -m 0755 "$HERE/provera.sh" /usr/local/bin/moba-provera   # sudo moba-provera
  postavi_proveru_paketa
  printf '%s\n' "$CADDY_PIN" > /etc/moba/caddy.verzije; chmod 644 /etc/moba/caddy.verzije
  postavi_nadzor
  # popravka iz 0.10.3 (kopija-r2 je folderu dala 0700, pa Caddy nije mogao da pročita Caddyfile)
  [[ -d /etc/moba ]] && chmod 755 /etc/moba
  [[ -f /etc/moba/Caddyfile ]] && chmod 644 /etc/moba/Caddyfile
}
# Dnevni nadzor (0.10.37): „moba-provera --brzo“ svakog jutra; kad nađe problem ili novo
# upozorenje (npr. nov SSH ključ), mejl operateru — podešavanje mejla je ono iz
# Upravljanja kapijom (Obaveštenja mejlom). Kad se sve popravi, javi i to.
postavi_nadzor() {
  cat > /usr/local/bin/moba-nadzor <<'NADZOR'
#!/usr/bin/env bash
# Dnevni nadzor Moba servera: sudo moba-nadzor (radi ga i tajmer moba-nadzor.timer svakog jutra).
set -uo pipefail
SP=/var/lib/moba-provera; install -d -m 0700 "$SP"
ST=$SP/nadzor.stanje; UP=$SP/nadzor.upozorenja
H=$(hostname -f 2>/dev/null || hostname)
OUT=$(/usr/local/bin/moba-provera --brzo 2>&1); rc=$?
LOS=$(grep -E '^\s*✗' <<<"$OUT" || true)
UPZ=$(grep -E '^\s*!' <<<"$OUT" | sort || true)
STARO=$(cat "$ST" 2>/dev/null || echo ok)
NOVA=$(comm -13 <(sort "$UP" 2>/dev/null) <(printf '%s\n' "$UPZ" | sed '/^$/d') || true)
posalji() { # $1 naslov, tekst sa ulaza
  /usr/local/bin/moba gateway-notify -data /var/lib/moba -subject "$1" -body-file - >/dev/null 2>"$SP/nadzor.greska" \
    && echo "nadzor: mejl poslat ($1)" || echo "nadzor: mejl NIJE poslat: $(tail -1 "$SP/nadzor.greska")"
}
if (( rc != 0 )) || [[ -n $LOS ]]; then
  { echo "Dnevna provera servera $H je našla problem:"; echo; printf '%s\n' "$LOS"
    [[ -n $NOVA ]] && { echo; echo "Nova upozorenja:"; printf '%s\n' "$NOVA"; }
    echo; echo "Ceo izveštaj (isto pokazuje: sudo moba-provera --brzo):"; echo; printf '%s\n' "$OUT"; } | posalji "Moba server $H: problem"
  echo problem > "$ST"
elif [[ -n $NOVA ]]; then
  { echo "Dnevna provera servera $H ima nova upozorenja:"; echo; printf '%s\n' "$NOVA"; echo
    echo "Ako je promena tvoja (npr. dodat ključ), prihvati je: sudo moba-provera --prihvati"
    echo; echo "Ceo izveštaj:"; echo; printf '%s\n' "$OUT"; } | posalji "Moba server $H: nova upozorenja"
  echo ok > "$ST"
elif [[ $STARO == problem ]]; then
  { echo "Dnevna provera servera $H: sve je opet u redu."; echo; printf '%s\n' "$OUT"; } | posalji "Moba server $H: opet u redu"
  echo ok > "$ST"
else
  echo ok > "$ST"
fi
printf '%s\n' "$UPZ" | sed '/^$/d' > "$UP"
date +%s > "$SP/nadzor.poslednji"
# zbir za upravljanje kapijom (Pregled → Zdravlje servera, od 0.13.29), sa mesečnom probom oporavka
printf '%s\n' "$OUT" | /usr/local/bin/moba gateway-health -data /var/lib/moba -probe "$SP/proba-kopije.json" 2>/dev/null || true
printf '%s\n' "$OUT"
exit $rc
NADZOR
  chmod 755 /usr/local/bin/moba-nadzor
  cat > /etc/systemd/system/moba-nadzor.service <<'UNIT'
[Unit]
Description=Moba: dnevna provera servera, mejl kad nešto nije u redu

[Service]
Type=oneshot
ExecStart=/usr/local/bin/moba-nadzor
UNIT
  cat > /etc/systemd/system/moba-nadzor.timer <<'UNIT'
[Unit]
Description=Moba: dnevna provera servera

[Timer]
OnCalendar=*-*-* 06:40:00
RandomizedDelaySec=900
Persistent=true

[Install]
WantedBy=timers.target
UNIT
  systemctl daemon-reload
  systemctl enable --now moba-nadzor.timer >/dev/null 2>&1 || true
}
# Provera posle nadogradnje (0.13.29): radi li novi program, rade li njegove
# funkcije na ovom serveru i odgovara li prava kapija spolja. Ako ne, nadogradnja
# vraća prethodnu verziju (MOBA_BEZ_PROVERE=1 preskače proveru, samo u nuždi).
provera_posle_nadogradnje() {
  local pid exe T out rc=0 bin=${MOBA_BIN:-/usr/local/bin/moba}
  korak "Provera posle nadogradnje"
  pid=$(systemctl show -p MainPID --value moba-gateway 2>/dev/null)
  exe=$(readlink "/proc/${pid:-0}/exe" 2>/dev/null || true)
  if [[ "$exe" == "$bin" ]]; then echo "  ✓ radi novi program (Moba $VERSION)"
  else echo "  ✗ kapiju ne pokreće novi program (${exe:-nepoznat proces})"; rc=1; fi
  # funkcije novim programom, u privremenom folderu i kao nobody: prava kapija se ne dira
  T=$(mktemp -d /tmp/moba-posle.XXXXXX); chmod 711 "$T"; chown nobody "$T"
  if out=$(cd "$T" && TMPDIR="$T" timeout 300 runuser -u nobody -- "$bin" selftest -brzo 2>&1); then
    echo "  ✓ objava, prikaz, istorija, forma, rezervacija i nalog rade (moba selftest -brzo)"
  else
    echo "  ✗ moba selftest -brzo nije prošao:"; grep -E -A1 '^✗' <<<"$out" | sed 's/^/      /'; rc=1
  fi
  rm -rf "$T"
  # prava kapija kroz Caddy, sa pravim sertifikatima; samo čita
  out=$("$bin" gateway-smoke -data /var/lib/moba -main "$GL" -sites "$DOMAIN" 2>&1) || rc=1
  printf '%s\n' "$out"
  return $rc
}
# Izveštaj o zdravlju u upravljanju odmah posle nadogradnje, ne tek sledećeg jutra.
zdravlje_odmah() {
  [[ -x /usr/local/bin/moba-provera ]] || return 0
  /usr/local/bin/moba-provera --brzo 2>&1 | /usr/local/bin/moba gateway-health -data /var/lib/moba -probe /var/lib/moba-provera/proba-kopije.json >/dev/null 2>&1 || true
}
# Da li kapija stvarno odgovara (ne samo da li je servis pokrenut).
kapija_radi() {
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    if systemctl is-active --quiet moba-gateway && curl -fsS --max-time 3 -o /dev/null http://127.0.0.1:8080/_moba/api/public 2>/dev/null; then return 0; fi
    sleep 1
  done
  return 1
}
# Otisak Caddy programa se zapisuje pri instalaciji i proverava pri svakoj nadogradnji.
caddy_otisak() {
  local F=/etc/moba/caddy.sha256 NOW
  [[ -x /usr/local/bin/caddy ]] || return 0
  NOW="$(sha256sum /usr/local/bin/caddy | cut -d' ' -f1)"
  if [[ ! -f $F ]]; then
    echo "$NOW  $(/usr/local/bin/caddy version 2>/dev/null | cut -d' ' -f1)" > $F; chmod 644 $F
    echo "caddy:   otisak zapisan ($(cut -c1-16 $F)…)"
  elif [[ "$(cut -d' ' -f1 $F)" == "$NOW" ]]; then
    echo "caddy:   program nepromenjen od instalacije ($(awk '{print $2}' $F))"
  else
    echo "caddy:   PAŽNJA: /usr/local/bin/caddy se razlikuje od onog koji je instaliran."
    echo "         Ako ga nisi sam menjao, proveri server. Ako jesi: rm $F, pa ponovi nadogradnju."
  fi
}

# ---------- Caddy proverene verzije ----------
# proveri_caddy FAJL: program je napravljen tačno od verzija iz CADDY_PIN (bez zamena) i ima Cloudflare modul
proveri_caddy() {
  local f=$1 bi m
  bi=$("$f" build-info 2>/dev/null) || { echo "caddy:   program ne može da se pokrene"; return 1; }
  if grep -q '^=>' <<<"$bi"; then echo "caddy:   program je napravljen sa zamenjenim modulima"; return 1; fi
  for m in $(awk 'NF{print $1}' <<<"$CADDY_PIN" | sort -u); do
    awk -v m="$m" -F'\t' 'NR==FNR { if ($0 ~ /./) { split($0, a, " "); if (a[1]==m) ok[a[2]" "a[3]]=1 }; next }
                          $1=="dep" && $2==m && (($3" "$4) in ok) {f=1} END {exit !f}' <(printf '%s\n' "$CADDY_PIN") - <<<"$bi" \
      || { local ima dozv; ima=$(awk -v m="$m" -F'\t' '$2==m {print $3}' <<<"$bi" | head -1)
           dozv=$(awk -v m="$m" '$1==m {printf "%s ", $2}' <<<"$CADDY_PIN" | sed 's/ $//')
           if [[ " $dozv " == *" $ima "* ]]; then echo "caddy:   $m $ima: otisak izvornog koda se ne slaže sa proverenim"
           else echo "caddy:   $m ${ima:-(nema)} nije među proverenim verzijama ($dozv)"; fi; return 1; }
  done
  "$f" list-modules 2>/dev/null | grep -q '^dns.providers.cloudflare$' || { echo "caddy:   nema Cloudflare modula"; return 1; }
}
caddy_url() { echo "https://caddyserver.com/api/download?os=linux&arch=${ARCH}&p=github.com%2Fcaddy-dns%2Fcloudflare"; }
# preuzmi_caddy FAJL: proverena verzija u FAJL (ili ne uspe i ništa ne ostavi). Iz paketa
# ako je u njemu (0.29.2, pokriven potpisom paketa), inače sa caddyserver.com.
preuzmi_caddy() {
  local out=$1 pk="$HERE/caddy/caddy-linux-$ARCH"
  rm -f "$out"
  if [[ -f $pk ]]; then
    install -m 0755 "$pk" "$out"
    proveri_caddy "$out" || { rm -f "$out"; echo "caddy:   program iz paketa nije prošao proveru"; return 1; }
    echo "caddy:   iz paketa, proveren: $("$out" version 2>/dev/null | cut -d" " -f1), sa Cloudflare modulom"
    return 0
  fi
  curl -fsSL --retry 3 --max-time 300 -o "$out" "$(caddy_url)" || { rm -f "$out"; echo "caddy:   preuzimanje nije uspelo"; return 1; }
  chmod 0755 "$out"
  proveri_caddy "$out" || { rm -f "$out"; echo "caddy:   caddyserver.com sada daje verziju koju ovaj paket Mobe još ne poznaje; potreban je noviji paket Mobe"; return 1; }
  echo "caddy:   preuzet i proveren: $("$out" version 2>/dev/null | cut -d" " -f1), sa Cloudflare modulom"
}
https_radi() {
  for _ in $(seq 1 15); do
    curl -fsS --max-time 5 --resolve "$GL:443:127.0.0.1" -o /dev/null "https://$GL/_moba/api/public" 2>/dev/null && return 0
    sleep 2
  done
  return 1
}
# caddy-program: postojeći Caddy se menja proverenom verzijom; ako HTTPS posle toga ne radi, vraća se stari
caddy_program() {
  local CF=/etc/moba/Caddyfile
  [[ -f $CF && -x /usr/local/bin/caddy ]] || die "Caddy još nije postavljen. Pokreni:  bash instaliraj.sh"
  korak "Caddy: proverena verzija"
  if proveri_caddy /usr/local/bin/caddy >/dev/null; then
    echo "caddy:   već je proverena verzija ($(/usr/local/bin/caddy version | cut -d' ' -f1))"
  else
    proveri_caddy /usr/local/bin/caddy || true
    preuzmi_caddy /usr/local/bin/caddy.novo || die "Caddy nije zamenjen (stari radi kao i do sada). Pokušaj ponovo kasnije ili mi javi poruku iznad."
    ( set -a; . /etc/moba/cloudflare.env; set +a; /usr/local/bin/caddy.novo validate --config $CF --adapter caddyfile ) >/tmp/moba-caddy-provera.txt 2>&1 \
      || { tail -5 /tmp/moba-caddy-provera.txt; rm -f /usr/local/bin/caddy.novo; die "nova verzija ne prihvata podešavanje; Caddy nije zamenjen"; }
    cp -p /usr/local/bin/caddy /usr/local/bin/caddy.prethodni
    mv /usr/local/bin/caddy.novo /usr/local/bin/caddy
    systemctl restart moba-caddy
    if https_radi; then
      echo "caddy:   radi ($(/usr/local/bin/caddy version | cut -d' ' -f1)), HTTPS odgovara"
    else
      echo "caddy:   HTTPS ne odgovara sa novom verzijom, vraćam staru…"
      cp -p /usr/local/bin/caddy.prethodni /usr/local/bin/caddy; systemctl restart moba-caddy
      https_radi && die "vraćena stara verzija i radi; nova nije postavljena (journalctl -u moba-caddy -n 30)" \
                 || die "ni stara verzija ne odgovara: journalctl -u moba-caddy -n 30"
    fi
  fi
  rm -f /etc/moba/caddy.sha256; caddy_otisak
  printf '%s\n' "$CADDY_PIN" > /etc/moba/caddy.verzije; chmod 644 /etc/moba/caddy.verzije
}

# ---------- Caddyfile za dva domena (0.11.0) ----------
# caddyfile_dva EMAIL: celo podešavanje. MAIN dobija sertifikat preko porta 80 (bez tokena),
# DOMAIN i *.DOMAIN preko Cloudflare DNS-a (token), sopstveni domeni na zahtev.
caddyfile_dva() {
  cat <<CADDY
{
	email $1
	on_demand_tls {
		ask http://127.0.0.1:8080/_moba/api/domain-ok
	}
}

(moba_tls) {
	tls {
		dns cloudflare {env.CF_API_TOKEN}
		resolvers 1.1.1.1
	}
}

# Glavni domen: sajt o Mobi, upravljanje, veze programa, preuzimanje, nalozi korisnika (/nalog)
$MAIN {
	encode zstd gzip

	@kapija path /_moba /_moba/* /s/* /nalog /nalog/*
	handle @kapija {
		reverse_proxy 127.0.0.1:8080 {
			flush_interval -1
		}
	}
	handle {
		root * /var/www/mobaweb
		file_server
	}
	handle_errors {
		@nema {
			expression {http.error.status_code} == 404
		}
		handle @nema {
			root * /var/www/mobaweb
			rewrite * /404.html
			file_server
		}
	}
	header -Server
	header Strict-Transport-Security "max-age=31536000"
}

www.$MAIN {
	redir https://$MAIN{uri} permanent
}

# Domen sajtova bez imena: starije verzije Mobe i dalje se ovde povezuju; sve ostalo ide na $MAIN
$DOMAIN {
	import moba_tls
	encode zstd gzip
	@stare_mobe path /_moba/tunnel /_moba/api/* /_moba/domain-check/* /s/*
	handle @stare_mobe {
		reverse_proxy 127.0.0.1:8080 {
			flush_interval -1
		}
	}
	handle {
		redir https://$MAIN{uri} permanent
	}
	header -Server
	header Strict-Transport-Security "max-age=31536000"
}

www.$DOMAIN {
	import moba_tls
	redir https://$MAIN{uri} permanent
}

# Sajtovi korisnika: ime.$DOMAIN
*.$DOMAIN {
	import moba_tls
	encode zstd gzip
	reverse_proxy 127.0.0.1:8080 {
		flush_interval -1
	}
	header -Server
	header Strict-Transport-Security "max-age=31536000"
}

# Sopstveni domeni korisnika: sertifikat na zahtev, samo za domene koje kapija odobri
https:// {
	tls {
		on_demand
	}
	encode zstd gzip
	reverse_proxy 127.0.0.1:8080 {
		flush_interval -1
	}
	header -Server
	header Strict-Transport-Security "max-age=31536000"
}
CADDY
}

# Da li MAIN pokazuje na ovaj server (pre bilo kakve izmene).
main_dns_ok() {
  local ip moje
  ip=$(getent ahostsv4 "$MAIN" 2>/dev/null | awk 'NR==1{print $1}')
  moje="$(hostname -I 2>/dev/null) $(curl -4 -fsS --max-time 8 https://api.ipify.org 2>/dev/null || true)"
  [[ -n $ip ]] && grep -qw -- "$ip" <<<"$moje"
}

# https_main: glavni domen odgovara preko Caddy-ja (sertifikat stiže za par sekundi do minut)
https_main() {
  local put=${1:-/}
  for _ in $(seq 1 30); do
    curl -fsS --max-time 5 --resolve "$MAIN:443:127.0.0.1" -o /dev/null "https://$MAIN$put" 2>/dev/null && return 0
    sleep 3
  done
  return 1
}

# dva_domena: postojeći server prelazi na MAIN + DOMAIN. Caddyfile se piše iznova (email i
# „sajt u izradi“ ostaju), proverava i primenjuje; ako MAIN ne odgovara, vraća se staro.
# Kapija dobija -public https://MAIN. Vraća 0 kad je sve prešlo, inače 1 (ništa nije promenjeno).
dva_domena() {
  local CF=/etc/moba/Caddyfile SVC=/etc/systemd/system/moba-gateway.service EMAIL
  [[ -f $CF && -x /usr/local/bin/caddy ]] || die "Caddy još nije postavljen. Pokreni:  bash instaliraj.sh"
  if grep -q "^$MAIN {" $CF; then echo "domeni:  već radi na dva domena ($MAIN i *.$DOMAIN)"; GL=$MAIN; return 0; fi
  korak "Dva domena: $MAIN za kapiju i sajt o Mobi, *.$DOMAIN za sajtove korisnika"
  if ! main_dns_ok; then
    echo "domeni:  $MAIN još ne pokazuje na ovaj server ($(getent ahostsv4 "$MAIN" | awk 'NR==1{print $1}' || true))."
    echo "         U Cloudflare-u: A zapis @ za $MAIN na adresu servera, siv oblak (DNS only)."
    return 1
  fi
  EMAIL=$(awk '/^[[:space:]]+email /{print $2; exit}' $CF); EMAIL=${EMAIL:-$EMAIL_DEFAULT}
  cp -p $CF $CF.pre-dva-domena
  caddyfile_dva "$EMAIL" > $CF.novi
  if grep -qF -- "$UZ_POCETAK" $CF; then ubaci_uizradi $CF.novi > $CF.novi2 && mv $CF.novi2 $CF.novi; fi
  mv $CF.novi $CF; chmod 644 $CF
  if ! ( set -a; . /etc/moba/cloudflare.env; set +a; /usr/local/bin/caddy validate --config $CF --adapter caddyfile ) >/tmp/moba-caddy-provera.txt 2>&1; then
    tail -5 /tmp/moba-caddy-provera.txt; cp -p $CF.pre-dva-domena $CF
    echo "domeni:  novo podešavanje Caddy-ja nije prošlo proveru; vraćeno staro"; return 1
  fi
  systemctl reload moba-caddy 2>/dev/null || systemctl restart moba-caddy
  if https_main /; then
    echo "domeni:  https://$MAIN/ radi (sertifikat izdat)"
  else
    cp -p $CF.pre-dva-domena $CF; systemctl reload moba-caddy 2>/dev/null || systemctl restart moba-caddy
    echo "domeni:  https://$MAIN/ ne odgovara (sertifikat?); vraćeno staro podešavanje."
    journalctl -u moba-caddy -n 30 --no-pager 2>/dev/null | grep -iE 'error|fail' | grep -i "$MAIN" | tail -3 | sed 's/^/         /' || true
    return 1
  fi
  cp -p $SVC $SVC.pre-dva-domena
  sed -i -E "s#-public https://[^ ]+#-public https://$MAIN#" $SVC
  GL=$MAIN
  echo "$MAIN" > /etc/moba/glavni-domen; chmod 644 /etc/moba/glavni-domen
  return 0
}
# vrati_jedan_domen: ako posle prelaska kapija ne radi
vrati_jedan_domen() {
  local CF=/etc/moba/Caddyfile SVC=/etc/systemd/system/moba-gateway.service
  [[ -f $CF.pre-dva-domena ]] && cp -p $CF.pre-dva-domena $CF && { systemctl reload moba-caddy 2>/dev/null || systemctl restart moba-caddy; }
  [[ -f $SVC.pre-dva-domena ]] && cp -p $SVC.pre-dva-domena $SVC
  rm -f /etc/moba/glavni-domen; GL=$DOMAIN
}

# ---------- firewall ----------
# Otvoreni su samo SSH (port na kom sshd stvarno sluša), 80 i 443 (i 443/udp za HTTP/3).
# Pravila se dodaju PRE uključivanja, pa SSH veza ostaje.
postavi_firewall() {
  korak "Firewall (ufw)"
  command -v ufw >/dev/null || { apt-get install -y -qq ufw >/dev/null || die "ufw nije instaliran"; }
  local p ports
  ports=$(sshd -T 2>/dev/null | awk '$1=="port"{print $2}' | sort -u)
  [[ -n $ports ]] || ports=22
  if [[ -n ${SSH_CONNECTION:-} ]]; then ports=$(printf '%s\n%s\n' "$ports" "$(awk '{print $4}' <<<"$SSH_CONNECTION")" | sort -u); fi
  for p in $ports; do ufw allow "$p/tcp" comment 'SSH' >/dev/null; done
  ufw allow 80/tcp comment 'HTTP (Caddy)' >/dev/null
  ufw allow 443/tcp comment 'HTTPS (Caddy)' >/dev/null
  ufw allow 443/udp comment 'HTTP/3 (Caddy)' >/dev/null
  ufw default deny incoming >/dev/null; ufw default allow outgoing >/dev/null
  if ufw status | grep -q "Status: active"; then
    ufw reload >/dev/null; echo "ufw:     već je uključen; dodata pravila za SSH ($(tr '\n' ' ' <<<"$ports" | sed 's/ $//')), 80 i 443"
  else
    ufw --force enable >/dev/null; echo "ufw:     uključen; otvoreni samo SSH ($(tr '\n' ' ' <<<"$ports" | sed 's/ $//')), 80 i 443"
  fi
}

# Noćna rezervna kopija podataka kapije: /var/backups/moba, čuvaju se kopije iz poslednjih 14 dana (najmanje 14).
postavi_kopiju() {
  korak "Noćna rezervna kopija kapije"
  command -v openssl >/dev/null || { apt-get update -qq; apt-get install -y -qq openssl >/dev/null; } || die "openssl nije instaliran"
  mkdir -p /etc/moba
  local NOVA_PW=0
  if [[ ! -s /etc/moba/kopija.lozinka ]]; then
    local L; L="$(head -c 48 /dev/urandom | base64 | tr -d '/+=\n')"
    ( umask 077; printf '%s\n' "${L:0:28}" > /etc/moba/kopija.lozinka )
    NOVA_PW=1
  fi
  chmod 600 /etc/moba/kopija.lozinka
  # oznaka ovog servera: u oblak šalje kopije samo glavni server (posle prelaska stari više ne šalje)
  [[ -s /etc/moba/server-id ]] || (umask 022; head -c 8 /dev/urandom | od -An -tx1 | tr -d ' \n' > /etc/moba/server-id)
  cat > /usr/local/bin/moba-kopija <<'KOPIJA'
#!/usr/bin/env bash
# Kopija podataka Moba kapije.
#  - na serveru: /var/backups/moba, kopije iz poslednjih 14 dana (najmanje 14), šifrovano (AES-256-GCM, lozinka iz
#    /etc/moba/kopija.lozinka), sve podatke kapije, i ključ za upravljanje (ova kopija ostaje na serveru)
#      provera:  moba gateway-check-backup -in FAJL -password-file /etc/moba/kopija.lozinka
#      vraćanje: systemctl stop moba-gateway; moba gateway-restore -in FAJL -data /var/lib/moba; chown -R moba:moba /var/lib/moba
#      (starije kopije .tar.gz.enc, do 0.10.35, otvaraju se istim komandama)
#  - u oblaku (ako je podešeno: instaliraj.sh kopija-r2): šifrovano, na Cloudflare R2
#      dnevno/    kopija podataka, čuva se 30 dana
#      nedeljno/  kopija sa sajtovima odobrenih naloga, jednom nedeljno, čuvaju se poslednje 4
#      obrisano.mobakapija  spisak obrisanih naloga i sajtova (samo oznake), šifrovan; šalje se i odmah posle
#                 svakog brisanja (moba-obrisano.path → moba-kopija obrisano), da obnova iz starije kopije
#                 ne vrati obrisano (od 0.13.26)
# Ključ za upravljanje i tajna za prijavu u dva koraka ne idu u oblak.
set -uo pipefail
D=/var/backups/moba; DATA=/var/lib/moba; STATUS=$DATA/backup-status.json
R2ENV=/etc/moba/r2.env; RC=/etc/moba/rclone.conf; PW=/etc/moba/kopija.lozinka
mkdir -p "$D"; chmod 700 "$D"
KAD=$(date +%F_%H-%M-%S); NOW=$(date +%s)
local_ok=false; remote=off; remote_ok=false; remote_size=""; remote_err=""

# spisak obrisanih u oblak: samo glavni server, samo ako je R2 podešen; $1 = privremeni folder
posalji_obrisano() {
  local t=$1 sid g
  [[ -f $R2ENV && -f $RC && -s $PW && -s $DATA/obrisano.json ]] || return 0
  # shellcheck disable=SC1090
  . "$R2ENV"
  sid=$(cat /etc/moba/server-id 2>/dev/null | tr -d '[:space:]')
  g=$(rclone --config "$RC" cat "r2:$BUCKET/glavni-server" 2>/dev/null | tr -d '[:space:]')
  [[ -z $sid || -z $g || $g == "$sid" ]] || return 0
  /usr/local/bin/moba gateway-backup -obrisano -data "$DATA" -password-file "$PW" -out "$t/obrisano.mobakapija" >/dev/null \
    && rclone --config "$RC" --retries 3 --low-level-retries 5 copyto "$t/obrisano.mobakapija" "r2:$BUCKET/obrisano.mobakapija"
}
if [[ ${1:-} == obrisano ]]; then # posle brisanja naloga ili sajta (moba-obrisano.path)
  T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
  if posalji_obrisano "$T"; then echo "oblak:   spisak obrisanih poslat"; exit 0; fi
  echo "oblak:   GREŠKA: spisak obrisanih nije poslat (ponovo noćas)"; exit 1
fi

F="$D/moba-kapija-$KAD.mobakapija"
napravi_lokalnu() { # Moba format (AES-256-GCM); program bez -all (vraćena starija verzija): stari način
  # (0.13.35) pomoć se prvo pročita cela: uz pipefail je „moba -h | grep -q“ ponekad
  # padala (grep se zatvori pre kraja ispisa, program dobije SIGPIPE), pa je noćna
  # kopija otišla u stari format .tar.gz.enc
  local pomoc; pomoc=$(/usr/local/bin/moba gateway-backup -h 2>&1)
  if [[ $pomoc == *-all* ]]; then
    ( umask 077; /usr/local/bin/moba gateway-backup -all -data "$DATA" -password-file "$PW" -out "$F" >/dev/null )
  else
    F="${F%.mobakapija}.tar.gz.enc"
    ( umask 077; tar --warning=no-file-changed -czf - -C "$DATA" . ; rc=$?; [[ $rc -le 1 ]] || exit 1 ) \
      | ( umask 077; openssl enc -aes-256-cbc -salt -pbkdf2 -iter 600000 -md sha256 -pass "file:$PW" -out "$F" )
    [[ ${PIPESTATUS[0]} == 0 && ${PIPESTATUS[1]} == 0 ]]
  fi
}
if [[ -s $PW ]]; then
  if napravi_lokalnu && [[ -s "$F" ]]; then
    chmod 600 "$F"; local_ok=true
    # čuvaju se sve kopije iz poslednjih 14 dana, a najmanje 14 poslednjih (i starije .tar.gz.enc, dok ne zastare)
    ls -1t "$D"/moba-kapija-*.mobakapija "$D"/moba-kapija-*.tar.gz.enc 2>/dev/null | tail -n +15 | while IFS= read -r f; do
      [[ -n $(find "$f" -mtime +13 2>/dev/null) ]] && rm -f "$f"
    done
    # stare nešifrovane kopije (pre 0.10.12) brišu se kad postoji šifrovana
    rm -f "$D"/moba-kapija-*.tar.gz
    echo "server:  $F ($(du -h "$F" | cut -f1), šifrovano)"
  else
    rm -f "$F" "$F.tmp"; echo "server:  GREŠKA pri pravljenju kopije"
  fi
else
  echo "server:  GREŠKA: nema lozinke $PW (pokreni: sudo bash instaliraj.sh nadogradnja)"
fi

if [[ -f $R2ENV && -f $RC && -s $PW ]]; then
  remote=r2
  # R2 vraća x-amz-version-id, a rclone 1.60 (Debian 12) posle upisa zato traži objekat sa ?versionId=,
  # što R2 odbija sa 501 NotImplemented; no_head = bez te provere posle upisa (MD5 proverava R2 pri upisu)
  grep -q '^no_head' "$RC" || sed -i '/^\[r2\]$/a no_head = true' "$RC"
  . "$R2ENV"
  T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
  rcl() { rclone --config "$RC" --retries 3 --low-level-retries 5 "$@" 2>>"$T/err"; }
  # glavni server: posle prelaska na novi server u oblaku je njegova oznaka, pa stari (ako se ponovo upali) ne šalje
  SID=$(cat /etc/moba/server-id 2>/dev/null | tr -d '[:space:]')
  G=$(rclone --config "$RC" cat "r2:$BUCKET/glavni-server" 2>/dev/null | tr -d '[:space:]')
  if [[ -n $SID && -z $G ]]; then printf '%s\n' "$SID" | rcl rcat "r2:$BUCKET/glavni-server" || true; G=$SID; fi
  if [[ -n $SID && $G != "$SID" ]]; then
    echo "ovaj server više nije glavni (kopije u oblak šalje server $G); kopija u oblak se ne šalje" >> "$T/err"
  elif /usr/local/bin/moba gateway-backup -data "$DATA" -password-file "$PW" -out "$T/d.mobakapija" >/dev/null 2>>"$T/err" \
     && rcl copyto "$T/d.mobakapija" "r2:$BUCKET/dnevno/moba-kapija-$KAD.mobakapija"; then
    remote_ok=true; remote_size=$(du -h "$T/d.mobakapija" | cut -f1)
    echo "oblak:   dnevno/moba-kapija-$KAD.mobakapija ($remote_size)"
    # nedeljna: nedeljom, ili ako u oblaku nema nijedne mlađe od 7 dana
    if [[ $(date +%u) == 7 || ${MOBA_KOPIJA_NEDELJNA:-} == 1 ]] || ! rclone --config "$RC" lsf --max-age 7d "r2:$BUCKET/nedeljno/" 2>/dev/null | grep -q .; then
      if /usr/local/bin/moba gateway-backup -full -data "$DATA" -password-file "$PW" -out "$T/w.mobakapija" >/dev/null 2>>"$T/err" \
         && rcl copyto "$T/w.mobakapija" "r2:$BUCKET/nedeljno/moba-kapija-$KAD-sa-sajtovima.mobakapija"; then
        echo "oblak:   nedeljno/moba-kapija-$KAD-sa-sajtovima.mobakapija ($(du -h "$T/w.mobakapija" | cut -f1))"
        rcl delete --min-age 27d "r2:$BUCKET/nedeljno/" || true
      else
        remote_ok=false
      fi
    fi
    # stare se brišu tek posle uspešnog slanja nove
    rcl delete --min-age 30d "r2:$BUCKET/dnevno/" || true
    posalji_obrisano "$T" 2>>"$T/err" || echo "oblak:   spisak obrisanih NIJE poslat"
  fi
  # R2 ponekad prvi put odbije (npr. 501), a rclone uspe iz ponovljenog pokušaja; to se beleži u dnevnik
  # (journalctl -u moba-kopija), da se vidi ako postane često
  if $remote_ok; then
    remote_pon=$(grep -ciE 'attempt [0-9]+/[0-9]+ failed|low level retry' "$T/err" 2>/dev/null || true)
    if [[ ${remote_pon:-0} -gt 0 ]]; then
      echo "oblak:   uspelo tek posle ponovljenog pokušaja ($remote_pon); poslednja greška: $(grep -iE 'attempt [0-9]+/[0-9]+ failed|low level retry' "$T/err" | tail -1 | tr -d '"\\' | cut -c1-160)"
      # i koja radnja nad kojim fajlom (red pre „Attempt“)
      gr=$(grep -iE 'ERROR : .+: (Failed|error)' "$T/err" | tail -1 | sed 's/^.*ERROR : //' | tr -d '"\\' | cut -c1-160)
      [[ -n $gr ]] && echo "oblak:   odbijeno: $gr"
    fi
  fi
  if ! $remote_ok; then
    remote_err=$(grep -v '^\s*$' "$T/err" 2>/dev/null | tail -1 | tr -d '"\\' | cut -c1-200)
    echo "oblak:   GREŠKA: ${remote_err:-nepoznata}"
  fi
fi

# stara lozinka (posle nova-lozinka-kopija) se briše kad u oblaku više nema kopija šifrovanih njom (30 dana)
find /etc/moba -maxdepth 1 -name 'kopija.lozinka.stara-*' -mtime +35 -delete 2>/dev/null || true

printf '{"time":%s,"local_ok":%s,"remote":"%s","remote_ok":%s,"remote_size":"%s","remote_error":"%s"}\n' \
  "$NOW" "$local_ok" "$remote" "$remote_ok" "$remote_size" "$remote_err" > "$STATUS.tmp"
chown moba:moba "$STATUS.tmp" 2>/dev/null || true; chmod 644 "$STATUS.tmp"; mv "$STATUS.tmp" "$STATUS"
$local_ok && { [[ $remote == off ]] || $remote_ok; }
KOPIJA
  chmod 755 /usr/local/bin/moba-kopija
  cat > /etc/systemd/system/moba-kopija.service <<'UNIT'
[Unit]
Description=Moba: rezervna kopija podataka kapije

[Service]
Type=oneshot
ExecStart=/usr/local/bin/moba-kopija
UNIT
  cat > /etc/systemd/system/moba-obrisano.service <<'UNIT'
[Unit]
Description=Moba: spisak obrisanih naloga i sajtova u oblak

[Service]
Type=oneshot
ExecStart=/usr/local/bin/moba-kopija obrisano
UNIT
  cat > /etc/systemd/system/moba-obrisano.path <<'UNIT'
[Unit]
Description=Moba: posle brisanja naloga ili sajta, spisak obrisanih odmah u oblak

[Path]
PathChanged=/var/lib/moba/obrisano.json
Unit=moba-obrisano.service

[Install]
WantedBy=paths.target
UNIT
  cat > /etc/systemd/system/moba-kopija.timer <<'UNIT'
[Unit]
Description=Moba: rezervna kopija svake noći

[Timer]
OnCalendar=*-*-* 03:30:00
RandomizedDelaySec=600
Persistent=true

[Install]
WantedBy=timers.target
UNIT
  cat > /usr/local/bin/moba-proba-kopije <<'PROBA'
#!/usr/bin/env bash
# Mesečna proba oporavka: poslednja nedeljna kopija iz oblaka (R2; ako R2 nije podešen,
# poslednja lokalna) otvara se lozinkom, raspakuje u privremeni folder i iz nje se
# pokrene privremena kapija samo na 127.0.0.1; otvori se svaki sajt. Prava kapija
# se ne dira. Rezultat: /var/lib/moba-provera/proba-kopije.json (pokazuje ga moba-provera).
set -uo pipefail
PW=/etc/moba/kopija.lozinka; RC=/etc/moba/rclone.conf; R2ENV=/etc/moba/r2.env
OUT=/var/lib/moba-provera/proba-kopije.json; install -d -m 0700 /var/lib/moba-provera
T=$(mktemp -d /tmp/moba-proba.XXXXXX); trap 'rm -rf "$T"' EXIT; chmod 711 "$T"
src=""
if [[ -f $R2ENV && -f $RC ]]; then
  . "$R2ENV"
  f=$(rclone --config "$RC" lsf --files-only "r2:$BUCKET/nedeljno/" 2>/dev/null | sort | tail -1)
  if [[ -n "$f" ]] && rclone --config "$RC" copyto "r2:$BUCKET/nedeljno/$f" "$T/k" 2>/dev/null; then src="oblak: nedeljno/$f"; fi
fi
if [[ -z "$src" ]]; then
  f=$(ls -1t /var/backups/moba/moba-kapija-*.mobakapija /var/backups/moba/moba-kapija-*.tar.gz.enc 2>/dev/null | head -1)
  [[ -n "$f" ]] && cp "$f" "$T/k" && src="server: $(basename "$f")"
fi
if [[ -z "$src" ]]; then
  printf '{"checked":%s,"ok":false,"problems":["nema nijedne kopije za probu"]}\n' "$(date +%s)" > "$OUT"; echo "nema kopije za probu"; exit 1
fi
install -m 0400 -o nobody "$PW" "$T/p"; chown nobody "$T/k" "$T"
echo "Proba oporavka iz kopije ($src)"
(cd "$T" && TMPDIR="$T" runuser -u nobody -- /usr/local/bin/moba gateway-check-backup -in "$T/k" -password-file "$T/p" -json "$T/r.json"); rc=$?
if [[ -s "$T/r.json" ]]; then sed "s#\"file\": \"k\"#\"file\": \"$src\"#" "$T/r.json" > "$OUT"; chmod 600 "$OUT"; fi
exit $rc
PROBA
  chmod 755 /usr/local/bin/moba-proba-kopije
  cat > /etc/systemd/system/moba-proba-kopije.service <<'UNIT'
[Unit]
Description=Moba: mesečna proba oporavka iz rezervne kopije

[Service]
Type=oneshot
ExecStart=/usr/local/bin/moba-proba-kopije
UNIT
  cat > /etc/systemd/system/moba-proba-kopije.timer <<'UNIT'
[Unit]
Description=Moba: proba oporavka jednom mesečno

[Timer]
OnCalendar=*-*-01 05:10:00
RandomizedDelaySec=3600
Persistent=true

[Install]
WantedBy=timers.target
UNIT
  systemctl daemon-reload
  systemctl enable --now moba-proba-kopije.timer >/dev/null 2>&1
  systemctl enable --now moba-kopija.timer >/dev/null 2>&1
  systemctl enable --now moba-obrisano.path >/dev/null 2>&1
  /usr/local/bin/moba-kopija || echo "kopija:  prva kopija nije uspela, proveri: journalctl -u moba-kopija"
  if [[ $NOVA_PW == 1 ]]; then
    echo
    echo "================================================================"
    echo " LOZINKA ZA REZERVNE KOPIJE:  $(cat /etc/moba/kopija.lozinka)"
    echo "================================================================"
    echo " Zapiši je odmah (npr. u password manager), odvojeno od servera."
    echo " Ponovo je vidiš sa:  sudo cat /etc/moba/kopija.lozinka"
  fi
}
# Šifrovana kopija u oblaku (Cloudflare R2). Podaci se upisuju na serveru, ne šalju se nikome.
# r2_veza FOLDER: pita za podatke R2, proveri vezu (upis i brisanje probnog fajla) i upiše FOLDER/rclone.conf i FOLDER/r2.env
r2_veza() {
  local DIR=$1 ACC BUCKET AK SK
  command -v rclone >/dev/null || { apt-get update -qq; apt-get install -y -qq rclone >/dev/null; } || die "rclone nije instaliran"
  echo "Upiši podatke iz Cloudflare-a (R2). Ne šalji ih nikome, ni u chat."
  read -r -p "Account ID: " ACC
  read -r -p "Ime bucket-a [moba-kopije]: " BUCKET; BUCKET=${BUCKET:-moba-kopije}
  read -r -p "Access Key ID: " AK
  read -r -s -p "Secret Access Key (ne vidi se dok kucaš): " SK; echo
  ACC=$(echo "$ACC" | tr -d '[:space:]'); AK=$(echo "$AK" | tr -d '[:space:]'); SK=$(echo "$SK" | tr -d '[:space:]')
  [[ "$ACC" =~ ^[a-z0-9]{16,64}$ ]] || die "Account ID nije ispravan (kopiraj ga iz Cloudflare-a: R2 → Overview)"
  [[ "$BUCKET" =~ ^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$ ]] || die "ime bucket-a nije ispravno"
  [[ -n "$AK" && -n "$SK" ]] || die "nedostaje Access Key ID ili Secret Access Key"
  install -d -m 0755 /etc/moba   # Caddy (korisnik caddy) mora da čita Caddyfile; tajni fajlovi su pojedinačno 600
  [[ $DIR == /etc/moba ]] || install -d -m 0700 "$DIR"
  ( umask 077
    cat > "$DIR/rclone.conf.novo" <<RC
[r2]
type = s3
provider = Cloudflare
access_key_id = $AK
secret_access_key = $SK
endpoint = https://$ACC.r2.cloudflarestorage.com
region = auto
no_check_bucket = true
no_head = true
RC
  )
  echo "provera $(date)" > /tmp/moba-provera.txt
  if rclone --config "$DIR/rclone.conf.novo" copyto /tmp/moba-provera.txt "r2:$BUCKET/provera.txt" 2>/tmp/moba-r2-greska.txt \
     && rclone --config "$DIR/rclone.conf.novo" deletefile "r2:$BUCKET/provera.txt" 2>>/tmp/moba-r2-greska.txt; then
    mv "$DIR/rclone.conf.novo" "$DIR/rclone.conf"
    ( umask 077; echo "BUCKET=$BUCKET" > "$DIR/r2.env" )
    chmod 600 "$DIR/rclone.conf" "$DIR/r2.env"
    echo "r2:      veza radi, bucket $BUCKET"
  else
    rm -f "$DIR/rclone.conf.novo" /tmp/moba-provera.txt
    echo "r2:      veza NE RADI. Poruka:"; tail -3 /tmp/moba-r2-greska.txt
    echo "Proveri: Account ID, ime bucket-a, i da ključ ima dozvolu „Object Read & Write“ za taj bucket."
    exit 1
  fi
  rm -f /tmp/moba-provera.txt /tmp/moba-r2-greska.txt
}
podesi_r2() {
  korak "Kopija u oblaku: Cloudflare R2"
  r2_veza /etc/moba
  local NOVA=0
  if [[ ! -s /etc/moba/kopija.lozinka ]]; then
    local L; L="$(head -c 48 /dev/urandom | base64 | tr -d '/+=\n')"
    ( umask 077; printf '%s\n' "${L:0:28}" > /etc/moba/kopija.lozinka )
    NOVA=1
  fi
  chmod 600 /etc/moba/kopija.lozinka /etc/moba/rclone.conf /etc/moba/r2.env
  korak "Prva kopija"
  /usr/local/bin/moba-kopija || echo "kopija:  nije uspela, vidi poruke iznad"
  echo
  echo "================================================================"
  echo " LOZINKA ZA KOPIJE U OBLAKU:  $(cat /etc/moba/kopija.lozinka)"
  echo "================================================================"
  if [[ $NOVA == 1 ]]; then
    echo " Zapiši je odmah (npr. u password manager), odvojeno od servera."
    echo " Bez nje kopija iz oblaka ne može da se vrati, a ako server propadne,"
    echo " propada i ova lozinka."
  fi
  echo " Ponovo je vidiš sa:  cat /etc/moba/kopija.lozinka"
}
# Izmena Caddyfile-a sa proverom i vraćanjem: primeni_caddy <rezervna kopija> <naziv>
# 1) caddy validate, 2) reload (ako ne uspe: restart), 3) da li https zaista odgovara.
# Ako bilo šta ne uspe, vraća se stari fajl i ispisuje se tačan razlog.
primeni_caddy() {
  local CF=/etc/moba/Caddyfile TOKEN_FILE=/etc/moba/cloudflare.env BAK="$1" STEP="" OUT=/tmp/moba-caddy-provera.txt
  chmod 755 /etc/moba; chmod 644 $CF
  if ! runuser -u caddy -- test -r $CF 2>/dev/null; then
    STEP="korisnik caddy ne može da pročita $CF"
  elif ! ( set -a; . "$TOKEN_FILE"; set +a; /usr/local/bin/caddy validate --config $CF --adapter caddyfile ) >$OUT 2>&1; then
    STEP="provera Caddyfile-a (caddy validate)"
  elif ! systemctl reload moba-caddy >>$OUT 2>&1; then
    echo "caddy:   reload nije uspeo, pokušavam restart" >>$OUT
    systemctl restart moba-caddy >>$OUT 2>&1 || STEP="restart Caddy-ja"
  fi
  if [[ -z "$STEP" ]]; then
    sleep 2
    curl -fsS -o /dev/null --max-time 10 --resolve "$GL:443:127.0.0.1" "https://$GL/" >>$OUT 2>&1 || STEP="https posle izmene ne odgovara"
  fi
  if [[ -z "$STEP" ]]; then echo "caddy:   dodato"; return 0; fi
  cp -p "$BAK" $CF; chmod 644 $CF
  systemctl reload moba-caddy 2>/dev/null || systemctl restart moba-caddy 2>/dev/null || true
  sleep 2
  if ! systemctl is-active --quiet moba-caddy; then
    echo "caddy:   PAŽNJA: Caddy ne radi ni sa starim podešavanjem. Pogledaj:  journalctl -u moba-caddy -n 20"
  fi
  echo "caddy:   izmena NIJE primenjena ($STEP); vraćeno staro podešavanje."
  echo "         Razlog:"
  grep -v '"level":"info"' $OUT | tail -8 | sed 's/^/         /'
  journalctl -u moba-caddy -n 8 --no-pager 2>/dev/null | grep -iE 'error|fail' | tail -4 | sed 's/^/         /' || true
  return 0
}
# Stranica „ne postoji“ na glavnom domenu: dodaje se u postojeći Caddyfile.
dodaj_404() {
  local CF=/etc/moba/Caddyfile
  [[ -f $CF && -x /usr/local/bin/caddy ]] || return 0
  grep -q handle_errors $CF && return 0
  korak "Caddy: stranica za nepostojeću adresu"
  cp -p $CF $CF.pre-404
  awk 'BEGIN{d=0} {print} !d && /^\t\tfile_server$/ {getline; print; d=1;
    print "\thandle_errors {"; print "\t\t@nema {"; print "\t\t\texpression {http.error.status_code} == 404"; print "\t\t}";
    print "\t\thandle @nema {"; print "\t\t\troot * /var/www/mobaweb"; print "\t\t\trewrite * /404.html"; print "\t\t\tfile_server"; print "\t\t}"; print "\t}"}' $CF.pre-404 > $CF
  primeni_caddy $CF.pre-404
}
# Sopstveni domeni (www.mojafirma.rs): sertifikat na zahtev, kapija odobrava domen.
dodaj_domene() {
  local CF=/etc/moba/Caddyfile
  [[ -f $CF && -x /usr/local/bin/caddy ]] || return 0
  grep -q on_demand_tls $CF && return 0
  korak "Caddy: sopstveni domeni korisnika"
  if ! grep -qE '^[[:space:]]+email ' $CF; then
    echo "caddy:   u Caddyfile-u nema globalnog bloka sa „email“; dodaj ručno (vidi UPUTSTVO.md)"; return 0
  fi
  cp -p $CF $CF.pre-domeni
  awk 'BEGIN{d=0} {print} !d && /^[[:space:]]+email / {print "\ton_demand_tls {"; print "\t\task http://127.0.0.1:8080/_moba/api/domain-ok"; print "\t}"; d=1}' $CF.pre-domeni > $CF
  cat >> $CF <<'BLOK'

# Sopstveni domeni korisnika: sertifikat na zahtev, samo za domene koje kapija odobri
https:// {
	tls {
		on_demand
	}
	encode zstd gzip
	reverse_proxy 127.0.0.1:8080 {
		flush_interval -1
	}
	header -Server
	header Strict-Transport-Security "max-age=31536000"
}
BLOK
  primeni_caddy $CF.pre-domeni
}
# HSTS: pregledač pamti da se mobaweb.rs i sajtovi otvaraju samo preko https.
dodaj_hsts() {
  local CF=/etc/moba/Caddyfile
  [[ -f $CF && -x /usr/local/bin/caddy ]] || return 0
  grep -q Strict-Transport-Security $CF && return 0
  korak "Caddy: HSTS (samo https)"
  if ! grep -qE '^[[:space:]]+header -Server[[:space:]]*$' $CF; then
    echo "caddy:   u Caddyfile-u nema reda „header -Server“; HSTS dodaj ručno"; return 0
  fi
  cp -p $CF $CF.pre-hsts
  awk '{print} /^[[:space:]]+header -Server[[:space:]]*$/ {match($0,/^[[:space:]]+/); print substr($0,1,RLENGTH) "header Strict-Transport-Security \"max-age=31536000\""}' $CF.pre-hsts > $CF
  primeni_caddy $CF.pre-hsts
}
# Nalog korisnika (0.12.0): /nalog na glavnom domenu ide kapiji (stranica naloga u izgledu sajta)
dodaj_nalog() {
  local CF=/etc/moba/Caddyfile
  [[ -f $CF && -x /usr/local/bin/caddy ]] || return 0
  grep -q "^$MAIN {" $CF || return 0
  grep -qE '^[[:space:]]+@kapija path /_moba /_moba/\* /s/\* /nalog /nalog/\*[[:space:]]*$' $CF && return 0
  if ! grep -qE '^[[:space:]]+@kapija path /_moba /_moba/\* /s/\*[[:space:]]*$' $CF; then
    echo "caddy:   u Caddyfile-u nema očekivanog reda „@kapija path“; /nalog dodaj ručno"; return 0
  fi
  korak "Caddy: /nalog ide kapiji"
  cp -p $CF $CF.pre-nalog
  sed -E 's#^([[:space:]]+)@kapija path /_moba /_moba/\* /s/\*[[:space:]]*$#\1@kapija path /_moba /_moba/* /s/* /nalog /nalog/*#' $CF.pre-nalog > $CF
  primeni_caddy $CF.pre-nalog
}
# Sajt u izradi: DOMEN pokazuje samo stranicu „Uskoro“, a pravi sajt vidi samo
# pregledač koji je jednom otvorio tajni link (kolačić važi godinu dana). Kapija
# (/_moba/…), sajtovi korisnika (ime.DOMEN, /s/…) i preuzimanje rade kao i pre.
# Ključ je u /etc/moba/cloudflare.env (root, 600), kao MOBA_PREGLED; Caddy ga čita pri pokretanju.
UZ_POCETAK="	# --- sajt u izradi (instaliraj.sh u-izradi / javno) ---"
UZ_KRAJ="	# --- kraj: sajt u izradi ---"
postavi_uskoro() {
  install -d -m 0755 /var/www/mobaweb-uskoro
  cat > /var/www/mobaweb-uskoro/index.html <<'HTML'
<!doctype html><html lang="sr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>Moba · uskoro</title>
<style>*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:#101b3b;color:#fff;font:17px/1.6 system-ui,-apple-system,"Segoe UI",sans-serif;text-align:center;padding:24px}
h1{font-size:44px;line-height:1;margin:18px 0 10px;letter-spacing:-.02em}p{margin:0 auto;max-width:440px;color:#b9c6e8}.en{margin-top:18px;font-size:15px;color:#8293bd}</style></head>
<body><main><svg width="72" height="72" viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="15.6" fill="#1a2a5e"/><path d="M16,16L16,5.8M16,16L25.7,12.85M16,16L22,24.25M16,16L10,24.25M16,16L6.3,12.85M16,5.8L25.7,12.85L22,24.25L10,24.25L6.3,12.85Z" fill="none" stroke="#6fa0f0" stroke-width="1.4" stroke-linejoin="round"/><circle cx="16" cy="5.8" r="2.7" fill="#9fc6ff"/><circle cx="25.7" cy="12.85" r="2.7" fill="#9fc6ff"/><circle cx="22" cy="24.25" r="2.7" fill="#9fc6ff"/><circle cx="10" cy="24.25" r="2.7" fill="#9fc6ff"/><circle cx="6.3" cy="12.85" r="2.7" fill="#9fc6ff"/><circle cx="16" cy="16" r="4.6" fill="#fff"/><circle cx="16" cy="16" r="2.9" fill="#1f6fe5"/></svg>
<h1>Moba</h1><p>Sajt je u pripremi. Uskoro.</p><p class="en">The site is being prepared. Coming soon.</p></main></body></html>
HTML
  chmod 644 /var/www/mobaweb-uskoro/index.html
}
pregled_kljuc() {
  local ENVF=/etc/moba/cloudflare.env K
  K="$(grep -s '^MOBA_PREGLED=' $ENVF | cut -d= -f2)"
  if [[ ! "$K" =~ ^[0-9a-f]{32}$ ]]; then
    K="$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
    sed -i '/^MOBA_PREGLED=/d' $ENVF
    echo "MOBA_PREGLED=$K" >> $ENVF
    chmod 600 $ENVF
  fi
  echo "$K"
}
# ubaci_uizradi FAJL: Caddyfile sa blokom „sajt u izradi“ u prvom bloku sa „@kapija path“ (glavni domen)
ubaci_uizradi() {
  awk -v p="$UZ_POCETAK" -v k="$UZ_KRAJ" 'BEGIN{d=0} !d && /^[[:space:]]+@kapija path / {
      print p
      print "\t@pregled_ulaz path /_pregled/{$MOBA_PREGLED}"
      print "\thandle @pregled_ulaz {"
      print "\t\theader Set-Cookie \"moba_pregled={$MOBA_PREGLED}; Path=/; Max-Age=31536000; Secure; HttpOnly; SameSite=Lax\""
      print "\t\theader Cache-Control \"no-store\""
      print "\t\tredir * / 302"
      print "\t}"
      print "\t@pregled_izlaz path /_pregled/odjava"
      print "\thandle @pregled_izlaz {"
      print "\t\theader Set-Cookie \"moba_pregled=; Path=/; Max-Age=0; Secure; HttpOnly; SameSite=Lax\""
      print "\t\tredir * / 302"
      print "\t}"
      print "\t@u_izradi {"
      print "\t\tnot path /_moba /_moba/* /s/* /preuzmi/* /_pregled/*"
      print "\t\tnot header Cookie *moba_pregled={$MOBA_PREGLED}*"
      print "\t}"
      print "\thandle @u_izradi {"
      print "\t\troot * /var/www/mobaweb-uskoro"
      print "\t\trewrite * /index.html"
      print "\t\tfile_server"
      print "\t}"
      print "\theader X-Robots-Tag \"noindex, nofollow\""
      print "\theader Cache-Control \"no-store\""
      print "\theader Vary \"Cookie\""
      print k
      d=1 }
      {print}' "$1"
}
u_izradi() {
  local CF=/etc/moba/Caddyfile K
  [[ -f $CF && -x /usr/local/bin/caddy ]] || die "Caddy još nije postavljen. Pokreni:  bash instaliraj.sh"
  grep -qE '^[[:space:]]+@kapija path ' $CF || die "u Caddyfile-u nema reda „@kapija path“; dodaj ručno (vidi UPUTSTVO.md)"
  korak "Sajt u izradi"
  postavi_uskoro
  K="$(pregled_kljuc)"
  cp -p $CF $CF.pre-uizradi
  awk -v p="$UZ_POCETAK" -v k="$UZ_KRAJ" '$0==p{s=1;next} $0==k{s=0;next} !s{print}' $CF.pre-uizradi > $CF.bez-uizradi
  if true; then
    ubaci_uizradi $CF.bez-uizradi > $CF.novi
    rm -f $CF.bez-uizradi
    if cmp -s $CF.novi $CF.pre-uizradi; then
      rm -f $CF.novi
      systemctl reload moba-caddy 2>/dev/null || systemctl restart moba-caddy
      echo "caddy:   već je uključeno (podešavanje ponovo učitano)"
    else
      mv $CF.novi $CF
      primeni_caddy $CF.pre-uizradi
      grep -qF -- "$UZ_POCETAK" $CF || die "sajt u izradi nije uključen (vidi razlog iznad)"
    fi
  fi
  echo
  echo "Sajt https://$GL/ sada svi vide kao „Uskoro“."
  echo "Pravi sajt vidiš kad u svakom svom pregledaču JEDNOM otvoriš ovaj link (ne šalji ga nikome):"
  echo
  echo "    https://$GL/_pregled/$K"
  echo
  echo "Pregledač zatim pamti pristup godinu dana. Odjava: https://$GL/_pregled/odjava"
  echo "Kad sajt bude spreman za sve:  sudo bash instaliraj.sh javno"
}
javno() {
  local CF=/etc/moba/Caddyfile
  [[ -f $CF ]] || die "nema $CF"
  if ! grep -qF -- "$UZ_POCETAK" $CF; then echo "Sajt je već javan."; return 0; fi
  korak "Sajt ponovo javan"
  cp -p $CF $CF.pre-javno
  awk -v p="$UZ_POCETAK" -v k="$UZ_KRAJ" '$0==p{s=1;next} $0==k{s=0;next} !s{print}' $CF.pre-javno > $CF
  primeni_caddy $CF.pre-javno
  grep -qF -- "$UZ_POCETAK" $CF && die "sajt nije vraćen na javni (vidi razlog iznad)"
  echo "Sajt https://$GL/ ponovo vide svi."
}
# SSH samo ključem. Pre isključivanja lozinke: root mora imati ključ, a ova
# prijava (ili bar jedna skorašnja) mora biti ključem, da se niko ne zaključa.
# Postojeće SSH veze ostaju otvorene; konzola u Contabo panelu (VNC) i dalje
# prima root lozinku, pa je to rezervni ulaz.
SK=${SK:-/etc/ssh/sshd_config.d/00-moba-samo-kljuc.conf}
SSHD_CFG=${SSHD_CFG:-/etc/ssh/sshd_config}
ssh_servis() { systemctl list-unit-files ssh.service >/dev/null 2>&1 && systemctl cat ssh.service >/dev/null 2>&1 && echo ssh || echo sshd; }
samo_kljuc() {
  korak "SSH prijava samo ključem"
  command -v sshd >/dev/null || die "nema sshd na ovom serveru"
  grep -qiE '^\s*Include\s+/etc/ssh/sshd_config\.d/\*\.conf' "$SSHD_CFG" || die "$SSHD_CFG ne učitava /etc/ssh/sshd_config.d/*.conf; podesi ručno (vidi UPUTSTVO.md)"
  # 1) root ima bar jedan ispravan ključ
  local AK=${ROOT_AK:-/root/.ssh/authorized_keys} n=0 line t
  t=$(mktemp)
  echo "Ključevi kojima se root može prijaviti ($AK):"
  if [[ -s $AK ]]; then
    while IFS= read -r line; do
      [[ "$line" =~ ^[[:space:]]*(#|$) ]] && continue
      printf '%s\n' "$line" > "$t"
      if ssh-keygen -lf "$t" >/dev/null 2>&1; then n=$((n+1)); echo "    $(ssh-keygen -lf "$t")"; fi
    done < "$AK"
  fi
  rm -f "$t"
  (( n > 0 )) || die "root nema nijedan ispravan ključ u $AK; lozinka ostaje uključena"
  # 2) ova prijava je ključem (ili bar jedna skorašnja, ako se ne vidi odakle je ova)
  local ip="${SSH_CONNECTION:-}" J
  ip="${ip%% *}"
  J="$(journalctl -q --no-pager --since "-7 days" _COMM=sshd 2>/dev/null | grep -E 'Accepted (publickey|password|keyboard-interactive/pam) for root from ' || true)"
  if [[ -n "$ip" ]]; then
    local poslednja; poslednja=$(grep -F " from $ip " <<<"$J" | tail -1)
    if grep -q 'Accepted publickey' <<<"$poslednja"; then echo "ova prijava: ključem, sa $ip"
    elif [[ -n "$poslednja" ]]; then die "ova prijava (sa $ip) je LOZINKOM, ne ključem. Prvo se prijavi ključem (ssh -i …), pa pokreni ponovo"
    else echo "ova prijava: u dnevniku nema zapisa za $ip (proveriću skorašnje prijave)"; ip=""; fi
  fi
  if [[ -z "$ip" ]]; then
    grep -q 'Accepted publickey for root' <<<"$J" || die "u poslednjih 7 dana nema nijedne root prijave ključem; prvo proveri da ključ radi (nova prijava: ssh root@server)"
    echo "skorašnja prijava ključem: $(grep 'Accepted publickey for root' <<<"$J" | tail -1 | sed -E 's/.* from ([^ ]+) .*/\1/')"
  fi
  # 3) potvrda
  if [[ -t 0 ]]; then
    read -r -p "Da li su ovo tvoji ključevi i da li hoćeš da isključiš SSH prijavu lozinkom? (da/ne) " t
    [[ "$t" == "da" ]] || { echo "Ništa nije promenjeno."; return 0; }
  fi
  # 4) podešavanje, provera, primena
  install -d -m 0755 "$(dirname "$SK")"
  cat > "$SK" <<'CFG'
# Moba (instaliraj.sh samo-kljuc): SSH prijava samo ključem.
# Vraćanje lozinke: sudo bash instaliraj.sh lozinka-ponovo  (ili obriši ovaj fajl i: systemctl reload ssh)
PubkeyAuthentication yes
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin prohibit-password
CFG
  chmod 644 "$SK"
  if ! sshd -t 2>/tmp/sshd-t.txt; then cat /tmp/sshd-t.txt; rm -f "$SK"; die "sshd ne prihvata podešavanje; ništa nije promenjeno"; fi
  local T; T="$(sshd -T 2>/dev/null)"
  if ! grep -qi '^passwordauthentication no' <<<"$T" || ! grep -qiE '^permitrootlogin (prohibit-password|without-password)' <<<"$T" || ! grep -qi '^kbdinteractiveauthentication no' <<<"$T"; then
    rm -f "$SK"; die "neko drugo podešavanje SSH-a ima prednost (npr. Match blok); ništa nije promenjeno"
  fi
  systemctl reload "$(ssh_servis)" || { rm -f "$SK"; systemctl reload "$(ssh_servis)" || true; die "SSH nije mogao da učita novo podešavanje; vraćeno je staro"; }
  echo
  echo "SSH prijava lozinkom je ISKLJUČENA. Ova veza ostaje otvorena."
  echo
  echo "  1. NE ZATVARAJ ovaj prozor."
  echo "  2. Otvori NOV terminal i prijavi se kao i obično (ssh root@server, ključem)."
  echo "  3. Ako nova prijava radi: gotovo. Proveri:  sudo moba-provera --brzo  (SSH: prijava lozinkom isključena)"
  echo "  4. Ako NE radi: u ovom prozoru pokreni  sudo bash instaliraj.sh lozinka-ponovo"
  echo
  echo "Rezervni ulaz: konzola (VNC) u Contabo panelu i dalje prima root lozinku. Čuvaj je."
}
lozinka_ponovo() {
  korak "SSH prijava lozinkom ponovo dozvoljena"
  [[ -f "$SK" ]] || { echo "Prijava lozinkom nije bila isključena ovom komandom (nema $SK)."; return 0; }
  rm -f "$SK"
  sshd -t || die "sshd -t javlja grešku u ostalom podešavanju; proveri $SSHD_CFG"
  systemctl reload "$(ssh_servis)"
  echo "SSH ponovo prima lozinku (kao pre). Kad ključ proradi: sudo bash instaliraj.sh samo-kljuc"
}
# Proba oporavka na drugoj mašini (npr. virtuelnoj, kod kuće): kopija se otvara
# lozinkom, iz nje se pokrene privremena kapija samo na 127.0.0.1 i otvori svaki sajt.
# Ne instalira ništa, ne povezuje se sa pravom kapijom i ne šalje ništa u oblak.
proba_oporavka() {
  local f="${1:-}"
  [[ -n "$f" && -f "$f" ]] || die "upotreba: sudo bash instaliraj.sh proba-oporavka /putanja/do/kopije.mobakapija"
  [[ -x "$HERE/bin/moba" ]] || die "u paketu nema bin/moba"
  korak "Proba oporavka iz kopije $(basename "$f")"
  local T pw k; T=$(mktemp -d /tmp/moba-proba.XXXXXX); chmod 711 "$T"
  k="$T/$(basename "$f")"; cp "$f" "$k"
  if [[ -s /etc/moba/kopija.lozinka ]]; then install -m 0400 /etc/moba/kopija.lozinka "$T/p"
  else
    read -r -s -p "Lozinka rezervnih kopija (ne prikazuje se dok kucaš): " pw; echo
    (umask 077; printf '%s\n' "$pw" > "$T/p"); unset pw
  fi
  # program u privremeni folder: korisnik nobody ne mora da može u folder paketa (npr. /home/ime je zatvoren na Debianu 13)
  install -m 0755 "$HERE/bin/moba" "$T/moba"
  chown nobody "$T" "$k" "$T/p"
  local rc=0
  (cd "$T" && TMPDIR="$T" runuser -u nobody -- "$T/moba" gateway-check-backup -in "$k" -password-file "$T/p") || rc=$?
  rm -rf "$T"
  echo
  if (( rc == 0 )); then echo "Proba je uspela: iz ove kopije i lozinke kapija može da se vrati."
  else echo "Proba NIJE uspela (vidi iznad)."; fi
  return $rc
}
# ---------- prelazak na novi server (hladna rezerva) ----------
# Na NOVOM, praznom serveru:  sudo bash instaliraj.sh prelazak
#  1. podaci za R2 i lozinka kopija; preuzmu se poslednja dnevna (podaci) i nedeljna kopija (sajtovi) i provere se
#  2. obična instalacija (Caddy, servisi, firewall, noćne kopije), a podaci kapije dolaze iz kopija
#     (sertifikat stiže preko Cloudflare DNS-a, pa sve radi i pre nego što se DNS prebaci)
#  3. uz potvrdu: A zapisi u Cloudflare-u sa adrese starog servera na ovaj; tek tada ovaj server šalje kopije u oblak
# Dok se DNS ne prebaci, ništa se ne menja za korisnike, pa je to i proba (npr. na privremenom serveru).
PREL=/etc/moba/prelazak; PRDIR=/root/moba-prelazak
CF_API=${MOBA_CF_API:-https://api.cloudflare.com/client/v4}

prelazak_priprema() {
  [[ $EUID -eq 0 ]] || die "pokreni kao root (sudo)"
  if [[ -s /var/lib/moba/accounts.json && -z ${MOBA_PRELAZAK_PREKO:-} ]]; then
    die "ovaj server već ima podatke kapije (/var/lib/moba). Prelazak se radi na novom, praznom serveru."
  fi
  korak "Prelazak na novi server: provera paketa"
  proveri_paket
  "$HERE/bin/moba" help >/dev/null 2>&1 || die "program iz paketa ne može da se pokrene na ovom serveru"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq; apt-get install -y -qq curl ca-certificates openssl rclone jq >/dev/null || die "osnovni paketi nisu instalirani"
  korak "Kopije iz oblaka (Cloudflare R2)"
  r2_veza "$PREL"
  local pw a d w BUCKET
  read -r -s -p "Lozinka rezervnih kopija (ne vidi se dok kucaš): " pw; echo
  [[ -n $pw ]] || die "lozinka je prazna"
  install -d -m 0755 /etc/moba; (umask 077; printf '%s\n' "$pw" > /etc/moba/kopija.lozinka); unset pw
  # shellcheck source=/dev/null
  . "$PREL/r2.env"
  install -d -m 0700 "$PRDIR"; rm -f "$PRDIR"/*.mobakapija
  # DO (npr. 2026-11-15): najnovije kopije do tog dana, za slučaj da su novije sumnjive (provala)
  local gr=${PRELAZAK_DO:-9999}
  [[ $gr == 9999 || $gr =~ ^20[0-9]{2}-[0-9]{2}-[0-9]{2}$ ]] || die "datum mora biti oblika 2026-11-15"
  izaberi() { rclone --config "$PREL/rclone.conf" lsf --files-only "r2:$BUCKET/$1/" 2>/dev/null | LC_ALL=C sort \
                | awk -v gr="$gr" '{ d = $0; sub(/^moba-kapija-/, "", d); if (substr(d, 1, 10) <= gr) f = $0 } END { print f }'; }
  d=$(izaberi dnevno); w=$(izaberi nedeljno)
  [[ -n $d || -n $w ]] || die "u bucket-u $BUCKET nema kopija (dnevno/ ni nedeljno/)"
  if [[ -n $d ]]; then rclone --config "$PREL/rclone.conf" copyto "r2:$BUCKET/dnevno/$d" "$PRDIR/dnevna.mobakapija" || die "dnevna kopija nije preuzeta"; fi
  if [[ -n $w ]]; then rclone --config "$PREL/rclone.conf" copyto "r2:$BUCKET/nedeljno/$w" "$PRDIR/nedeljna.mobakapija" || die "nedeljna kopija nije preuzeta"; fi
  # najnoviji spisak obrisanih (posle kopije mogli su da budu obrisani nalozi; kapija ih ponovo briše)
  rm -f "$PRDIR/obrisano.kopija"
  rclone --config "$PREL/rclone.conf" copyto "r2:$BUCKET/obrisano.mobakapija" "$PRDIR/obrisano.kopija" 2>/dev/null || true
  for a in "$PRDIR"/*.mobakapija; do proba_oporavka "$a" || die "kopija $(basename "$a") se ne otvara (pogrešna lozinka ili oštećena kopija)"; done
  echo
  echo "Vraća se:"
  [[ -n $d ]] && echo "   podaci (nalozi, imena, poruke u redu):   $d"
  [[ -n $w ]] && echo "   sajtovi odobrenih naloga:                $w"
  [[ -z $d ]] && echo "   (nema dnevne kopije: i podaci se uzimaju iz nedeljne)"
  echo "Sajtove ostalih naloga Moba korisnika ponovo pošalje kad se poveže."
  read -r -p "Nastaviti instalaciju sa ovim podacima? [d/N] " a
  [[ $a == [dD] ]] || exit 1
}

vrati_podatke() {
  korak "Podaci kapije iz kopija"
  local pwf=/etc/moba/kopija.lozinka obr=()
  [[ -s $PRDIR/obrisano.kopija ]] && obr=(-obrisano "$PRDIR/obrisano.kopija")
  systemctl stop moba-gateway 2>/dev/null || true
  if [[ -s $PRDIR/dnevna.mobakapija ]]; then
    MOBA_BACKUP_PASSWORD="$(cat "$pwf")" /usr/local/bin/moba gateway-restore -in "$PRDIR/dnevna.mobakapija" -data /var/lib/moba "${obr[@]}" || die "dnevna kopija nije vraćena"
    if [[ -s $PRDIR/nedeljna.mobakapija ]]; then
      MOBA_BACKUP_PASSWORD="$(cat "$pwf")" /usr/local/bin/moba gateway-restore -sites-only -in "$PRDIR/nedeljna.mobakapija" -data /var/lib/moba || die "sajtovi iz nedeljne kopije nisu vraćeni"
    fi
  else
    MOBA_BACKUP_PASSWORD="$(cat "$pwf")" /usr/local/bin/moba gateway-restore -in "$PRDIR/nedeljna.mobakapija" -data /var/lib/moba "${obr[@]}" || die "nedeljna kopija nije vraćena"
  fi
  chown -R moba:moba /var/lib/moba; chmod 700 /var/lib/moba
}

cf() { # cf METODA PUTANJA [JSON]: Cloudflare API tokenom iz $TOKEN_FILE
  local t; t=$(sed -n 's/^CF_API_TOKEN=//p' /etc/moba/cloudflare.env)
  curl -fsS --max-time 20 -X "$1" -H "Authorization: Bearer $t" -H "Content-Type: application/json" ${3:+--data "$3"} "$CF_API$2"
}

# prebaci_dns NOVA_IP: svi A zapisi obe zone koji pokazuju na stari server (adresa $MAIN, bez proxy-ja)
# dobiju novu adresu; narandžasti ili sivi oblak ostaje kakav je bio. Posle izmena svaki zapis se ponovo
# čita iz Cloudflare-a: uspeh je tek kad SVI pokazuju na novi server.
# 0 = gotovo, 1 = API ne radi, 2 = odustao, 3 = prebačeno samo delimično (spisak je ispisan).
# Stara adresa se pamti u $PRDIR/stara-ip, pa ponovno pokretanje posle delimičnog prelaska nastavlja.
prebaci_dns() {
  local ip=$1 old z zid a n=0 bad=0 L st=${PRDIR:-/root/moba-prelazak}/stara-ip
  command -v jq >/dev/null || apt-get install -y -qq jq >/dev/null || return 1
  [[ -s ${CF_ENV:-/etc/moba/cloudflare.env} ]] || { echo "dns:     nema Cloudflare tokena"; return 1; }
  old=${MOBA_STARA_IP:-$(cat "$st" 2>/dev/null || true)}
  [[ -n $old ]] || old=$(getent ahostsv4 "$MAIN" 2>/dev/null | awk 'NR==1{print $1}')
  [[ -n $old ]] || { echo "dns:     $MAIN nema A zapis"; return 1; }
  if [[ $old == "$ip" ]]; then echo "dns:     $MAIN već pokazuje na ovaj server ($ip)"; return 0; fi
  L=$(mktemp)
  for z in "$MAIN" "$DOMAIN"; do
    zid=$(cf GET "/zones?name=$z" | jq -r '.result[0].id // empty') || zid=""
    [[ -n $zid ]] || { echo "dns:     token ne vidi zonu $z (treba mu Zone: Read i DNS: Edit)"; rm -f "$L"; return 1; }
    cf GET "/zones/$zid/dns_records?type=A&per_page=100" \
      | jq -r --arg old "$old" --arg z "$zid" '.result[] | select(.content==$old) | [$z, .id, .name, (.proxied|tostring)] | @tsv' >> "$L" \
      || { echo "dns:     zapisi zone $z nisu pročitani"; rm -f "$L"; return 1; }
  done
  if [[ ! -s $L ]]; then
    rm -f "$L"
    if [[ -s $st ]]; then echo "dns:     nijedan A zapis više ne pokazuje na stari server ($old)"; return 0; fi
    echo "dns:     nema A zapisa sa adresom $old"; return 1
  fi
  echo "A zapisi koji prelaze sa $old na $ip:"
  awk -F'\t' '{ printf "   %-30s %s\n", $3, ($4 == "true" ? "(narandžasti oblak ostaje)" : "(siv oblak ostaje)") }' "$L"
  read -r -p "Prebaciti DNS na ovaj server? Posetioci i Mobe korisnika tada prelaze ovde. [d/N] " a
  [[ $a == [dD] ]] || { rm -f "$L"; return 2; }
  mkdir -p "$(dirname "$st")" && echo "$old" > "$st"
  local zid2 rid name total
  total=$(wc -l < "$L")
  while IFS=$'\t' read -r zid2 rid name _; do
    if cf PATCH "/zones/$zid2/dns_records/$rid" "{\"content\":\"$ip\"}" | jq -e '.success' >/dev/null; then
      echo "dns:     $name → $ip"; n=$((n + 1))
    else
      echo "dns:     $name NIJE prebačen"
    fi
  done < "$L"
  # provera: šta Cloudflare stvarno ima, zapis po zapis
  while IFS=$'\t' read -r zid2 rid name _; do
    if [[ $(cf GET "/zones/$zid2/dns_records/$rid" | jq -r '.result.content // empty') != "$ip" ]]; then
      echo "dns:     PROVERA: $name i dalje ne pokazuje na $ip"; bad=$((bad + 1))
    fi
  done < "$L"
  rm -f "$L"
  if (( bad > 0 )); then
    echo "dns:     prebačeno samo $((total - bad)) od $total zapisa. Posetioci sada delom idu na stari, a delom na novi server."
    return 3
  fi
  echo "dns:     prebačeno i provereno svih $total zapisa; posetioci prelaze za par minuta"
  return 0
}

prelazak_zavrsi() {
  [[ -f /etc/systemd/system/moba-gateway.service ]] || die "kapija nije instalirana na ovom serveru"
  local ip rc=0 a
  ip=${MOBA_NOVA_IP:-$(curl -4 -fsS --max-time 8 https://api.ipify.org 2>/dev/null || true)}
  [[ -n $ip ]] || die "ne mogu da saznam adresu ovog servera"
  korak "DNS na novi server ($ip)"
  prebaci_dns "$ip" || rc=$?
  if (( rc == 2 )); then echo "DNS nije menjan. Kad budeš spreman:  sudo bash instaliraj.sh prelazak-zavrsi"; return 0; fi
  if (( rc == 3 )); then
    echo
    echo "DNS je prebačen samo delimično, pa ovaj server još NIJE proglašen glavnim za kopije u oblaku."
    echo "Zapise sa spiska iznad promeni ručno u Cloudflare-u na $ip, ili pokreni ponovo (nastavlja gde je stalo):"
    echo "   sudo bash instaliraj.sh prelazak-zavrsi"
    return 1
  fi
  if (( rc == 1 )); then
    echo "Prebaci ga ručno: u Cloudflare-u svaki A zapis sa adresom starog servera promeni na $ip (oblak ostaje kakav je bio)."
    read -r -p "Da li je DNS sada prebačen (ručno)? [d/N] " a
    [[ $a == [dD] ]] || { echo "Kad prebaciš DNS:  sudo bash instaliraj.sh prelazak-zavrsi"; return 0; }
  fi
  korak "Kopije u oblak sada šalje ovaj server"
  if [[ -f $PREL/rclone.conf && -f $PREL/r2.env ]]; then
    mv "$PREL/rclone.conf" /etc/moba/rclone.conf; mv "$PREL/r2.env" /etc/moba/r2.env; rmdir "$PREL" 2>/dev/null || true
    chmod 600 /etc/moba/rclone.conf /etc/moba/r2.env
  fi
  if [[ -f /etc/moba/r2.env && -s /etc/moba/server-id ]]; then
    local BUCKET; BUCKET=$(sed -n 's/^BUCKET=//p' /etc/moba/r2.env)
    if rclone --config /etc/moba/rclone.conf rcat "r2:$BUCKET/glavni-server" < /etc/moba/server-id; then
      echo "oblak:   ovaj server je sada glavni; stari, ako se ponovo upali, više ne šalje kopije u oblak"
    fi
    /usr/local/bin/moba-kopija || echo "kopija:  prva kopija sa ovog servera nije uspela (journalctl -u moba-kopija)"
  fi
  rm -rf "$PRDIR"
  echo
  echo "Prelazak je završen. Još ovo:"
  echo " - Upravljanje: https://$MAIN/_moba/admin, ključ je nov:  sudo cat /var/lib/moba/admin.key"
  echo "   Ponovo podesi prijavu u dva koraka i „Obaveštenja mejlom“ (oni se namerno ne čuvaju u oblaku)."
  echo " - Stari server, ako se ikad ponovo upali, ugasi:"
  echo "     sudo systemctl disable --now moba-gateway moba-caddy moba-kopija.timer moba-proba-kopije.timer moba-obrisano.path"
  echo " - Spoljni nadzor (UptimeRobot) i link za preuzimanje Mobe ostaju isti."
}
# ---------- tajne (TAJNE.md) ----------
# tajne_spisak: putanja|vlasnik|opis|u oblaku|kako se menja
tajne_spisak() {
  cat <<'SPISAK'
/etc/moba/cloudflare.env|root|Cloudflare token (DNS za sertifikate i prelazak) i tajni ključ „u izradi“|ne|sudo bash instaliraj.sh nov-cloudflare-token
/etc/moba/rclone.conf|root|R2 ključ (kopije u oblaku)|ne|sudo bash instaliraj.sh kopija-r2  (nov ključ u Cloudflare-u, pa ovo)
/etc/moba/kopija.lozinka|root|lozinka rezervnih kopija|ne|sudo bash instaliraj.sh nova-lozinka-kopija
/etc/moba/preuzimanje-kljuc|root|tajni deo linka za preuzimanje Mobe|da, šifrovano|obriši fajl i u data folderu, pa nadogradnja (nov link)
/var/lib/moba/admin.key|moba|ključ za upravljanje kapijom|ne|sudo bash instaliraj.sh nov-kljuc-upravljanja
/var/lib/moba/admin-2fa.json|moba|tajna za prijavu u dva koraka|ne|upravljanje → Bezbednost (isključi pa uključi)
/var/lib/moba/notify.json|moba|SMTP lozinka za obaveštenja|ne|upravljanje → Obaveštenja mejlom
/var/lib/moba/private.key|moba|ključ kapije (potpisuje odgovore kapije)|da, šifrovano|ne menja se (Mobe korisnika ga poznaju)
SPISAK
}

tajne_pregled() {
  korak "Tajne na ovom serveru (vrednosti se ne prikazuju)"
  local path own opis oblak kako p o d now; now=$(date +%s)
  while IFS='|' read -r path own opis oblak kako; do
    if [[ ! -e $path ]]; then printf '  ·  %-30s %s: nema\n' "$path" "$opis"; continue; fi
    p=$(stat -c %a "$path"); o=$(stat -c %U "$path"); d=$(( (now - $(stat -c %Y "$path")) / 86400 ))
    if [[ $p == 600 && $o == "$own" ]]; then printf '  ✓  %-30s %s\n' "$path" "$opis"
    else printf '  ✗  %-30s %s: prava %s, vlasnik %s (treba 600, %s)\n' "$path" "$opis" "$p" "$o" "$own"; fi
    printf '       starost %s dana · u kopiji u oblaku: %s · menja se: %s\n' "$d" "$oblak" "$kako"
  done < <(tajne_spisak)
  echo
  echo "Van servera (menadžer lozinki): Cloudflare token, R2 podaci, lozinka kopija, ključ za upravljanje."
  echo "Ključ za potpis paketa nije na serveru (na serveru je samo javni: /etc/moba/paket.pub)."
  echo "Spisak, šta raditi kad tajna procuri i šta ako se izgubi: TAJNE.md"
}

# cf_token_proveri TOKEN: token je aktivan i vidi obe zone (0) ili ispiše šta ne valja (1).
# Korisnički token (My Profile) se proverava na /user/tokens/verify, a token naloga
# (Manage Account → Account API Tokens, „cfat_…“) na /accounts/ID/tokens/verify.
cf_token_proveri() {
  local t=$1 z zid st acc="" r
  command -v jq >/dev/null || apt-get install -y -qq jq >/dev/null || return 1
  for z in "$MAIN" "$DOMAIN"; do
    r=$(curl -sS --max-time 20 -H "Authorization: Bearer $t" "$CF_API/zones?name=$z" 2>/dev/null)
    zid=$(jq -r '.result[0].id // empty' <<<"$r" 2>/dev/null)
    [[ -n $zid ]] || { echo "token:   ne vidi zonu $z (treba mu Zone: Read i DNS: Edit za oba domena)"; return 1; }
    acc=$(jq -r '.result[0].account.id // empty' <<<"$r" 2>/dev/null)
    curl -fsS --max-time 20 -o /dev/null -H "Authorization: Bearer $t" "$CF_API/zones/$zid/dns_records?per_page=1" 2>/dev/null \
      || { echo "token:   ne može da čita DNS zapise zone $z (treba mu DNS: Edit)"; return 1; }
  done
  st=$(curl -sS --max-time 20 -H "Authorization: Bearer $t" "$CF_API/user/tokens/verify" 2>/dev/null | jq -r '.result.status // empty' 2>/dev/null)
  if [[ $st != active && -n $acc ]]; then
    st=$(curl -sS --max-time 20 -H "Authorization: Bearer $t" "$CF_API/accounts/$acc/tokens/verify" 2>/dev/null | jq -r '.result.status // empty' 2>/dev/null)
  fi
  [[ $st == active ]] || { echo "token:   Cloudflare kaže da nije aktivan (${st:-nema odgovora})"; return 1; }
  echo "token:   aktivan, vidi $MAIN i $DOMAIN"
}

# zameni_token FAJL TOKEN: novi CF_API_TOKEN, ostale linije (MOBA_PREGLED) ostaju
zameni_token() {
  local f=$1 t=$2 n; n=$(mktemp "$f.XXXXXX")
  { grep -v '^CF_API_TOKEN=' "$f" 2>/dev/null || true; printf 'CF_API_TOKEN=%s\n' "$t"; } > "$n"
  chmod 600 "$n"; mv "$n" "$f"
}

nov_cloudflare_token() {
  korak "Nov Cloudflare token"
  local f=/etc/moba/cloudflare.env t ok=""
  [[ -s $f ]] || die "nema $f (kapija nije instalirana)"
  echo "Napravi nov token u Cloudflare-u (My Profile → API Tokens, ili Manage Account → Account API Tokens),"
  echo "dozvole Zone: Read i DNS: Edit, samo za zone $MAIN i $DOMAIN."
  read -r -s -p "Nov token (ne vidi se dok kucaš): " t; echo
  t=$(echo "$t" | tr -d '[:space:]')
  [[ -n $t ]] || die "token je prazan"
  cf_token_proveri "$t" || die "token nije zamenjen (stari i dalje radi)"
  cp -p "$f" "$f.staro"
  zameni_token "$f" "$t"; unset t
  if ( set -a; . "$f"; set +a; /usr/local/bin/caddy validate --config /etc/moba/Caddyfile --adapter caddyfile ) >/tmp/moba-caddy-provera.txt 2>&1 \
     && systemctl restart moba-caddy; then
    for _ in $(seq 1 20); do
      if curl -fsS -o /dev/null --max-time 5 --resolve "$MAIN:443:127.0.0.1" "https://$MAIN/_moba/api/public" 2>/dev/null; then ok=1; break; fi  # Caddy se upravo pokreće: prvi pokušaji smeju da ne uspeju
      sleep 1
    done
  fi
  if [[ -z $ok ]]; then
    mv "$f.staro" "$f"; systemctl restart moba-caddy
    tail -5 /tmp/moba-caddy-provera.txt 2>/dev/null
    die "sa novim tokenom HTTPS ne radi; vraćen je stari token"
  fi
  rm -f "$f.staro" /tmp/moba-caddy-provera.txt
  echo "Nov token radi. U Cloudflare-u sada obriši stari (My Profile → API Tokens) i upiši novi u menadžer lozinki."
}

nova_lozinka_kopija() {
  korak "Nova lozinka rezervnih kopija"
  local f=/etc/moba/kopija.lozinka st L
  [[ -s $f ]] || die "nema $f (noćna kopija nije podešena)"
  st="$f.stara-$(date +%Y%m%d-%H%M%S)"
  cp "$f" "$st"; chmod 600 "$st"   # bez -p: 35 dana se broji od danas
  L="$(head -c 48 /dev/urandom | base64 | tr -d '/+=\n')"
  ( umask 077; printf '%s\n' "${L:0:28}" > "$f.novo" ); mv "$f.novo" "$f"; chmod 600 "$f"
  echo "Pravim novu kopiju (i nedeljnu sa sajtovima) novom lozinkom…"
  if ! MOBA_KOPIJA_NEDELJNA=1 /usr/local/bin/moba-kopija; then
    mv "$st" "$f"; die "kopija sa novom lozinkom nije uspela; vraćena je stara lozinka"
  fi
  echo
  echo "======================================================================"
  echo " NOVA LOZINKA ZA REZERVNE KOPIJE:  $(cat "$f")"
  echo " Upiši je u menadžer lozinki umesto stare. Ponovo je vidiš sa:  sudo cat $f"
  echo "======================================================================"
  echo "Stara lozinka ostaje u $st, jer su starije kopije šifrovane njom."
  echo "Briše se sama posle 35 dana, kad u oblaku više nema kopija sa njom. Do tada je čuvaj i u menadžeru lozinki."
}

nov_kljuc_upravljanja() {
  korak "Nov ključ za upravljanje kapijom"
  local f=/var/lib/moba/admin.key a k
  [[ -f /etc/systemd/system/moba-gateway.service ]] || die "kapija nije instalirana"
  read -r -p "Kapija se ponovo pokreće (par sekundi), a sve prijave u upravljanje se odjavljuju. Nastaviti? [d/N] " a
  [[ $a == [dD] ]] || exit 1
  k=$(head -c 18 /dev/urandom | base32 | tr -d '=\n')
  ( umask 077; printf '%s\n' "$k" > "$f.novo" ); chown moba:moba "$f.novo"; chmod 600 "$f.novo"; unset k
  cp -p "$f" "$f.staro" 2>/dev/null || true
  mv "$f.novo" "$f"
  systemctl restart moba-gateway
  sleep 2
  if ! curl -fsS -o /dev/null --max-time 5 http://127.0.0.1:8080/_moba/api/public; then
    [[ -f $f.staro ]] && mv "$f.staro" "$f"; systemctl restart moba-gateway
    die "kapija se nije podigla sa novim ključem; vraćen je stari"
  fi
  rm -f "$f.staro"
  echo "Nov ključ:  sudo cat $f   (upiši ga u menadžer lozinki; stari više ne važi)"
}
if [[ "$MODE" == "sajt" ]]; then postavi_sajt; zaboravi_prethodni_sajt; echo "Sajt je osvežen."; exit 0; fi
if [[ "$MODE" == "proba-oporavka" ]]; then rc=0; proba_oporavka "${2:-}" || rc=$?; exit $rc; fi
if [[ "$MODE" == "samo-kljuc" ]]; then samo_kljuc; exit 0; fi
if [[ "$MODE" == "lozinka-ponovo" ]]; then lozinka_ponovo; exit 0; fi
if [[ "$MODE" == "u-izradi" ]]; then u_izradi; exit 0; fi
if [[ "$MODE" == "javno" ]]; then javno; exit 0; fi
if [[ "$MODE" == "caddy" ]]; then dodaj_404; dodaj_hsts; dodaj_domene; dodaj_nalog; exit 0; fi
if [[ "$MODE" == "dva-domena" ]]; then
  [[ -f /etc/systemd/system/moba-gateway.service ]] || die "kapija još nije instalirana. Pokreni:  bash instaliraj.sh"
  "$(command -v moba || echo /usr/local/bin/moba)" help 2>/dev/null | grep -q "Moba 0\.\(1[1-9]\|[2-9][0-9]\)\|Moba [1-9]" || die "prvo:  sudo moba-paket nadogradi FOLDER  (nadogradnja na 0.11.0 sama prelazi na dva domena)"
  dva_domena || die "prelazak na $MAIN nije uspeo (razlog je iznad); ništa nije promenjeno"
  postavi_link_za_preuzimanje
  systemctl daemon-reload; systemctl restart moba-gateway
  if kapija_radi && https_main /_moba/api/public; then echo "domeni:  gotovo"; kljuc_info
  else vrati_jedan_domen; postavi_link_za_preuzimanje; systemctl daemon-reload; systemctl restart moba-gateway; die "kapija ne odgovara na $MAIN; vraćeno na jedan domen"; fi
  /usr/local/bin/moba-provera --posle-instalacije >/dev/null 2>&1 || true
  exit 0
fi
if [[ "$MODE" == "caddy-program" ]]; then caddy_program; /usr/local/bin/moba-provera --posle-instalacije >/dev/null 2>&1 || true; exit 0; fi
if [[ "$MODE" == "firewall" ]]; then postavi_firewall; /usr/local/bin/moba-provera --posle-instalacije >/dev/null 2>&1 || true; exit 0; fi
if [[ "$MODE" == "kopija-r2" ]]; then
  [[ -x /usr/local/bin/moba && -f /etc/systemd/system/moba-gateway.service ]] || die "kapija još nije instalirana"
  # (bez cevi: uz pipefail bi izlazni kod programa oborio proveru)
  PROVERA="$(/usr/local/bin/moba gateway-backup 2>&1 || true)"
  [[ "$PROVERA" == *upotreba* ]] || die "prvo pokreni:  bash instaliraj.sh nadogradnja"
  postavi_kopiju; podesi_r2; exit 0
fi
kljuc_info() {
  echo
  echo "Upravljanje kapijom:  https://$GL/_moba/admin"
  echo "Ključ za prijavu:     sudo cat /var/lib/moba/admin.key"
}
if [[ "$MODE" == "program" || "$MODE" == "nadogradnja" ]]; then
  [[ -f /etc/systemd/system/moba-gateway.service ]] || die "kapija još nije instalirana. Pokreni:  bash instaliraj.sh"
  korak "Provera paketa"
  proveri_paket   # ceo paket pre bilo kakve izmene
  [[ -x "$HERE/bin/moba" ]] && "$HERE/bin/moba" help >/dev/null 2>&1 || die "novi program ne može da se pokrene na ovom serveru; ništa nije promenjeno"
  NOVI_DVA=""
  if [[ "$MODE" == "nadogradnja" && "$GL" != "$MAIN" ]]; then
    dva_domena || die "prelazak na $MAIN nije uspeo (razlog je iznad); ništa nije promenjeno. Kad to središ, ponovi nadogradnju."
    NOVI_DVA=1
  fi
  [[ "$MODE" == "nadogradnja" ]] && postavi_sajt
  [[ "$MODE" == "nadogradnja" ]] && dodaj_404
  [[ "$MODE" == "nadogradnja" ]] && dodaj_hsts
  [[ "$MODE" == "nadogradnja" ]] && dodaj_nalog
  [[ "$MODE" == "nadogradnja" ]] && dodaj_domene
  [[ "$MODE" == "nadogradnja" ]] && postavi_kopiju
  cp -p /etc/systemd/system/moba-gateway.service /etc/systemd/system/moba-gateway.service.prethodna
  postavi_program
  sed -i -E -e "s/-latest [0-9][0-9.]*/-latest $VERSION/" /etc/systemd/system/moba-gateway.service
  postavi_link_za_preuzimanje
  systemctl daemon-reload
  systemctl restart moba-gateway
  vrati_prethodnu() { # $1: zašto
    echo "kapija:  $1, vraćam prethodnu verziju…"
    cp -p /usr/local/bin/moba.prethodna /usr/local/bin/moba
    sha256sum /usr/local/bin/moba | cut -d' ' -f1 > /etc/moba/program.sha256
    cp -p /etc/systemd/system/moba-gateway.service.prethodna /etc/systemd/system/moba-gateway.service
    [[ -n $NOVI_DVA ]] && vrati_jedan_domen
    vrati_sajt
    systemctl daemon-reload; systemctl restart moba-gateway
    if kapija_radi; then echo "kapija:  prethodna verzija je vraćena i radi. Pošalji poruke iznad da vidimo šta nije u redu."
    else echo "kapija:  NE RADI ni prethodna verzija   (journalctl -u moba-gateway -n 30 --no-pager)"; fi
    exit 1
  }
  if kapija_radi; then
    echo "kapija:  radi (Moba $VERSION)"
  elif [[ -f /usr/local/bin/moba.prethodna ]]; then
    journalctl -u moba-gateway -n 15 --no-pager 2>/dev/null | tail -15 || true
    vrati_prethodnu "nova verzija NE RADI"
  else
    echo "kapija:  NE RADI   (journalctl -u moba-gateway -n 30 --no-pager)"; exit 1
  fi
  if [[ ${MOBA_BEZ_PROVERE:-} == 1 ]]; then
    echo "provera: preskočena (MOBA_BEZ_PROVERE=1)"
  elif ! provera_posle_nadogradnje; then
    if [[ -f /usr/local/bin/moba.prethodna ]]; then vrati_prethodnu "provera posle nadogradnje nije prošla (uzrok je iznad)"
    else echo "provera: nije prošla (uzrok je iznad); prethodne verzije nema, kapija ostaje na novoj"; fi
  fi
  zaboravi_prethodni_sajt
  if [[ "$GL" == "$MAIN" ]]; then
    https_main /_moba/api/public && echo "domeni:  kapija odgovara na https://$MAIN/ ; sajtovi korisnika ostaju na *.$DOMAIN" \
      || echo "domeni:  PAŽNJA: https://$MAIN/_moba/api/public ne odgovara (journalctl -u moba-caddy -n 30)"
  fi
  caddy_otisak
  [[ -x /usr/local/bin/caddy ]] && ! proveri_caddy /usr/local/bin/caddy >/dev/null && echo "caddy:   nije proverena verzija; zameni je (sa vraćanjem ako ne radi):  sudo bash instaliraj.sh caddy-program"
  command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q "Status: active" || echo "ufw:     firewall nije uključen; uključi ga:  sudo bash instaliraj.sh firewall"
  /usr/local/bin/moba-provera --posle-instalacije >/dev/null 2>&1 || true   # Mobine izmene (cron, tajmeri, portovi) nisu „nepoznate promene“
  zdravlje_odmah
  kljuc_info; exit 0
fi
# ======================= Cloudflare kao kod (OpenTofu) =======================
# sudo bash instaliraj.sh dns [primeni|caa|bez-caa]. Kod je u infra/cloudflare, stanje u $INFRA.
# Token je onaj koji Caddy već ima (Zone: Read + DNS: Edit), pa ovo ne traži nova prava.
INFRA=${MOBA_INFRA:-/var/lib/moba-infra}
TOFU=${MOBA_TOFU:-/usr/local/bin/tofu}
TOFU_V=1.13.9
# otisci zvaničnih zip fajlova (tofu_<verzija>_linux_<arh>.zip), zapisani posle provere u GitHub Actions;
# preuzeti fajl mora da se slaže i sa SHA256SUMS izdanja i sa ovim
tofu_otisak() { case $1 in amd64) echo bc44eb6b06446ba83bd4072114891987f590f66cca712737a7f1147c50c539ce ;; arm64) echo 04f7c93828b859d420269ed30f923ffebf09157b5d7fb95bf8d88a4d208b7fa3 ;; esac; }

tofu_instaliraj() {
  if [[ -x $TOFU ]] && "$TOFU" version 2>/dev/null | head -1 | grep -qF "v$TOFU_V"; then return 0; fi
  local arh t url pin
  case $(uname -m) in x86_64) arh=amd64 ;; aarch64|arm64) arh=arm64 ;; *) die "OpenTofu: nepoznata arhitektura $(uname -m)" ;; esac
  command -v unzip >/dev/null || apt-get install -y -qq unzip >/dev/null || die "nema unzip"
  korak "OpenTofu $TOFU_V"
  t=$(mktemp -d); url="https://github.com/opentofu/opentofu/releases/download/v$TOFU_V"
  curl -fsSL --max-time 120 -o "$t/tofu.zip" "$url/tofu_${TOFU_V}_linux_${arh}.zip" \
    && curl -fsSL --max-time 30 -o "$t/SUMS" "$url/tofu_${TOFU_V}_SHA256SUMS" || { rm -rf "$t"; die "OpenTofu nije preuzet"; }
  local ima treba; ima=$(sha256sum "$t/tofu.zip" | cut -d' ' -f1)
  treba=$(awk -v f="tofu_${TOFU_V}_linux_${arh}.zip" '$2==f {print $1}' "$t/SUMS")
  pin=$(tofu_otisak "$arh")
  [[ -n $treba && $ima == "$treba" ]] || { rm -rf "$t"; die "OpenTofu: otisak preuzetog fajla se ne slaže sa izdanjem"; }
  [[ -z $pin || $ima == "$pin" ]] || { rm -rf "$t"; die "OpenTofu: otisak se ne slaže sa onim zapisanim u skripti"; }
  unzip -q -o "$t/tofu.zip" tofu -d "$t" && install -m 0755 "$t/tofu" "$TOFU"
  rm -rf "$t"
  echo "tofu:    $("$TOFU" version | head -1)"
}

# dns_uvoz: zapisi koje plan hoće da napravi, a već postoje u Cloudflare-u (napravljeni ručno,
# ili je stanje izgubljeno), uvoze se umesto da se prave dvaput. Ispis: broj uvezenih.
dns_uvoz() {
  local W=$1 n=0 adr zid tip ime tag val lista id broj
  : > "$W/imports.tf"
  while IFS=$'\t' read -r adr zid tip ime tag val; do
    lista=$(cf GET "/zones/$zid/dns_records?type=$tip&name=$ime&per_page=100") || die "dns: zapisi zone nisu pročitani"
    if [[ $tip == CAA ]]; then
      id=$(jq -r --arg t "$tag" --arg v "$val" '[.result[] | select(.data.tag==$t and .data.value==$v)][0].id // empty' <<<"$lista")
    else
      broj=$(jq '.result | length' <<<"$lista")
      (( broj <= 1 )) || die "dns: $ime ($tip) ima $broj zapisa u Cloudflare-u; ostavi jedan (obriši višak ručno), pa ponovi"
      id=$(jq -r '.result[0].id // empty' <<<"$lista")
    fi
    [[ -n $id ]] || continue
    printf 'import {\n  to = %s\n  id = "%s/%s"\n}\n' "$adr" "$zid" "$id" >> "$W/imports.tf"
    n=$((n + 1))
  done < <("$TOFU" -chdir="$W" show -json plan.bin | jq -r '.resource_changes[]?
      | select(.change.actions == ["create"] and .type == "cloudflare_dns_record")
      | [.address, .change.after.zone_id, .change.after.type, .change.after.name,
         (.change.after.data.tag // "-"), (.change.after.data.value // "-")] | @tsv')
  [[ $n -gt 0 ]] || rm -f "$W/imports.tf"
  echo "$n"
}

dns_kod() {
  local sta=${1:-plan} W=$INFRA/cloudflare ip trenutno caa=false zastita=false a izm
  [[ -s /etc/moba/cloudflare.env ]] || die "nema Cloudflare tokena (/etc/moba/cloudflare.env)"
  [[ -d $HERE/infra/cloudflare ]] || die "nema foldera infra/cloudflare u paketu"
  command -v jq >/dev/null || apt-get install -y -qq jq >/dev/null || die "nema jq"
  install -d -m 0700 "$INFRA"
  case $sta in
    caa) touch "$INFRA/caa"; sta=plan ;;
    bez-caa) rm -f "$INFRA/caa"; sta=plan ;;
    zastita) touch "$INFRA/zastita"; sta=plan ;;
    bez-zastite) rm -f "$INFRA/zastita"; sta=plan ;;
    plan|primeni) ;;
    *) die "upotreba: instaliraj.sh dns [primeni|caa|bez-caa|zastita|bez-zastite]" ;;
  esac
  [[ -f $INFRA/caa ]] && caa=true
  [[ -f $INFRA/zastita ]] && zastita=true
  tofu_instaliraj
  ip=${MOBA_NOVA_IP:-$(curl -4 -fsS --max-time 8 https://api.ipify.org 2>/dev/null || true)}
  [[ $ip =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "ne mogu da saznam adresu ovog servera"
  # kod upisuje adresu OVOG servera; na drugom serveru (proba prelaska) to bi prebacilo sajt
  trenutno=${MOBA_DNS_SADA:-$(getent ahostsv4 "$MAIN" 2>/dev/null | awk 'NR==1{print $1}')}
  if [[ -n $trenutno && $trenutno != "$ip" && ${MOBA_DNS_PREBACI:-} != 1 ]]; then
    die "$MAIN sada pokazuje na $trenutno, a ovaj server je $ip. Ovo nije glavni server, pa se DNS odavde ne menja. Prelazak ide sa:  bash instaliraj.sh prelazak-zavrsi"
  fi
  korak "Cloudflare kao kod: $([[ $sta == primeni ]] && echo primena || echo plan)"
  install -d -m 0700 "$W"
  rm -f "$W"/*.tf "$W/plan.bin"
  cp "$HERE"/infra/cloudflare/*.tf "$W/"
  [[ -f $HERE/infra/cloudflare/.terraform.lock.hcl ]] && cp "$HERE/infra/cloudflare/.terraform.lock.hcl" "$W/"
  printf 'server_ip       = "%s"\nglavni_domen    = "%s"\ndomen_sajtova   = "%s"\ncaa             = %s\nzastita_sajtova = %s\n' \
    "$ip" "$MAIN" "$DOMAIN" "$caa" "$zastita" > "$W/terraform.tfvars"
  [[ $zastita == true ]] && echo "dns:     ZAŠTITA UKLJUČENA: *.$DOMAIN ide kroz Cloudflare (isključi sa:  dns bez-zastite, pa dns primeni)"
  CLOUDFLARE_API_TOKEN=$(sed -n 's/^CF_API_TOKEN=//p' /etc/moba/cloudflare.env); export CLOUDFLARE_API_TOKEN
  export TF_IN_AUTOMATION=1 TF_INPUT=0
  "$TOFU" -chdir="$W" init -input=false -no-color > "$W/init.log" 2>&1 || { cat "$W/init.log"; die "tofu init nije uspeo"; }
  "$TOFU" -chdir="$W" plan -input=false -no-color -out=plan.bin > "$W/plan.log" 2>&1 || { cat "$W/plan.log"; die "plan nije uspeo (poruka iznad)"; }
  local n; n=$(dns_uvoz "$W") || exit 1
  if [[ $n -gt 0 ]]; then
    "$TOFU" -chdir="$W" plan -input=false -no-color -out=plan.bin > "$W/plan.log" 2>&1 || { cat "$W/plan.log"; die "plan sa uvozom nije uspeo"; }
  fi
  izm=$("$TOFU" -chdir="$W" show -json plan.bin | jq -r '[.resource_changes[]? | .change.actions | join("+")] | map(select(. != "no-op")) | group_by(.) | map("\(.[0])=\(length)") | join(" ")')
  local uvoz; uvoz=$("$TOFU" -chdir="$W" show -json plan.bin | jq '[.resource_changes[]? | select(.change.importing != null)] | length')
  if [[ -z $izm && $uvoz == 0 ]]; then
    echo "dns:     Cloudflare je isti kao kod; ništa za promenu"
    "$TOFU" -chdir="$W" output -no-color zapisi 2>/dev/null | sed 's/^/         /' || true
    return 0
  fi
  sed -n '/will perform the following actions/,$p' "$W/plan.log" | grep -v '^Saved the plan\|tofu apply "plan.bin"\|^$' || true
  [[ $uvoz -gt 0 ]] && echo "dns:     $uvoz postojećih zapisa se samo uvozi (ne menjaju se)"
  [[ $izm == *delete* ]] && echo "PAŽNJA: plan briše ili zamenjuje zapise ($izm). Pročitaj plan pre primene."
  if [[ $sta != primeni ]]; then
    echo "Ništa nije promenjeno. Primena:  sudo bash instaliraj.sh dns primeni"
    return 0
  fi
  read -r -p "Primeniti ovo u Cloudflare-u? [d/N] " a
  [[ $a == [dD] ]] || { echo "dns:     odustao, ništa nije promenjeno"; return 0; }
  "$TOFU" -chdir="$W" apply -input=false -no-color plan.bin > "$W/apply.log" 2>&1 || { cat "$W/apply.log"; die "primena nije uspela (poruka iznad); stanje je u $W"; }
  rm -f "$W/imports.tf"
  echo "dns:     primenjeno"
  "$TOFU" -chdir="$W" output -no-color zapisi | sed 's/^/         /'
}

if [[ "$MODE" == "dns" ]]; then dns_kod "${2:-plan}"; exit 0; fi
if [[ "$MODE" == "tajne" ]]; then tajne_pregled; exit 0; fi
if [[ "$MODE" == "nov-cloudflare-token" ]]; then nov_cloudflare_token; exit 0; fi
if [[ "$MODE" == "nova-lozinka-kopija" ]]; then nova_lozinka_kopija; exit 0; fi
if [[ "$MODE" == "nov-kljuc-upravljanja" ]]; then nov_kljuc_upravljanja; exit 0; fi
if [[ "$MODE" == "prelazak-zavrsi" ]]; then prelazak_zavrsi; exit 0; fi
PRELAZAK=""
if [[ "$MODE" == "prelazak" ]]; then PRELAZAK_DO=${2:-}; [[ -n $PRELAZAK_DO ]] || PRELAZAK_DO=9999; prelazak_priprema; PRELAZAK=1; MODE=sve; fi
[[ "$MODE" == "sve" ]] || die "nepoznata opcija: $MODE"

# ---------- provere pre bilo kakve izmene ----------
korak "Provere"
command -v curl >/dev/null && command -v openssl >/dev/null || { apt-get update -qq; apt-get install -y -qq curl ca-certificates openssl >/dev/null; }
proveri_paket
if ss -tln 2>/dev/null | grep -E ':(80|443)\s' | grep -qv caddy; then
  if ! systemctl is-active --quiet moba-caddy 2>/dev/null; then
    ss -tlnp | grep -E ':(80|443)\s' || true
    die "portove 80 ili 443 već drži drugi program (vidi iznad). Ugasi ga ili mi javi šta je."
  fi
fi
if ss -tln 2>/dev/null | grep -qE '127\.0\.0\.1:8080\s|0\.0\.0\.0:8080\s|\*:8080\s' && ! systemctl is-active --quiet moba-gateway 2>/dev/null; then
  die "port 8080 je zauzet drugim programom"
fi
MYIP="$(curl -4 -fsS --max-time 8 https://api.ipify.org 2>/dev/null || true)"
DNSIP="$(getent ahostsv4 "$DOMAIN" 2>/dev/null | awk 'NR==1{print $1}')"
WILDIP="$(getent ahostsv4 "provera-dns.$DOMAIN" 2>/dev/null | awk 'NR==1{print $1}')"
echo "Adresa servera:        ${MYIP:-nepoznata}"
echo "$DOMAIN pokazuje na:   ${DNSIP:-(nema zapisa)}"
echo "*.$DOMAIN pokazuje na: ${WILDIP:-(nema zapisa)}"
MAINIP="$(getent ahostsv4 "$MAIN" 2>/dev/null | awk 'NR==1{print $1}')"
echo "$MAIN pokazuje na:  ${MAINIP:-(nema zapisa)}"
if [[ -n $PRELAZAK ]]; then
  echo "Prelazak: DNS još pokazuje na stari server; prebacuje se na kraju, uz tvoju potvrdu."
elif [[ -n "$MYIP" && "$MAINIP" != "$MYIP" ]]; then
  die "$MAIN mora pokazivati direktno na $MYIP (A zapis @, siv oblak). Sredi DNS, pa ponovi."
fi
if [[ -z $PRELAZAK && -n "$MYIP" && ( "$DNSIP" != "$MYIP" || "$WILDIP" != "$MYIP" ) ]]; then
  echo
  echo "PAŽNJA: DNS ne pokazuje direktno na ovaj server. U Cloudflare-u oba A zapisa (@ i *)"
  echo "treba da imaju adresu $MYIP. Ako je uključen narandžasti oblak (proxy), adrese"
  echo "iznad su Cloudflare-ove i to je u redu: kapija od 0.10.12 radi i preko njega."
  read -r -p "Nastaviti svejedno? Sertifikat će raditi, ali sajt neće biti vidljiv dok se DNS ne promeni. [d/N] " a
  [[ "$a" == "d" || "$a" == "D" ]] || exit 1
fi

echo
read -r -p "E-mail za obaveštenja o sertifikatu [$EMAIL_DEFAULT]: " EMAIL
EMAIL="${EMAIL:-$EMAIL_DEFAULT}"
TOKEN_FILE=/etc/moba/cloudflare.env
if [[ -f "$TOKEN_FILE" ]]; then
  read -r -p "Cloudflare token je već sačuvan. Upisati novi? [d/N] " a
  [[ "$a" == "d" || "$a" == "D" ]] && rm -f "$TOKEN_FILE"
fi
if [[ ! -f "$TOKEN_FILE" ]]; then
  read -r -s -p "Cloudflare API token (ne prikazuje se dok kucaš ili lepiš): " CF_TOKEN; echo
  [[ ${#CF_TOKEN} -ge 20 ]] || die "token izgleda prekratko"
fi

# ---------- instalacija ----------
korak "Osnovni paketi"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq curl ca-certificates libcap2-bin >/dev/null

postavi_program
id -u moba >/dev/null 2>&1 || useradd --system --home /var/lib/moba --shell /usr/sbin/nologin moba
install -d -o moba -g moba -m 0700 /var/lib/moba
[[ -n $PRELAZAK ]] && vrati_podatke

korak "Caddy sa Cloudflare modulom"
if [[ -x /usr/local/bin/caddy ]] && proveri_caddy /usr/local/bin/caddy >/dev/null; then
  echo "caddy:   već je postavljena proverena verzija"
else
  preuzmi_caddy /usr/local/bin/caddy.novo || die "Caddy proverene verzije nije postavljen. Pokušaj ponovo za par minuta; ako se ponovi, javi mi poruku iznad."
  mv /usr/local/bin/caddy.novo /usr/local/bin/caddy
fi
printf '%s\n' "$CADDY_PIN" > /etc/moba/caddy.verzije; chmod 644 /etc/moba/caddy.verzije
/usr/local/bin/caddy version
mkdir -p /etc/moba; caddy_otisak
id -u caddy >/dev/null 2>&1 || useradd --system --home /var/lib/caddy --shell /usr/sbin/nologin caddy
install -d -o caddy -g caddy -m 0700 /var/lib/caddy
install -d -m 0755 /etc/moba
if [[ ! -f "$TOKEN_FILE" ]]; then
  ( umask 077; printf 'CF_API_TOKEN=%s\n' "$CF_TOKEN" > "$TOKEN_FILE" )
  unset CF_TOKEN
fi
chown root:caddy "$TOKEN_FILE"; chmod 0640 "$TOKEN_FILE"

postavi_sajt
zaboravi_prethodni_sajt

korak "Caddyfile"
[[ -f /etc/moba/Caddyfile ]] && cp -p /etc/moba/Caddyfile "/etc/moba/Caddyfile.staro-$(date +%Y%m%d-%H%M%S)"
caddyfile_dva "$EMAIL" > /etc/moba/Caddyfile
GL=$MAIN; echo "$MAIN" > /etc/moba/glavni-domen; chmod 644 /etc/moba/glavni-domen
set -a; . "$TOKEN_FILE"; set +a
/usr/local/bin/caddy validate --config /etc/moba/Caddyfile --adapter caddyfile >/dev/null 2>/tmp/moba-caddy-provera.txt \
  || { cat /tmp/moba-caddy-provera.txt; die "Caddyfile nije prošao proveru"; }
unset CF_API_TOKEN

korak "Servisi"
cat > /etc/systemd/system/moba-gateway.service <<UNIT
[Unit]
Description=Moba kapija
After=network-online.target
Wants=network-online.target

[Service]
User=moba
Group=moba
ExecStart=/usr/local/bin/moba gateway -listen 127.0.0.1:8080 -data /var/lib/moba -domain $DOMAIN -public https://$MAIN -trust-proxy -latest $VERSION
Restart=always
RestartSec=3
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=/var/lib/moba
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT
postavi_link_za_preuzimanje
cat > /etc/systemd/system/moba-caddy.service <<'UNIT'
[Unit]
Description=Caddy (HTTPS ispred Moba kapije i sajta)
After=network-online.target moba-gateway.service
Wants=network-online.target

[Service]
User=caddy
Group=caddy
EnvironmentFile=/etc/moba/cloudflare.env
Environment=XDG_DATA_HOME=/var/lib/caddy XDG_CONFIG_HOME=/var/lib/caddy
ExecStart=/usr/local/bin/caddy run --config /etc/moba/Caddyfile --adapter caddyfile
ExecReload=/usr/local/bin/caddy reload --config /etc/moba/Caddyfile --adapter caddyfile
Restart=always
RestartSec=3
AmbientCapabilities=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=full
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT
postavi_firewall
systemctl daemon-reload
systemctl enable moba-gateway moba-caddy >/dev/null 2>&1
systemctl restart moba-gateway
systemctl restart moba-caddy

postavi_kopiju

korak "Čekam sertifikat (do 2 minuta)"
OK=""
for _ in $(seq 1 24); do
  sleep 5
  if curl -fsS --max-time 6 --resolve "$MAIN:443:127.0.0.1" "https://$MAIN/_moba/api/catalog" >/dev/null 2>&1; then OK=1; break; fi
  printf "."
done
echo
systemctl is-active --quiet moba-gateway && echo "kapija:  radi" || echo "kapija:  NE RADI   (journalctl -u moba-gateway -n 30)"
systemctl is-active --quiet moba-caddy   && echo "caddy:   radi" || echo "caddy:   NE RADI   (journalctl -u moba-caddy -n 30)"
if [[ -n "$OK" ]]; then
  echo "HTTPS:   radi, sertifikat je izdat"
  echo
  echo "Gotovo. Otvori https://$MAIN/ (sajt) i https://$MAIN/_moba/admin (upravljanje). Sajtovi korisnika: https://ime.$DOMAIN/"
  /usr/local/bin/moba-provera --posle-instalacije >/dev/null 2>&1 || true
  kljuc_info
else
  echo "HTTPS:   još ne odgovara"
  echo
  echo "Sertifikat još nije stigao. Pogledaj šta Caddy kaže:"
  echo "   journalctl -u moba-caddy -n 40 --no-pager"
  echo "Najčešći uzroci su opisani u UPUTSTVO.md, odeljak „Ako nešto ne radi“."
fi
if [[ -n $PRELAZAK ]]; then
  if [[ -n "$OK" ]]; then prelazak_zavrsi
  else echo "Prelazak: HTTPS još ne radi na ovom serveru, pa se DNS ne prebacuje. Kad proradi:  sudo bash instaliraj.sh prelazak-zavrsi"; fi
fi
