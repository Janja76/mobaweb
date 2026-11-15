#!/usr/bin/env bash
# Vraća server u stanje pre Mobe: briše blok iz Caddyfile-a, vraća originalni Caddy, gasi kapiju.
# Podaci kapije (imena, keš) ostaju u <projekat>/moba/data.
# Upotreba: sudo ./ukloni-kapiju.sh [folder-projekta] [ime-caddy-kontejnera]
set -euo pipefail
PROJ="${1:-/opt/matrix-server}"
CADDY_CT="${2:-matrix-server-caddy-1}"
[[ $EUID -eq 0 ]] || { echo "pokreni kao root (sudo)"; exit 1; }
if docker compose version >/dev/null 2>&1; then DC=(docker compose); else DC=(docker-compose); fi
SERVICE="$(docker inspect "$CADDY_CT" --format '{{index .Config.Labels "com.docker.compose.service"}}')"
CF="$(docker inspect "$CADDY_CT" --format '{{range .Mounts}}{{if eq .Destination "/etc/caddy/Caddyfile"}}{{.Source}}{{end}}{{end}}')"
if [[ -z "$CF" ]]; then
  D="$(docker inspect "$CADDY_CT" --format '{{range .Mounts}}{{if eq .Destination "/etc/caddy"}}{{.Source}}{{end}}{{end}}')"
  CF="$D/Caddyfile"
fi
cd "$PROJ"
if [[ -f "$CF" ]] && grep -q '^# BEGIN moba' "$CF"; then
  cp -p "$CF" "$CF.sa-mobom-$(date +%Y%m%d-%H%M%S)"
  sed -i '/^# BEGIN moba/,/^# END moba/d' "$CF"
  echo "Blok moba uklonjen iz $CF"
fi
"${DC[@]}" rm -sf moba 2>/dev/null || true
for f in docker-compose.override.yml docker-compose.override.yaml compose.override.yml compose.override.yaml; do
  if [[ -f "$f" ]] && grep -q "MOBA-KAPIJA" "$f"; then rm -f "$f"; echo "Uklonjen $f"; fi
done
"${DC[@]}" up -d "$SERVICE"
echo "Vraćeno. Caddy ponovo radi sa originalnom slikom."
