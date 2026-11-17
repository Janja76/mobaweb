package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Command line for developers. When Moba is running (tray or "moba node"),
// the commands go through its panel on this computer, using the address and
// token Moba writes to panel.json in its data folder (readable only by the
// user). Otherwise they work on the data folder directly.

type panelFile struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
}

func writePanelFile(dataDir, addr string) {
	b, _ := json.Marshal(panelFile{addr, panelCLIToken})
	os.WriteFile(filepath.Join(dataDir, "panel.json"), b, 0o600)
}

type panelClient struct {
	base, token string
	c           *http.Client
}

// runningPanel: the panel of a Moba that runs right now with this data folder.
func runningPanel(dataDir string) *panelClient {
	b, err := os.ReadFile(filepath.Join(dataDir, "panel.json"))
	if err != nil {
		return nil
	}
	var pf panelFile
	if json.Unmarshal(b, &pf) != nil || pf.Addr == "" {
		return nil
	}
	pc := &panelClient{base: "http://" + pf.Addr, token: pf.Token, c: &http.Client{Timeout: 5 * time.Minute}}
	var st struct {
		Site string `json:"site"`
	}
	if pc.get("/api/status", &st) != nil || st.Site == "" {
		return nil
	}
	if id, err := loadOrCreateIdentity(dataDir); err != nil || id.SiteID() != st.Site {
		return nil // another Moba (other data folder) on that port
	}
	return pc
}

func (pc *panelClient) get(p string, out any) error {
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(pc.base + p)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return decodeResp(resp, out)
}

