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

// encode36: 22 bytes → 36 Crockford characters in 9 groups of 4.
func encode36(raw []byte) string {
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

// formatRecoveryKey: 20 secret bytes + 2 check bytes → 36 characters, 9 groups.
func formatRecoveryKey(secret []byte) string {
	return encode36(append(append([]byte{}, secret...), recoveryCheck(secret)...))
}

var errRecoveryKey = errors.New("ključ za oporavak nije ispravan (proveri da li je dobro prepisan)")

// decode36: the 36 characters back to 22 bytes. It accepts the text with or
// without dashes and spaces, in small or capital letters, with O for 0 and I
// or L for 1.
func decode36(s string) ([]byte, error) {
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
	return raw, nil
}

func parseRecoveryKey(s string) ([]byte, error) {
	if _, _, ok := shareOf(s); ok {
		return nil, errors.New("ovo je jedan deo ključa za oporavak; upiši i drugi deo")
	}
	raw, err := decode36(s)
	if err != nil {
		return nil, err
	}
	secret := raw[:recoverySecretLen]
	if !bytes.Equal(raw[recoverySecretLen:], recoveryCheck(secret)) {
		return nil, errRecoveryKey
	}
	return secret, nil
}

// ---------- the key in three parts, any two open it (0.13.24) ----------
//
// Shamir's scheme over GF(256), byte by byte: f(x) = s + a·x with a random a,
// part x is f(x) for x = 1, 2, 3. One part alone says nothing about s; any two
// give s back. The parts are written like the key, with "D1-", "D2-" or "D3-"
// in front and their own check, so a typo or a mixed-up part is noticed.
//   D1: printed on paper, D2: kept on the phone (QR into a password manager),
//   D3: kept by the gateway and shown only after signing in to the account.

func shMul(a, b byte) byte {
	var p byte
	for b > 0 {
		if b&1 != 0 {
			p ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1b // x^8 + x^4 + x^3 + x + 1
		}
		b >>= 1
	}
	return p
}

func shInv(a byte) byte { // a^254
	r := byte(1)
	for i := 0; i < 254; i++ {
		r = shMul(r, a)
	}
	return r
}

// splitRecovery: the three parts (x = 1, 2, 3) of a secret.
func splitRecovery(secret []byte) [3][]byte {
	coef := make([]byte, len(secret))
	rand.Read(coef)
	var parts [3][]byte
	for i := range parts {
		x := byte(i + 1)
		parts[i] = make([]byte, len(secret))
		for j, s := range secret {
			parts[i][j] = s ^ shMul(coef[j], x)
		}
	}
	return parts
}

// combineRecovery: the secret from two different parts.
func combineRecovery(x1 byte, y1 []byte, x2 byte, y2 []byte) ([]byte, error) {
	if x1 == x2 || x1 < 1 || x1 > 3 || x2 < 1 || x2 > 3 || len(y1) != len(y2) {
		return nil, errors.New("potrebna su dva različita dela ključa (npr. deo 1 i deo 2)")
	}
	inv := shInv(x1 ^ x2)
	out := make([]byte, len(y1))
	for j := range y1 {
		a := shMul(y1[j]^y2[j], inv) // the slope
		out[j] = y1[j] ^ shMul(a, x1)
	}
	return out, nil
}

func shareCheck(x byte, y []byte) []byte {
	s := sha256.Sum256(append([]byte{'m', 'o', 'b', 'a', '-', 'd', 'e', 'o', '-', '0' + x, '\n'}, y...))
	return s[:2]
}

func formatShare(x byte, y []byte) string {
	return "D" + string('0'+rune(x)) + "-" + encode36(append(append([]byte{}, y...), shareCheck(x, y)...))
}

// shareOf: a part of the key ("D2-…"), or ok = false if s is not one.
func shareOf(s string) (byte, []byte, bool) {
	t := strings.ToUpper(strings.TrimSpace(s))
	if len(t) < 3 || t[0] != 'D' || t[1] < '1' || t[1] > '3' {
		return 0, nil, false
	}
	raw, err := decode36(t[2:])
	if err != nil {
		return 0, nil, false
	}
	x, y := t[1]-'0', raw[:recoverySecretLen]
	if !bytes.Equal(raw[recoverySecretLen:], shareCheck(x, y)) {
		return 0, nil, false
	}
	return x, y, true
}

// looksLikeShare: 38 characters starting with D1, D2 or D3 (a whole key has 36).
func looksLikeShare(s string) bool {
	t := strings.ToUpper(strings.TrimSpace(s))
	n := 0
	for _, r := range t {
		if !strings.ContainsRune("- \t\n\r.", r) {
			n++
		}
	}
	return n == 38 && len(t) >= 2 && t[0] == 'D' && t[1] >= '1' && t[1] <= '3'
}

// recoverySecretFrom: the secret from one whole key, or from two parts.
func recoverySecretFrom(key, key2 string) ([]byte, error) {
	x1, y1, ok1 := shareOf(key)
	if !ok1 {
		if secret, err := parseRecoveryKey(key); err == nil {
			return secret, nil
		}
		if looksLikeShare(key) {
			return nil, errors.New("prvi deo ključa nije ispravan (proveri da li je dobro prepisan)")
		}
		return nil, errRecoveryKey
	}
	if strings.TrimSpace(key2) == "" {
		return nil, errors.New("ovo je jedan deo ključa za oporavak; upiši i drugi deo")
	}
	x2, y2, ok2 := shareOf(key2)
	if !ok2 {
		return nil, errors.New("drugi deo ključa nije ispravan (proveri da li je dobro prepisan)")
	}
	return combineRecovery(x1, y1, x2, y2)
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
