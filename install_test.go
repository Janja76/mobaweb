package main

import (
	"testing"
	"time"
)

// 0.40.0: the installation mark, and counting computers and sites
func TestInstallAndTotals(t *testing.T) {
	d := t.TempDir()
	a := installID(d)
	if !installRe.MatchString(a) || installID(d) != a || cleanInstall(a) != a || cleanInstall("../x") != "" {
		t.Fatal("install id: " + a)
	}
	installMu.Lock()
	delete(installCache, d)
	installMu.Unlock()
	if installID(d) != a { // read back from the file
		t.Fatal("install id not kept")
	}
	tt := &Totals{Nodes: map[string]int64{}, Inst: map[string]string{}, City: map[string]string{}}
	tt.Seen("s1", "i1")
	tt.Seen("s2", "i1")
	tt.Seen("s3", "")
	if _, sites, comps := tt.Get(); sites != 3 || comps != 2 {
		t.Fatal("counts", sites, comps)
	}
	tt.Forget("s3")
	if _, sites, comps := tt.Get(); sites != 2 || comps != 1 {
		t.Fatal("after forget", sites, comps)
	}
	tt.Nodes["old"] = time.Now().Add(-48 * time.Hour).Unix()
	n := tt.Prune(func(s string) bool { return s == "s1" }, 24*time.Hour)
	if _, sites, _ := tt.Get(); n != 1 || sites != 2 {
		t.Fatal("prune", n, sites)
	}
	if tt.Prune(func(string) bool { return false }, 0) != 2 {
		t.Fatal("prune all")
	}
}
