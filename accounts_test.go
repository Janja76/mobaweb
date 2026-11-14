package main

import (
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
	x, err := a.Open("hnovinovinovinovi", "1.2.3.4")
	if err != nil || x.Status != accTrial || x.MaxMB != 10 || x.Until == 0 {
		t.Fatalf("trial: %+v %v", x, err)
	}
	a.Open("hb", "1.2.3.4")
	a.Open("hc", "1.2.3.4")
	if _, err := a.Open("hd", "1.2.3.4"); err == nil {
		t.Fatal("4th trial from one address accepted")
	}
	if _, err := a.Open("he", "5.6.7.8"); err != nil {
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
