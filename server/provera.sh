#!/usr/bin/env bash
# shellcheck disable=SC1111  # „…“ su srpski navodnici u porukama, ne navodnici ljuske
# Moba — provera servera jednom komandom:   sudo moba-provera
#
# 1) instalacija: servisi, HTTPS i sertifikati, DNS, firewall, SSH, rezervne
#    kopije, disk, sat, prava na fajlovima, greške u dnevniku
# 2) sve funkcije kapije i Mobe na privremenoj kapiji (moba selftest)
#
# Samo čita: ništa ne menja na pravoj kapiji, ne otvara naloge i ne šalje mejl.
# 3) bezbednost servera: otisak Moba.exe i programa kapije, ključevi za SSH,
#    korisnici, sudo, cron, portovi, prijave (nove SSH adrese, konzola), restart
#
# Opcije:  --brzo      samo instalacija (bez funkcionalnih testova)
#          -v          uz funkcionalne testove prikaži i dnevnik
#          --prihvati  samo bezbednost: prikaži promene i prihvati trenutno stanje kao ispravno

set -uo pipefail
DOMAIN="mobaweb.rs"
DATA=/var/lib/moba
BIN=/usr/local/bin/moba
BRZO=0; VERB=""
AKCIJA=""
for a in "$@"; do
  case "$a" in --brzo) BRZO=1 ;; -v) VERB="-v" ;; --prihvati) AKCIJA=prihvati ;; --posle-instalacije) AKCIJA=posle-instalacije ;; -h|--help) sed -n '2,15p' "$0"; exit 0 ;; esac
done
[[ $EUID -eq 0 ]] || { echo "Pokreni kao root:  sudo moba-provera"; exit 1; }
[[ -f /etc/moba/domen ]] && DOMAIN="$(cat /etc/moba/domen)"
# dva domena (0.11.0): GLAVNI = domen kapije i sajta o Mobi, DOMAIN = sajtovi korisnika
GLAVNI=$DOMAIN
[[ -s /etc/moba/glavni-domen ]] && GLAVNI="$(cat /etc/moba/glavni-domen)"

OK=0; LOS=0; UPOZ=0
ok()   { echo "  ✓ $*"; OK=$((OK+1)); }
los()  { echo "  ✗ $*"; LOS=$((LOS+1)); }
upoz() { echo "  ! $*"; UPOZ=$((UPOZ+1)); }
deo()  { echo; echo "$*"; }

