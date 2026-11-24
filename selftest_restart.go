package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// restoreRestart (0.13.28): a restored backup waits next to the data folder
// until a new Moba starts; a folder held for a moment (antivirus) is retried,
// a failed move puts the old data back and the restore keeps waiting; the
// panel tells a new Moba from the old one by its boot id and can ask again.
func (t *selfTest) restoreRestart() error {
	defer func(r func(string, string) error, w time.Duration) { renameDir, restoreRetryWait = r, w }(renameDir, restoreRetryWait)
	restoreRetryWait = time.Millisecond
	root := filepath.Join(t.root, "restart")
	data := filepath.Join(root, "node")
	stage := data + restoreDir
	os.MkdirAll(data, 0o700)
	os.WriteFile(filepath.Join(data, "staro"), []byte("1"), 0o600)
	if restorePending(data) {
		return errors.New("vraćanje čeka, a kopije nema")
	}
	if ok, err := applyPendingRestore(data); ok || err != nil {
		return fmt.Errorf("pokretanje bez kopije: %v %v", ok, err)
	}
	os.MkdirAll(stage, 0o700)
	os.WriteFile(filepath.Join(stage, "identity.key"), []byte("k"), 0o600)
	if !restorePending(data) {
		return errors.New("spremna kopija se ne vidi")
	}

	// the restored folder cannot be moved in: the old data is back, the copy waits
	renameDir = func(from, to string) error {
		if from == stage {
			return errors.New("zauzeto")
		}
		return os.Rename(from, to)
	}
	if ok, err := applyPendingRestore(data); ok || err == nil {
		return errors.New("neuspelo premeštanje je prijavljeno kao vraćanje")
	}
	if _, err := os.Stat(filepath.Join(data, "staro")); err != nil {
		return errors.New("posle neuspelog vraćanja stari podaci nisu na mestu")
	}
	if !restorePending(data) {
		return errors.New("posle neuspelog vraćanja kopija više ne čeka")
	}

	// held for a moment: retried until it lets go
	busy := 3
	renameDir = func(from, to string) error {
		if busy > 0 {
			busy--
			return errors.New("zauzeto")
		}
		return os.Rename(from, to)
	}
	if ok, err := applyPendingRestore(data); !ok || err != nil {
		return fmt.Errorf("vraćanje posle kratkog zauzeća: %v %v", ok, err)
	}
	if _, err := os.Stat(filepath.Join(data, "identity.key")); err != nil {
		return errors.New("vraćeni podaci nisu u folderu")
	}
	if restorePending(data) {
		return errors.New("posle vraćanja kopija i dalje čeka")
	}
	old, _ := filepath.Glob(data + "-pre-restore-*")
	if len(old) != 1 {
		return fmt.Errorf("stari podaci nisu sačuvani sa strane: %v", old)
	}
	if b, _ := os.ReadFile(filepath.Join(old[0], "staro")); string(b) != "1" {
		return errors.New("u sačuvanim starim podacima nema starog fajla")
	}

	// the panel: boot id and a waiting restore; "Pokreni ponovo"
	n, err := newNode(nodeConfig{dataDir: filepath.Join(root, "panel"), gateway: t.gwURL, gatewayExplicit: true, maxSiteMB: 50})
	if err != nil {
		return err
	}
	n.noRestart = true
	status := func() map[string]any {
		rec := httptest.NewRecorder()
		n.apiStatus(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
		var m map[string]any
		json.Unmarshal(rec.Body.Bytes(), &m)
		return m
	}
	restart := func() (int, string) {
		rec := httptest.NewRecorder()
		n.apiRestart(rec, httptest.NewRequest(http.MethodPost, "/api/restart", strings.NewReader("{}")))
		return rec.Code, rec.Body.String()
	}
	if s := status(); s["boot"] != bootID || bootID == "" || s["restore_pending"] != false {
		return fmt.Errorf("stanje bez vraćanja: boot %v, čeka %v", s["boot"], s["restore_pending"])
	}
	if code, _ := restart(); code != http.StatusBadRequest {
		return errors.New("ponovno pokretanje prihvaćeno, a ništa ne čeka")
	}
	os.MkdirAll(n.dataDir+restoreDir, 0o700)
	os.WriteFile(filepath.Join(n.dataDir+restoreDir, "identity.key"), []byte("k"), 0o600)
	n.restartErr = "staro"
	if s := status(); s["restore_pending"] != true || s["restart_err"] != "staro" {
		return fmt.Errorf("panel ne zna da vraćanje čeka: %v %v", s["restore_pending"], s["restart_err"])
	}
	if code, body := restart(); code != 200 || !strings.Contains(body, bootID) || n.restartErr != "" {
		return fmt.Errorf("pokreni ponovo: %d %s (greška %q)", code, body, n.restartErr)
	}
	return nil
}
