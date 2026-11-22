package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// The site's account on the gateway's site (0.12.0), from the Moba panel:
// open it (e-mail + password, signed with the site key), resend the
// confirmation, change the password, take the site off the account.

func (n *Node) nalogCall(action, email, pw string) (UserStatus, error) {
	var st UserStatus
	b, _ := json.Marshal(signNalogReq(n.id, action, email, pw)) // #nosec G117 -- lozinka se namerno šalje kapiji (preko HTTPS-a) da bi se napravio nalog
	resp, err := n.client.Post(n.gw()+"/_moba/api/nalog", "application/json", bytes.NewReader(b))
	if err != nil {
		return st, errors.New("kapija nije dostupna")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode == http.StatusNotFound {
		return st, errors.New("kapija još nema naloge na sajtu (starija verzija kapije)")
	}
	if resp.StatusCode != 200 {
		return st, errors.New(strings.TrimSpace(string(raw)))
	}
	err = json.Unmarshal(raw, &st)
	return st, err
}

// nalogCallErr: an action without e-mail and password (resend, unlink).
func (n *Node) nalogCallErr(action string) error {
	_, err := n.nalogCall(action, "", "")
	return err
}

func (n *Node) apiNalog(w http.ResponseWriter, r *http.Request) {
	action, email, pw := "status", "", ""
	if r.Method == http.MethodPost {
		var req struct{ Action, Email, Password string }
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req) != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		switch req.Action {
		case "link", "resend", "password", "unlink", "delete", "oauth":
		default:
			http.Error(w, "nepoznata radnja", http.StatusBadRequest)
			return
		}
		action, email, pw = req.Action, strings.TrimSpace(req.Email), req.Password
	}
	st, err := n.nalogCall(action, email, pw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if action == "delete" {
		// the gateway deleted the account and every site on it: drop our own copy
		// and the name too, so the panel does not show a site that no longer exists
		n.store.Remove(n.id.SiteID())
		n.mu.Lock()
		n.settings.Unpublished = true
		n.settings.Name = ""
		n.publishWarn = ""
		n.saveSettings()
		n.mu.Unlock()
		n.logf("nalog na sajtu kapije je obrisan, zajedno sa svim sajtovima na njemu; fajlovi na ovom računaru su ostali")
		writeJSON(w, map[string]any{"ok": true, "deleted": true})
		return
	}
	// the gateway's answer to "may I publish" changes with the account: ask again now,
	// so the panel does not wait for the next minute
	go n.refreshAccount()
	// password: an older gateway does not say, and its accounts always have one
	writeJSON(w, map[string]any{"email": st.Email, "confirmed": st.Confirmed, "sites": st.Sites, "url": n.gw() + "/nalog/",
		"password": st.Password || st.Providers == nil, "via": st.Via, "providers": st.Providers, "reauth": st.Reauth, "link": st.Link})
}
