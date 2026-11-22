package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAccountStates(t *testing.T) {
	now := int64(1_000_000_000)
	day := int64(86400)
	cases := []struct {
		x    Account
		want string
	}{
		{Account{Status: accTrial, Until: now + day}, stOK},
		{Account{Status: accActive, Until: 0}, stOK},
		{Account{Status: accTrial, Until: now - 2*day}, stGrace},
		{Account{Status: accActive, Until: now - 5*day}, stGrace},
		{Account{Status: accActive, Until: now - 5*day - 1}, stSuspended},
		{Account{Status: accPending}, stPending},
		{Account{Status: accBlocked, Until: now + day}, stBlocked},
	}
	for i, c := range cases {
		if got := stateOf(c.x, 5, now); got != c.want {
			t.Errorf("case %d: got %s, want %s", i, got, c.want)
		}
	}
	a, err := openAccounts(t.TempDir(), []string{"hstarisajtstarisaj"})
	if err != nil {
		t.Fatal(err)
	}
	if x, _ := a.Get("hstarisajtstarisaj"); x.Status != accActive || x.Until != 0 {
		t.Fatal("existing site must stay without a time limit")
	}
	x, _, err := a.Open("hnovinovinovinovi", "1.2.3.4", "", nil)
	if err != nil || x.Status != accTrial || x.MaxMB != 10 || x.Until == 0 {
		t.Fatalf("trial: %+v %v", x, err)
	}
	a.Open("hb", "1.2.3.4", "", nil)
	a.Open("hc", "1.2.3.4", "", nil)
	if _, _, err := a.Open("hd", "1.2.3.4", "", nil); err == nil {
		t.Fatal("4th trial from one address accepted")
	}
	if _, _, err := a.Open("he", "5.6.7.8", "", nil); err != nil {
		t.Fatal("other address refused")
	}
	b, _ := openAccounts(a.dir, nil) // reload
	if len(b.List()) != 5 {
		t.Fatalf("not persisted: %d", len(b.List()))
	}
}

func TestTombstoneFloor(t *testing.T) {
	ts := openTombstones(t.TempDir())
	if ts.Floor("hx") != 0 {
		t.Fatal("empty floor expected")
	}
	before := time.Now().UnixNano()
	ts.Set("hx")
	if f := ts.Floor("hx"); f < before {
		t.Fatalf("floor %d < %d", f, before)
	}
	if got := openTombstones(filepath.Dir(ts.path)).Floor("hx"); got != ts.Floor("hx") {
		t.Fatal("tombstone was not saved")
	}
}

func TestReservedNames(t *testing.T) {
	for _, n := range []string{"admin", "moba", "janja", "mobaweb", "podrska", "www"} {
		if checkName(n) == nil {
			t.Errorf("%q should be reserved", n)
		}
	}
	for _, n := range []string{"cvecara-latica", "pekara-zora", "janja-cvece"} {
		if err := checkName(n); err != nil {
			t.Errorf("%q should be free: %v", n, err)
		}
	}
	dir := t.TempDir()
	extraReserved.path = filepath.Join(dir, "reserved.txt")
	os.WriteFile(extraReserved.path, []byte("# moja imena\nPekara-Zora\n"), 0o600)
	if checkName("pekara-zora") == nil {
		t.Error("name from reserved.txt should be reserved")
	}
	extraReserved.path = ""
}

func TestKeptSites(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().Unix()
	d := int64(86400)
	accs := []Account{
		{Site: "hplaceni", Status: accActive, Until: now + 100*d},
		{Site: "hbezroka", Status: accActive},
		{Site: "hpocek", Status: accActive, Until: now - 2*d},
		{Site: "hugasen", Status: accActive, Until: now - 20*d},
		{Site: "hprobni", Status: accTrial, Until: now + 10*d},
		{Site: "hprobnipocek", Status: accTrial, Until: now - 2*d},
		{Site: "hceka", Status: accPending},
		{Site: "hblok", Status: accBlocked},
		{Site: "hblokime", Status: accActive},
	}
	b, _ := json.Marshal(accs)
	os.WriteFile(filepath.Join(dir, "accounts.json"), b, 0o600)
	os.WriteFile(filepath.Join(dir, "names.json"), []byte(`{"zlo":{"site":"hblokime"}}`), 0o600)
	os.WriteFile(filepath.Join(dir, "blocklist.txt"), []byte("zlo # prevara\n"), 0o600)
	k := keptSites(dir)
	for _, s := range []string{"hplaceni", "hbezroka", "hpocek"} {
		if !k[s] {
			t.Errorf("%s should be kept", s)
		}
	}
	for _, s := range []string{"hugasen", "hprobni", "hprobnipocek", "hceka", "hblok", "hblokime"} {
		if k[s] {
			t.Errorf("%s should be left out", s)
		}
	}
}

func TestIPLimits(t *testing.T) {
	a, err := openAccounts(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	p := a.Policy()
	p.IPLimits = map[string]int{"9.9.9.9": 5}
	if err := a.SetPolicy(p); err != nil {
		t.Fatal(err)
	}
	for i, s := range []string{"ha", "hb", "hc", "hd", "he"} {
		if _, created, err := a.Open(s, "9.9.9.9", "", nil); err != nil || !created {
			t.Fatalf("trial %d at the school should open: %v", i+1, err)
		}
	}
	if _, _, err := a.Open("hf", "9.9.9.9", "", nil); err == nil {
		t.Fatal("6th trial should be refused")
	}
	p.IPLimits = map[string]int{"nije-adresa": 5}
	if a.SetPolicy(p) == nil {
		t.Fatal("bad address accepted")
	}
}
