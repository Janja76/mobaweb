package main

import "testing"

// TestSelfTest runs the whole end-to-end check (moba selftest) as part of go test,
// so every new function covered there is checked on each build.
func TestSelfTest(t *testing.T) {
	if testing.Short() {
		t.Skip("go test -short preskače proveru svih funkcija")
	}
	if code := runSelfTest(false, false); code != 0 {
		t.Fatal("moba selftest nije prošao (vidi ispis iznad)")
	}
}
