package main

import (
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"time"
)

// GET/POST /api/racunar (0.29.0): the program on this computer. {autostart}
// turns starting with the computer on or off; {quit:true} closes Moba (on
// Windows the icon by the clock does both).
func (n *Node) apiComputer(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct {
			Autostart *bool `json:"autostart"`
			Quit      bool  `json:"quit"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		if req.Quit {
			n.logf("Moba je zatvorena iz panela")
			writeJSON(w, map[string]any{"ok": true})
			go func() {
				time.Sleep(300 * time.Millisecond)
				quitApp()
			}()
			return
		}
		if req.Autostart != nil {
			if err := setAutostart(*req.Autostart); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
	} else if r.Method != http.MethodGet {
		http.Error(w, "GET/POST", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, map[string]any{"os": runtime.GOOS, "autostart": autostartEnabled(), "translocated": translocated(exePath)})
}
