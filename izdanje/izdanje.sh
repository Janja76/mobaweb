#!/usr/bin/env bash
# Usage: izdanje.sh <version> <previous>  — builds, selftests, packages, commits Moba.
# Pravi oba paketa iz istog stabla: provere.sh (gofmt, vet, testovi, shellcheck, tajne,
# dokumentacija), programi za sve sisteme (-trimpath -buildvcs=false, Go iz $GOROOT),
# selftest i provera JS-a, spisak izdanja (izdanje.json), potpisani SHA256SUMS za
# paket sa kodom i za serverski paket, zipovi, commit i push.
# Putanje (/home/claude, /opt/go127, ključ paketa u ~/.moba-potpis) su okruženje u kome
# se izdanja prave; kopija ove skripte ide u repo i u paket sa kodom (izdanje/).
set -euo pipefail
V=$1; H=/home/claude   # $2 (prethodna verzija) se više ne koristi; ostaje zbog navike pozivanja
export GOROOT=/opt/go127 PATH=/opt/go127/bin:$PATH GOTOOLCHAIN=local CGO_ENABLED=0
cd $H/moba
grep -q "const version = \"$V\"" main.go
# verzija i datum u arhitekturi i izveštaju (provere.sh traži da dokumentacija prati kod)
DAN=$(date +%-d.\ %-m.\ %Y)
sed -i -E "s/^Stanje: Moba [0-9.]+, [0-9. ]+\./Stanje: Moba $V, $DAN./" docs/arhitektura/README.md
sed -i -E "s/^Stanje: [0-9. ]+, verzija [0-9.]+\./Stanje: $DAN, verzija $V./" docs/arhitektura/izvestaj.md
python3 docs/arhitektura/brojke.py . "$V"   # brojke u izveštaju iz koda (0.23.0)
grep -q "^Stanje: Moba $V," docs/arhitektura/README.md && grep -q "verzija $V\." docs/arhitektura/izvestaj.md || { echo "izdanje: verzija nije upisana u docs/arhitektura"; exit 1; }
# security gates: gofmt, vet, testovi, shellcheck, tajne (provere.sh); bez njih nema izdanja
bash $H/moba/provere.sh $H/moba $H/pak/mobaweb-server
D=$H/dist/moba-$V; rm -rf $D; mkdir -p $D/bin $D/izdanje-mobaweb
GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -o $D/bin/moba-linux-amd64 .
GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false -o $D/bin/moba-linux-arm64 .
GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -o $D/bin/moba-macos-arm64 .
GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -o $D/bin/moba-windows-amd64.exe .
GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "-X main.defaultGateway=https://mobaweb.net" -o $D/izdanje-mobaweb/Moba.exe .
# za stranicu Preuzimanje na mobaweb.net: isti program za sve sisteme, sa kapijom mobaweb.net
MW="-X main.defaultGateway=https://mobaweb.net"
GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags "$MW" -o $D/izdanje-mobaweb/moba-macos-apple .
GOOS=darwin GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "$MW" -o $D/izdanje-mobaweb/moba-macos-intel .
GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "$MW" -o $D/izdanje-mobaweb/moba-linux-x64 .
GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags "$MW" -o $D/izdanje-mobaweb/moba-linux-arm64 .
cp $D/izdanje-mobaweb/Moba.exe $D/izdanje-mobaweb/MobaSetup.exe   # isti program: pod imenom sa „setup“ se instalira (0.13.30)
# 0.29.0: Moba.app za macOS (dvoklik iz Findera), isti program kao moba-macos-* (njih koristi automatska nadogradnja)
$D/bin/moba-linux-amd64 napravi-mac-app $D/izdanje-mobaweb/moba-macos-apple $D/izdanje-mobaweb/Moba-macos-apple.zip "$V"
$D/bin/moba-linux-amd64 napravi-mac-app $D/izdanje-mobaweb/moba-macos-intel $D/izdanje-mobaweb/Moba-macos-intel.zip "$V"
(cd $D/izdanje-mobaweb && sha256sum MobaSetup.exe Moba.exe Moba-macos-apple.zip Moba-macos-intel.zip moba-macos-apple moba-macos-intel moba-linux-x64 moba-linux-arm64 > moba-sha256.txt)
# 0.26.0: spisak izdanja za automatsku nadogradnju; potpis (izdanje.json.sig) dodaje MJ na svom računaru: Moba.exe potpisi-izdanje mobaweb-server.zip
python3 - "$D/izdanje-mobaweb" "$V" <<'PY'
import hashlib, json, os, sys
d, v = sys.argv[1], sys.argv[2]
m = {"windows-amd64": "Moba.exe", "darwin-arm64": "moba-macos-apple", "darwin-amd64": "moba-macos-intel", "linux-amd64": "moba-linux-x64", "linux-arm64": "moba-linux-arm64"}
files = {}
for k, n in m.items():
    b = open(os.path.join(d, n), "rb").read()
    files[k] = {"name": n, "sha256": hashlib.sha256(b).hexdigest(), "size": len(b)}