func (pc *panelClient) post(p string, in, out any) error {
	b, _ := json.Marshal(in)
	req, _ := http.NewRequest(http.MethodPost, pc.base+p, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Moba-Panel", pc.token)
	resp, err := pc.c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return decodeResp(resp, out)
}

func decodeResp(resp *http.Response, out any) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return errors.New(strings.TrimSpace(string(b)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

func readNodeSettings(dataDir string) Settings {
	var s Settings
	if b, err := os.ReadFile(filepath.Join(dataDir, "settings.json")); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func cliFlags(name string, args []string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	data := fs.String("data", defaultDataDir("node"), "folder za podatke čvora")
	return fs, data
}

// moba publish [folder]
func cliPublish(args []string) {
	fs := flag.NewFlagSet("publish", flag.ExitOnError)
	gw := fs.String("gateway", cliDefaultGateway(), "adresa kapije")
	data := fs.String("data", defaultDataDir("node"), "folder za podatke čvora")
	force := fs.Bool("force", false, "objavi i kad provera nađe greške")
	fs.Parse(args)
	dir := fs.Arg(0)
	if dir == "" {
		dir = readNodeSettings(*data).SiteDir
	}
	if dir == "" {
		fatal("navedi folder sa sajtom: moba publish <folder>")
	}
	if rep, err := checkSite(dir); err == nil {
		printCheck(rep, false)
		if rep.Errors > 0 && !*force {
			fmt.Println("Nije objavljeno zbog grešaka. Popravi ih ili pokreni sa -force.")
			os.Exit(1)
		}
	}
	if pc := runningPanel(*data); pc != nil {
		var r struct {
			Files   int    `json:"files"`
			Warning string `json:"warning"`
		}
		abs, _ := filepath.Abs(dir)
		if err := pc.post("/api/publish", map[string]string{"dir": abs}, &r); err != nil {
			fatal(err)
		}
		if r.Warning != "" {
			fmt.Printf("Kapija nije prihvatila objavu: %s\n", r.Warning)
			os.Exit(2)
		}
		fmt.Printf("Objavljeno preko Mobe koja radi: %d fajlova\n", r.Files)
		return
	}
	n, err := newNode(nodeConfig{dataDir: *data, gateway: *gw, maxSiteMB: defaultMaxSiteMB})
	if err != nil {
		fatal(err)
	}
	m, err := n.Publish(dir)
	if err != nil {
		fatal(err)
	}
	if n.publishWarn != "" {
		fmt.Printf("Kapija nije prihvatila objavu: %s\n", n.publishWarn)
		os.Exit(2)
	}
	fmt.Printf("Objavljeno: %s (%d fajlova)\n", m.Site, len(m.Files))
}

// moba check [folder]
func cliCheck(args []string) {
	fs, data := cliFlags("check", args)
	fs.Parse(args)
	dir := fs.Arg(0)
	if dir == "" {
		dir = readNodeSettings(*data).SiteDir
	}
	if dir == "" {
		fatal("navedi folder sa sajtom: moba check <folder>")
	}
	rep, err := checkSite(dir)
	if err != nil {
		fatal(err)
	}
	printCheck(rep, true)
	if rep.Errors > 0 {
		os.Exit(1)
	}
}

func printCheck(r *CheckReport, all bool) {
	names := map[string]string{"error": "GREŠKA", "warn": "UPOZORENJE", "tip": "preporuka"}
	for _, i := range r.Issues {
		if !all && i.Level == "tip" {
			continue
		}
		f := i.File
		if f == "" {
			f = "-"
		}
		fmt.Printf("%-11s %s: %s\n", names[i.Level], f, i.Msg)
	}
	if r.More > 0 {
		fmt.Printf("… i još %d\n", r.More)
	}
	fmt.Printf("Provera: %d stranica, %d fajlova · greške %d · upozorenja %d · preporuke %d\n", r.Pages, r.Files, r.Errors, r.Warns, r.Tips)
}

// moba status
func cliStatus(args []string) {
	fs, data := cliFlags("status", args)
	fs.Parse(args)
	pc := runningPanel(*data)
	if pc == nil {
		s := readNodeSettings(*data)
		id, err := loadOrCreateIdentity(*data)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("Moba sada ne radi.\nidentitet: %s\nfolder:    %s\n", id.SiteID(), orDash(s.SiteDir))
		if s.LastPublished != 0 {
			fmt.Printf("objavljeno: %s\n", fmtVersionTime(s.LastPublished))
		}
		return
	}
	var st struct {
		Site      string `json:"site"`
		Version   string `json:"version"`
		Connected bool   `json:"connected"`
		Gateway   string `json:"gateway"`
		URL       string `json:"url"`
		LastError string `json:"last_error"`
		Own       *struct {
			Version int64 `json:"version"`
			Files   int   `json:"files"`
			KB      int64 `json:"kb"`
		} `json:"own"`
		Account *struct {
			Status string `json:"status"`
			State  string `json:"state"`
			Until  int64  `json:"until"`
		} `json:"account"`
		Settings struct {
			SiteDir string `json:"site_dir"`
			Auto    int    `json:"auto_publish"`
		} `json:"settings"`
	}
	if err := pc.get("/api/status", &st); err != nil {
		fatal(err)
	}
	conn := "nije povezano"
	if st.Connected {
		conn = "povezano"
	}
	fmt.Printf("Moba %s radi · panel %s\n", st.Version, pc.base)
	fmt.Printf("identitet: %s\nkapija:    %s (%s)\n", st.Site, st.Gateway, conn)
	if st.URL != "" {
		fmt.Printf("adresa:    %s\n", st.URL)
	}
	fmt.Printf("folder:    %s\n", orDash(st.Settings.SiteDir))
	if st.Own != nil {
		fmt.Printf("objavljeno: %s · %d fajlova · %d KB\n", fmtVersionTime(st.Own.Version), st.Own.Files, st.Own.KB)
	} else {
		fmt.Println("objavljeno: još nije")
	}
	if st.Account != nil && st.Account.Until > 0 {
		fmt.Printf("nalog:     %s, važi do %s\n", st.Account.Status, time.Unix(st.Account.Until, 0).Format("02.01.2006."))
	}
	if st.Settings.Auto > 0 {
		fmt.Printf("automatska objava: %d s posle izmene\n", st.Settings.Auto)
	}
	if !st.Connected && st.LastError != "" {
		fmt.Printf("greška:    %s\n", st.LastError)
	}
}

// moba history
func cliHistory(args []string) {
	fs, data := cliFlags("history", args)
	fs.Parse(args)
	rows, cur := cliHistoryRows(*data)
	if len(rows) == 0 {
		fmt.Println("Istorija je prazna: još nema objava sa ovom verzijom Mobe.")
		return
	}
	for i, r := range rows {
		mark := " "
		if r.Version == cur {
			mark = "*"
		}
		ch := []string{}
		if r.First {
			ch = append(ch, "najstarija sačuvana")
		} else {
			if len(r.Change.Added) > 0 {
				ch = append(ch, fmt.Sprintf("+%d", len(r.Change.Added)))
			}
			if len(r.Change.Changed) > 0 {
				ch = append(ch, fmt.Sprintf("~%d", len(r.Change.Changed)))
			}
			if len(r.Change.Removed) > 0 {
				ch = append(ch, fmt.Sprintf("-%d", len(r.Change.Removed)))
			}
		}
		if r.Restored != 0 {
			ch = append(ch, "vraćena od "+fmtVersionTime(r.Restored))
		}
		fmt.Printf("%s %2d  %s  %3d fajlova %6d KB  %s\n", mark, i+1, fmtVersionTime(r.Version), r.Files, r.KB, strings.Join(ch, ", "))
	}
	fmt.Println("* = na mreži · vraćanje: moba rollback <broj>")
}

func cliHistoryRows(dataDir string) ([]HistRow, int64) {
	if pc := runningPanel(dataDir); pc != nil {
		var r struct {
			Versions []HistRow `json:"versions"`
			Current  string    `json:"current"`
		}
		if err := pc.get("/api/history", &r); err != nil {
			fatal(err)
		}
		cur, _ := strconv.ParseInt(r.Current, 10, 64)
		return r.Versions, cur
	}
	s := readNodeSettings(dataDir)
	cur := s.LastPublished
	if s.Unpublished {
		cur = 0
	}
	return openHistory(dataDir).List(), cur
}

// moba rollback <broj>
func cliRollback(args []string) {
	fs := flag.NewFlagSet("rollback", flag.ExitOnError)
	gw := fs.String("gateway", cliDefaultGateway(), "adresa kapije")
	data := fs.String("data", defaultDataDir("node"), "folder za podatke čvora")
	fs.Parse(args)
	k, err := strconv.Atoi(fs.Arg(0))
	rows, _ := cliHistoryRows(*data)
	if err != nil || k < 1 || k > len(rows) {
		fatal(fmt.Sprintf("navedi broj verzije iz „moba history“ (1–%d): moba rollback <broj>", len(rows)))
	}
	ver := rows[k-1].Version
	if pc := runningPanel(*data); pc != nil {
		var r struct {
			Files   int    `json:"files"`
			Warning string `json:"warning"`
		}
		if err := pc.post("/api/history/restore", map[string]string{"version": strconv.FormatInt(ver, 10)}, &r); err != nil {
			fatal(err)
		}
		if r.Warning != "" {
			fmt.Printf("Kapija nije prihvatila objavu: %s\n", r.Warning)
			os.Exit(2)
		}
	} else {
		n, err := newNode(nodeConfig{dataDir: *data, gateway: *gw, maxSiteMB: defaultMaxSiteMB})
		if err != nil {
			fatal(err)
		}
		if _, err := n.restoreVersion(ver); err != nil {
			fatal(err)
		}
		if n.publishWarn != "" {
			fmt.Printf("Kapija nije prihvatila objavu: %s\n", n.publishWarn)
			os.Exit(2)
		}
	}
	fmt.Printf("Na mreži je verzija od %s. Folder nije menjan; sledeće „moba publish“ ponovo objavljuje folder.\n", fmtVersionTime(ver))
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