# ---------- Bezbednost servera ----------
# Snimak stanja (ključevi, korisnici, sudo, cron, portovi, SSH adrese, pokretanje)
# poredi se sa stanjem zapisanim pri prvoj proveri ili poslednjem
# „sudo moba-provera --prihvati“. Promena ostaje upozorenje dok je ne prihvatiš.
SP=${SP:-/var/lib/moba-provera}
WWW=${WWW:-/var/www/mobaweb}
ETC=${ETC:-/etc/moba}
snimak() { # piše trenutno stanje u folder $1, jedan fajl po celini
  local o=$1 f u h
  mkdir -p "$o"
  # ključevi za SSH: korisnik i otisak svakog ključa
  : > "$o/kljucevi"
  while IFS=: read -r u _ _ _ _ h _; do
    for f in "$h/.ssh/authorized_keys" "$h/.ssh/authorized_keys2"; do
      [[ -s "$f" ]] || continue
      grep -vE '^\s*(#|$)' "$f" | while IFS= read -r line; do
        printf '%s\n' "$line" > "$o/.k"
        echo "$u $(ssh-keygen -lf "$o/.k" 2>/dev/null | awk '{$1=""; print substr($0,2)}' || echo nečitljiv-ključ)"
      done >> "$o/kljucevi"
    done
  done < <(getent passwd)
  rm -f "$o/.k"; sort -u -o "$o/kljucevi" "$o/kljucevi"
  # korisnici koji mogu da se prijave (uid 0 ili od 1000, sa pravom ljuskom)
  getent passwd | awk -F: '($3==0 || $3>=1000) && $3!=65534 && $7 !~ /(nologin|false|sync)$/ {print $1" uid="$3" "$7}' | sort > "$o/korisnici"
  # ko ima sudo: članovi grupa sudo/admin/wheel i fajlovi sudoers
  { for g in sudo admin wheel; do getent group $g | awk -F: -v g=$g '{print "grupa "g": "$4}'; done
    sha256sum /etc/sudoers /etc/sudoers.d/* 2>/dev/null | awk '{print "fajl "$2" "substr($1,1,16)}'; } | sort > "$o/sudo"
  # cron i systemd tajmeri
  { sha256sum /etc/crontab /etc/cron.d/* /etc/cron.hourly/* /etc/cron.daily/* /etc/cron.weekly/* /etc/cron.monthly/* /var/spool/cron/crontabs/* 2>/dev/null | awk '{print $2" "substr($1,1,16)}'
    systemctl list-unit-files --type=timer --no-legend 2>/dev/null | awk '$2!="disabled" && $2!="masked" {print "tajmer "$1}'; } | sort -u > "$o/cron"
  # programi koji slušaju na portovima: program, adresa i port
  ss -Hltnup 2>/dev/null | awk '{a=$5; p=$NF; sub(/.*\(\("/,"",p); sub(/".*/,"",p); n=split(a,x,":"); port=x[n]; host=substr(a,1,length(a)-length(port)-1); print p" "host":"port" "($1=="udp"?"udp":"tcp")}' | sort -u > "$o/portovi"
  # SSH prijave (adrese) i prijave preko konzole (tty, npr. VNC kod Contaba):
  # iz dnevnika sistema (60 dana); ako ga nema, iz „last“
  local J; J="$(journalctl -q --no-pager -o short-iso --since "60 days ago" 2>/dev/null)"
  if [[ -n "$J" ]]; then
    sed -nE 's/^[^ ]+ .*sshd\[[0-9]+\]: Accepted [a-z-]+ for ([^ ]+) from ([^ ]+) .*/\2 \1/p' <<<"$J" | sort -u > "$o/ssh-adrese"
    # 0.39.2: kada je bila prva prijava sa svake adrese (za poruku o novoj adresi; ne poredi se)
    sed -nE 's/^([^ ]+) .*sshd\[[0-9]+\]: Accepted [a-z-]+ for ([^ ]+) from ([^ ]+) .*/\3 \2 \1/p' <<<"$J" | awk '!v[$1" "$2]++ {print $1" "$2" "$3}' > "$o/ssh-prvi"
    sed -nE 's/^([^ ]+) .*login\[[0-9]+\]: ROOT LOGIN ON ([^ ]+).*/\1 root \2/p; s/^([^ ]+) .*login\[[0-9]+\]: LOGIN ON ([^ ]+) BY ([^ ]+).*/\1 \3 \2/p' <<<"$J" | sort -u > "$o/konzola"
  else
    last -iw 2>/dev/null | awk '$2 ~ /^pts/ && $3 ~ /[0-9]+\.[0-9]+|:/ {print $3" "$1}' | sort -u > "$o/ssh-adrese"
    last -Fw 2>/dev/null | awk '$2 ~ /^(tty[0-9]+|ttyS[0-9]+|console)$/ {print $5"."$4"."$7"-"$6" "$1" "$2}' | sort -u > "$o/konzola"
  fi
  # kada je server poslednji put pokrenut
  uptime -s 2>/dev/null > "$o/pokrenut"
}
razlika() { # $1 celina, $2 staro, $3 novo → ispis novih i nestalih redova
  comm -13 "$2" "$3" | sed "s/^/      + /"
  comm -23 "$2" "$3" | sed "s/^/      − /"
}
bezbednost() {
  local AK=${1:-}   # "prihvati" ili "posle-instalacije"
  deo "Bezbednost servera"
  install -d -m 0700 "$SP"
  local N; N=$(mktemp -d /tmp/moba-bezbednost.XXXXXX)
  snimak "$N"
  # 1) programi koje ljudi preuzimaju i koje kapija pokreće: otisak iz paketa (zapisan pri instalaciji)
  if [[ -s $ETC/preuzimanje.sha256 ]]; then
    local bad=0 f
    while read -r h f; do
      if [[ ! -f "$WWW/$f" ]]; then los "Moba.exe za preuzimanje ne postoji: $WWW/$f"; bad=1
      elif [[ "$(sha256sum "$WWW/$f" | cut -d' ' -f1)" != "$h" ]]; then los "Moba.exe za preuzimanje JE IZMENJEN (otisak se ne slaže sa paketom): $WWW/$f — vrati ispravan iz paketa: sudo bash instaliraj.sh sajt"; bad=1; fi
    done < $ETC/preuzimanje.sha256
    # u tajnom folderu za preuzimanje smeju da budu samo Moba.exe i MobaSetup.exe iz paketa (preuzmi/index.html je stranica sajta)
    local extra; extra=$(find "$WWW/preuzmi" -mindepth 2 -type f 2>/dev/null | sed "s#^$WWW/##" | grep -vxF -f <(awk '{print $2}' $ETC/preuzimanje.sha256) || true)
    [[ -n "$extra" ]] && { los "u tajnom folderu za preuzimanje ima i fajlova koje instalacija nije postavila: $(echo $extra)"; bad=1; }
    (( bad == 0 )) && ok "Moba.exe za preuzimanje je isti kao u paketu (sha256)"
    # 0.26.0: automatska nadogradnja traži potpis izdavača (Moba.exe potpisi-izdanje mobaweb-server.zip, na računaru izdavača)
    if [[ -f "$WWW/preuzmi/izdanje.json" ]]; then
      if [[ -f "$WWW/preuzmi/izdanje.json.sig" ]]; then ok "izdanje je potpisano: Moba korisnika se nadograđuje sama"
      else upoz "izdanje nije potpisano: Moba korisnika se ne nadograđuje sama (na svom računaru: Moba.exe potpisi-izdanje mobaweb-server.zip, pa paket ponovo na server)"; fi
    fi
  else upoz "nema zapisanog otiska za Moba.exe (zapisuje ga instalacija od 0.10.33: sudo bash instaliraj.sh nadogradnja)"; fi
  # ceo sajt: svaki fajl kao pri instalaciji
  if [[ -s $ETC/sajt.sha256 ]]; then
    local izm nov
    izm=$(cd "$WWW" && sha256sum -c --quiet $ETC/sajt.sha256 2>/dev/null | sed -E 's#^\./##; s#: FAILED open or read$# (nestao)#; s#: FAILED$# (izmenjen)#' | head -20)
    nov=$(cd "$WWW" && find . -type f | sort | grep -vxF -f <(awk '{print $2}' $ETC/sajt.sha256) | sed 's#^\./##' | head -20)
    if [[ -z "$izm$nov" ]]; then ok "sajt $GLAVNI: svi fajlovi su kao pri instalaciji (fajlova: $(wc -l < $ETC/sajt.sha256))"
    else
      los "sajt $GLAVNI SE RAZLIKUJE od instaliranog paketa — vrati ga iz paketa: sudo bash instaliraj.sh sajt"
      [[ -n "$izm" ]] && sed 's/^/      ≠ /' <<<"$izm"
      [[ -n "$nov" ]] && sed 's/^/      + /; s/$/ (dodat)/' <<<"$nov"
    fi
  else upoz "nema zapisanih otisaka fajlova sajta (zapisuje ih instalacija: sudo bash instaliraj.sh nadogradnja)"; fi
  if [[ -s $ETC/program.sha256 ]]; then
    [[ "$(sha256sum ${BIN:-/usr/local/bin/moba} | cut -d' ' -f1)" == "$(cat $ETC/program.sha256)" ]] && ok "program kapije je isti kao u paketu (sha256)" || los "program kapije /usr/local/bin/moba JE IZMENJEN posle instalacije — vrati ispravan iz paketa: sudo bash instaliraj.sh program"
  fi
  # 2) poređenje sa zapisanim stanjem
  if [[ ! -f $SP/stanje/pokrenut ]]; then
    rm -rf "$SP/stanje"; cp -r "$N" "$SP/stanje"; date '+%F %T' > "$SP/zapisano"
    ok "zapisano početno stanje servera; sledeće provere ga porede sa njim"
    echo "      Pregledaj da li je sve ovo tvoje (ako nije, javi odmah):"
    sed 's/^/      ključ: /' "$N/kljucevi"
    echo "      korisnici: $(cut -d' ' -f1 "$N/korisnici" | tr '\n' ' ')"
    echo "      SSH prijave za 60 dana sa adresa: $(cut -d' ' -f1 "$N/ssh-adrese" | sort -u | tr '\n' ' ')"
    [[ -s "$N/konzola" ]] && sed 's/^/      prijava preko konzole: /' "$N/konzola"
    rm -rf "$N"; return
  fi
  local S=$SP/stanje izmena=0 c
  # 0.39.2: „30. 11. 2026. u 13:47“ (kada je stanje poslednji put zapisano ili prihvaćeno)
  zapisano_kad() { local z; z=$(cat $SP/zapisano 2>/dev/null); date -d "$z" '+%-d. %-m. %Y. u %H:%M' 2>/dev/null || echo "$z"; }
  if [[ "$AK" == "posle-instalacije" ]]; then # samo Mobine stavke (cron/tajmeri moba*, portovi moba/caddy)
    { grep -v moba "$S/cron"; grep moba "$N/cron"; } | sort -u > "$S/cron.n" && mv "$S/cron.n" "$S/cron"
    { grep -vE '^(moba|caddy) ' "$S/portovi"; grep -E '^(moba|caddy) ' "$N/portovi"; } | sort -u > "$S/portovi.n" && mv "$S/portovi.n" "$S/portovi"
    rm -rf "$N"; return
  fi
  declare -A IME=([kljucevi]="ključevi za SSH prijavu" [korisnici]="korisnici koji mogu da se prijave" [sudo]="ko ima sudo" [cron]="cron i tajmeri" [portovi]="programi koji slušaju na portovima" [ssh-adrese]="SSH prijave sa novih adresa" [konzola]="prijave preko konzole (VNC/tty)")
  declare -A NIVO=([kljucevi]=los [korisnici]=los [sudo]=los [cron]=upoz [portovi]=upoz [ssh-adrese]=upoz [konzola]=upoz)
  for c in kljucevi korisnici sudo cron portovi ssh-adrese konzola; do
    touch "$S/$c"
    local d
    if [[ $c == ssh-adrese ]]; then # 0.39.2: uz novu adresu i vreme prve prijave sa nje
      d=$(comm -13 "$S/$c" "$N/$c" | while read -r ip ko; do
        t=$(awk -v a="$ip" -v k="$ko" '$1==a && $2==k {print $3; exit}' "$N/ssh-prvi" 2>/dev/null)
        [[ -n "$t" ]] && t=" (prva prijava: $(date -d "$t" '+%-d. %-m. %Y. u %H:%M' 2>/dev/null || echo "$t"))"
        echo "      + $ip $ko$t"; done)
    elif [[ $c == konzola ]]; then d=$(comm -13 "$S/$c" "$N/$c" | sed "s/^/      + /") # novo je važno; stare prijave ispadaju iz dnevnika
    else d=$(razlika "$c" "$S/$c" "$N/$c"); fi
    if [[ -z "$d" ]]; then ok "${IME[$c]}: bez promene"
    else ${NIVO[$c]} "${IME[$c]}: PROMENA u odnosu na stanje prihvaćeno $(zapisano_kad)"; echo "$d"; izmena=1; fi
  done
  # javno slušaju samo sshd, caddy i moba
  local jav; jav=$(awk '$2 !~ /^(127\.|\[::1\]|::1|localhost|\[?fe80)/ && $1 !~ /^(sshd|caddy|moba|systemd-resolve|chronyd|dhclient|systemd-network|ntpd)$/ {print $1" "$2}' "$N/portovi" | sort -u | tr '\n' ';')
  [[ -n "$jav" ]] && upoz "spolja dostupni i drugi programi: $jav"
  if [[ "$(cat "$S/pokrenut")" != "$(cat "$N/pokrenut")" ]]; then upoz "server je ponovo pokretan: $(cat "$N/pokrenut") (zapisano: $(cat "$S/pokrenut"))"; izmena=1
  else ok "server nije ponovo pokretan od $(cat "$N/pokrenut")"; fi
  if [[ "$AK" == "prihvati" ]]; then
    for c in kljucevi korisnici sudo cron portovi pokrenut; do cp "$N/$c" "$S/$c"; done
    sort -u "$S/ssh-adrese" "$N/ssh-adrese" -o "$S/ssh-adrese"; sort -u "$S/konzola" "$N/konzola" -o "$S/konzola"
    date '+%F %T' > "$SP/zapisano"
    echo; echo "  Trenutno stanje je prihvaćeno kao ispravno (od $(cat $SP/zapisano))."
  elif (( izmena )); then
    echo "      Ako su sve promene iznad tvoje (npr. novi ključ, restart koji si ti uradio): sudo moba-provera --prihvati"
  fi
  rm -rf "$N"
}

