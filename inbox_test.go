package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func TestInboxRoundTrip(t *testing.T) {
	k, _ := ecdh.X25519().GenerateKey(rand.Reader)
	pub := base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
	plain := []byte(`{"poruka":"Treba mi buket za petak"}`)
	blob, err := sealForInbox(pub, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(blob, []byte("buket")) {
		t.Fatal("plaintext leaked")
	}
	got, err := openFromInbox(k, blob)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatal("decrypt failed", err)
	}
	other, _ := ecdh.X25519().GenerateKey(rand.Reader)
	if _, err := openFromInbox(other, blob); err == nil {
		t.Fatal("wrong key decrypted")
	}
	blob[len(blob)-1] ^= 1
	if _, err := openFromInbox(k, blob); err == nil {
		t.Fatal("tampered blob accepted")
	}
}

func TestValidPath(t *testing.T) {
	for _, p := range []string{"../x", "/etc/passwd", "a/../b", "a//b", "", ".", "a\\b"} {
		if validPath(p) {
			t.Errorf("accepted %q", p)
		}
	}
	for _, p := range []string{"index.html", "css/s.css", "a/b/c.png"} {
		if !validPath(p) {
			t.Errorf("rejected %q", p)
		}
	}
}
