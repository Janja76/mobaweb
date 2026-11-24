package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A newer Moba started while an older one runs: the older one is asked to
// close (with the panel key it left in the data folder, readable only by this
// user), and the newer one takes its place. The same or an older version just
// opens the running Moba's panel, as before.

// panelTokenPath is replaceable in the self-test.
var panelTokenPath = func() string { return filepath.Join(defaultDataDir("node"), "panel.token") }

func savePanelToken() { os.WriteFile(panelTokenPath(), []byte(panelCLIToken), 0o600) }

// replaceOlder: true when an older running Moba has closed and its ports are free.
func replaceOlder(panelURL, panelAddr string) bool {
	older, asked := olderRunning(panelURL)
	if !older {
		return false
	}
	if !asked && !forceCloseOld(panelAddr) {
		tellCannotReplace()
		return false
	}
	for i := 0; i < 75; i++ { // up to 15 s for it to close
		time.Sleep(200 * time.Millisecond)
		if portFree(panelAddr) && portFree("127.0.0.1:8080") {
			return true
		}
	}
	return false
}

// askOlderToQuit: the Moba answering at panelURL is older than this one and
// has agreed to close.
func askOlderToQuit(panelURL string) bool {
	_, asked := olderRunning(panelURL)
	return asked
}

// olderRunning: whether the Moba answering at panelURL is older than this one,
// and whether it agreed to close (versions before 0.10.20 cannot be asked).
func olderRunning(panelURL string) (older, agreed bool) {
	c := &http.Client{Timeout: 3 * time.Second}
	// the running Moba's local key: with a panel password (0.10.29+) its status
	// needs it, otherwise it answers "log in" and looks like no Moba at all
	tok, _ := os.ReadFile(panelTokenPath())
	sreq, _ := http.NewRequest("GET", panelURL+"api/status", nil) // #nosec G704 -- adresa je lokalni panel 127.0.0.1
	if t := strings.TrimSpace(string(tok)); t != "" {
		sreq.Header.Set("X-Moba-Panel", t)
	}
	resp, err := c.Do(sreq) // #nosec G704 -- adresa je lokalni panel 127.0.0.1
	if err != nil {
		return false, false
	}
	var st struct {
		Version string `json:"version"`
	}
	json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if st.Version == "" || !newerVersion(myVersion, st.Version) {
		return false, false
	}
	if len(tok) == 0 {
		return true, false
	}
	req, _ := http.NewRequest("POST", panelURL+"api/quit", strings.NewReader(`{"version":"`+myVersion+`"}`)) // #nosec G704 -- adresa je lokalni panel 127.0.0.1
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Moba-Panel", strings.TrimSpace(string(tok)))
	resp, err = c.Do(req) // #nosec G704 -- adresa je lokalni panel 127.0.0.1
	if err != nil {
		return true, false
	}
	resp.Body.Close()
	return true, resp.StatusCode == http.StatusOK
}

// myVersion: this program's version (replaceable in the self-test).
var myVersion = version

// quitApp closes this Moba (the tray icon too). Replaceable in tests.
var quitApp = func() {
	trayCleanup()
	os.Exit(0)
}

// POST /api/quit: a newer Moba takes over.
func (n *Node) apiQuit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, "loš zahtev", http.StatusBadRequest)
		return
	}
	n.logf("pokrenuta je nova verzija Mobe (%s); ova (%s) se zatvara", req.Version, version)
	writeJSON(w, map[string]any{"ok": true})
	go func() {
		time.Sleep(300 * time.Millisecond)
		quitApp()
	}()
}

// quitRunning: the Moba answering on the panel, of any version, is asked to
// close (setup replaces its program); true when its ports are free.
func quitRunning(panelURL, panelAddr string) bool {
	if portFree(panelAddr) {
		return true
	}
	tok, _ := os.ReadFile(panelTokenPath())
	asked := false
	if t := strings.TrimSpace(string(tok)); t != "" {
		c := &http.Client{Timeout: 3 * time.Second}
		req, _ := http.NewRequest("POST", panelURL+"api/quit", strings.NewReader(`{"version":"`+myVersion+`"}`)) // #nosec G704 -- adresa je lokalni panel 127.0.0.1
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Moba-Panel", t)
		if resp, err := c.Do(req); err == nil { // #nosec G704 -- adresa je lokalni panel 127.0.0.1
			asked = resp.StatusCode == http.StatusOK
			resp.Body.Close()
		}
	}
	if !asked && !forceCloseOld(panelAddr) {
		return false
	}
	for i := 0; i < 75; i++ {
		if portFree(panelAddr) && portFree("127.0.0.1:8080") {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}
