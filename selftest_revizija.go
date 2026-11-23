package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// rollbackOnFailedSave (revision 0.13.21, 3.2): a change whose save failed is
// not left in memory, where a later successful save would store it.
func (t *selfTest) rollbackOnFailedSave() error {
	dir := filepath.Join(t.root, "revizija-nalozi")
	os.MkdirAll(dir, 0o700)
	u := openUsers(dir)
	if _, err := u.LinkVerified("sajt-a", "prvi@primer.rs", "google", "1"); err != nil {
		return err
	}
	defer func() { writeUsers = writeDurable }()
	writeUsers = func(string, []byte) error { return errors.New("disk je pun") }
	if _, err := u.LinkVerified("sajt-b", "drugi@primer.rs", "google", "2"); err == nil {
		return errors.New("povezivanje je prijavljeno kao uspešno iako upis nije uspeo")
	}
	if u.Status("sajt-b").Email != "" {
		return errors.New("neuspelo povezivanje je ostalo u memoriji")
	}
	if u.Status("sajt-a").Email != "prvi@primer.rs" {
		return errors.New("posle neuspelog upisa nestao je i nalog koji je bio sačuvan")
	}
	if e, tok := u.StartReset("prvi@primer.rs"); e != "" || tok != "" {
		return errors.New("link za novu lozinku je poslat iako nije sačuvan")
	}
	// signing out stays in effect even if it cannot be saved
	writeUsers = writeDurable
	tok, err := u.LoginVerified("prvi@primer.rs", "google", "1")
	if err != nil {
		return err
	}
	writeUsers = func(string, []byte) error { return errors.New("disk je pun") }
	u.Logout(tok)
	if u.Session(tok) != nil {
		return errors.New("odjava ne važi kad upis ne uspe")
	}
	writeUsers = writeDurable
	if _, err := u.LinkVerified("sajt-c", "treci@primer.rs", "github", "3"); err != nil {
		return err
	}
	again := openUsers(dir)
	if again.Status("sajt-b").Email != "" || again.Status("sajt-c").Email == "" || again.Status("sajt-a").Email == "" {
		return errors.New("kasniji uspešan upis je sačuvao izmenu koja nije uspela")
	}

	// the recovery shelf: the copy and its index go together
	rdir := filepath.Join(t.root, "revizija-oporavak")
	v := openRecoveryVault(rdir)
	old, nw := []byte("stara kopija"), []byte("nova kopija")
	if err := v.Put("sajt-a", "adresa-1", old); err != nil {
		return err
	}
	defer func() { writeRecoveryIndex = writeDurable }()
	writeRecoveryIndex = func(string, []byte) error { return errors.New("disk je pun") }
	if err := v.Put("sajt-a", "adresa-2", nw); err == nil {
		return errors.New("kopija za oporavak je prihvaćena iako indeks nije sačuvan")
	}
	writeRecoveryIndex = writeDurable
	for name, vv := range map[string]*RecoveryVault{"u memoriji": v, "posle ponovnog pokretanja": openRecoveryVault(rdir)} {
		if b, ok := vv.Find("adresa-1"); !ok || !bytes.Equal(b, old) {
			return fmt.Errorf("oporavak %s: stara kopija nije ostala na staroj adresi", name)
		}
		if _, ok := vv.Find("adresa-2"); ok {
			return fmt.Errorf("oporavak %s: nova adresa važi iako indeks nije sačuvan", name)
		}
	}
	if _, err := os.Stat(v.file("sajt-a") + ".novo"); err == nil {
		return errors.New("oporavak: ostao je privremeni fajl")
	}
	if err := v.Put("sajt-a", "adresa-2", nw); err != nil {
		return err
	}
	if b, ok := openRecoveryVault(rdir).Find("adresa-2"); !ok || !bytes.Equal(b, nw) {
		return errors.New("oporavak: posle popravke nova kopija nije na novoj adresi")
	}
	return nil
}
