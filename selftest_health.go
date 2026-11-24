package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// healthCard (0.13.29): the daily server check leaves its summary for the
// admin page; together with the backup status, the restore probe, the disk and
// the program it becomes one report, and the worst row decides its colour.
func (t *selfTest) healthCard() error {
	g := t.g
	dir := g.dataDir
	bs := filepath.Join(dir, "backup-status.json")
	defer os.Remove(bs)
	defer os.Remove(filepath.Join(dir, healthFile))
	defer g.maint.set(Maintenance{})
	defer func(d func(string) (int64, int64)) { healthDisk = d }(healthDisk)
	healthDisk = func(string) (int64, int64) { return 60 << 30, 100 << 30 }
	now := time.Now()
	row := func(key string) (healthRow, string) {
		rows, overall := g.healthReport(now)
		for _, r := range rows {
			if r.Key == key {
				return r, overall
			}
		}
		return healthRow{}, overall
	}
	out := "Bezbednost servera\n  ✓ ključevi isti\n\nProgram i servisi\n  ✓ kapija radi\n  ! stara verzija Caddy-ja\n\nDNS\n  ✓ mobaweb.rs → 1.2.3.4 (ovaj server)\n  (zapis za www ide preko Cloudflare-a)\n  ✓ www.mobaweb.rs → 1.2.3.4\n\nHTTPS i sertifikati\n  ✗ sertifikat za mobaweb.net ističe za 3 dana\n  ✓ sajt odgovara\n\nPrazan deo\n"
	secs := parseServerCheck(out)
	if len(secs) != 4 || secs[1].Name != "Program i servisi" || secs[2].Name != "DNS" || secs[2].OK != 2 || secs[1].OK != 1 || secs[1].Warn != 1 || secs[3].Fail != 1 ||
		len(secs[3].Lines) != 1 || !strings.HasPrefix(secs[3].Lines[0], "✗ sertifikat") {
		return fmt.Errorf("čitanje provere servera: %+v", secs)
	}

	// nothing yet: no check, no backup, no probe
	if r, _ := row("provera"); r.State != "warn" {
		return fmt.Errorf("bez izveštaja provere: %+v", r)
	}
	if r, overall := row("kopija"); r.State != "bad" || overall != "bad" {
		return fmt.Errorf("bez kopije: %+v %s", r, overall)
	}
	if r, _ := row("proba"); r.State != "warn" {
		return fmt.Errorf("bez probe oporavka: %+v", r)
	}

	// the daily check with a monthly probe that passed
	probe := filepath.Join(t.root, "proba-kopije.json")
	pr, _ := json.Marshal(backupReport{File: "oblak: nedeljno/k", Checked: now.Add(-5 * 24 * time.Hour).Unix(), Sites: 4, SitesOK: 4, Names: 3, OK: true})
	os.WriteFile(probe, pr, 0o600)
	if err := writeServerCheck(dir, strings.NewReader(out), probe, now.Add(-2*time.Hour)); err != nil {
		return err
	}
	os.WriteFile(bs, []byte(fmt.Sprintf(`{"time":%d,"local_ok":true,"remote":"r2","remote_ok":true,"remote_size":"12 MiB","remote_error":""}`, now.Add(-3*time.Hour).Unix())), 0o644)
	if r, _ := row("provera"); r.State != "bad" || len(r.Lines) != 2 || !strings.Contains(r.Lines[0], "Program i servisi: ! stara verzija") {
		return fmt.Errorf("izveštaj provere sa problemom: %+v", r)
	}
	if r, _ := row("dns"); r.State != "ok" {
		return fmt.Errorf("DNS bez problema: %+v", r)
	}
	if r, _ := row("https"); r.State != "bad" || len(r.Lines) != 1 {
		return fmt.Errorf("sertifikat koji ističe: %+v", r)
	}
	if r, _ := row("kopija"); r.State != "ok" || !strings.Contains(r.Text, "12 MiB") {
		return fmt.Errorf("uspela kopija: %+v", r)
	}
	if r, _ := row("proba"); r.State != "ok" || !strings.Contains(r.Text, "4 od 4") {
		return fmt.Errorf("uspela proba oporavka: %+v", r)
	}

	// all good: the whole report is green
	good := strings.ReplaceAll(strings.ReplaceAll(out, "  ✗ sertifikat za mobaweb.net ističe za 3 dana\n", ""), "  ! stara verzija Caddy-ja\n", "")
	writeServerCheck(dir, strings.NewReader(good), probe, now.Add(-time.Hour))
	if r, overall := row("provera"); r.State != "ok" || overall != "ok" {
		rows, _ := g.healthReport(now)
		return fmt.Errorf("sve u redu, a izveštaj nije zelen: %+v %s %+v", r, overall, rows)
	}

	// each kind of trouble shows
	cases := []struct {
		name, key, want string
		set             func()
	}{
		{"stara provera", "provera", "warn", func() { writeServerCheck(dir, strings.NewReader(good), probe, now.Add(-40*time.Hour)) }},
		{"kopija stara 2 dana", "kopija", "bad", func() {
			os.WriteFile(bs, []byte(fmt.Sprintf(`{"time":%d,"local_ok":true,"remote":"r2","remote_ok":true}`, now.Add(-48*time.Hour).Unix())), 0o644)
		}},
		{"kopija na serveru pala", "kopija", "bad", func() {
			os.WriteFile(bs, []byte(fmt.Sprintf(`{"time":%d,"local_ok":false,"remote":"off","remote_ok":false}`, now.Unix())), 0o644)
		}},
		{"oblak nije podešen", "kopija", "warn", func() {
			os.WriteFile(bs, []byte(fmt.Sprintf(`{"time":%d,"local_ok":true,"remote":"off","remote_ok":false}`, now.Unix())), 0o644)
		}},
		{"oblak odbio", "kopija", "bad", func() {
			os.WriteFile(bs, []byte(fmt.Sprintf(`{"time":%d,"local_ok":true,"remote":"r2","remote_ok":false,"remote_error":"NotImplemented"}`, now.Unix())), 0o644)
		}},
		{"proba pala", "proba", "bad", func() {
			b, _ := json.Marshal(backupReport{Checked: now.Unix(), Problems: []string{"sajt x: oštećen paket"}})
			os.WriteFile(probe, b, 0o600)
			writeServerCheck(dir, strings.NewReader(good), probe, now)
		}},
		{"proba stara", "proba", "warn", func() {
			b, _ := json.Marshal(backupReport{Checked: now.Add(-45 * 24 * time.Hour).Unix(), OK: true})
			os.WriteFile(probe, b, 0o600)
			writeServerCheck(dir, strings.NewReader(good), probe, now)
		}},
		{"disk skoro pun", "disk", "warn", func() { healthDisk = func(string) (int64, int64) { return 10 << 30, 100 << 30 } }},
		{"održavanje", "verzija", "warn", func() { g.maint.set(Maintenance{On: true, Since: now.Unix(), Until: now.Add(time.Hour).Unix()}) }},
	}
	for _, c := range cases {
		c.set()
		r, overall := row(c.key)
		if r.State != c.want || stateRank[overall] < stateRank[c.want] {
			return fmt.Errorf("%s: %s je %q (ukupno %q), a treba %q", c.name, c.key, r.State, overall, c.want)
		}
	}
	// the cloud error of the backup is shown (set by "oblak odbio" above)
	os.WriteFile(bs, []byte(fmt.Sprintf(`{"time":%d,"local_ok":true,"remote":"r2","remote_ok":false,"remote_error":"NotImplemented"}`, now.Unix())), 0o644)
	if r, _ := row("kopija"); len(r.Lines) != 1 || r.Lines[0] != "NotImplemented" {
		return fmt.Errorf("greška oblaka se ne vidi: %+v", r)
	}

	// the admin page gets it as JSON
	rec := httptest.NewRecorder()
	g.adminHealth(rec, httptest.NewRequest(http.MethodGet, "/_moba/admin/zdravlje", nil))
	var res struct {
		Rows    []healthRow `json:"rows"`
		Overall string      `json:"overall"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &res) != nil || len(res.Rows) != 8 || res.Overall == "" {
		return fmt.Errorf("upravljanje: %d %s", rec.Code, rec.Body.String())
	}
	// and the summary never goes into the gateway's backup
	tgz, err := g.gatewayArchive(true)
	if err != nil {
		return err
	}
	if tarHas(tgz, healthFile) {
		return fmt.Errorf("%s je u rezervnoj kopiji kapije", healthFile)
	}
	return nil
}
