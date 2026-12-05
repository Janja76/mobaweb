package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// builderSite (0.31.0; 0.34.0: published only through an exported folder): a
// site of a kind is made, exported (needs the account) and published the usual
// way, in both scripts; it follows a price changed in the Data (the folder stays
// linked), and is deleted with its collection; the owner goes back to the
// folder the site was published from before.
func (t *selfTest) builderSite() error {
	n := t.owner
	n.mu.Lock()
	prevDir, prevBiz := n.settings.SiteDir, n.settings.SEOBiz
	n.settings.SEOBiz = SEOBiz{Name: "Salon Proba", Street: "Glavna 1", City: "Požega", Phone: "063 111 222", Hours: "Mo-Fr 09:00-20:00, Sa 09:00-15:00"}
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		n.settings.SiteDir, n.settings.SEOBiz = prevDir, prevBiz
		n.settings.Unpublished = false
		n.saveSettings()
		n.mu.Unlock()
		n.data.DeleteCollection("usluge")
		n.Publish(prevDir)
	}()
	// 0.39.0: the owner's site from a folder is on the network: no template here
	start := func(kind string) int {
		rec := httptest.NewRecorder()
		n.apiGBuilder(rec, httptest.NewRequest("POST", "/api/graditelj", strings.NewReader(`{"start":"`+kind+`"}`)))
		return rec.Code
	}
	if st, _ := n.gPubState(); st != "folder" || start("frizer") != http.StatusConflict {
		return fmt.Errorf("šablon na objavljenom sajtu iz foldera: %s", st)
	}
	setOff := func(off bool) {
		n.mu.Lock()
		n.settings.Unpublished = off
		n.mu.Unlock()
	}
	setOff(true) // as if taken off the network
	// a collection of the owner's own with the template's name: the builder makes its own beside it
	n.data.EnsureCollection("usluge", modePublic, []string{"naziv", "cena"})
	n.data.Upsert("usluge", "", map[string]string{"naziv": "Moja usluga", "cena": "1 din"})
	if c := start("frizer"); c != 200 {
		return fmt.Errorf("šablon posle uklanjanja sa mreže: %d", c)
	}
	gs, _ := n.loadGSite()
	coll := ""
	for _, x := range gs.Sections {
		if x.Type == "usluge" {
			coll = x.F["kolekcija"]
		}
	}
	if coll != "usluge-2" || !contains(gs.Made, "kolekcija:usluge-2") || contains(gs.Made, "kolekcija:usluge") {
		return fmt.Errorf("sopstvena kolekcija graditelja: %q %v", coll, gs.Made)
	}
	exp := filepath.Join(t.root, "izvoz-sajta")
	export := func(dir string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		n.apiGBuilderExport(rec, httptest.NewRequest("POST", "/api/graditelj/izvezi", strings.NewReader(`{"dir":`+strconv.Quote(dir)+`}`)))
		return rec
	}
	// free to build, but the export waits for the account
	n.mu.Lock()
	acc := n.account
	n.account = &AccountInfo{NeedUser: true}
	n.mu.Unlock()
	rec := export(exp)
	n.mu.Lock()
	n.account = acc
	n.mu.Unlock()
	if rec.Code != 403 {
		return fmt.Errorf("izvoz bez naloga: %d", rec.Code)
	}
	if rec = export(exp); rec.Code != 200 {
		return fmt.Errorf("izvoz: %d %s", rec.Code, rec.Body.String())
	}
	for _, f := range []string{"index.html", "cir/index.html", "sajt.css", "PROCITAJ.txt", gLinkFile} {
		if _, err := os.Stat(filepath.Join(exp, f)); err != nil {
			return fmt.Errorf("u izvozu nema %s", f)
		}
	}
	// the usual publish of that folder
	if _, err := n.Publish(exp); err != nil {
		return err
	}
	if err := expectPage(t, 200, "Salon Proba", t.site(), "/"); err != nil {
		return err
	}
	for _, want := range []string{"Žensko šišanje", "1.800 din", `"@type":"HairSalon"`, "Zakaži termin", "Moba Website"} {
		if err := expectPage(t, 200, want, t.site(), "/"); err != nil {
			return fmt.Errorf("početna: %v", err)
		}
	}
	if err := expectPage(t, 200, "Салон Проба", t.site(), "/cir/"); err != nil {
		return fmt.Errorf("ćirilica: %v", err)
	}
	if err := expectPage(t, 200, "font/woff2", t.site(), "/"); err != nil { // the typeface is preloaded
		return err
	}
	if err := expectPage(t, 200, `"prefetch-proxy"`, t.site(), "/.well-known/traffic-advice"); err != nil { // 0.38.0
		return err
	}
	if a, err := t.page(t.site(), "/"+gLinkFile); err == nil && a.code == 200 {
		return errors.New("oznaka povezanog foldera je na sajtu")
	}
	// a new price in the Data: the linked folder is made again, the page follows by itself
	if _, err := n.data.Upsert(coll, "", map[string]string{"naziv": "Pletenice", "cena": "2.222 din", "kategorija": "Šišanje"}); err != nil {
		return err
	}
	n.dataChanged()
	if err := until(20*time.Second, "nova cena na sajtu", func() bool {
		a, err := t.page(t.site(), "/")
		return err == nil && strings.Contains(a.body, "2.222 din")
	}); err != nil {
		return err
	}
	if b, _ := os.ReadFile(filepath.Join(exp, "index.html")); !strings.Contains(string(b), "2.222 din") {
		return errors.New("povezani folder nema novu cenu")
	}
	// the same folder again is fine; another folder that is not empty is not
	if rec = export(exp); rec.Code != 200 {
		return fmt.Errorf("ponovni izvoz u isti folder: %d %s", rec.Code, rec.Body.String())
	}
	other := filepath.Join(t.root, "pun-folder")
	os.MkdirAll(other, 0o700)
	os.WriteFile(filepath.Join(other, "moje.html"), []byte("x"), 0o600)
	if rec = export(other); rec.Code == 200 {
		return errors.New("izvoz u folder koji nije prazan")
	}
	// the panel's description has no contact (it comes from the business details)
	var g struct {
		Site json.RawMessage `json:"site"`
	}
	rec = httptest.NewRecorder()
	n.apiGBuilder(rec, httptest.NewRequest("GET", "/api/graditelj", nil))
	json.Unmarshal(rec.Body.Bytes(), &g)
	if len(g.Site) == 0 || strings.Contains(string(g.Site), "063 111 222") {
		return errors.New("opis sajta u panelu: " + string(g.Site))
	}
	// 0.39.0: published from the builder: no other template, no deleting
	if st, _ := n.gPubState(); st != "builder" || start("restoran") != http.StatusConflict || n.deleteGSite(nil) == nil {
		return fmt.Errorf("objavljen sajt iz graditelja nije zaključan: %s", st)
	}
	setOff(true)
	// 0.34.0: delete the site with its collection (something not of the site is refused)
	var list struct {
		Items []gDelItem `json:"items"`
	}
	rec = httptest.NewRecorder()
	n.apiGBuilderDelete(rec, httptest.NewRequest("GET", "/api/graditelj/obrisi", nil))
	json.Unmarshal(rec.Body.Bytes(), &list)
	has := false
	for _, x := range list.Items {
		has = has || (x.Kind == "kolekcija" && x.Name == coll && x.Count > 0 && x.Mine)
	}
	if !has {
		return errors.New("brisanje: nema kolekcije usluge u spisku: " + rec.Body.String())
	}
	rec = httptest.NewRecorder()
	n.apiGBuilderDelete(rec, httptest.NewRequest("POST", "/api/graditelj/obrisi", strings.NewReader(`{"items":[{"kind":"kolekcija","name":"tudja"}]}`)))
	if rec.Code == 200 {
		return errors.New("brisanje tuđe kolekcije")
	}
	rec = httptest.NewRecorder()
	n.apiGBuilderDelete(rec, httptest.NewRequest("POST", "/api/graditelj/obrisi", strings.NewReader(`{"items":[{"kind":"kolekcija","name":"`+coll+`"}]}`)))
	if rec.Code != 200 {
		return fmt.Errorf("brisanje: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := n.loadGSite(); ok {
		return errors.New("sajt iz graditelja nije obrisan")
	}
	if _, ok := n.data.Records(coll); ok {
		return errors.New("kolekcija graditelja nije obrisana")
	}
	if recs, ok := n.data.Records("usluge"); !ok || len(recs) != 1 { // the owner's own stays
		return errors.New("vlasnikova kolekcija usluge nije ostala")
	}
	if _, err := os.Stat(filepath.Join(exp, gLinkFile)); err == nil {
		return errors.New("folder je i dalje povezan")
	}
	if _, err := os.Stat(filepath.Join(exp, "index.html")); err != nil {
		return errors.New("izvezeni folder mora da ostane")
	}
	// 0.36.0: the portfolio starts with its works (three examples), which go with it
	if _, err := n.startGSite("portfolio"); err != nil {
		return err
	}
	if recs, ok := n.data.Records("radovi"); !ok || len(recs) != 3 {
		return errors.New("portfolio: nema primera radova")
	}
	ps, _ := n.loadGSite()
	if !strings.Contains(string(renderGSite(ps, n.gInputFor(n.withBiz(ps), false))["index.html"]), `class="works"`) {
		return errors.New("portfolio: radovi nisu na stranici")
	}
	if err := n.deleteGSite([]gDelItem{{Kind: "kolekcija", Name: "radovi"}, {Kind: "kolekcija", Name: "usluge-2"}, {Kind: "forma", Name: "saradnja"}}); err != nil {
		return fmt.Errorf("portfolio: brisanje: %v", err)
	}
	if _, ok := n.data.Records("radovi"); ok {
		return errors.New("portfolio: radovi nisu obrisani")
	}
	// 0.37.1: the empty site uses nothing: the list is empty (not null), and it can be deleted
	if _, err := n.startGSite("prazno"); err != nil {
		return err
	}
	rec = httptest.NewRecorder()
	n.apiGBuilderDelete(rec, httptest.NewRequest("GET", "/api/graditelj/obrisi", nil))
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		return errors.New("prazan sajt: spisak za brisanje: " + rec.Body.String())
	}
	if err := n.deleteGSite(nil); err != nil {
		return fmt.Errorf("prazan sajt: brisanje: %v", err)
	}
	// 0.37.0: the blog: a page for each post in the exported folder; a post taken out
	// of the Data, its page goes at the next export
	if _, err := n.startGSite("blog"); err != nil {
		return err
	}
	bdir := filepath.Join(t.root, "izvoz-bloga")
	if _, err := n.exportGSite(bdir); err != nil {
		return fmt.Errorf("blog: izvoz: %v", err)
	}
	first := filepath.Join(bdir, "blog", "primer-prvi-tekst-na-blogu", "index.html")
	for _, f := range []string{first, filepath.Join(bdir, "cir", "blog", "primer-kako-se-pise-tekst", "index.html"), filepath.Join(bdir, "blog", "index.html")} {
		if _, err := os.Stat(f); err != nil {
			return errors.New("blog: nema stranice " + f)
		}
	}
	recs, _ := n.data.Records("blog")
	for _, r := range recs {
		if strings.Contains(r.Data["naslov"], "prvi tekst") {
			n.data.Act("blog", "delete", r.ID)
		}
	}
	if _, err := n.exportGSite(bdir); err != nil {
		return fmt.Errorf("blog: ponovni izvoz: %v", err)
	}
	if _, err := os.Stat(first); err == nil {
		return errors.New("blog: stranica obrisanog teksta je ostala")
	}
	if err := n.deleteGSite([]gDelItem{{Kind: "kolekcija", Name: "blog"}, {Kind: "forma", Name: "poruka"}}); err != nil {
		return fmt.Errorf("blog: brisanje: %v", err)
	}
	return nil
}
