package main

import (
	"encoding/json"
	"testing"
)

func TestPublicSnapshot(t *testing.T) {
	d := openData(t.TempDir())
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(d.SaveCollection(Collection{Name: "proizvodi", Mode: modePublic, Fields: []string{"naziv"}}))
	must(d.SaveCollection(Collection{Name: "porudzbine", Mode: modePrivate}))
	must(d.SaveCollection(Collection{Name: "recenzije", Mode: modeModerated}))
	if _, err := d.Upsert("proizvodi", "", map[string]string{"naziv": "Lala", "_skriveno": "x"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.AddFromVisitor("proizvodi", "m1", 1, map[string]string{"naziv": "hak"}); err == nil {
		t.Fatal("visitor wrote to a public collection")
	}
	d.AddFromVisitor("porudzbine", "m2", 1, map[string]string{"ime": "Ana"})
	d.AddFromVisitor("recenzije", "m3", 1, map[string]string{"tekst": "super"})
	if added, _, _ := d.AddFromVisitor("recenzije", "m3", 1, map[string]string{"tekst": "super"}); added {
		t.Fatal("re-delivery stored twice")
	}
	files := d.PublicFiles()
	if _, ok := files["_data/porudzbine.json"]; ok {
		t.Fatal("private collection published")
	}
	var rev []map[string]any
	json.Unmarshal(files["_data/recenzije.json"], &rev)
	if len(rev) != 0 {
		t.Fatal("pending review published")
	}
	var prod []map[string]any
	json.Unmarshal(files["_data/proizvodi.json"], &prod)
	if len(prod) != 1 || prod[0]["naziv"] != "Lala" || prod[0]["_skriveno"] != nil {
		t.Fatalf("bad public data: %v", prod)
	}
	must(d.Act("recenzije", "approve", "m3"))
	json.Unmarshal(d.PublicFiles()["_data/recenzije.json"], &rev)
	if len(rev) != 1 {
		t.Fatal("approved review not published")
	}
	if m := d.SubmitModes(); m["porudzbine"] != modePrivate || m["recenzije"] != modeModerated || m["proizvodi"] != "" {
		t.Fatalf("bad submit modes %v", m)
	}
	// reload from disk
	d2 := openData(d.dir[:len(d.dir)-len("/data")])
	if len(d2.Collections()) != 3 {
		t.Fatal("collections not persisted")
	}
}
