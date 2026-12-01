#!/usr/bin/env bash
# Provera potpisa serverskog paketa Moba (Ed25519). Na serveru je i kao
# /usr/local/bin/moba-paket, pa novi paket proverava program koji je već na serveru,
# a ne skripta iz samog paketa.
#
#   sudo moba-paket proveri FOLDER       otisci svih fajlova + potpis ključem /etc/moba/paket.pub
#   sudo moba-paket nadogradi FOLDER     proveri, pa pokrene FOLDER/instaliraj.sh nadogradnja
#   sudo moba-paket novi-kljuc FOLDER    prihvati novi ključ iz paketa (samo kad ga promeni izdavač)
#   moba-paket otisak [KLJUČ.pub]        otisak ključa (za poređenje)
# Prvi put (server još nema ključ) otisak ključa iz paketa mora da se potvrdi:
# upiše se kad skripta pita, ili unapred u MOBA_PAKET_OTISAK.
set -euo pipefail
KEY=${MOBA_PAKET_KLJUC:-/etc/moba/paket.pub}

otisak() { openssl pkey -pubin -in "$1" -outform DER 2>/dev/null | tail -c 32 | sha256sum | cut -c1-32 | sed 's/..../& /g; s/ $//'; }

# Svaki fajl u paketu mora biti u SHA256SUMS.txt (i obrnuto), sa tačnim otiskom,
# a SHA256SUMS.txt mora biti potpisan ključem kom server veruje.
proveri() {
  local D=$1 K
  [[ -f "$D/SHA256SUMS.txt" ]] || { echo "paket:   nema SHA256SUMS.txt"; return 1; }
  [[ -f "$D/SHA256SUMS.txt.sig" ]] || { echo "paket:   nije potpisan (nema SHA256SUMS.txt.sig)"; return 1; }
  if [[ -f $KEY ]]; then K=$KEY
  else
    [[ -f "$D/paket.pub" ]] || { echo "paket:   nema ključa za proveru ($KEY ni paket.pub)"; return 1; }
    K="$D/paket.pub"
    # Prvi put ključ dolazi iz samog paketa, pa mu se veruje tek kad se otisak
    # potvrdi iz nezavisnog izvora: README na GitHubu (revizija 0.13.21, 3.4).
    local o want w f
    o=$(otisak "$K")
    echo "paket:   PRVI PUT: server još nema ključ izdavača. Paket donosi ključ sa otiskom:"
    echo "           $o"
    echo "         Isti otisak je objavljen na https://github.com/Janja76/mobaweb (README, odeljak Ključ izdavača)."
    want=${MOBA_PAKET_OTISAK:-}
    if [[ -z $want ]]; then
      if [[ -t 0 ]]; then
        read -r -p "         Prepiši otisak sa GitHub-a (dovoljna su prva dva bloka): " want
      else
        echo "paket:   prva instalacija traži potvrdu otiska. Pokreni ovako (otisak sa GitHub-a):"
        echo "           sudo MOBA_PAKET_OTISAK='xxxx xxxx' bash instaliraj.sh ..."
        return 1
      fi
    fi
    w=$(tr -dc '0-9a-f' <<<"${want,,}"); f=$(tr -d ' ' <<<"$o")
    if (( ${#w} < 8 )) || [[ $f != "$w"* ]]; then
      echo "paket:   otisak se NE slaže sa ključem iz paketa. Ne instaliraj ovaj paket i javi izdavaču."
      return 1
    fi
    echo "paket:   otisak ključa je potvrđen"
  fi
  command -v openssl >/dev/null || { echo "paket:   nema programa openssl (apt-get install openssl)"; return 1; }
  if ! openssl pkeyutl -verify -pubin -inkey "$K" -rawin -in "$D/SHA256SUMS.txt" -sigfile "$D/SHA256SUMS.txt.sig" >/dev/null 2>&1; then
    echo "paket:   POTPIS NE VAŽI: paket nije potpisao izdavač kom ovaj server veruje (ključ $(otisak "$K"))."
    if [[ $K == "$KEY" && -f "$D/paket.pub" ]] && ! cmp -s "$KEY" "$D/paket.pub"; then
      echo "         Paket nosi drugi ključ ($(otisak "$D/paket.pub")). Ako je izdavač zaista promenio ključ"
      echo "         i otisak se slaže sa onim koji ti je javio:  sudo moba-paket novi-kljuc $D"
    fi
    return 1
  fi
  (cd "$D" && sha256sum --quiet --strict -c SHA256SUMS.txt) || { echo "paket:   neki fajl je izmenjen (otisci se ne slažu sa SHA256SUMS.txt)"; return 1; }
  local have want extra missing
  # preuzimanje/izdanje.json.sig: potpis izdanja koji izdavač dodaje posle (0.26.0); proverava ga Moba korisnika
  have=$(cd "$D" && find . -type f ! -name SHA256SUMS.txt ! -name SHA256SUMS.txt.sig ! -path ./preuzimanje/izdanje.json.sig | sed 's#^\./##' | LC_ALL=C sort)
  want=$(sed -E 's/^[0-9a-f]{64} [ *]//' "$D/SHA256SUMS.txt" | LC_ALL=C sort)
  extra=$(comm -23 <(echo "$have") <(echo "$want") | sed '/^$/d; s/^/         /')
  missing=$(comm -13 <(echo "$have") <(echo "$want") | sed '/^$/d; s/^/         /')
  if [[ -n $extra ]]; then
    echo "paket:   u folderu su fajlovi koji nisu deo potpisanog paketa:"; echo "$extra"
    echo "         Najčešće su ostali iz starije verzije, jer je novi paket raspakovan preko starog foldera."
    echo "         Obriši folder i raspakuj paket ponovo:"
    echo "           cd $(dirname "$D") && rm -rf $(basename "$D") && unzip -q mobaweb-server.zip"
    echo "         Ako ih nisi ti ostavio, ne nastavljaj i javi."
  fi
  [[ -z $missing ]] || { echo "paket:   nedostaju fajlovi iz potpisanog paketa:"; echo "$missing"; }
  [[ -z $extra && -z $missing ]] || return 1
  echo "paket:   potpis važi (ključ $(otisak "$K")), svi fajlovi su kao kad je paket napravljen"
}

cmd=${1:-}; D=${2:-}
case "$cmd" in
  proveri)   [[ -n $D ]] || { echo "upotreba: moba-paket proveri FOLDER"; exit 2; }; proveri "$(cd "$D" && pwd)" ;;
  nadogradi) [[ -n $D ]] || { echo "upotreba: moba-paket nadogradi FOLDER"; exit 2; }
             D=$(cd "$D" && pwd); proveri "$D" || exit 1
             MOBA_PAKET_PROVEREN=1 exec bash "$D/instaliraj.sh" nadogradnja ;;
  novi-kljuc)
    [[ $EUID -eq 0 ]] || { echo "pokreni kao root"; exit 1; }
    [[ -n $D && -f "$D/paket.pub" ]] || { echo "upotreba: moba-paket novi-kljuc FOLDER (u folderu mora biti paket.pub)"; exit 2; }
    o=$(otisak "$D/paket.pub"); echo "Novi ključ izdavača, otisak: $o"
    [[ -f $KEY ]] && echo "Sadašnji ključ, otisak:      $(otisak "$KEY")"
    read -r -p "Upiši prve 4 grupe otiska novog ključa (kako ti ih je javio izdavač): " a
    [[ "$(tr -d ' ' <<<"$a")" == "$(tr -d ' ' <<<"$o" | cut -c1-16)" ]] || { echo "Ne slaže se, ključ NIJE promenjen."; exit 1; }
    [[ -f $KEY ]] && cp -p "$KEY" "$KEY.prethodni"
    install -m 0644 "$D/paket.pub" "$KEY"; echo "Ključ je promenjen. Sada:  sudo moba-paket nadogradi $D" ;;
  otisak) otisak "${D:-$KEY}" ;;
  *) sed -n '2,9p' "$0"; exit 2 ;;
esac
