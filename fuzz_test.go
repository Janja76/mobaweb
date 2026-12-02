package main

// Fuzzing (0.29.0) of what crosses the trust boundary: a published version
// (manifest and files, signed), an encrypted form message, the redirect list,
// the times in pages, the release list of the automatic update. Run here as
// ordinary tests with the seeds; CI fuzzes each for a while
// (go test -run '^$' -fuzz FuzzX -fuzztime 20s).

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testSite(t testing.TB) (*Identity, string) {
	dir := t.TempDir()
	id, err := loadOrCreateIdentity(filepath.Join(dir, "kljuc"))
	if err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(dir, "sajt")
	os.MkdirAll(site, 0o750)
	os.WriteFile(filepath.Join(site, "index.html"), []byte("<title>P</title><p>zdravo</p>"), 0o600)
	os.WriteFile(filepath.Join(site, "akcija.html"), []byte(`<head><title>A</title><meta name="moba-expires" content="2027-01-14 18:00"></head>`), 0o600)
	return id, site
}

// unavailable_after (0.29.0): a page that expires tells search engines when.
func TestUnavailableAfter(t *testing.T) {
	id, site := testSite(t)
	raw, m, err := buildBundle(id, "", site, 50<<20, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, files, err := readBundle(bytes.NewReader(raw), 50<<20)
	if err != nil {
		t.Fatal(err)
	}
	exp := m.Expires["akcija.html"]
	want := `<meta name="robots" content="unavailable_after: ` + time.Unix(exp, 0).Format(time.RFC3339) + `">`
	if exp == 0 || !strings.Contains(string(files["akcija.html"]), want) {
		t.Fatalf("akcija.html without %s: %s", want, files["akcija.html"])
	}
	if strings.Contains(string(files["index.html"]), "unavailable_after") {
		t.Fatal("a page without expiry got unavailable_after")
	}
	own := []byte(`<meta name="moba-expires" content="2027-01-14"><meta name="robots" content="unavailable_after: 2027-02-01">`)
	if got := addUnavailableAfter(own, exp); !bytes.Equal(got, own) {
		t.Fatalf("the page's own unavailable_after was changed: %s", got)
	}
}

func FuzzReadBundle(f *testing.F) {
	id, site := testSite(f)
	raw, _, err := buildBundle(id, "", site, 50<<20, nil, nil, nil)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(raw)
	f.Add([]byte{})
	f.Add(raw[:len(raw)/2])
	f.Fuzz(func(t *testing.T, b []byte) {
		m, files, err := readBundle(bytes.NewReader(b), 1<<20)
		if err != nil {
			return
		}
		// whatever is accepted is signed and complete
		if m.Verify() != nil {
			t.Fatal("accepted a version that does not verify")
		}
		for rel := range files {
			if _, ok := m.Files[rel]; !ok || !validPath(rel) {
				t.Fatalf("accepted a file outside the manifest: %q", rel)
			}
		}
	})
}

func FuzzManifestJSON(f *testing.F) {
	f.Add([]byte(`{"site":"x","version":1,"files":{"index.html":{"sha256":"00","size":1}},"redirects":{"/a":"/b"}}`))
	f.Add([]byte(`{"redirects":{"//x":"https://y"}}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		var m Manifest
		if json.Unmarshal(b, &m) != nil {
			return
		}
		m.Verify() // never panics
		if checkRedirects(m.Redirects) == nil {
			for from, to := range m.Redirects {
				if !strings.HasPrefix(from, "/") || !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") || from == to {
					t.Fatalf("accepted redirect %q → %q", from, to)
				}
			}
		}
		for _, p := range []string{"/", "/x", "/onama.html"} {
			redirectTarget(&m, p)
		}
	})
}

func FuzzRedirectPath(f *testing.F) {
	for _, s := range []string{"/stara.html", "//zli.test", "https://x", "/a/../../b", "/a\\b", "/ćevapi", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c, ok := cleanRedirectPath(s)
		if !ok {
			return
		}
		if !strings.HasPrefix(c, "/") || strings.HasPrefix(c, "//") || strings.ContainsAny(c, "?#\\") || strings.Contains(c, "/../") {
			t.Fatalf("%q cleaned to %q", s, c)
		}
	})
}

func FuzzInbox(f *testing.F) {
	priv, _ := ecdh.X25519().GenerateKey(rand.Reader)
	pub := base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes())
	sealed, _ := sealForInbox(pub, []byte(`{"ime":["Ana"]}`))
	f.Add(sealed)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, err := openFromInbox(priv, b); err == nil && !bytes.Equal(b, sealed) {
			t.Fatal("a changed message opened")
		}
	})
}

func FuzzPageExpiry(f *testing.F) {
	for _, s := range []string{`<meta name="moba-expires" content="2026-12-31 18:00">`, `<meta name="moba-expires" content="31.12.2026.">`, `<meta name='moba-expires'>`, `x`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if exp := pageExpiry(b); exp > 0 {
			out := addUnavailableAfter(b, exp)
			if len(out) < len(b) || pageExpiry(out) != exp {
				t.Fatal("unavailable_after broke the page")
			}
		}
	})
}

func FuzzRelease(f *testing.F) {
	f.Add([]byte(`{"product":"moba","version":"9.9.9","files":{"linux-amd64":{"name":"m","sha256":"`+strings.Repeat("a", 64)+`","size":1}}}`), "AAAA")
	f.Fuzz(func(t *testing.T, raw []byte, sig string) {
		// without a valid signature nothing is accepted, whatever the bytes
		if _, err := verifyRelease(raw, sig, []string{base64.StdEncoding.EncodeToString(make([]byte, 32))}); err == nil {
			t.Fatal("accepted a release without a valid signature")
		}
	})
}
