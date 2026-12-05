package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// 0.34.0: the builder's site can be deleted, with what it brought (the
// collections, forms and booking calendars it uses; the owner ticks which), and
// the folder it was exported to stays linked: publishing that folder makes the
// pages again first (prices from the Data, the hours…).

// gLinkFile: in an exported folder; the files the builder wrote there last time
const gLinkFile = ".moba-graditelj"

// gDelItem: something the site uses that may go with it
type gDelItem struct {
	Kind  string `json:"kind"` // kolekcija, forma, kalendar
	Name  string `json:"name"`
	Count int    `json:"count"` // records in the collection, upcoming bookings in the calendar
	Mine  bool   `json:"mine"`  // 0.39.0: the builder made it (ticked at first); the rest was there before
}

// gFreeName (0.39.0): the name for the builder's own collection or form: base
// when there is none, or when it is the builder's own; otherwise base-2, base-3…
func (n *Node) gFreeName(kind, base string, made []string) string {
	exists := func(name string) bool {
		if kind == "forma" {
			for _, f := range n.savedForms() {
				if f.Name == name {
					return true
				}
			}
			return false
		}
		_, ok := n.data.Records(name)
		return ok
	}
	for i := 1; i < 100; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		if !exists(name) || contains(made, kind+":"+name) {
			return name
		}
	}
	return base
}

// gPubState (0.39.0): "" when the site is not on the network, "builder" when it
// is published from the builder (its exported folder or its own), "folder" when
// from another folder; and that folder
func (n *Node) gPubState() (string, string) {
	n.mu.Lock()
	dir, pub := n.settings.SiteDir, n.settings.LastPublished > 0 && !n.settings.Unpublished
	n.mu.Unlock()
	if !pub || dir == "" {
		return "", ""
	}
	if filepath.Clean(dir) == filepath.Clean(n.gDir()) || n.gLinked(dir) {
		return "builder", dir
	}
	return "folder", dir
}

func gPubRefusal(state, dir string) string {
	if state == "builder" {
		return tr("ovaj sajt je objavljen iz graditelja; za drugi šablon napravi nov sajt u Mobi (ili ga prvo ukloni sa mreže na Objavi)", "this site is published from the builder; for another template make a new site in Moba (or first take it off the network under Publish)")
	}
	return tr("na ovom sajtu je već objavljen sajt iz foldera "+dir+"; nov sajt napravi kao poseban sajt u Mobi (ili postojeći prvo ukloni sa mreže na Objavi)", "a site from the folder "+dir+" is already published here; make the new one as a separate site in Moba (or first take the present one off the network under Publish)")
}

// gDeleteList: the collections, forms and calendars of this site that exist
func (n *Node) gDeleteList(s GSite) []gDelItem {
	out := []gDelItem{} // an empty list, not null: the empty site uses nothing (0.37.1)
	seen := map[string]bool{}
	add := func(kind, name string, count int) {
		if name == "" || seen[kind+"|"+name] {
			return
		}
		seen[kind+"|"+name] = true
		out = append(out, gDelItem{kind, name, count, s.Tracked && contains(s.Made, kind+":"+name)})
	}
	colls := map[string]bool{}
	for _, c := range n.data.Collections() {
		colls[c.Name] = true
	}
	coll := func(name string) {
		if colls[name] {
			recs, _ := n.data.Records(name)
			add("kolekcija", name, len(recs))
		}
	}
	forms := map[string]bool{}
	for _, f := range n.savedForms() {
		forms[f.Name] = true
	}
	n.mu.Lock()
	cals := map[string]bool{}
	for _, c := range n.settings.BookingCals {
		cals[c.Name] = true
	}
	n.mu.Unlock()
	if k := gKindByID(s.Kind); k != nil {
		coll(k.Collection)
		if k.ID == "smestaj" {
			coll(gBusyCollection)
		}
		if k.Form != nil && forms[k.Form.Name] {
			add("forma", k.Form.Name, 0)
		}
	}
	for _, x := range s.Sections {
		coll(x.F["kolekcija"])
		if x.Type == "zauzetost" {
			coll(gBusyCollection)
		}
		if f := x.F["forma"]; forms[f] {
			add("forma", f, 0)
		}
		if c := x.F["kalendar"]; cals[c] {
			busy := 0
			for _, e := range n.bookings.upcoming() {
				if e.Cal == c && e.State == "" {
					busy++
				}
			}
			add("kalendar", c, busy)
		}
	}
	return out
}

