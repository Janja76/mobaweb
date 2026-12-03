package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// builderSite (0.31.0): a site of a kind is made (publishing waits for the
// account, 0.31.1), published through the
// gateway in both scripts, follows a price changed in the Data, and the owner
// goes back to the folder the site was published from before.
func (t *selfTest) builderSite() error {
	n := t.owner
	n.mu.Lock()
	prevDir, prevBiz := n.settings.SiteDir, n.settings.SEOBiz
	n.settings.SEOBiz = SEOBiz{Name: "Salon Proba", Street: "Glavna 1", City: "Požega", Phone: "063 111 222", Hours: "Mo-Fr 09:00-20:00, Sa 09:00-15:00"}
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		n.settings.SiteDir, n.settings.SEOBiz = prevDir, prevBiz
		n.saveSettings()
		n.mu.Unlock()
		n.Publish(prevDir)
	}()
	if _, err := n.startGSite("frizer"); err != nil {
		return err
	}
	// 0.31.1: free to build, but publishing waits for the account (and the folder stays)
	n.mu.Lock()
	acc := n.account
	n.account = &AccountInfo{NeedUser: true}
	n.mu.Unlock()
	rec := httptest.NewRecorder()
	n.apiGBuilderPublish(rec, httptest.NewRequest("POST", "/api/graditelj/objavi", nil))
	n.mu.Lock()
	n.account = acc
	dirNow := n.settings.SiteDir
	n.mu.Unlock()
	if rec.Code != 403 || dirNow != prevDir {
		return fmt.Errorf("objava bez naloga: %d, folder %s", rec.Code, dirNow)
	}
	rec = httptest.NewRecorder()
	n.apiGBuilderPublish(rec, httptest.NewRequest("POST", "/api/graditelj/objavi", nil))
	if rec.Code != 200 {
		return fmt.Errorf("objava sajta iz graditelja: %d %s", rec.Code, rec.Body.String())
	}
	if err := expectPage(t, 200, "Salon Proba", t.site(), "/"); err != nil {
		return err
	}
	for _, want := range []string{"Žensko šišanje", "1.800 din", `"@type":"HairSalon"`, "Zakaži termin"} {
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
	// a new price in the Data: the page follows by itself
	if _, err := n.data.Upsert("usluge", "", map[string]string{"naziv": "Pletenice", "cena": "2.222 din", "kategorija": "Šišanje"}); err != nil {
		return err
	}
	n.dataChanged()
	if err := until(20*time.Second, "nova cena na sajtu", func() bool {
		a, err := t.page(t.site(), "/")
		return err == nil && strings.Contains(a.body, "2.222 din")
	}); err != nil {
		return err
	}
	// 0.33.0: export to a folder: needs the account, an empty folder, and gives plain files
	exp := filepath.Join(t.root, "izvoz-sajta")
	n.mu.Lock()
	n.account = &AccountInfo{NeedUser: true}
	n.mu.Unlock()
	rec = httptest.NewRecorder()
	n.apiGBuilderExport(rec, httptest.NewRequest("POST", "/api/graditelj/izvezi", strings.NewReader(`{"dir":`+strconv.Quote(exp)+`}`)))
	n.mu.Lock()
	n.account = acc
	n.mu.Unlock()
	if rec.Code != 403 {
		return fmt.Errorf("izvoz bez naloga: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	n.apiGBuilderExport(rec, httptest.NewRequest("POST", "/api/graditelj/izvezi", strings.NewReader(`{"dir":`+strconv.Quote(exp)+`}`)))
	if rec.Code != 200 {
		return fmt.Errorf("izvoz: %d %s", rec.Code, rec.Body.String())
	}
	for _, f := range []string{"index.html", "cir/index.html", "sajt.css", "PROCITAJ.txt"} {
		if _, err := os.Stat(filepath.Join(exp, f)); err != nil {
			return fmt.Errorf("u izvozu nema %s", f)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(exp, "index.html")); !strings.Contains(string(b), "2.222 din") {
		return errors.New("izvoz nema cene iz Podataka")
	}
	rec = httptest.NewRecorder()
	n.apiGBuilderExport(rec, httptest.NewRequest("POST", "/api/graditelj/izvezi", strings.NewReader(`{"dir":`+strconv.Quote(exp)+`}`)))
	if rec.Code == 200 {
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
	return nil
}
