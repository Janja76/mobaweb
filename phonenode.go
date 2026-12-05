package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// The panel's side of the owner's phone (0.18.0, phones.go): Ovaj računar →
// Telefon. One pairing covers every site of this Moba; each site signs the
// request with its own key, so the gateway knows the phone may get its messages.

// phoneCall: one signed request to the gateway for all sites of this Moba.
func (n *Node) phoneCall(action, id string) (json.RawMessage, error) {
	all := []*Node{n}
	if n.sites != nil {
		all = n.sites.all()
	}
	var reqs []OwnerReq
	t := time.Now().Unix()
	for _, x := range all {
		x.mu.Lock()
		pub := x.settings.LastPublished > 0
		x.mu.Unlock()
		if pub || len(all) == 1 { // 0.38.0: a site not published yet would stop the request for all
			reqs = append(reqs, signOwnerReqWhat(x.id, "phone-"+action+":"+id, t))
		}
	}
	if len(reqs) == 0 {
		return nil, errors.New(tr("nijedan sajt još nije objavljen; telefon se povezuje posle prve objave", "no site is published yet; the phone is connected after the first publish"))
	}
	b, _ := json.Marshal(map[string]any{"action": action, "id": id, "reqs": reqs})
	resp, err := n.client.Post(n.gw()+"/_moba/api/owner/phone", "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf(tr("kapija nije dostupna: %v", "the gateway is not reachable: %v"), err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNotFound && len(bytes.TrimSpace(body)) > 0 && bytes.Contains(body, []byte("404 page not found")) {
		return nil, errors.New(tr("ova kapija još ne zna za telefone (potrebna je novija verzija kapije)", "this gateway does not know about phones yet (it needs a newer version)"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(string(bytes.TrimSpace(body)))
	}
	return body, nil
}

// /api/telefon: GET the paired phones; POST {action: pair|remove|test, id}.
func (n *Node) apiPhone(w http.ResponseWriter, r *http.Request) {
	action, id := "list", ""
	if r.Method == http.MethodPost {
		var req struct {
			Action string `json:"action"`
			ID     string `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		switch req.Action {
		case "pair", "test":
		case "remove":
			if req.ID == "" {
				http.Error(w, "id", http.StatusBadRequest)
				return
			}
		default:
			http.Error(w, "nepoznata radnja", http.StatusBadRequest)
			return
		}
		action, id = req.Action, req.ID
	} else if r.Method != http.MethodGet {
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
		return
	}
	raw, err := n.phoneCall(action, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if action == "pair" {
		// the QR code of the address with the code, drawn here (no outside service)
		var p struct {
			Code string `json:"code"`
			Exp  int64  `json:"exp"`
			URL  string `json:"url"`
		}
		json.Unmarshal(raw, &p)
		svg, _ := qrSVG(p.URL)
		writeJSON(w, map[string]any{"code": p.Code, "exp": p.Exp, "url": p.URL, "qr": svg})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw) // #nosec G705 -- JSON od kapije, Content-Type application/json
}
