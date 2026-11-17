package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupRestore(t *testing.T) {
	if _, err := decryptBackup("x", []byte("nije kopija")); err == nil {
		t.Fatal("accepted garbage")
	}
	blob, _ := encryptBackup("tajna-lozinka", []byte("sadrzaj"))
	if _, err := decryptBackup("pogresna-lozinka", blob); err == nil {
		t.Fatal("wrong password accepted")
	}
	if p, err := decryptBackup("tajna-lozinka", blob); err != nil || string(p) != "sadrzaj" {
		t.Fatal("roundtrip failed")
	}

	// computer A: site + data
	root := t.TempDir()
	site := filepath.Join(root, "sajt")
	os.MkdirAll(site, 0o755)
	os.WriteFile(filepath.Join(site, "index.html"), []byte("<h1>Latica</h1>"), 0o644)
	a, err := newNode(nodeConfig{dataDir: filepath.Join(root, "a"), gateway: "http://127.0.0.1:1", maxSiteMB: 10})
	if err != nil {
		t.Fatal(err)
	}
	a.data.SaveCollection(Collection{Name: "proizvodi", Mode: modePublic, Fields: []string{"naziv"}})
	a.data.Upsert("proizvodi", "", map[string]string{"naziv": "Lala"})
	if _, err := a.Publish(site); err != nil {
		t.Fatal(err)
	}
	a.settings.Name = "latica"
	backup, meta, err := a.MakeBackup("dugacka-lozinka")
	if err != nil || meta.Site != a.id.SiteID() {
		t.Fatal(err)
	}

	// computer B: fresh, then restore
	bDir := filepath.Join(root, "b")
	b0, _ := newNode(nodeConfig{dataDir: bDir, gateway: "http://127.0.0.1:1", maxSiteMB: 10})
	oldID := b0.id.SiteID()
	if _, err := StageRestore(bDir, "pogresna", backup); err == nil {
		t.Fatal("restore with wrong password")
	}
	if _, err := StageRestore(bDir, "dugacka-lozinka", backup); err != nil {
		t.Fatal(err)
	}
	b, err := newNode(nodeConfig{dataDir: bDir, gateway: "http://127.0.0.1:1", maxSiteMB: 10})
	if err != nil {
		t.Fatal(err)
	}
	if b.id.SiteID() != a.id.SiteID() || b.id.SiteID() == oldID {
		t.Fatal("identity not restored")
	}
	if b.settings.Name != "latica" || len(b.data.Collections()) != 1 {
		t.Fatalf("settings/data not restored: %+v", b.settings)
	}
	if b.store.Get(b.id.SiteID()) == nil {
		t.Fatal("own site not restored")
	}
	// previous data kept aside
	if m, _ := filepath.Glob(bDir + "-pre-restore-*"); len(m) != 1 {
		t.Fatal("old data not kept")
	}
	// site folder does not exist on B: republish from the stored copy
	os.RemoveAll(site)
	dir, isFolder := b.sourceDir()
	if isFolder || dir == "" {
		t.Fatal("expected stored copy as source")
	}
	b.data.Upsert("proizvodi", "", map[string]string{"naziv": "Ruža"})
	m, err := b.publish(dir, isFolder)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files["index.html"]; !ok || m.Files["_data/proizvodi.json"].Size == 0 {
		t.Fatal("republish from copy lost files")
	}
}

func TestBackupFileName(t *testing.T) {
	loc := time.FixedZone("CET", 3600)
	a := backupFileName("moba-latica", ".moba", time.Date(2026, 11, 17, 9, 5, 7, 0, loc))
	b := backupFileName("moba-latica", ".moba", time.Date(2026, 11, 17, 11, 58, 12, 0, loc))
	if a != "moba-latica-2026-11-17_09-05-07.moba" {
		t.Errorf("name = %q", a)
	}
	if a == b {
		t.Error("two backups on the same day get the same name")
	}
	if a >= b {
		t.Error("names do not sort by time")
	}
}
