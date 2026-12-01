package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// durability (0.23.0, revision 1. 12., 2.1, 2.5, 5.3): with a full disk an item
// or a message from a visitor is not lost and not confirmed; the gateway keeps
// it and delivers it again, and it is stored once. The owner's change fails
// whole. A damaged state file is kept, copied and never written over. A
// recovery copy is replaced only after the new one is whole.
func (t *selfTest) durability() error {
	full := func(part string) func(string) error {
		return func(p string) error {
			if strings.Contains(filepath.ToSlash(p), part) {
				return syscall.ENOSPC
			}
			return nil
		}
	}
	defer func() { diskFail = nil }()
	queued := func() int { return t.g.queuedCount(t.site()) }
	again := func() {
		t.g.mu.Lock()
		t.g.lastRedeliver = time.Time{}
		t.g.mu.Unlock()
		t.g.redeliver()
	}
	count := func(coll, field, val string) int {
		rs, _ := t.owner.data.Records(coll)
		n := 0
		for _, r := range rs {
			if r.Data[field] == val {
				n++
			}
		}
		return n
	}

	// 1. an item from a visitor, while the data cannot be saved
	diskFail = full("/data/porudzbine.json")
	a, err := t.visit("POST", t.site(), "/_data/porudzbine", formBody(url.Values{"ime": {"Pun disk"}, "artikal": {"TRAJNO-1"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if err != nil || a.code >= 400 {
		return fmt.Errorf("upis posetioca: %v %d", err, a.code)
	}
	time.Sleep(1500 * time.Millisecond)
	if count("porudzbine", "artikal", "TRAJNO-1") != 0 {
		return errors.New("stavka je u memoriji iako nije sačuvana na disk")
	}
	if queued() == 0 {
		return errors.New("Moba je potvrdila stavku koju nije sačuvala; kapija ju je obrisala")
	}
	diskFail = nil
	// a message that has waited less than redeliverAge may still be on its way
	// to Moba: redelivery leaves it alone (no second copy in flight)
	again()
	time.Sleep(800 * time.Millisecond)
	if count("porudzbine", "artikal", "TRAJNO-1") != 0 {
		return errors.New("sveža poruka je poslata ponovo, a možda je još na putu do Mobe")
	}
	oldAge := redeliverAge
	redeliverAge = 0
	defer func() { redeliverAge = oldAge }()
	again()
	if err := until(10*time.Second, "stavka posle ponovne isporuke", func() bool { return count("porudzbine", "artikal", "TRAJNO-1") == 1 && queued() == 0 }); err != nil {
		return err
	}
	again() // once more: stored once
	time.Sleep(800 * time.Millisecond)
	if n := count("porudzbine", "artikal", "TRAJNO-1"); n != 1 {
		return fmt.Errorf("stavka je sačuvana %d puta", n)
	}

	// 2. a message from a form, while the messages cannot be saved
	diskFail = full("messages.json")
	if a, err := t.visit("POST", t.site(), "/_forms/kontakt", formBody(url.Values{"ime": {"Pun disk"}, "poruka": {"TRAJNO-PORUKA"}}), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); err != nil || a.code >= 400 {
		return fmt.Errorf("forma: %v", err)
	}
	time.Sleep(1500 * time.Millisecond)
	has := func() int {
		l, _ := t.owner.msgs.List()
		n := 0
		for _, m := range l {
			if fmt.Sprint(m.Fields["poruka"]) == "[TRAJNO-PORUKA]" {
				n++
			}
		}
		return n
	}
	if has() != 0 || queued() == 0 {
		return fmt.Errorf("poruka koja nije sačuvana: u Mobi %d, na kapiji %d", has(), queued())
	}
	diskFail = nil
	again()
	if err := until(10*time.Second, "poruka posle ponovne isporuke", func() bool { return has() == 1 && queued() == 0 }); err != nil {
		return err
	}

	// 3. the owner's change fails whole
	before, _ := t.owner.data.Records("porudzbine")
	diskFail = full("/data/porudzbine.json")
	if _, err := t.owner.data.Upsert("porudzbine", "", map[string]string{"ime": "x", "artikal": "NE-SME"}); err == nil {
		return errors.New("izmena je prijavljena kao uspela na punom disku")
	}
	if len(before) > 0 {
		if err := t.owner.data.Act("porudzbine", "delete", before[0].ID); err == nil {
			return errors.New("brisanje je prijavljeno kao uspelo na punom disku")
		}
	}
	diskFail = nil
	if after, _ := t.owner.data.Records("porudzbine"); len(after) != len(before) || count("porudzbine", "artikal", "NE-SME") != 0 {
		return errors.New("neuspela izmena je ostala u memoriji")
	}

	// 4. a damaged file: kept as it is, copied, never written over
	dir := filepath.Join(t.root, "ostecen")
	os.RemoveAll(dir)
	os.MkdirAll(filepath.Join(dir, "data"), 0o700)
	bad := []byte(`[{"id":"1","data":{"ime":"Važno"`)
	os.WriteFile(filepath.Join(dir, "messages.json"), bad, 0o600)
	os.WriteFile(filepath.Join(dir, "data", "collections.json"), bad, 0o600)
	m := openMessages(dir)
	d := openData(dir)
	if l, _ := m.List(); len(l) != 0 {
		return errors.New("oštećene poruke su delimično učitane")
	}
	if len(corruptUnder(dir)) != 2 {
		return fmt.Errorf("oštećeni fajlovi nisu prepoznati: %v", corruptUnder(dir))
	}
	if _, err := m.Add(Submission{ID: "novi", Time: 1}); err == nil {
		return errors.New("nova poruka je upisana preko oštećenog fajla")
	}
	if err := d.SaveCollection(Collection{Name: "nova", Mode: modePublic, Fields: []string{"a"}}); err == nil {
		return errors.New("kolekcija je upisana preko oštećenog spiska")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "messages.json")); !bytes.Equal(b, bad) {
		return errors.New("oštećen fajl je prepisan")
	}
	cp := corruptUnder(dir)[1].Copy
	if b, _ := os.ReadFile(cp); !bytes.Equal(b, bad) {
		return fmt.Errorf("kopija oštećenog fajla: %s", cp)
	}
	// the owner chooses to start the messages again: then they are written
	if !corruptRelease(dir, "messages.json") {
		return errors.New("oštećen fajl nije oslobođen")
	}
	if added, err := m.Add(Submission{ID: "novi", Time: 1}); err != nil || !added {
		return fmt.Errorf("posle izbora „ispočetka“: %v", err)
	}
	corruptRelease(dir, "collections.json")

	// 5. a recovery copy: the new one whole first, the old one goes only after
	v := openRecoveryVault(filepath.Join(t.root, "trezor"))
	if err := v.Put("sajt1", "adr1", []byte("PRVA")); err != nil {
		return err
	}
	first := v.file("sajt1")
	failIdx := writeRecoveryIndex
	writeRecoveryIndex = func(string, []byte) error { return syscall.ENOSPC }
	err = v.Put("sajt1", "adr2", []byte("DRUGA"))
	writeRecoveryIndex = failIdx
	if err == nil {
		return errors.New("kopija za oporavak je prijavljena kao sačuvana bez indeksa")
	}
	if b, _ := v.Find("adr1"); string(b) != "PRVA" || v.file("sajt1") != first {
		return errors.New("posle neuspelog upisa indeks ne pokazuje na staru kopiju")
	}
	if es, _ := os.ReadDir(v.dir); len(es) != 2 { // index.json and the first copy
		return fmt.Errorf("posle neuspelog upisa u folderu: %d fajlova", len(es))
	}
	if err := v.Put("sajt1", "adr2", []byte("DRUGA")); err != nil {
		return err
	}
	if b, _ := v.Find("adr2"); string(b) != "DRUGA" {
		return errors.New("nova kopija se ne nalazi")
	}
	if _, err := os.Stat(first); err == nil {
		return errors.New("stara kopija je ostala posle nove")
	}
	// a crash after the new copy, before the index: the extra file goes, the index stays right
	extra := filepath.Join(v.dir, "sajt1.zzzz.moba")
	os.WriteFile(extra, []byte("NEDOVRSENA"), 0o600)
	v2 := openRecoveryVault(filepath.Join(t.root, "trezor"))
	if _, err := os.Stat(extra); err == nil {
		return errors.New("kopija van indeksa je ostala")
	}
	if b, _ := v2.Find("adr2"); string(b) != "DRUGA" {
		return errors.New("posle ponovnog otvaranja indeks ne pokazuje na kopiju")
	}
	return nil
}
