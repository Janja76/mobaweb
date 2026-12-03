package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The script really seals as Moba and the phone open (run in Node's WebCrypto;
// skipped where there is no node).
func TestFormSealJSOpensInGo(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("nema node")
	}
	inbox, _ := ecdh.X25519().GenerateKey(rand.Reader)
	phone, _ := ecdh.P256().GenerateKey(rand.Reader)
	k := formKeys{Inbox: base64.StdEncoding.EncodeToString(inbox.PublicKey().Bytes()),
		Phones: []phoneKey{{ID: "0000000000000000001-aaaaaaaaaaaa", Box: base64.RawURLEncoding.EncodeToString(phone.PublicKey().Bytes())}}}
	kb, _ := json.Marshal(k)
	js := strings.Replace(formSealJS, "__KLJUCEVI__", string(kb), 1)
	harness := `globalThis.window=globalThis;globalThis.document={currentScript:{src:'https://ana.moba.test/_forma.js'},addEventListener(){}};
globalThis.location={href:'https://ana.moba.test/',origin:'https://ana.moba.test'};
let sent=null;globalThis.fetch=async(url,o)=>{sent={url,body:JSON.parse(o.body)};return{ok:true,status:202,json:async()=>({ok:true})}};
` + js + `
(async()=>{if(!(await mobaForma.sifruje())){console.log('NEMA-X25519');return}
await mobaForma.posalji('kontakt',{ime:'Ana Š',poruka:'Zdravo\nsvete',_gotcha:'',_next:'/hvala.html',izbor:['a','b']});console.log(JSON.stringify(sent))})().catch(e=>{console.log('GRESKA '+e);process.exit(1)})`
	p := filepath.Join(t.TempDir(), "h.js")
	os.WriteFile(p, []byte(harness), 0o600)
	out, err := exec.Command(node, p).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v %s", err, out)
	}
	if strings.TrimSpace(string(out)) == "NEMA-X25519" {
		t.Skip("ovaj node nema X25519 u WebCrypto")
	}
	var sent struct {
		URL  string            `json:"url"`
		Body map[string]string `json:"body"`
	}
	if err := json.Unmarshal(out, &sent); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if sent.URL != "https://ana.moba.test/_forms/kontakt" || sent.Body["_next"] != "/hvala.html" {
		t.Fatalf("sent: %+v", sent)
	}
	for k, v := range sent.Body {
		if strings.Contains(v, "Ana") || strings.Contains(v, "Zdravo") {
			t.Fatalf("plain text in %s", k)
		}
	}
	blob, boxes, ok := sealedFrom(sent.Body["_moba_sealed"], sent.Body["_moba_phones"])
	if !ok || len(boxes) != 1 {
		t.Fatalf("sealedFrom: %v %d", ok, len(boxes))
	}
	s := Submission{Sealed: blob}
	openSealedFields(inbox, &s)
	if !s.E2E || s.Sealed != nil || s.Fields["ime"][0] != "Ana Š" || s.Fields["poruka"][0] != "Zdravo\nsvete" || len(s.Fields["izbor"]) != 2 || len(s.Fields) != 3 {
		t.Fatalf("opened in Moba: %+v", s)
	}
	pl, err := openForPhone(phone, boxes[k.Phones[0].ID])
	if err != nil || !strings.Contains(string(pl), `"Ana Š"`) || !strings.Contains(string(pl), `"t":"polja"`) {
		t.Fatalf("opened on the phone: %v %s", err, pl)
	}
	// another key does not open it, and a changed byte breaks it
	other, _ := ecdh.X25519().GenerateKey(rand.Reader)
	s2 := Submission{Sealed: blob}
	openSealedFields(other, &s2)
	if _, bad := s2.Fields["Greška"]; !bad && s2.Fields["Error"] == nil {
		t.Fatalf("another key opened it: %+v", s2.Fields)
	}
	b3 := append([]byte(nil), blob...)
	b3[len(b3)-1] ^= 1
	s3 := Submission{Sealed: b3}
	openSealedFields(inbox, &s3)
	if s3.Fields["ime"] != nil {
		t.Fatal("a changed message opened")
	}
}

// fields named with "_" are the gateway's (honeypot, next page), never the visitor's text
func TestOpenSealedFieldsDropsUnderscore(t *testing.T) {
	k, _ := ecdh.X25519().GenerateKey(rand.Reader)
	plain, _ := json.Marshal(map[string]any{"t": "polja", "f": map[string][]string{"ime": {"A"}, "_next": {"/x"}, "": {"y"}}})
	blob, err := sealForInbox(base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()), plain)
	if err != nil {
		t.Fatal(err)
	}
	s := Submission{Sealed: blob}
	openSealedFields(k, &s)
	if len(s.Fields) != 1 || s.Fields["ime"][0] != "A" {
		t.Fatalf("%+v", s.Fields)
	}
}

func TestSealedFrom(t *testing.T) {
	good := base64.StdEncoding.EncodeToString(make([]byte, 80))
	box := base64.RawURLEncoding.EncodeToString(make([]byte, 120))
	if _, _, ok := sealedFrom("nije base64!", ""); ok {
		t.Fatal("bad base64")
	}
	if _, _, ok := sealedFrom(base64.StdEncoding.EncodeToString(make([]byte, 20)), ""); ok {
		t.Fatal("too short")
	}
	if _, _, ok := sealedFrom(good, "{nije json"); ok {
		t.Fatal("bad phones json")
	}
	_, ph, ok := sealedFrom(good, `{"0000000000000000001-aaaaaaaaaaaa":"`+box+`","../x":"`+box+`","0000000000000000002-bbbbbbbbbbbb":"kratko"}`)
	if !ok || len(ph) != 1 {
		t.Fatalf("phones: %v %v", ok, ph)
	}
}

func TestSealedSitesNote(t *testing.T) {
	s := openSealedSites(t.TempDir())
	s.note("a", "0.29.3")
	s.note("b", "0.30.0")
	s.note("c", "0.31.2")
	if s.ok("a") || !s.ok("b") || !s.ok("c") {
		t.Fatalf("%v", s.m)
	}
	s.note("b", "0.29.0") // went back to an older Moba
	if s.ok("b") {
		t.Fatal("an older Moba must not get sealed messages")
	}
	if !openSealedSites(s.path[:len(s.path)-len("forme-sifrovane.json")]).ok("c") {
		t.Fatal("not kept on disk")
	}
}

func TestKeepSealedForPhone(t *testing.T) {
	ps := openPhones(t.TempDir())
	p := Phone{ID: "0000000000000000001-aaaaaaaaaaaa", BoxPub: "x"}
	ps.phones = append(ps.phones, &p)
	meta := PhoneMsg{T: "msg", Site: "s", ID: "m1", Kind: "poruka", Sealed: true}
	for i := 0; i < 2; i++ { // the second time is not added again
		if err := ps.keepSealed(p, "m1", time.Now().Unix(), "KUTIJA", meta); err != nil {
			t.Fatal(err)
		}
	}
	items := ps.extra().box[p.ID]
	if len(items) != 1 || items[0].Box != "KUTIJA" || items[0].M == nil || !items[0].M.Sealed || items[0].M.ID != "m1" {
		t.Fatalf("%+v", items)
	}
}
