#!/usr/bin/env bash
# Moba kapija pored postojećeg Caddy-ja u Dockeru (npr. /opt/matrix-server).
#
# Šta radi:
#   1. pravi istu verziju Caddy-ja sa dodatim Cloudflare DNS modulom (za wildcard sertifikat)
#   2. dodaje kontejner "moba" (kapija) u istu Docker mrežu, bez otvaranja portova spolja
#   3. dodaje blok "# BEGIN moba … # END moba" na kraj Caddyfile-a
#   4. proverava novi Caddyfile PRE nego što dirne Caddy koji radi
#   5. ponovo pokreće samo Caddy (prekid oko 10 sekundi) i pokreće kapiju
# Postojeći docker-compose.yml se NE menja: sve ide u docker-compose.override.yml.
# Povratak na staro: sudo ./ukloni-kapiju.sh
#
# Upotreba (iz foldera deploy/docker, kao root):
#   sudo ./postavi-kapiju.sh mobaweb.rs [folder-projekta] [ime-caddy-kontejnera]
set -euo pipefail

DOMAIN="${1:-}"
PROJ="${2:-/opt/matrix-server}"
CADDY_CT="${3:-matrix-server-caddy-1}"
PORT=8787
HERE="$(cd "$(dirname "$0")" && pwd)"
TS="$(date +%Y%m%d-%H%M%S)"

die() { echo "GREŠKA: $*" >&2; exit 1; }
[[ -n "$DOMAIN" ]] || { sed -n '2,16p' "$0"; exit 1; }
[[ $EUID -eq 0 ]] || die "pokreni kao root (sudo)"
[[ "$DOMAIN" =~ ^[a-z0-9.-]+\.[a-z]{2,}$ ]] || die "neispravan domen: $DOMAIN"
if docker compose version >/dev/null 2>&1; then DC=(docker compose); elif command -v docker-compose >/dev/null; then DC=(docker-compose); else die "nema docker compose"; fi

# --- šta već postoji ---
BASE=""; OVR=""
for f in docker-compose.yml docker-compose.yaml compose.yml compose.yaml; do
  if [[ -f "$PROJ/$f" ]]; then BASE="$f"; break; fi
done
[[ -n "$BASE" ]] || die "u $PROJ nema compose fajla"
case "$BASE" in
  docker-compose.yml)  OVR=docker-compose.override.yml ;;
  docker-compose.yaml) OVR=docker-compose.override.yaml ;;
  compose.yml)         OVR=compose.override.yml ;;
  compose.yaml)        OVR=compose.override.yaml ;;
esac
if [[ -f "$PROJ/$OVR" ]] && ! grep -q "MOBA-KAPIJA" "$PROJ/$OVR"; then
  die "$PROJ/$OVR već postoji i nije Mobin. Javi pre nastavka, da ga ne pregazimo."
fi
docker inspect "$CADDY_CT" >/dev/null 2>&1 || die "nema kontejnera $CADDY_CT"

SERVICE="$(docker inspect "$CADDY_CT" --format '{{index .Config.Labels "com.docker.compose.service"}}')"
PROJECT="$(docker inspect "$CADDY_CT" --format '{{index .Config.Labels "com.docker.compose.project"}}')"
[[ -n "$SERVICE" && -n "$PROJECT" ]] || die "$CADDY_CT nije pokrenut preko docker compose"
CADDY_VER="$(docker exec "$CADDY_CT" caddy version | awk '{print $1}' | sed 's/^v//')"
[[ "$CADDY_VER" =~ ^2\.[0-9]+\.[0-9]+$ ]] || die "ne mogu da pročitam verziju Caddy-ja ($CADDY_VER)"

# Caddyfile na disku servera (montiran kao fajl ili kao folder /etc/caddy)
CF="$(docker inspect "$CADDY_CT" --format '{{range .Mounts}}{{if eq .Destination "/etc/caddy/Caddyfile"}}{{.Source}}{{end}}{{end}}')"
if [[ -z "$CF" ]]; then
  D="$(docker inspect "$CADDY_CT" --format '{{range .Mounts}}{{if eq .Destination "/etc/caddy"}}{{.Source}}{{end}}{{end}}')"
  [[ -n "$D" ]] && CF="$D/Caddyfile"
fi
[[ -n "$CF" && -f "$CF" ]] || die "ne nalazim Caddyfile na disku (nije montiran u kontejner?)"