if [[ -n "$AKCIJA" ]]; then
  [[ "$AKCIJA" == prihvati ]] && echo "Bezbednost Moba servera ($DOMAIN) — $(date '+%d.%m.%Y. %H:%M')"
  bezbednost "$AKCIJA"
  [[ "$AKCIJA" == prihvati ]] && { echo; echo "Ukupno: u redu $OK, upozorenja $UPOZ, problema $LOS"; }
  exit 0
fi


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

echo "Provera Moba servera ($GLAVNI$([[ $GLAVNI != "$DOMAIN" ]] && echo ", sajtovi *.$DOMAIN")) — $(date '+%d.%m.%Y. %H:%M')"

deo "Program i servisi"
if [[ -x $BIN ]]; then ok "program: $($BIN help 2>/dev/null | head -1)"; else los "nema $BIN"; fi
for s in moba-gateway moba-caddy moba-kopija.timer; do
  if systemctl is-active --quiet "$s" 2>/dev/null; then ok "$s radi"; else los "$s ne radi  (journalctl -u ${s%.timer} -n 30)"; fi
  systemctl is-enabled --quiet "$s" 2>/dev/null || upoz "$s se ne pokreće sam posle restarta"
done
if systemctl is-active --quiet moba-nadzor.timer 2>/dev/null; then ok "dnevni nadzor (moba-nadzor) uključen"; else upoz "dnevni nadzor nije uključen (sudo bash instaliraj.sh nadogradnja)"; fi
if $BIN gateway-notify -check -data "$DATA" >/dev/null 2>&1; then ok "nadzor i kapija javljaju mejlom (Upravljanje kapijom → Obaveštenja mejlom)"
else upoz "nadzor nema kome da javi: u Upravljanju kapijom uključi Obaveštenja mejlom"; fi
if [[ -s /etc/moba/caddy.verzije && -x /usr/local/bin/caddy ]]; then
  BI=$(/usr/local/bin/caddy build-info 2>/dev/null); CPIN=1
  for m in $(awk 'NF{print $1}' /etc/moba/caddy.verzije | sort -u); do
    awk -v m="$m" -F'\t' 'NR==FNR { if ($0 ~ /./) { split($0, a, " "); if (a[1]==m) ok[a[2]" "a[3]]=1 }; next }
                          $1=="dep" && $2==m && (($3" "$4) in ok) {f=1} END {exit !f}' /etc/moba/caddy.verzije - <<<"$BI" || CPIN=0
  done
  grep -q '^=>' <<<"$BI" && CPIN=0
  (( CPIN )) && ok "Caddy je proverena verzija ($(/usr/local/bin/caddy version 2>/dev/null | cut -d' ' -f1))" \
    || upoz "Caddy nije proverena verzija ($(/usr/local/bin/caddy version 2>/dev/null | cut -d' ' -f1)); zameni ga:  sudo bash instaliraj.sh caddy-program"
