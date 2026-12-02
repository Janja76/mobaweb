package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The health report (0.13.29): what the operator otherwise looks for in five
// places, on one card of the admin page. The gateway runs without root, so
// what only root can see comes from the daily server check: moba-nadzor runs
// `moba-provera --brzo` and hands its output to `moba gateway-health`, which
// leaves a summary in the gateway's data folder (with the result of the
// monthly restore probe). The rest the gateway knows itself.

const healthFile = "zdravlje.json"

// healthDisk is replaceable in the self-test.
var healthDisk = diskSpace

type healthSection struct {
	Name  string   `json:"name"`
	OK    int      `json:"ok"`
	Warn  int      `json:"warn"`
	Fail  int      `json:"fail"`
	Lines []string `json:"lines,omitempty"` // only the warnings and problems
}

type serverCheck struct {
	Time     int64           `json:"time"`
	Sections []healthSection `json:"sections"`
	Probe    *backupReport   `json:"probe,omitempty"`
}

// parseServerCheck reads the text of moba-provera: a line without indent opens
// a part, "  ✓", "  !" and "  ✗" are its results.
func parseServerCheck(out string) []healthSection {
	var secs []healthSection
	cur := -1
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		mark, rest, _ := strings.Cut(t, " ")
		if ln == t && mark != "✓" && mark != "!" && mark != "✗" {
			secs = append(secs, healthSection{Name: t})
			cur = len(secs) - 1
			continue
		}
		if cur < 0 {
			secs = append(secs, healthSection{Name: "Opšte"})
			cur = 0
		}
		s := &secs[cur]
		switch mark {
		case "✓":
			s.OK++
		case "!":
			s.Warn++
			s.Lines = append(s.Lines, "! "+rest)
		case "✗":
			s.Fail++
			s.Lines = append(s.Lines, "✗ "+rest)
		}
	}
	out2 := secs[:0]
	for _, s := range secs {
		if s.OK+s.Warn+s.Fail > 0 {
			out2 = append(out2, s)
		}
	}
	return out2
}

// writeServerCheck: `moba gateway-health`, called by moba-nadzor (root).
func writeServerCheck(dataDir string, in io.Reader, probeFile string, now time.Time) error {
	b, err := io.ReadAll(io.LimitReader(in, 1<<20))
	if err != nil {
		return err
	}
	c := serverCheck{Time: now.Unix(), Sections: parseServerCheck(string(b))}
	if probeFile != "" {
		if pb, err := os.ReadFile(probeFile); err == nil { // #nosec G304 -- fajl koji mu da moba-nadzor
			var p backupReport
			if json.Unmarshal(pb, &p) == nil && p.Checked > 0 {
				c.Probe = &p
			}
		}
	}
	j, _ := json.Marshal(c)
	p := filepath.Join(dataDir, healthFile)
	if err := os.WriteFile(p+".tmp", j, 0o644); err != nil { // #nosec G306 -- samo zbir provere, čita ga kapija (drugi korisnik)
		return err
	}
	return os.Rename(p+".tmp", p)
}

type healthRow struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	State string   `json:"state"` // ok / warn / bad
	Text  string   `json:"text"`
	At    int64    `json:"at,omitempty"` // when it was checked (the page shows "pre 5 h")
	Lines []string `json:"lines,omitempty"`
}

var stateRank = map[string]int{"ok": 0, "warn": 1, "bad": 2}