open(os.path.join(d, "izdanje.json"), "w").write(json.dumps({"product": "moba", "version": v, "files": files}, sort_keys=True, separators=(",", ":")))
PY
pkill -f "/tmp/moba (gateway|node)" || true; sleep 1
cp $D/bin/moba-linux-amd64 /tmp/moba
(cd /tmp && ./moba selftest | grep -A2 -E "✗|neuspešno") | tee /tmp/st.log; grep -q "neuspešno: 0" /tmp/st.log
bash $H/proba-js.sh /tmp/moba   # JS panela, upravljanja i telefona se parsira (0.23.0)
cp -r $H/moba $D/src; rm -f $D/src/*.bak
cp -r $H/sajt2 $D/sajt-izvor   # deploy/ je u src/ (0.28.1: više se ne vuče iz prethodnog izdanja)
mkdir -p $D/server; cp $H/pak/mobaweb-server/*.sh $H/pak/mobaweb-server/*.md $H/pak/mobaweb-server/paket.pub $D/server/; cp -r $H/pak/mobaweb-server/infra $D/server/
mkdir -p $D/izdanje; cp $H/izdanje.sh $H/proba-js.sh $D/izdanje/; cp $H/moba/LICENSE $D/
cp $H/moba/README.md $H/moba/to-do-list.md $D/; cp $H/moba/to-do-list.md $H/dist/to-do-list.md
# 0.28.1: spisak svih fajlova paketa sa kodom, potpisan istim ključem kao serverski paket
cp $H/.moba-potpis/paket.pub $D/paket.pub
(cd $D && find . -type f ! -name SHA256SUMS.txt ! -name SHA256SUMS.txt.sig | sed 's#^\./##' | LC_ALL=C sort | xargs -d '\n' sha256sum > /tmp/moba-src-sums.txt && mv /tmp/moba-src-sums.txt SHA256SUMS.txt)
openssl pkeyutl -sign -inkey $H/.moba-potpis/paket.key -rawin -in $D/SHA256SUMS.txt -out $D/SHA256SUMS.txt.sig
openssl pkeyutl -verify -pubin -inkey $D/paket.pub -rawin -in $D/SHA256SUMS.txt -sigfile $D/SHA256SUMS.txt.sig >/dev/null
P=$H/pak/mobaweb-server
# 0.29.2: Caddy se pravi ovde, od verzija iz caddy/go.sum, i ide u potpisan paket (server ga više ne preuzima)
rm -rf $P/caddy; mkdir -p $P/caddy; bash $H/moba/caddy/napravi.sh $P/caddy/caddy-linux-amd64 && bash $H/moba/proba-caddy.sh $P/instaliraj.sh $P/caddy/caddy-linux-amd64
cp $D/bin/moba-linux-amd64 $P/bin/moba; rm -rf $P/preuzimanje; mkdir -p $P/preuzimanje; cp $D/izdanje-mobaweb/* $P/preuzimanje/; cp $H/moba/to-do-list.md $P/
grep -q "^VERSION=\"$V\"" $P/instaliraj.sh
# every file of the server package is listed and the list is signed (Ed25519)
cp $H/.moba-potpis/paket.pub $P/paket.pub
(cd $P && rm -f SHA256SUMS.txt SHA256SUMS.txt.sig && find . -type f | sed 's#^\./##' | LC_ALL=C sort | xargs sha256sum > /tmp/moba-sums.txt && mv /tmp/moba-sums.txt SHA256SUMS.txt)
openssl pkeyutl -sign -inkey $H/.moba-potpis/paket.key -rawin -in $P/SHA256SUMS.txt -out $P/SHA256SUMS.txt.sig
MOBA_PAKET_KLJUC=$H/.moba-potpis/paket.pub bash $P/paket.sh proveri $P
mkdir -p $H/dist/Moba-$V-mobaweb; cp $D/izdanje-mobaweb/* $H/dist/Moba-$V-mobaweb/
cd $H/dist; rm -f moba-$V.zip Moba-$V-mobaweb.zip mobaweb-server.zip
zip -qr moba-$V.zip moba-$V; zip -qr Moba-$V-mobaweb.zip Moba-$V-mobaweb; (cd $H/pak && zip -qr $H/dist/mobaweb-server.zip mobaweb-server)
cd $H/moba-git; cp $H/moba/*.go $H/moba/go.mod $H/moba/README.md $H/moba/LICENSE $H/moba/SECURITY.md $H/moba/to-do-list.md $H/moba/provere.sh $H/moba/proba-dns.sh $H/moba/proba-paket.sh $H/moba/proba-posle.sh $H/moba/proba-token.sh $H/moba/proba-kopija.sh $H/moba/proba-caddy.sh $H/moba/staticcheck.conf $H/moba/.gitleaks.toml .
rm -rf fonts .github sajt docs demo caddy deploy graditelj; cp -r $H/moba/fonts $H/moba/.github $H/moba/docs $H/moba/demo $H/moba/caddy $H/moba/deploy $H/moba/graditelj .; cp -r $H/sajt2 sajt
mkdir -p server; cp $H/pak/mobaweb-server/*.sh $H/pak/mobaweb-server/*.md $H/pak/mobaweb-server/paket.pub server/
mkdir -p izdanje; cp $H/izdanje.sh $H/proba-js.sh izdanje/
rm -rf server/infra infra-proba; cp -r $H/pak/mobaweb-server/infra server/; cp -r $H/moba/infra-proba .
git add -A; git status --short
git -c user.name="MJ" -c user.email="Janja76@users.noreply.github.com" commit -q -m "Moba $V

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_01M9KQnMEoF223z5SzH3NAbi"
git push -q origin main; git status -sb | sed -n 1p; git log --oneline -1