# mreže Caddy kontejnera → imena u compose fajlu
mapfile -t NETS < <(docker inspect "$CADDY_CT" --format '{{range $k, $v := .NetworkSettings.Networks}}{{$k}}{{"\n"}}{{end}}' | sed '/^$/d')
[[ ${#NETS[@]} -gt 0 ]] || die "Caddy kontejner nema mrežu"
NET_KEYS=(); EXT_NETS=()
for n in "${NETS[@]}"; do
  if [[ "$n" == "${PROJECT}_"* ]]; then NET_KEYS+=("${n#"${PROJECT}_"}"); else NET_KEYS+=("$n"); EXT_NETS+=("$n"); fi
done

echo "Projekat:   $PROJ ($BASE, servis \"$SERVICE\")"
echo "Caddy:      $CADDY_VER, Caddyfile: $CF"
echo "Mreže:      ${NET_KEYS[*]}"
echo "Domen:      $DOMAIN i *.$DOMAIN  →  moba:$PORT"
echo
read -r -s -p "Cloudflare API token (ne prikazuje se dok kucaš): " CF_TOKEN; echo
[[ ${#CF_TOKEN} -ge 20 ]] || die "token izgleda prekratko"

# --- fajlovi kapije ---
case "$(uname -m)" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) die "nepodržana arhitektura" ;; esac
BIN="$HERE/../../bin/moba-linux-$ARCH"
[[ -f "$BIN" ]] || die "nema $BIN"
install -d -m 0755 "$PROJ/moba" "$PROJ/moba/bin" "$PROJ/moba/caddy"
install -d -m 0700 -o 10001 -g 10001 "$PROJ/moba/data"
install -m 0755 "$BIN" "$PROJ/moba/bin/moba"
( umask 077; printf 'CF_API_TOKEN=%s\n' "$CF_TOKEN" > "$PROJ/moba/cloudflare.env" )
unset CF_TOKEN
cat > "$PROJ/moba/caddy/Dockerfile" <<DOCKER
# Isti Caddy kao do sada, sa dodatim Cloudflare DNS modulom.
FROM caddy:${CADDY_VER}-builder AS builder
RUN xcaddy build v${CADDY_VER} --with github.com/caddy-dns/cloudflare
FROM caddy:${CADDY_VER}
COPY --from=builder /usr/bin/caddy /usr/bin/caddy
DOCKER

# --- override (osnovni compose fajl ostaje netaknut) ---
{
  echo "# MOBA-KAPIJA: napravio postavi-kapiju.sh $TS. Uklanja se sa ukloni-kapiju.sh"
  echo "services:"
  echo "  $SERVICE:"
  echo "    build: ./moba/caddy"
  echo "    image: moba-caddy-cloudflare:$CADDY_VER"
  echo "    env_file:"
  echo "      - ./moba/cloudflare.env"
  echo "  moba:"
  echo "    image: alpine:3.20"
  echo "    restart: unless-stopped"
  echo "    user: \"10001:10001\""
  echo "    command: [\"/usr/local/bin/moba\", \"gateway\", \"-listen\", \"0.0.0.0:$PORT\", \"-data\", \"/data\", \"-domain\", \"$DOMAIN\", \"-public\", \"https://$DOMAIN\", \"-trust-proxy\"]"
  echo "    volumes:"
  echo "      - ./moba/bin/moba:/usr/local/bin/moba:ro"
  echo "      - ./moba/data:/data"
  echo "    networks:"
  for k in "${NET_KEYS[@]}"; do echo "      - $k"; done
  if [[ ${#EXT_NETS[@]} -gt 0 ]]; then
    echo "networks:"
    for n in "${EXT_NETS[@]}"; do echo "  $n:"; echo "    external: true"; done
  fi
} > "$PROJ/$OVR.novo"

cd "$PROJ"
echo "==> Pravim Caddy sa Cloudflare modulom (par minuta; Caddy koji radi se još ne dira)"
cp "$OVR.novo" "$OVR"; rm -f "$OVR.novo"
if ! "${DC[@]}" build "$SERVICE"; then
  rm -f "$OVR"; die "pravljenje Caddy slike nije uspelo. Ništa nije promenjeno."
fi

# --- Caddyfile: kopija, pa blok na kraj ---
cp -p "$CF" "$CF.pre-moba-$TS"
if grep -q '^# BEGIN moba' "$CF"; then sed -i '/^# BEGIN moba/,/^# END moba/d' "$CF"; fi
cat >> "$CF" <<CADDY

# BEGIN moba
$DOMAIN, *.$DOMAIN {
	tls {
		dns cloudflare {env.CF_API_TOKEN}
		resolvers 1.1.1.1
	}
	encode zstd gzip
	reverse_proxy moba:$PORT {
		flush_interval -1
	}
}
# END moba
CADDY

echo "==> Proveravam novi Caddyfile novom slikom"
if ! docker run --rm -e CF_API_TOKEN=provera -v "$CF":/etc/caddy/Caddyfile:ro "moba-caddy-cloudflare:$CADDY_VER" \
     caddy adapt --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null; then
  cp -p "$CF.pre-moba-$TS" "$CF"; rm -f "$OVR"
  die "novi Caddyfile nije prošao proveru. Vraćeno je staro stanje, Caddy nije diran."
fi

echo "==> Pokrećem kapiju i ponovo pokrećem Caddy (kratak prekid)"
"${DC[@]}" up -d moba "$SERVICE"
sleep 6
"${DC[@]}" ps moba "$SERVICE" || true
echo
echo "Gotovo. Kopija starog Caddyfile-a: $CF.pre-moba-$TS"
echo "Sertifikat stiže za minut-dva. Provera:"
echo "   ${DC[*]} logs --tail 40 $SERVICE     (traži \"certificate obtained successfully\")"
echo "   https://$DOMAIN/                      (statusna strana kapije)"
echo "Povratak na staro:  sudo $HERE/ukloni-kapiju.sh $PROJ $CADDY_CT"
