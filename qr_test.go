package main

import (
	"os"
	"testing"
	"time"
)

func TestTOTP(t *testing.T) {
	// RFC 6238 test vector (SHA-1, secret "12345678901234567890"), truncated to 6 digits
	if c := totpCode([]byte("12345678901234567890"), 59/30); c != "287082" {
		t.Fatalf("TOTP at 59s = %s, want 287082", c)
	}
	if c := totpCode([]byte("12345678901234567890"), 1111111109/30); c != "081804" {
		t.Fatalf("TOTP = %s, want 081804", c)
	}
}

func TestTwoFactorFlow(t *testing.T) {
	a := openAdminSec(t.TempDir())
	secret, _, err := a.setup("mobaweb.rs")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := tfB32.DecodeString(secret)
	now := time.Now().Unix() / 30
	if a.twoFactorOn() {
		t.Fatal("must not be on before the first code")
	}
	codes, err := a.enable(totpCode(raw, now))
	if err != nil || len(codes) != 10 {
		t.Fatalf("enable: %v %d", err, len(codes))
	}
	if a.checkCode(totpCode(raw, now)) {
		t.Error("the same code must not work twice")
	}
	if !a.checkCode(codes[3]) || a.checkCode(codes[3]) {
		t.Error("a backup code must work exactly once")
	}
	if a.checkCode("000000") && totpCode(raw, now+1) != "000000" {
		t.Error("wrong code accepted")
	}
	if b := openAdminSec(a.dir); !b.twoFactorOn() || b.backupLeft() != 9 {
		t.Error("state was not saved")
	}
}

func TestSessions(t *testing.T) {
	a := openAdminSec(t.TempDir())
	tok := a.newSession("1.2.3.4", "test")
	if !a.valid(tok) || a.valid("x") || a.valid("") {
		t.Fatal("session check")
	}
	a.end(tok)
	if a.valid(tok) {
		t.Fatal("ended session still valid")
	}
	t1, t2 := a.newSession("", ""), a.newSession("", "")
	a.endAll()
	if a.valid(t1) || a.valid(t2) {
		t.Fatal("endAll")
	}
	for i := 0; i < lockAfter; i++ {
		if a.locked() {
			t.Fatal("locked too early")
		}
		a.failed()
	}
	if !a.locked() {
		t.Fatal("should be locked")
	}
}

func TestQR(t *testing.T) {
	svg, err := qrSVG("otpauth://totp/Moba:mobaweb.rs?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=Moba")
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("MOBA_QR_SVG"); out != "" {
		os.WriteFile(out, []byte(svg), 0o644)
	}
}
