package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// trialFreeUntil (0.13.34): the rules can give a free period until a date
// (instead of a number of days) and more than one trial site per account. The
// date reaches the trials already running, a bigger trial size too, while an
// account the operator approved stays as it is; a used e-mail without its
// sites still counts as one trial, and rules without the field keep one.
func (t *selfTest) trialFreeUntil() error {
	dir := filepath.Join(t.root, "besplatno-do")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	a, err := openAccounts(dir, nil)
	if err != nil {
		return err
	}
	if a.Policy().trialsPerUser() != 1 {
		return fmt.Errorf("nova kapija: %d probnih sajtova po nalogu, a treba 1 dok operater ne promeni", a.Policy().trialsPerUser())
	}
	now := time.Now().Unix()
	// a running trial and an approved account, before the rule
	old, _, err := a.Open("bd-stari", "10.1.0.1", "", nil)
	if err != nil {
		return err
	}
	if old.Status != accTrial || old.Until > now+31*86400 || old.MaxMB != 10 {
		return fmt.Errorf("probni nalog pre pravila: %+v", old)
	}
	a.Open("bd-odobren", "10.1.0.2", "", nil)
	a.mu.Lock()
	a.acc["bd-odobren"].Status, a.acc["bd-odobren"].Until, a.acc["bd-odobren"].MaxMB = accActive, now+5*86400, 10
	a.acc["bd-stari2"] = &Account{Site: "bd-stari2", Status: accTrial, Until: now + 9*86400, MaxMB: 12}
	a.mu.Unlock()

	end := now + 400*86400
	p := a.Policy()
	p.TrialUntil, p.TrialMB, p.TrialsPerUser = end, 15, 2
	bad := p
	bad.TrialsPerUser = 101
	if a.SetPolicy(bad) == nil {
		return errors.New("101 probni sajt po nalogu je prihvaćen")
	}
	bad = p
	bad.TrialUntil = now + 20*366*86400
	if a.SetPolicy(bad) == nil {
		return errors.New("kraj probnog perioda za 20 godina je prihvaćen")
	}
	if err := a.SetPolicy(p); err != nil {
		return err
	}
	if x, _ := a.Get("bd-stari"); x.Until != end || x.MaxMB != 15 {
		return fmt.Errorf("postojeći probni nalog nije produžen do dana i 15 MB: %+v", x)
	}
	if x, _ := a.Get("bd-stari2"); x.Until != end || x.MaxMB != 12 {
		return fmt.Errorf("probni nalog sa posebnom veličinom: %+v", x)
	}
	if x, _ := a.Get("bd-odobren"); x.Until != now+5*86400 {
		return fmt.Errorf("odobren nalog je promenjen: %+v", x)
	}
	// the change is on disk
	b, err := openAccounts(dir, nil)
	if err != nil {
		return err
	}
	if x, _ := b.Get("bd-stari"); x.Until != end {
		return fmt.Errorf("produženje nije sačuvano: %+v", x)
	}

	// a new trial ends on the day; two sites of one account, the third waits
	// (a site on the account that was never published does not count)
	mk := "mail:besplatno@primer.rs"
	x1, _, err := a.Open("bd-1", "10.2.0.1", mk, []string{"bd-1"})
	if err != nil || x1.Status != accTrial || x1.Until != end || x1.MaxMB != 15 {
		return fmt.Errorf("prvi sajt naloga: %+v %v", x1, err)
	}
	x2, _, err := a.Open("bd-2", "10.2.0.2", mk, []string{"bd-1", "bd-2", "bd-jos-neobjavljen"})
	if err != nil || x2.Status != accTrial {
		return fmt.Errorf("drugi sajt naloga nije probni: %+v %v", x2, err)
	}
	x3, _, err := a.Open("bd-3", "10.2.0.3", mk, []string{"bd-1", "bd-2", "bd-3"})
	if err != nil || x3.Status != accPending || x3.Note != otherTrialNote {
		return fmt.Errorf("treći sajt naloga ne čeka odobrenje: %+v %v", x3, err)
	}
	// an e-mail that had a trial, with its sites gone, counts as one
	a.mu.Lock()
	a.used["mail:sam@primer.rs"] = now
	a.mu.Unlock()
	y, _, _ := a.Open("bd-4", "10.2.0.4", "mail:sam@primer.rs", []string{"bd-4"})
	if y.Status != accTrial {
		return fmt.Errorf("drugi sajt (prvi obrisan) nije probni: %+v", y)
	}
	p.TrialsPerUser = 1
	a.SetPolicy(p)
	a.mu.Lock()
	a.used["mail:jedan@primer.rs"] = now
	a.mu.Unlock()
	if z, _, _ := a.Open("bd-5", "10.2.0.5", "mail:jedan@primer.rs", nil); z.Status != accPending {
		return fmt.Errorf("uz jedan probni sajt po nalogu, drugi je probni: %+v", z)
	}
	// a date in the past: days again
	p.TrialUntil = now - 86400
	a.SetPolicy(p)
	if w, _, _ := a.Open("bd-6", "10.2.0.6", "", nil); w.Until > now+31*86400 {
		return fmt.Errorf("prošao datum i dalje važi: %+v", w)
	}
	return nil
}
