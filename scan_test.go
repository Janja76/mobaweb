package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPage = `<html><body>
<!-- <form action="stari"><input name="skriveno"></form> -->
<form action="https://formspree.io/f/abc" method="POST" class="k">
  <input name="ime" required> <input type="email" name="email">
  <textarea name="poruka"></textarea><input type="submit" value="Pošalji">
  <input type="hidden" name="_subject" value="x">
</form>
<form id="porudzbina" action="naruci.php"><select name="buket"></select><input name="telefon"></form>
<div id="ponuda"></div>
<script>
fetch('_data/proizvodi').then(r => r.json()).then(items => {
  items.forEach(p => {
    const d = document.createElement('div');
    d.textContent = p.naziv + ' ' + p.cena + ' ' + p['na stanju'];
    box.appendChild(d);
  });
});
fetch('_data/recenzije', { method: 'POST', headers: {}, body: JSON.stringify({ ime: x, tekst: y }) });
fetch('_data/recenzije').then(r => r.json()).then(list => list.map(function (q) { return q.tekst + q.ime }));
</script></body></html>`

func TestScanAndRewrite(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "kontakt.html"), []byte(testPage), 0o644)
	os.WriteFile(filepath.Join(dir, "sub", "strana.html"), []byte(`<form><input name="a"></form>`), 0o644)
	links := map[string]string{"kontakt.html#1": "_forms/kontakt", "kontakt.html#porudzbina": "_data/porudzbine", "sub/strana.html#1": "_forms/x"}
	res := ScanSite(dir, links)
	if len(res.Forms) != 3 {
		t.Fatalf("forms: %+v", res.Forms)
	}
	f := res.Forms[0]
	if f.Key != "kontakt.html#1" || strings.Join(f.Fields, ",") != "ime,email,poruka" || f.Suggest != "kontakt" || f.Target != "_forms/kontakt" {
		t.Fatalf("form 1: %+v", f)
	}
	if res.Forms[1].Key != "kontakt.html#porudzbina" || res.Forms[1].Suggest != "porudzbina" {
		t.Fatalf("form 2: %+v", res.Forms[1])
	}
	got := map[string]ScanCollection{}
	for _, c := range res.Collections {
		got[c.Name] = c
	}
	if c := got["proizvodi"]; c.Mode != modePublic || strings.Join(c.Fields, ",") != "naziv,cena,na stanju" {
		t.Fatalf("proizvodi: %+v", c)
	}
	if c := got["recenzije"]; c.Mode != modeModerated || !strings.Contains(strings.Join(c.Fields, ","), "tekst") {
		t.Fatalf("recenzije: %+v", c)
	}
	if c := got["porudzbine"]; c.Mode != modePrivate || strings.Join(c.Fields, ",") != "buket,telefon" {
		t.Fatalf("porudzbine: %+v", c)
	}
	out := string(rewriteForms("kontakt.html", []byte(testPage), links))
	if !strings.Contains(out, `<form class="k" action="_forms/kontakt" method="post">`) {
		t.Fatalf("rewrite 1:\n%s", out)
	}
	if !strings.Contains(out, `<form id="porudzbina" action="_data/porudzbine" method="post">`) {
		t.Fatalf("rewrite 2:\n%s", out)
	}
	if !strings.Contains(out, `<!-- <form action="stari">`) {
		t.Fatal("comment changed")
	}
	sub := string(rewriteForms("sub/strana.html", []byte(`<form><input name="a"></form>`), links))
	if !strings.Contains(sub, `action="../_forms/x"`) {
		t.Fatalf("relative path: %s", sub)
	}
}