// deleteGSite: the site's description, its folder (the pictures added in the
// builder) and the chosen items. The calendars go first (they need the
// gateway): if that fails, nothing else is deleted.
func (n *Node) deleteGSite(chosen []gDelItem) error {
	s, ok := n.loadGSite()
	if !ok {
		return errors.New(tr("sajt iz graditelja ne postoji", "there is no site from the builder"))
	}
	if st, dir := n.gPubState(); st == "builder" { // 0.39.0: not the site that is on the network
		return errors.New(gPubRefusal(st, dir))
	}
	allowed := map[string]bool{}
	for _, x := range n.gDeleteList(s) {
		allowed[x.Kind+"|"+x.Name] = true
	}
	for _, x := range chosen {
		if !allowed[x.Kind+"|"+x.Name] {
			return errors.New(tr("to ne pripada ovom sajtu: ", "that is not part of this site: ") + x.Name)
		}
	}
	sort.SliceStable(chosen, func(i, j int) bool { return chosen[i].Kind == "kalendar" && chosen[j].Kind != "kalendar" })
	for _, x := range chosen {
		switch x.Kind {
		case "kalendar":
			if err := n.RemoveBookingCal(x.Name); err != nil {
				return err
			}
		case "forma":
			n.DeleteForm(x.Name)
		case "kolekcija":
			if err := n.data.DeleteCollection(x.Name); err != nil {
				return err
			}
		}
	}
	if s.Folder != "" {
		os.Remove(filepath.Join(s.Folder, gLinkFile)) // the folder stays the owner's, no longer linked
	}
	n.mu.Lock()
	if filepath.Clean(n.settings.SiteDir) == filepath.Clean(n.gDir()) { // published from the builder (0.31–0.33)
		n.settings.SiteDir, n.settings.GBuilderPrevDir = n.settings.GBuilderPrevDir, ""
		n.saveSettings()
	}
	n.mu.Unlock()
	os.Remove(filepath.Join(n.dataDir, "graditelj-mapa.txt"))
	if err := os.RemoveAll(n.gDir()); err != nil {
		return err
	}
	if err := os.Remove(n.gFile()); err != nil && !os.IsNotExist(err) {
		return err
	}
	n.logf("sajt iz graditelja je obrisan")
	return nil
}

// RemoveBookingCal: the calendar off the gateway and from here (the bookings
// already made stay in the list).
func (n *Node) RemoveBookingCal(name string) error {
	if err := n.bookingCall(BookingReq{Remove: name}); err != nil {
		return err
	}
	n.mu.Lock()
	out := n.settings.BookingCals[:0]
	for _, c := range n.settings.BookingCals {
		if c.Name != name {
			out = append(out, c)
		}
	}
	n.settings.BookingCals = out
	n.saveSettings()
	n.mu.Unlock()
	n.logf("kalendar za rezervacije „%s“ je uklonjen", name)
	return nil
}

// apiGBuilderDelete: GET what would go; POST {items} deletes the site and those.
func (n *Node) apiGBuilderDelete(w http.ResponseWriter, r *http.Request) {
	s, ok := n.loadGSite()
	if !ok {
		http.Error(w, tr("sajt iz graditelja ne postoji", "there is no site from the builder"), http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodGet:
		pst, _ := n.gPubState()
		writeJSON(w, map[string]any{"items": n.gDeleteList(s), "folder": s.Folder, "tracked": s.Tracked, "locked": pst == "builder"})
	case http.MethodPost:
		var req struct {
			Items []gDelItem `json:"items"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil || len(req.Items) > 50 {
			http.Error(w, "loš zahtev", http.StatusBadRequest)
			return
		}
		if err := n.deleteGSite(req.Items); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	default:
		http.Error(w, "GET ili POST", http.StatusMethodNotAllowed)
	}
}

// gLinked: the folder is the one the site was exported to (and still has the mark)
func (n *Node) gLinked(dir string) bool {
	s, ok := n.loadGSite()
	if !ok || s.Folder == "" || filepath.Clean(s.Folder) != filepath.Clean(dir) {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, gLinkFile))
	return err == nil
}

// gLinkRead: the files the builder wrote into the folder last time
func gLinkRead(dir string) []string {
	b, err := os.ReadFile(filepath.Join(dir, gLinkFile)) // #nosec G304 -- oznaka u folderu u koji je vlasnik izvezao sajt
	if err != nil {
		return nil
	}
	var l []string
	json.Unmarshal(b, &l)
	var out []string
	for _, p := range l {
		if c := path.Clean(p); c == p && validPath(c) && !strings.HasPrefix(c, "../") && !strings.HasPrefix(c, ".") {
			out = append(out, c)
		}
	}
	return out
}
