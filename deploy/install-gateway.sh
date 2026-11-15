#!/usr/bin/env bash
# Moba kapija na VPS-u (Debian/Ubuntu), iza Caddy-ja sa wildcard HTTPS-om.
#
# Upotreba (iz foldera moba-0.9, kao root):
#   sudo ./deploy/install-gateway.sh <domen> <email> <cloudflare-api-token>
# Primer:
#   sudo ./deploy/install-gateway.sh moba-primer.rs ja@primer.rs cf_XXXXXXXX
#
# Pre pokretanja: DNS domena je na Cloudflare-u i postoje A zapisi
#   <domen>    -> IP servera   (proxy: isključen, siva oblačić ikona)
#   *.<domen>  -> IP servera   (proxy: isključen)
set -euo pipefail

DOMAIN="${1:-}"; EMAIL="${2:-}"; CF_TOKEN="${3:-}"
if [[ -z "$DOMAIN" || -z "$EMAIL" || -z "$CF_TOKEN" ]]; then
  sed -n '2,12p' "$0"; exit 1
fi
if [[ $EUID -ne 0 ]]; then echo "Pokreni kao root (sudo)."; exit 1; fi
if ! [[ "$DOMAIN" =~ ^[a-z0-9.-]+\.[a-z]{2,}$ ]]; then echo "Neispravan domen: $DOMAIN"; exit 1; fi

HERE="$(cd "$(dirname "$0")/.." && pwd)"
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "Nepodržana arhitektura $(uname -m)"; exit 1 ;;
esac

echo "==> Moba ($ARCH)"
install -m 0755 "$HERE/bin/moba-linux-$ARCH" /usr/local/bin/moba
id -u moba >/dev/null 2>&1 || useradd --system --home /var/lib/moba --shell /usr/sbin/nologin moba
install -d -o moba -g moba -m 0700 /var/lib/moba

echo "==> Caddy sa Cloudflare DNS modulom (za wildcard sertifikat)"
if ! /usr/local/bin/caddy list-modules 2>/dev/null | grep -q dns.providers.cloudflare; then
  curl -fsSL -o /usr/local/bin/caddy \
    "https://caddyserver.com/api/download?os=linux&arch=${ARCH}&p=github.com%2Fcaddy-dns%2Fcloudflare"
  chmod 0755 /usr/local/bin/caddy
fi
id -u caddy >/dev/null 2>&1 || useradd --system --home /var/lib/caddy --shell /usr/sbin/nologin caddy
install -d -o caddy -g caddy -m 0700 /var/lib/caddy
install -d -m 0755 /etc/moba

umask 077
cat > /etc/moba/moba.env <<EOF
MOBA_DOMAIN=$DOMAIN
ACME_EMAIL=$EMAIL
CF_API_TOKEN=$CF_TOKEN
EOF
chown root:caddy /etc/moba/moba.env; chmod 0640 /etc/moba/moba.env
umask 022
install -m 0644 "$HERE/deploy/Caddyfile" /etc/moba/Caddyfile

cat > /etc/systemd/system/moba-gateway.service <<EOF
[Unit]
Description=Moba kapija
After=network-online.target
Wants=network-online.target

[Service]
User=moba
Group=moba
ExecStart=/usr/local/bin/moba gateway -listen 127.0.0.1:8080 -data /var/lib/moba \\
  -domain $DOMAIN -public https://$DOMAIN -trust-proxy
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
EOF

cat > /etc/systemd/system/moba-caddy.service <<'EOF'
[Unit]
Description=Caddy (HTTPS ispred Moba kapije)
After=network-online.target moba-gateway.service
Wants=network-online.target

[Service]
User=caddy
Group=caddy
EnvironmentFile=/etc/moba/moba.env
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
EOF

if command -v ufw >/dev/null && ufw status | grep -q active; then
  ufw allow 80/tcp; ufw allow 443/tcp
fi

systemctl daemon-reload
systemctl enable --now moba-gateway moba-caddy
sleep 2
systemctl --no-pager --lines=0 status moba-gateway moba-caddy || true

cat <<EOF

Gotovo. Za minut-dva Caddy dobija sertifikat, a onda:
  Status kapije:   https://$DOMAIN/
  Sajtovi:         https://<ime>.$DOMAIN/
  Na svom računaru pokreni čvor sa:
     moba node -gateway https://$DOMAIN

Logovi:     journalctl -u moba-gateway -f     journalctl -u moba-caddy -f
Blokiranje: echo "ime-sajta" >> /var/lib/moba/blocklist.txt   (bez restarta)
EOF