func TestImportFormats(t *testing.T) {
	csvT, err := parseTable("p.csv", []byte("\xEF\xBB\xBFNaziv;Cena (RSD);Opis\nRuže;2500;\"crvene; 11 kom\"\n;;\nLale;300;\n"))
	if err != nil || len(csvT.rows) != 2 || csvT.cols[1] != "Cena (RSD)" || csvT.rows[0][2] != "crvene; 11 kom" {
		t.Fatalf("csv: %+v %v", csvT, err)
	}
	if fieldFromColumn("Cena (RSD)") != "Cena RSD" {
		t.Fatal(fieldFromColumn("Cena (RSD)"))
	}
	js, err := parseTable("x.json", []byte(`{"data":[{"naziv":"Ruže","cena":2500,"aktivno":true},{"naziv":"Lale","opis":null}]}`))
	if err != nil || len(js.rows) != 2 || strings.Join(js.cols, ",") != "aktivno,cena,naziv,opis" || js.rows[0][1] != "2500" || js.rows[0][0] != "da" {
		t.Fatalf("json: %+v %v", js, err)
	}
	// minimal xlsx
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(n, s string) { w, _ := zw.Create(n); w.Write([]byte(s)) }
	add("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Lista" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	add("xl/sharedStrings.xml", `<sst><si><t>naziv</t></si><si><t>cena</t></si><si><r><t>Buket </t></r><r><t>ruža</t></r></si></sst>`)
	add("xl/worksheets/sheet1.xml", `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>2500</v></c></row><row r="3"><c r="B3"><v>300</v></c></row></sheetData></worksheet>`)
	zw.Close()
	x, err := parseTable("t.xlsx", buf.Bytes())
	if err != nil || len(x.rows) != 2 || x.rows[0][0] != "Buket ruža" || x.rows[1][0] != "" || x.rows[1][1] != "300" {
		t.Fatalf("xlsx: %+v %v", x, err)
	}
}

// Moba must recognise its own "HTML za sajt" snippet after it is pasted.
func TestScanOwnSnippet(t *testing.T) {
	dir := t.TempDir()
	snip := `<h2>Utisci</h2><div id="recenzije"></div>
<script>
fetch('_data/recenzije').then(r => r.json()).then(items => {
  const box = document.getElementById('recenzije');
  items.forEach(it => {
    const e0 = document.createElement('h3');
    e0.textContent = it['ime'] || '';
    const e1 = document.createElement('div');
    e1.textContent = it['tekst'] || '';
  });
});
</script>
<form action="_data/recenzije" method="post">
  <input name="ime"><textarea name="tekst"></textarea><input name="ocena">
  <input name="_gotcha" style="display:none"><button>Pošalji</button>
</form>
<h2>Kontakt</h2><form action="x.php"><input name="ime"></form>`
	os.WriteFile(filepath.Join(dir, "index.html"), []byte(snip), 0o644)
	res := ScanSite(dir, nil)
	if len(res.Collections) != 1 || res.Collections[0].Mode != modeModerated || strings.Join(res.Collections[0].Fields, ",") != "ime,tekst,ocena" {
		t.Fatalf("%+v", res.Collections)
	}
	if res.Forms[0].Native != "_data/recenzije" || res.Forms[1].Suggest != "kontakt" {
		t.Fatalf("%+v", res.Forms)
	}
}

func TestSignedNames(t *testing.T) {
	r, _ := openNames(t.TempDir())
	id, _ := loadOrCreateIdentity(t.TempDir())
	if _, err := r.Claim(signNameClaim(id, "latica")); err != nil {
		t.Fatal(err)
	}
	ex := r.Export()
	c := ex[0]["claim"].(*NameClaim)
	if site, ok := VerifyClaim(c); !ok || site != id.SiteID() || c.Name != "latica" {
		t.Fatal("stored claim does not verify")
	}
	c2 := *c
	c2.Name = "ruza"
	if _, ok := VerifyClaim(&c2); ok {
		t.Fatal("tampered claim verified")
	}
	r2, _ := openNames(filepath.Dir(r.path)) // reload from disk
	if s, ok := r2.Lookup("latica"); !ok || s != id.SiteID() || r2.Export()[0]["claim"] == nil {
		t.Fatal("claim not persisted")
	}
}
