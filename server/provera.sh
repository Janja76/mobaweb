#!/usr/bin/env bash
# Moba — provera servera jednom komandom:   sudo moba-provera
#
# 1) instalacija: servisi, HTTPS i sertifikati, DNS, firewall, SSH, rezervne
#    kopije, disk, sat, prava na fajlovima, greške u dnevniku
# 2) sve funkcije kapije i Mobe na privremenoj kapiji (moba selftest)
#
# Samo čita: ništa ne menja na pravoj kapiji, ne otvara naloge i ne šalje mejl.
# Opcije:  --brzo   samo instalacija (bez funkcionalnih testova)
#          -v       uz funkcionalne testove prikaži i dnevnik

set -uo pipefail
DOMAIN="mobaweb.rs"
DATA=/var/lib/moba
BIN=/usr/local/bin/moba
BRZO=0; VERB=""
for a in "$@"; do
  case "$a" in --brzo) BRZO=1 ;; -v) VERB="-v" ;; -h|--help) sed -n '2,10p' "$0"; exit 0 ;; esac
done
[[ $EUID -eq 0 ]] || { echo "Pokreni kao root:  sudo moba-provera"; exit 1; }
[[ -f /etc/moba/domen ]] && DOMAIN="$(cat /etc/moba/domen)"

OK=0; LOS=0; UPOZ=0
ok()   { echo "  ✓ $*"; OK=$((OK+1)); }
los()  { echo "  ✗ $*"; LOS=$((LOS+1)); }
upoz() { echo "  ! $*"; UPOZ=$((UPOZ+1)); }
deo()  { echo; echo "$*"; }

dana_do() { # days until a certificate expires: host, IPv4 address:port to connect to
  # prints "<days>" or "-1 <reason>". openssl first; if it cannot (e.g. it tries
  # IPv6 first and this server has no IPv6 route), curl over IPv4 to the same address.
  local end out
  out="$(echo | timeout 10 openssl s_client -4 -servername "$1" -connect "$2" 2>&1)"
  end="$(openssl x509 -noout -enddate 2>/dev/null <<<"$out" | cut -d= -f2)"
  if [[ -z "$end" ]]; then
    end="$(curl -4 -sv --max-time 10 -o /dev/null --connect-to "$1:443:$2" "https://$1/" 2>&1 | sed -n 's/^\*  *expire date: //p' | head -1)"
  fi
  if [[ -z "$end" ]]; then
    echo "-1 $(grep -m1 -iE 'errno|error|refused|timed out|unable|no route' <<<"$out" | sed -E 's/.*:([^:]+):\.\.\/.*/\1/' | tr -s ' ' | cut -c1-100)"
    return
  fi
  echo $(( ( $(date -d "$end" +%s) - $(date +%s) ) / 86400 ))
}

echo "Provera Moba servera ($DOMAIN) — $(date '+%d.%m.%Y. %H:%M')"

deo "Program i servisi"
if [[ -x $BIN ]]; then ok "program: $($BIN help 2>/dev/null | head -1)"; else los "nema $BIN"; fi
for s in moba-gateway moba-caddy moba-kopija.timer; do
  if systemctl is-active --quiet "$s" 2>/dev/null; then ok "$s radi"; else los "$s ne radi  (journalctl -u ${s%.timer} -n 30)"; fi
  systemctl is-enabled --quiet "$s" 2>/dev/null || upoz "$s se ne pokreće sam posle restarta"
done
R=$(systemctl show moba-gateway -p NRestarts --value 2>/dev/null || echo 0)
[[ "${R:-0}" -gt 3 ]] && upoz "kapija se restartovala $R puta od pokretanja servisa" || ok "kapija stabilna (restartovanja: ${R:-0})"
if [[ -f /etc/moba/Caddyfile ]]; then
  runuser -u caddy -- test -r /etc/moba/Caddyfile 2>/dev/null && ok "Caddy može da pročita svoje podešavanje" \
    || los "korisnik caddy ne može da pročita /etc/moba/Caddyfile (sledeći restart Caddy-ja bi ugasio sajt): sudo chmod 755 /etc/moba"