fi
if [[ -f /etc/moba/paket.pub && -x /usr/local/bin/moba-paket ]]; then ok "nadogradnje primaju samo potpisane pakete (ključ $(/usr/local/bin/moba-paket otisak))"
else upoz "server još nema ključ za potpis paketa (postaviće ga sledeća nadogradnja)"; fi
R=$(systemctl show moba-gateway -p NRestarts --value 2>/dev/null || echo 0)
[[ "${R:-0}" -gt 3 ]] && upoz "kapija se restartovala $R puta od pokretanja servisa" || ok "kapija stabilna (restartovanja: ${R:-0})"
if [[ -f /etc/moba/Caddyfile ]]; then
  runuser -u caddy -- test -r /etc/moba/Caddyfile 2>/dev/null && ok "Caddy može da pročita svoje podešavanje" \
    || los "korisnik caddy ne može da pročita /etc/moba/Caddyfile (sledeći restart Caddy-ja bi ugasio sajt): sudo chmod 755 /etc/moba"
fi
if curl -fsS --max-time 5 -o /dev/null http://127.0.0.1:8080/_moba/api/public 2>/dev/null; then ok "kapija odgovara lokalno (127.0.0.1:8080)"; else los "kapija ne odgovara na 127.0.0.1:8080"; fi
if command -v ss >/dev/null && ss -tln | grep -qE '0\.0\.0\.0:8080\s|\*:8080\s|\[::\]:8080\s'; then los "kapija je dostupna spolja na portu 8080 (treba samo 127.0.0.1)"; else ok "port 8080 nije otvoren ka internetu"; fi

