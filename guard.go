package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
)

// guard keeps one bug in a background task from closing all of Moba: the
// panic and its stack go to the log, and Moba keeps running.
// Use as the first line of a goroutine: defer guard("replikacija")
func guard(task string) {
	if r := recover(); r != nil {
		log.Printf("GREŠKA u „%s“: %v\n%s", task, r, debug.Stack())
	}
}

// setupCrashLog: if Moba still crashes, the reason is written to
// moba-crash.log next to the data folder (in tray mode there is no console).
func setupCrashLog(dataDir string) {
	p := filepath.Join(filepath.Dir(dataDir), "moba-crash.log")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	debug.SetCrashOutput(f, debug.CrashOptions{})
}

func guardLog(task string, r any) {
	log.Printf("GREŠKA u „%s“: %v\n%s", task, r, debug.Stack())
}