// healthReport puts together what is known now; overall is the worst row.
func (g *Gateway) healthReport(now time.Time) (rows []healthRow, overall string) {
	n := now.Unix()
	var chk *serverCheck
	if b, err := os.ReadFile(filepath.Join(g.dataDir, healthFile)); err == nil {
		var c serverCheck
		if json.Unmarshal(b, &c) == nil && c.Time > 0 {
			chk = &c
		}
	}
	section := func(name string) *healthSection {
		if chk == nil {
			return nil
		}
		for i := range chk.Sections {
			if chk.Sections[i].Name == name {
				return &chk.Sections[i]
			}
		}
		return nil
	}
	fromSection := func(key, label, name, okText string) {
		s := section(name)
		r := healthRow{Key: key, Label: label}
		switch {
		case s == nil:
			r.State, r.Text = "warn", "nema podataka iz dnevne provere"
		case s.Fail > 0:
			r.State, r.Text, r.Lines = "bad", fmt.Sprintf("%d %s", s.Fail, plural(s.Fail, "problem", "problema", "problema")), s.Lines
		case s.Warn > 0:
			r.State, r.Text, r.Lines = "warn", fmt.Sprintf("%d %s", s.Warn, plural(s.Warn, "upozorenje", "upozorenja", "upozorenja")), s.Lines
		default:
			r.State, r.Text = "ok", okText
		}
		if chk != nil {
			r.At = chk.Time
		}
		rows = append(rows, r)
	}

	// 1. the daily server check as a whole
	r := healthRow{Key: "provera", Label: "Dnevna provera servera"}
	if chk == nil {
		r.State, r.Text = "warn", "još nema izveštaja; stiže posle prve jutarnje provere (moba-nadzor) na serveru sa ovom verzijom"
	} else {
		ok, w, f := 0, 0, 0
		for _, s := range chk.Sections {
			ok, w, f = ok+s.OK, w+s.Warn, f+s.Fail
			for _, l := range s.Lines {
				r.Lines = append(r.Lines, s.Name+": "+l)
			}
		}
		r.At = chk.Time
		r.Text = fmt.Sprintf("%d u redu, %d %s, %d %s", ok, w, plural(w, "upozorenje", "upozorenja", "upozorenja"), f, plural(f, "problem", "problema", "problema"))
		switch {
		case n-chk.Time > 36*3600:
			r.State, r.Text = "warn", "poslednji izveštaj je stariji od dan i po; proveri tajmer: systemctl status moba-nadzor.timer"
		case f > 0:
			r.State = "bad"
		case w > 0:
			r.State = "warn"
		default:
			r.State = "ok"
		}
	}
	rows = append(rows, r)

	// 2. the nightly backup (moba-kopija leaves backup-status.json)
	r = healthRow{Key: "kopija", Label: "Rezervna kopija"}
	var bk struct {
		Time       int64  `json:"time"`
		LocalOK    bool   `json:"local_ok"`
		Remote     string `json:"remote"`
		RemoteOK   bool   `json:"remote_ok"`
		RemoteSize string `json:"remote_size"`
		RemoteErr  string `json:"remote_error"`
	}
	if b, err := os.ReadFile(filepath.Join(g.dataDir, "backup-status.json")); err != nil || json.Unmarshal(b, &bk) != nil || bk.Time == 0 {
		r.State, r.Text = "bad", "nema podataka o kopiji (moba-kopija još nije radila)"
	} else {
		r.At = bk.Time
		switch {
		case !bk.LocalOK:
			r.State, r.Text = "bad", "kopija na serveru nije uspela"
		case n-bk.Time > 30*3600:
			r.State, r.Text = "bad", "poslednja kopija je starija od 30 sati; proveri: systemctl status moba-kopija.timer"
		case bk.Remote == "off" || bk.Remote == "":
			r.State, r.Text = "warn", "samo na serveru; oblak nije podešen (instaliraj.sh kopija-r2)"
		case !bk.RemoteOK:
			r.State, r.Text = "bad", "na serveru je, u oblak nije stigla"
			if bk.RemoteErr != "" {
				r.Lines = []string{bk.RemoteErr}
			}
		default:
			r.State, r.Text = "ok", "na serveru i u oblaku"
			if bk.RemoteSize != "" {
				r.Text += " (" + bk.RemoteSize + ")"
			}
		}
	}
	rows = append(rows, r)

	// 3. the monthly restore probe
	r = healthRow{Key: "proba", Label: "Proba oporavka iz kopije"}
	switch {
	case chk == nil || chk.Probe == nil:
		r.State, r.Text = "warn", "još nema rezultata (radi se prvog u mesecu; odmah: sudo moba-proba-kopije)"
	default:
		p := chk.Probe
		r.At = p.Checked
		switch {
		case !p.OK:
			r.State, r.Text, r.Lines = "bad", "kopija nije prošla probu", p.Problems
		case n-p.Checked > 40*86400:
			r.State, r.Text = "warn", "poslednja proba je starija od 40 dana; proveri: systemctl status moba-proba-kopije.timer"
		default:
			r.State, r.Text = "ok", fmt.Sprintf("kopija se otvara: %d od %d sajtova ispravno, %d imena", p.SitesOK, p.Sites, p.Names)
		}
	}
	rows = append(rows, r)

	// 4–5. from the daily check: DNS, certificates and reachability
	fromSection("dns", "DNS", "DNS", "sva imena vode na ovaj server")
	fromSection("https", "Dostupnost i sertifikati", "HTTPS i sertifikati", "sajtovi i upravljanje odgovaraju preko HTTPS-a, sertifikati važe")

	// 5b. the main domain's certificate, as Caddy holds it now (checked hourly; 0.28.0)
	if d, ok := g.certDays(); ok {
		r = healthRow{Key: "sertifikat", Label: "Sertifikat glavnog domena", At: n}
		switch {
		case d < 7:
			r.State, r.Text = "bad", fmt.Sprintf("ističe za %d dana; Caddy ga nije obnovio (journalctl -u caddy)", d)
		case d < 14:
			r.State, r.Text = "warn", fmt.Sprintf("ističe za %d dana; Caddy treba sam da ga obnovi", d)
		default:
			r.State, r.Text = "ok", fmt.Sprintf("važi još %d dana", d)
		}
		rows = append(rows, r)
	}

	// 6. disk, as the gateway sees it now
	free, total := healthDisk(g.dataDir)
	r = healthRow{Key: "disk", Label: "Prostor na disku", At: n}
	switch {
	case total == 0:
		r.State, r.Text = "ok", "nepoznato na ovom sistemu"
	case g.disk.critical():
		r.State, r.Text = "bad", fmt.Sprintf("pun: slobodno %s od %s; nove objave se odbijaju", sizeText(free), sizeText(total))
	case free*100 < total*15:
		r.State, r.Text = "warn", fmt.Sprintf("slobodno %s od %s (manje od 15%%)", sizeText(free), sizeText(total))
	default:
		r.State, r.Text = "ok", fmt.Sprintf("slobodno %s od %s", sizeText(free), sizeText(total))
	}
	rows = append(rows, r)

	// 7. refused visits (overload) since the start
	r = healthRow{Key: "odbijeno", Label: "Odbijene posete (preopterećenje)", At: n}
	if s := g.visits.shed.Load(); s > 0 {
		r.State, r.Text = "warn", fmt.Sprintf("%d od pokretanja kapije", s)
	} else {
		r.State, r.Text = "ok", "nijedna od pokretanja kapije"
	}
	rows = append(rows, r)

	// 8. the program
	r = healthRow{Key: "verzija", Label: "Kapija", State: "ok", Text: "v" + version + ", " + goVersion(), At: g.started.Unix()}
	if m := g.maint.get(); m.On {
		r.State, r.Text = "warn", "v"+version+", održavanje je uključeno"
	}
	rows = append(rows, r)

	overall = "ok"
	for _, x := range rows {
		if stateRank[x.State] > stateRank[overall] {
			overall = x.State
		}
	}
	return rows, overall
}

func sizeText(b int64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%d MB", b>>20)
}

// adminHealth: GET /_moba/admin/zdravlje
func (g *Gateway) adminHealth(w http.ResponseWriter, r *http.Request) {
	rows, overall := g.healthReport(time.Now())
	writeJSON(w, map[string]any{"rows": rows, "overall": overall, "now": time.Now().Unix()})
}