deo "HTTPS i sertifikati"
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$GLAVNI/")
[[ "$c" == 200 ]] && ok "https://$GLAVNI/ radi" || los "https://$GLAVNI/ vraća $c"
c=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 10 "http://$GLAVNI/")
[[ "$c" == 30[18]\ https://* ]] && ok "http:// preusmerava na https://" || los "http:// ne preusmerava na https:// ($c)"
# the certificate Caddy itself holds (what Cloudflare or the visitor gets from this server)
for h in $(printf "%s\n" "$GLAVNI" "$DOMAIN" | sort -u) "provera-$(date +%s).$DOMAIN"; do
  read -r d zasto <<<"$(dana_do "$h" 127.0.0.1:443)"
  label="$h"; [[ "$h" == provera-* ]] && label="poddomene (*.$DOMAIN)"
  if (( d < 0 )); then los "Caddy nema sertifikat za $label${zasto:+ ($zasto)}"
  elif (( d < 14 )); then los "sertifikat za $label na serveru ističe za $d dana (Caddy treba sam da ga obnovi)"
  else ok "sertifikat za $label na serveru važi još $d dana"; fi
done
HD=$(curl -sI --max-time 10 "https://$GLAVNI/")
grep -qi '^strict-transport-security:' <<<"$HD" && ok "HSTS uključen" || upoz "nema zaglavlja Strict-Transport-Security"
if grep -q 'sajt u izradi (instaliraj.sh' /etc/moba/Caddyfile 2>/dev/null; then
  if curl -s --max-time 10 "https://$GLAVNI/" | grep -q 'Sajt je u pripremi'; then ok "sajt je u izradi: drugi vide „Uskoro“, ti pravi sajt (link: sudo bash instaliraj.sh u-izradi)"
  else los "sajt bi trebalo da je u izradi, ali https://$GLAVNI/ ne pokazuje „Uskoro“"; fi
else
  ok "sajt https://$GLAVNI/ je javan"
fi
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://nepostoji-provera-$RANDOM.$DOMAIN/")
[[ "$c" == 404 ]] && ok "nepostojeći poddomen daje 404" || los "nepostojeći poddomen vraća $c (treba 404)"
AH=$(curl -sI --max-time 10 "https://$GLAVNI/_moba/admin")
if grep -q ' 200' <<<"$(head -1 <<<"$AH")"; then
  grep -qi '^x-frame-options: *deny' <<<"$AH" && grep -qi '^cache-control: *no-store' <<<"$AH" \
    && ok "stranica za upravljanje radi, sa zaštitnim zaglavljima" || upoz "stranici za upravljanje nedostaju zaštitna zaglavlja"
else los "stranica za upravljanje ne odgovara"; fi
c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$GLAVNI/_moba/admin/state")
[[ "$c" == 401 ]] && ok "podaci upravljanja traže prijavu" || los "/_moba/admin/state bez prijave vraća $c (treba 401)"
curl -fsS --max-time 10 "https://$GLAVNI/_moba/api/public" 2>/dev/null | grep -q '{' && ok "javni API radi" || los "javni API (/_moba/api/public) ne radi"
if [[ $GLAVNI != "$DOMAIN" ]]; then
  c=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 10 "https://$DOMAIN/provera")
  [[ "$c" == "301 https://$GLAVNI/provera" ]] && ok "$DOMAIN preusmerava na $GLAVNI (sajtovi korisnika ostaju na *.$DOMAIN)" || los "https://$DOMAIN/ treba da preusmerava na $GLAVNI, a vraća: $c"
  curl -fsS --max-time 10 "https://$DOMAIN/_moba/api/public" 2>/dev/null | grep -q '{' && ok "starije Mobe se i dalje povezuju preko $DOMAIN" || los "https://$DOMAIN/_moba/api/public ne radi (starije Mobe ne mogu da se povežu)"
  c=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$GLAVNI/s/provera/")
  [[ "$c" == 301 ]] && ok "sadržaj korisnika se ne prikazuje na $GLAVNI" || los "https://$GLAVNI/s/… vraća $c (treba preusmerenje na *.$DOMAIN)"
fi

DL=$(grep -oE -- '-download [^ ]+' /etc/systemd/system/moba-gateway.service 2>/dev/null | cut -d' ' -f2)
if [[ -n "$DL" ]]; then
  c=$(curl -s -o /dev/null -w '%{http_code}' -I --max-time 10 "$DL" 2>/dev/null)
  [[ "$c" == 200 ]] && ok "nova Moba za korisnike se preuzima (link u panelu starijih verzija)" || los "link za preuzimanje nove Mobe vraća $c: $DL"
else upoz "kapija ne nudi link za preuzimanje nove Mobe (u paketu nema preuzimanje/Moba.exe)"; fi

deo "DNS"
MOJ=$(hostname -I 2>/dev/null)
CFN=0
CFIP=
for h in $([[ $GLAVNI != "$DOMAIN" ]] && echo "$GLAVNI www.$GLAVNI") "$DOMAIN" "www.$DOMAIN" "bilo-sta-$RANDOM.$DOMAIN"; do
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
else los "firewall (ufw) nije uključen (sudo bash instaliraj.sh firewall)"; fi
SSHD=$(sshd -T 2>/dev/null)
grep -qi '^passwordauthentication no' <<<"$SSHD" && ok "SSH: prijava lozinkom isključena" || upoz "SSH: prijava lozinkom je dozvoljena"
grep -qiE '^permitrootlogin (no|prohibit-password|without-password)' <<<"$SSHD" && ok "SSH: root bez lozinke" || upoz "SSH: root može lozinkom"
if timedatectl show -p NTPSynchronized --value 2>/dev/null | grep -q yes; then ok "sat je usklađen (NTP)"; else upoz "sat nije usklađen; potpisani zahtevi traže tačno vreme"; fi
U=$(apt-get -s upgrade 2>/dev/null | grep -c '^Inst .*security' || true)
[[ "$U" -gt 0 ]] && upoz "$U bezbednosnih ispravki čeka (apt upgrade)" || ok "nema bezbednosnih ispravki na čekanju"

bezbednost

deo "Tajne"
for f in /etc/moba/cloudflare.env /etc/moba/rclone.conf /etc/moba/kopija.lozinka /etc/moba/preuzimanje-kljuc; do
  [[ -f $f ]] || continue
  p=$(stat -c %a "$f"); o=$(stat -c %U "$f")
  [[ $p == 600 && $o == root ]] && ok "$(basename "$f"): samo root (600)" || los "$f ima prava $p, vlasnik $o (treba 600, root)"
done
for f in /etc/moba/cloudflare.env /etc/moba/rclone.conf; do
  [[ -f $f ]] || continue
  d=$(( ($(date +%s) - $(stat -c %Y "$f")) / 86400 ))
  (( d > 365 )) && upoz "$(basename "$f") je star $d dana: razmisli o novom ključu (TAJNE.md)"
done
for f in /etc/moba/cloudflare.env.staro /var/lib/moba/admin.key.staro; do
  [[ -e $f ]] && upoz "ostao je $f od prekinute zamene tajne; proveri da nova radi, pa ga obriši"
done
# tajna u dnevniku sistema (poslednjih 30 dana): traži se sama vrednost, a ne ispisuje
tajne_vrednosti() {
  sed -n 's/^CF_API_TOKEN=//p' /etc/moba/cloudflare.env 2>/dev/null | sed 's/^/Cloudflare token|/'
  sed -n 's/^secret_access_key = //p' /etc/moba/rclone.conf 2>/dev/null | sed 's/^/R2 ključ|/'
  sed 's/^/lozinka kopija|/' /etc/moba/kopija.lozinka 2>/dev/null
  sed 's/^/ključ za upravljanje|/' "$DATA/admin.key" 2>/dev/null
  grep -o '"pass": *"[^"]*"' "$DATA/notify.json" 2>/dev/null | cut -d'"' -f4 | sed 's/^/SMTP lozinka|/'
}
J=$(mktemp); chmod 600 "$J"
journalctl --since "-30d" -o cat 2>/dev/null > "$J" || true
nasao=""
while IFS='|' read -r ime v; do
  [[ ${#v} -ge 12 ]] || continue
  grep -qF -- "$v" "$J" && nasao="${nasao:+$nasao, }$ime"
done < <(tajne_vrednosti)
rm -f "$J"
[[ -z $nasao ]] && ok "nijedna tajna se ne pojavljuje u dnevniku sistema (30 dana)" || los "u dnevniku sistema se pojavljuje: $nasao. Promeni tu tajnu (TAJNE.md)"

deo "Podaci i rezervne kopije"
[[ -d $DATA ]] && [[ "$(stat -c %U $DATA)" == moba ]] && ok "$DATA pripada korisniku moba" || los "$DATA ne postoji ili ne pripada korisniku moba"
for f in admin.key admin-2fa.json notify.json; do
  [[ -f $DATA/$f ]] || continue
  p=$(stat -c %a "$DATA/$f"); [[ "$p" == 600 ]] && ok "$f dostupan samo kapiji ($p)" || los "$f ima prava $p (treba 600)"
done
[[ -f $DATA/admin-2fa.json ]] && grep -q '"enabled": *true' $DATA/admin-2fa.json && ok "dvostepena prijava uključena" || upoz "dvostepena prijava za upravljanje nije uključena"
[[ -s /etc/moba/kopija.lozinka && "$(stat -c %a /etc/moba/kopija.lozinka)" == 600 ]] && ok "lozinka za kopije postoji (600)" || los "nema /etc/moba/kopija.lozinka ili su prava pogrešna"
L=$(ls -1t /var/backups/moba/moba-kapija-*.mobakapija /var/backups/moba/moba-kapija-*.tar.gz.enc 2>/dev/null | head -1)
if [[ -z "$L" ]]; then los "nema šifrovane noćne kopije u /var/backups/moba"
else
  h=$(( ( $(date +%s) - $(stat -c %Y "$L") ) / 3600 ))
  (( h <= 26 )) && ok "poslednja noćna kopija pre $h h ($(du -h "$L" | cut -f1))" || los "poslednja noćna kopija je stara $h h"
  [[ "$L" == *.tar.gz.enc ]] && upoz "poslednja kopija je u starom formatu (bez provere izmena); sledeća noćna biće .mobakapija, a odmah je praviš sa: sudo moba-kopija"
  PT=$(mktemp -d /tmp/moba-pk.XXXXXX); chmod 711 "$PT"; cp "$L" "$PT/k"; install -m 0400 /etc/moba/kopija.lozinka "$PT/p"; chown nobody "$PT" "$PT/k" "$PT/p"
  PR=$(cd "$PT" && TMPDIR="$PT" runuser -u nobody -- $BIN gateway-check-backup -in "$PT/k" -password-file "$PT/p" 2>&1); prc=$?
  rm -rf "$PT"
  if (( prc == 0 )); then ok "poslednja kopija se otvara lozinkom, cela je, i kapija se iz nje pokreće ($(grep -m1 '^Sajtovi' <<<"$PR" | sed 's/^Sajtovi: *//'))"
  else los "poslednja kopija NIJE ispravna:"; grep -E '^(PROBLEM|Format)' <<<"$PR" | sed 's/^/      /'; fi
fi
PK=/var/lib/moba-provera/proba-kopije.json
if [[ -s $PK ]]; then
  pd=$(( ( $(date +%s) - $(grep -o '"checked": *[0-9]*' $PK | grep -o '[0-9]*$') ) / 86400 ))
  if grep -q '"ok": *true' $PK; then
    (( pd <= 40 )) && ok "mesečna proba oporavka pre $pd dana: uspela ($(grep -o '"file": *"[^"]*"' $PK | cut -d'"' -f4))" || upoz "poslednja mesečna proba oporavka je stara $pd dana (systemctl status moba-proba-kopije.timer)"
  else los "mesečna proba oporavka pre $pd dana NIJE uspela (sudo moba-proba-kopije)"; fi
else upoz "mesečna proba oporavka još nije rađena (pokreni odmah: sudo moba-proba-kopije)"; fi
ls /var/backups/moba/moba-kapija-*.tar.gz >/dev/null 2>&1 && upoz "ima starih nešifrovanih kopija (.tar.gz) u /var/backups/moba"
if [[ -f /etc/moba/r2.env ]]; then
  ST=$DATA/backup-status.json
  if [[ -f $ST ]] && grep -q '"remote_ok": *true' $ST; then ok "kopija u oblaku (R2): poslednja uspela"
  else
    re=$(grep -o '"remote_error": *"[^"]*"' "$ST" 2>/dev/null | cut -d'"' -f4)
    if [[ $re == *"više nije glavni"* ]]; then los "ovaj server više nije glavni: kopije u oblak šalje novi server. Ako je prelazak završen, ugasi ovaj (STA-KAD.md)"
    else los "kopija u oblaku (R2) nije uspela ili nema podataka${re:+: $re}"; fi
  fi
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
