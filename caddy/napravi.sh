#!/usr/bin/env bash
# napravi.sh IZLAZ: Caddy za kapiju (linux/amd64, standardni moduli + Cloudflare DNS),
# tačno od verzija iz go.mod/go.sum (iste su u CADDY_PIN u instaliraj.sh). Isti Go i isti
# go.sum daju isti program, bajt po bajt. Poziva ga izdanje.sh (0.29.2); program ide u
# potpisan serverski paket, pa server više ne preuzima Caddy sa caddyserver.com.
set -euo pipefail
OUT=$(realpath -m "$1"); HERE="$(cd "$(dirname "$0")" && pwd)"
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOFLAGS=-mod=readonly
LP=$(mktemp -d); trap 'rm -rf "$LP"' EXIT
cd "$HERE"
# proxy.golang.org velike zipove šalje sa storage.googleapis.com, a google.golang.org nije
# na GitHub-u pod svojim imenom; gde su te adrese zatvorene (okruženje u kome se prave
# izdanja), modul se pravi iz njegovog GitHub taga. go ga proverava prema go.sum (a go.sum
# je proveren na sum.golang.org), pa pogrešan zip ne prolazi.
export GOPROXY="https://proxy.golang.org|direct"
if ! go mod download google.golang.org/api 2>/dev/null; then
  v=$(go list -m -f '{{.Version}}' google.golang.org/api)
  git clone -q --depth 1 --branch "$v" https://github.com/googleapis/google-api-go-client "$LP/src" 2>/dev/null
  rm -rf "$LP/src/.git"; d="$LP/proxy/google.golang.org/api/@v"; mkdir -p "$d"
  (cd mkzip && go build -o "$LP/mkzip" .)
  "$LP/mkzip" "$LP/src" google.golang.org/api "$v" "$d/$v.zip"
  cp "$LP/src/go.mod" "$d/$v.mod"; printf '{"Version":"%s"}\n' "$v" > "$d/$v.info"; echo "$v" > "$d/list"
  export GOPROXY="file://$LP/proxy|https://proxy.golang.org|direct"
fi
go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$OUT" .
"$OUT" list-modules | grep -q '^dns.providers.cloudflare$' || { echo "caddy: nema Cloudflare modula"; exit 1; }
echo "caddy: $("$OUT" version | cut -d' ' -f1), $(sha256sum "$OUT" | cut -c1-16)…"
