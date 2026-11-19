package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// Recovery (0.13.0, first part): an encrypted copy of what makes the site the
// owner's (site key, inbox key, settings, data, messages) can also be kept on
// the gateway. It is opened only with the recovery key the owner prints: 20
// random bytes, written as 9 groups of 4 characters (with a check, so a typo
// is noticed). From the key come
//
//   - an X25519 key pair: Moba keeps only the public half and encrypts every
//     copy to it, so neither the gateway nor this computer can open the copies;
//   - the copy's address on the gateway (16 bytes): on a new computer the key
//     alone finds the copy, no site name or password is needed.
//
// Copy: "MOBA-OPORAVAK-1\n" | ephemeral X25519 public (32) | nonce (12) | AES-256-GCM(zip)
// AES key: HKDF-SHA256(X25519(eph, pub), salt = eph pub | pub, "moba-oporavak-1 sifra")

const (
	recoveryMagic     = "MOBA-OPORAVAK-1\n"
	recoverySecretLen = 20
	recoveryMaxBlob   = 20 << 20 // keys, settings, data and messages; the site itself comes from the gateway
)

// Crockford base32: no I, L, O, U (they are read as 1, 1, 0 or are not used).
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func recoveryCheck(secret []byte) []byte {
	s := sha256.Sum256(append([]byte("moba-oporavak-provera\n"), secret...))
	return s[:2]
}

// formatRecoveryKey: 20 secret bytes + 2 check bytes → 36 characters, 9 groups.
func formatRecoveryKey(secret []byte) string {
	raw := append(append([]byte{}, secret...), recoveryCheck(secret)...)
	var out strings.Builder
	var acc uint32
	bits := 0
	n := 0
	emit := func(v uint32) {
		if n > 0 && n%4 == 0 {
			out.WriteByte('-')
		}
		out.WriteByte(crockford[v&31])
		n++
	}
	for _, b := range raw {
		acc = acc<<8 | uint32(b)
		bits += 8
		for bits >= 5 {
			emit(acc >> (bits - 5))
			bits -= 5
		}
	}
	if bits > 0 {
		emit(acc << (5 - bits))
	}
	return out.String()
}

var errRecoveryKey = errors.New("ključ za oporavak nije ispravan (proveri da li je dobro prepisan)")

// parseRecoveryKey accepts the key with or without dashes and spaces, in small
// or capital letters, with O for 0 and I or L for 1.
func parseRecoveryKey(s string) ([]byte, error) {
	var vals []uint32
	for _, r := range strings.ToUpper(s) {
		switch r {
		case '-', ' ', '\t', '\n', '\r', '.':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		i := strings.IndexRune(crockford, r)
		if i < 0 {
			return nil, errRecoveryKey
		}
		vals = append(vals, uint32(i)) // #nosec G115 -- Crockford base32: vrednosti su 0-31 i 0-255 po konstrukciji
	}
	if len(vals) != 36 {
		return nil, errRecoveryKey
	}
	var raw []byte
	var acc uint32
	bits := 0
	for _, v := range vals {
		acc = acc<<5 | v
		bits += 5
		if bits >= 8 {
			raw = append(raw, byte(acc>>(bits-8))) // #nosec G115 -- Crockford base32: vrednosti su 0-31 i 0-255 po konstrukciji
			bits -= 8
		}
	}
	if len(raw) != recoverySecretLen+2 || acc&(1<<bits-1) != 0 {
		return nil, errRecoveryKey
	}
	secret := raw[:recoverySecretLen]
	if !bytes.Equal(raw[recoverySecretLen:], recoveryCheck(secret)) {
		return nil, errRecoveryKey
	}
	return secret, nil
}

func newRecoverySecret() []byte {
	b := make([]byte, recoverySecretLen)
	rand.Read(b)
	return b
}

// recoveryKeys: the private key that opens the copies and the copy's address.
func recoveryKeys(secret []byte) (*ecdh.PrivateKey, string, error) {
	pk, err := hkdf.Key(sha256.New, secret, nil, "moba-oporavak-1 kljuc", 32)
	if err != nil {
		return nil, "", err
	}
	priv, err := ecdh.X25519().NewPrivateKey(pk)
	if err != nil {
		return nil, "", err
	}
	look, err := hkdf.Key(sha256.New, secret, nil, "moba-oporavak-1 adresa", 16)
	if err != nil {
		return nil, "", err
	}
	return priv, hex.EncodeToString(look), nil
}

func recoveryAEAD(shared, ephPub, pub []byte) (cipher.AEAD, error) {
	k, err := hkdf.Key(sha256.New, shared, append(append([]byte{}, ephPub...), pub...), "moba-oporavak-1 sifra", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// sealRecovery encrypts to the recovery public key (only the printed key opens it).
func sealRecovery(pub *ecdh.PublicKey, plain []byte) ([]byte, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := eph.ECDH(pub)
	if err != nil {
		return nil, err
	}
	ephPub := eph.PublicKey().Bytes()
	gcm, err := recoveryAEAD(shared, ephPub, pub.Bytes())
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	rand.Read(nonce)
	out := append([]byte(recoveryMagic), ephPub...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plain, []byte(recoveryMagic)), nil
}

func openRecovery(priv *ecdh.PrivateKey, blob []byte) ([]byte, error) {
	if !bytes.HasPrefix(blob, []byte(recoveryMagic)) {
		return nil, errors.New("ovo nije kopija za oporavak")
	}
	rest := blob[len(recoveryMagic):]
	if len(rest) < 32+12+16 {
		return nil, errors.New("kopija za oporavak je oštećena")
	}
	ephPub, err := ecdh.X25519().NewPublicKey(rest[:32])
	if err != nil {
		return nil, errors.New("kopija za oporavak je oštećena")
	}
	shared, err := priv.ECDH(ephPub)
	if err != nil {
		return nil, errors.New("kopija za oporavak je oštećena")
	}
	gcm, err := recoveryAEAD(shared, rest[:32], priv.PublicKey().Bytes())
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, rest[32:44], rest[44:], []byte(recoveryMagic))
	if err != nil {
		return nil, errors.New("ključ ne otvara ovu kopiju (ili je kopija oštećena)")
	}
	return plain, nil
}

var lookupRe = func(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && strings.ToLower(s) == s
}