fi
if curl -fsS --max-time 5 -o /dev/null http://127.0.0.1:8080/_moba/api/public 2>/dev/null; then ok "kapija odgovara lokalno (127.0.0.1:8080)"; else los "kapija ne odgovara na 127.0.0.1:8080"; fi
if command -v ss >/dev/null && ss -tln | grep -qE '0\.0\.0\.0:8080\s|\*:8080\s|\[::\]:8080\s'; then los "kapija je dostupna spolja na portu 8080 (treba samo 127.0.0.1)"; else ok "port 8080 nije otvoren ka internetu"; fi

deo "HTTPS i sertifikati"
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$DOMAIN/")
[[ "$c" == 200 ]] && ok "https://$DOMAIN/ radi" || los "https://$DOMAIN/ vraća $c"
c=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 10 "http://$DOMAIN/")
[[ "$c" == 30[18]\ https://* ]] && ok "http:// preusmerava na https://" || los "http:// ne preusmerava na https:// ($c)"
# the certificate Caddy itself holds (what Cloudflare or the visitor gets from this server)
for h in "$DOMAIN" "provera-$(date +%s).$DOMAIN"; do
  read -r d zasto <<<"$(dana_do "$h" 127.0.0.1:443)"
  label="$h"; [[ "$h" == provera-* ]] && label="poddomene (*.$DOMAIN)"
  if (( d < 0 )); then los "Caddy nema sertifikat za $label${zasto:+ ($zasto)}"
  elif (( d < 14 )); then los "sertifikat za $label na serveru ističe za $d dana (Caddy treba sam da ga obnovi)"
  else ok "sertifikat za $label na serveru važi još $d dana"; fi
done
HD=$(curl -sI --max-time 10 "https://$DOMAIN/")
grep -qi '^strict-transport-security:' <<<"$HD" && ok "HSTS uključen" || upoz "nema zaglavlja Strict-Transport-Security"
if grep -q 'sajt u izradi (instaliraj.sh' /etc/moba/Caddyfile 2>/dev/null; then
  if curl -s --max-time 10 "https://$DOMAIN/" | grep -q 'Sajt je u pripremi'; then ok "sajt je u izradi: drugi vide „Uskoro“, ti pravi sajt (link: sudo bash instaliraj.sh u-izradi)"
  else los "sajt bi trebalo da je u izradi, ali https://$DOMAIN/ ne pokazuje „Uskoro“"; fi
else
  ok "sajt https://$DOMAIN/ je javan"
fi
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://nepostoji-provera-$RANDOM.$DOMAIN/")
[[ "$c" == 404 ]] && ok "nepostojeći poddomen daje 404" || los "nepostojeći poddomen vraća $c (treba 404)"
AH=$(curl -sI --max-time 10 "https://$DOMAIN/_moba/admin")
if grep -q ' 200' <<<"$(head -1 <<<"$AH")"; then
  grep -qi '^x-frame-options: *deny' <<<"$AH" && grep -qi '^cache-control: *no-store' <<<"$AH" \
    && ok "stranica za upravljanje radi, sa zaštitnim zaglavljima" || upoz "stranici za upravljanje nedostaju zaštitna zaglavlja"
else los "stranica za upravljanje ne odgovara"; fi
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$DOMAIN/_moba/admin/state")
[[ "$c" == 401 ]] && ok "podaci upravljanja traže prijavu" || los "/_moba/admin/state bez prijave vraća $c (treba 401)"
curl -fsS --max-time 10 "https://$DOMAIN/_moba/api/public" 2>/dev/null | grep -q '{' && ok "javni API radi" || los "javni API (/_moba/api/public) ne radi"

DL=$(grep -oE -- '-download [^ ]+' /etc/systemd/system/moba-gateway.service 2>/dev/null | cut -d' ' -f2)
if [[ -n "$DL" ]]; then
  c=$(curl -s -o /dev/null -w '%{http_code}' -I --max-time 10 "$DL" 2>/dev/null)
  [[ "$c" == 200 ]] && ok "nova Moba za korisnike se preuzima (link u panelu starijih verzija)" || los "link za preuzimanje nove Mobe vraća $c: $DL"
else upoz "kapija ne nudi link za preuzimanje nove Mobe (u paketu nema preuzimanje/Moba.exe)"; fi

deo "DNS"
MOJ=$(hostname -I 2>/dev/null)
CFN=0
CFIP=
for h in "$DOMAIN" "www.$DOMAIN" "bilo-sta-$RANDOM.$DOMAIN"; do
  ip=$(getent ahostsv4 "$h" | awk 'NR==1{print $1}')
  if [[ -z "$ip" ]]; then los "$h se ne razrešava"
  elif grep -qw "$ip" <<<"$MOJ"; then ok "$h → $ip (ovaj server)"
  elif $BIN cloudflare-ip "$ip" 2>/dev/null; then ok "$h → $ip (Cloudflare, narandžasti oblak)"; CFN=$((CFN+1)); [[ "$h" == "$DOMAIN" ]] && CFIP=$ip
  else upoz "$h → $ip, a adrese servera su: $MOJ"; fi
done
# sopstveni domeni korisnika: domeni.<domen> mora direktno na server (sivi oblak)
dip=$(getent ahostsv4 "domeni.$DOMAIN" | awk 'NR==1{print $1}')
if [[ -z "$dip" ]]; then upoz "domeni.$DOMAIN nema A zapis (potreban za sopstvene domene korisnika; sivi oblak)"
elif grep -qw "$dip" <<<"$MOJ"; then ok "domeni.$DOMAIN → $dip (direktno na server, za sopstvene domene)"
elif $BIN cloudflare-ip "$dip" 2>/dev/null; then los "domeni.$DOMAIN ide preko Cloudflare-a; za sopstvene domene mora „DNS only“ (sivi oblak)"
else upoz "domeni.$DOMAIN → $dip, a adrese servera su: $MOJ"; fi
grep -q on_demand_tls /etc/moba/Caddyfile 2>/dev/null && ok "Caddy pravi sertifikate za sopstvene domene (na zahtev, uz dozvolu kapije)" || upoz "Caddy još nije podešen za sopstvene domene (sudo bash instaliraj.sh caddy)"
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "http://127.0.0.1:8080/_moba/api/domain-ok?domain=nepovezan-$RANDOM.test" 2>/dev/null)
[[ "$c" == 404 ]] && ok "kapija odbija sertifikat za nepovezan domen" || los "kapija za nepovezan domen vraća $c (treba 404)"
if (( CFN > 0 )); then
  # through Cloudflare the gateway must see the visitors' real addresses (limits per address)
  if $BIN help 2>/dev/null | grep -q selftest && $BIN cloudflare-ip 104.16.0.1 2>/dev/null; then
    ok "kapija prepoznaje Cloudflare i koristi stvarne adrese posetilaca"
  else los "kapija ne prepoznaje Cloudflare: ograničenja po adresi važe za Cloudflare servere, ne za posetioce (nadogradi kapiju)"; fi
  read -r d zasto <<<"$(dana_do "$DOMAIN" "${CFIP:-$DOMAIN}:443")"
  if (( d >= 14 )); then ok "Cloudflare sertifikat za posetioce važi još $d dana"
  elif (( d >= 0 )); then upoz "Cloudflare sertifikat za posetioce ističe za $d dana (Cloudflare ga obnavlja sam)"
  else upoz "ne mogu da pročitam Cloudflare sertifikat (ne utiče na rad)${zasto:+: $zasto}"; fi
fi

deo "Zaštita servera"
if command -v ufw >/dev/null && ufw status | grep -q "Status: active"; then
  ok "firewall (ufw) uključen"
  EXTRA=$(ufw status | awk 'NR>4 && $2 ~ /ALLOW/ {print $1}' | grep -vE '^(22|80|443)(/tcp|/udp)?$|^(OpenSSH|WWW Full|Nginx Full)$' | sort -u | tr '\n' ' ')
  [[ -n "$EXTRA" ]] && upoz "otvoreni i drugi portovi: $EXTRA" || ok "otvoreni samo 22, 80 i 443"
else los "firewall (ufw) nije uključen"; fi
SSHD=$(sshd -T 2>/dev/null)
grep -qi '^passwordauthentication no' <<<"$SSHD" && ok "SSH: prijava lozinkom isključena" || upoz "SSH: prijava lozinkom je dozvoljena"
grep -qiE '^permitrootlogin (no|prohibit-password|without-password)' <<<"$SSHD" && ok "SSH: root bez lozinke" || upoz "SSH: root može lozinkom"
if timedatectl show -p NTPSynchronized --value 2>/dev/null | grep -q yes; then ok "sat je usklađen (NTP)"; else upoz "sat nije usklađen; potpisani zahtevi traže tačno vreme"; fi
U=$(apt-get -s upgrade 2>/dev/null | grep -c '^Inst .*security' || true)
[[ "$U" -gt 0 ]] && upoz "$U bezbednosnih ispravki čeka (apt upgrade)" || ok "nema bezbednosnih ispravki na čekanju"

deo "Podaci i rezervne kopije"
[[ -d $DATA ]] && [[ "$(stat -c %U $DATA)" == moba ]] && ok "$DATA pripada korisniku moba" || los "$DATA ne postoji ili ne pripada korisniku moba"
for f in admin.key admin-2fa.json notify.json; do
  [[ -f $DATA/$f ]] || continue
  p=$(stat -c %a "$DATA/$f"); [[ "$p" == 600 ]] && ok "$f dostupan samo kapiji ($p)" || los "$f ima prava $p (treba 600)"
done
[[ -f $DATA/admin-2fa.json ]] && grep -q '"enabled": *true' $DATA/admin-2fa.json && ok "dvostepena prijava uključena" || upoz "dvostepena prijava za upravljanje nije uključena"
[[ -s /etc/moba/kopija.lozinka && "$(stat -c %a /etc/moba/kopija.lozinka)" == 600 ]] && ok "lozinka za kopije postoji (600)" || los "nema /etc/moba/kopija.lozinka ili su prava pogrešna"
L=$(ls -1t /var/backups/moba/moba-kapija-*.tar.gz.enc 2>/dev/null | head -1)
if [[ -z "$L" ]]; then los "nema šifrovane noćne kopije u /var/backups/moba"
else
  h=$(( ( $(date +%s) - $(stat -c %Y "$L") ) / 3600 ))
  (( h <= 26 )) && ok "poslednja noćna kopija pre $h h ($(du -h "$L" | cut -f1))" || los "poslednja noćna kopija je stara $h h"
  if openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -md sha256 -pass file:/etc/moba/kopija.lozinka -in "$L" 2>/dev/null | tar -tz >/dev/null 2>&1; then
    ok "poslednja kopija se otvara lozinkom i ispravna je"
  else los "poslednja kopija se ne otvara (lozinka ili oštećen fajl)"; fi
fi
ls /var/backups/moba/moba-kapija-*.tar.gz >/dev/null 2>&1 && upoz "ima starih nešifrovanih kopija (.tar.gz) u /var/backups/moba"
if [[ -f /etc/moba/r2.env ]]; then
  ST=$DATA/backup-status.json
  if [[ -f $ST ]] && grep -q '"remote_ok": *true' $ST; then ok "kopija u oblaku (R2): poslednja uspela"; else los "kopija u oblaku (R2) nije uspela ili nema podataka"; fi
else upoz "kopija u oblaku nije podešena (sudo bash instaliraj.sh kopija-r2)"; fi

deo "Disk i dnevnik"
P=$(df --output=pcent / | tail -1 | tr -dc 0-9)
(( P < 85 )) && ok "disk zauzet $P%" || los "disk zauzet $P%"
[[ -d $DATA ]] && ok "podaci kapije: $(du -sh $DATA 2>/dev/null | cut -f1), kopije: $(du -sh /var/backups/moba 2>/dev/null | cut -f1)"
E=$(journalctl -u moba-gateway --since "24 hours ago" --no-pager 2>/dev/null | grep -ciE 'panic|fatal|pad ' || true)
[[ "$E" -gt 0 ]] && los "$E padova u dnevniku kapije za 24 h (journalctl -u moba-gateway --since -24h)" || ok "nema padova u dnevniku za 24 h"
W=$(journalctl -u moba-gateway --since "24 hours ago" --no-pager 2>/dev/null | grep -c 'UPOZORENJE' || true)
[[ "$W" -gt 0 ]] && upoz "$W upozorenja u dnevniku za 24 h (npr. izmenjene kopije kod komšija)" || ok "nema upozorenja u dnevniku za 24 h"

if (( BRZO == 0 )); then
  deo "Funkcije kapije i Mobe (privremena kapija na ovom serveru)"
  T=$(mktemp -d /tmp/moba-provera.XXXXXX); chown nobody "$T" 2>/dev/null
  if (cd "$T" && TMPDIR="$T" runuser -u nobody -- $BIN selftest $VERB) | sed 's/^/  /'; then
    ok "sve funkcije rade"
  else los "neke funkcije ne rade (spisak iznad)"; fi
  rm -rf "$T"
fi

echo
echo "Ukupno: u redu $OK, upozorenja $UPOZ, problema $LOS"
(( LOS == 0 )) && exit 0 || exit 1
