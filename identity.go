package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Identity is a node's keypair. The site ID is derived from the public key,
// so whoever holds the private key is the only one who can publish that site.
type Identity struct {
	Pub  ed25519.PublicKey
	Priv ed25519.PrivateKey
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// siteIDFromPub returns a short, DNS-safe name such as "hq3k7m2x9ab4cdef".
func siteIDFromPub(pub ed25519.PublicKey) string {
	h := sha256.Sum256(pub)
	return "h" + strings.ToLower(b32.EncodeToString(h[:10]))
}

func (id *Identity) SiteID() string { return siteIDFromPub(id.Pub) }

func (id *Identity) PubB64() string { return base64.StdEncoding.EncodeToString(id.Pub) }

func loadOrCreateIdentity(dataDir string) (*Identity, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, "identity.key")
	if b, err := os.ReadFile(path); err == nil {
		seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, errors.New("identity.key je oštećen")
		}
		priv := ed25519.NewKeyFromSeed(seed)
		return &Identity{Pub: priv.Public().(ed25519.PublicKey), Priv: priv}, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	if err := os.WriteFile(path, []byte(seed+"\n"), 0o600); err != nil {
		return nil, err
	}
	return &Identity{Pub: pub, Priv: priv}, nil
}

func decodePub(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, errors.New("neispravan javni ključ")
	}
	return ed25519.PublicKey(b), nil
}
