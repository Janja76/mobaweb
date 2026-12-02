#!/usr/bin/env bash
# proba-js.sh <moba-binarni>: JavaScript panela, upravljanja, demoa i telefona mora da se parsira (node --check).
# Jedna greška u JS-u panela gasi ceo panel, a selftest JS ne izvršava (0.23.0).
set -euo pipefail
B=$1; T=$(mktemp -d); H=/home/claude
pkill -f -- "--tray" 2>/dev/null || true; sleep 1
(HOME=$T XDG_CONFIG_HOME=$T timeout 25 "$B" --tray >/dev/null 2>&1 &)
for _ in $(seq 1 20); do curl -sf http://127.0.0.1:7777/ -o $T/p.html && break; sleep 0.5; done
x(){ python3 -c "import re,sys;s=open(sys.argv[1]).read();open(sys.argv[2],'w').write('\n;\n'.join(re.findall(r'<script[^>]*>(.*?)</script>',s,re.S)))" "$1" "$2"; }
x $T/p.html $T/panel.js; x $H/moba/admin_html.go $T/admin.js
[[ $(wc -c < $T/panel.js) -gt 10000 ]] || { echo "proba-js: panel nije učitan"; exit 1; }
for f in $T/panel.js $T/admin.js $H/sajt2/telefon/telefon.js $H/sajt2/telefon/sw.js $H/moba/demo/moba-demo.js; do
  node --check "$f" || { echo "proba-js: GREŠKA u $f"; exit 1; }
done
pkill -f -- "--tray" 2>/dev/null || true; rm -rf $T
echo "proba-js: JS panela, upravljanja, demoa i telefona je ispravan"
