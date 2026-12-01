#!/usr/bin/env python3
"""Osvežava tabelu „Brojke“ u izvestaj.md iz samog koda, da izveštaj ne zastareva.

Poziva ga izdanje.sh pre provera: python3 docs/arhitektura/brojke.py <folder-mobe> <verzija>
Menja samo redove tabele čiji je prvi stubac poznat; ostatak izveštaja piše čovek.
"""
import glob
import os
import re
import sys

root = sys.argv[1] if len(sys.argv) > 1 else "."
ver = sys.argv[2] if len(sys.argv) > 2 else ""
rep = os.path.join(root, "docs", "arhitektura", "izvestaj.md")


def lines(paths):
    n = 0
    for p in paths:
        with open(p, encoding="utf-8") as f:
            n += sum(1 for _ in f)
    return n


def hund(n):
    # 44445 -> "44.400" (zaokruženo na stotinu, srpski separator hiljada)
    return f"{round(n, -2):,}".replace(",", ".")


gofiles = sorted(glob.glob(os.path.join(root, "*.go")))
tests = [p for p in gofiles if p.endswith("_test.go") or os.path.basename(p).startswith("selftest")]
src = "".join(open(p, encoding="utf-8").read() for p in gofiles)
steps = src.count("t.step(")
gotests = len(re.findall(r"^func Test", "".join(open(p, encoding="utf-8").read() for p in gofiles if p.endswith("_test.go")), re.M))

rows = {
    "Kod programa": f"{len(gofiles)} Go fajlova, oko {hund(lines(gofiles))} redova, od toga oko {hund(lines(tests))} redova provera",
    "Program": "jedan izvršni fajl oko 20 MB; Windows, Linux (amd64, arm64), macOS (Apple i Intel)",
    "Selftest": f"{steps} koraka, uključuje nagli prekid (kill -9), pun disk, oštećene fajlove, opterećenje, dva domena, oporavak",
    "Go testovi": str(gotests),
}
if ver:
    rows["Izdanja"] = f"od 0.10.0 do {ver}; svako je u repou (`Janja76/mobaweb`)"

with open(rep, encoding="utf-8") as f:
    text = f.read()
for key, val in rows.items():
    pat = re.compile(r"^\| " + re.escape(key) + r" \|.*\|$", re.M)
    if not pat.search(text):
        sys.exit(f"brojke: u izveštaju nema reda „{key}“")
    text = pat.sub(lambda _m, k=key, v=val: f"| {k} | {v} |", text)
with open(rep, "w", encoding="utf-8") as f:
    f.write(text)
print(f"brojke: {len(gofiles)} Go fajlova, {steps} koraka selftesta, {gotests} Go testova")
