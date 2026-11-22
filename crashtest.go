package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Crash checks (0.11.1): what the gateway confirmed to a visitor (a booking and its
// message to the owner) must survive a sudden stop, and a stop half-way must never
// leave a broken file.

const crashSite = "prekid"

func crashMsg(i int) []byte { // a recognizable message of some size
	return bytes.Repeat([]byte(fmt.Sprintf("poruka-%06d;", i)), 400)
}

// The child is started with MOBA_CRASH_CHILD=DIR|FIRST (works from the moba
// program and from "go test" alike) and never returns: it is killed.
func init() {
	if v := os.Getenv("MOBA_CRASH_CHILD"); v != "" {
		dir, first, _ := strings.Cut(v, "|")
		n, _ := strconv.Atoi(first)
		crashChild(dir, n)
	}
}

// crashChild runs as a separate process: it
// books slot after slot like the gateway does (save the booking, queue the message
// for the owner, then confirm) and prints "OK i" after each confirmation, until killed.
func crashChild(dir string, first int) {
	g := &Gateway{dataDir: dir, bookings: openBookings(dir)}
	b := g.bookings
	out := bufio.NewWriter(os.Stdout)
	for i := first; ; i++ {
		b.mu.Lock()
		s := b.siteLocked(crashSite)
		if s.Cals["termini"] == nil {
			s.Cals["termini"] = &BookingCal{Name: "termini"}
		}
		slot := time.Now().Add(48*time.Hour).Unix() + int64(i)
		b.takeLocked(s, codeHash(strconv.Itoa(i)), bookingCode{Cal: "termini", Slot: slot})
		err := b.saveLocked(crashSite)
		b.mu.Unlock()
		if err == nil {
			err = g.enqueue(crashSite, fmt.Sprintf("%09d", i), crashMsg(i))
		}
		if err != nil && strings.Contains(err.Error(), "red je pun") {
			// a fast disk filled the owner's queue before the kill; the booking
			// was not confirmed, so wait to be killed instead of failing
			out.Flush()
			select {}
		}
		if err != nil {
			fmt.Fprintln(out, "GRESKA", err)
			out.Flush()
			os.Exit(1)
		}
		fmt.Fprintln(out, "OK", i)
		out.Flush()
	}
}

// crashCheck: the state on disk after a stop. confirmed = what was confirmed so far.
func crashCheck(dir string, confirmed map[int]bool) error {
	raw, err := os.ReadFile(filepath.Join(dir, "bookings", crashSite+".json"))
	if err != nil {
		if len(confirmed) == 0 {
			return nil
		}
		return fmt.Errorf("rezervacije: %v", err)
	}
	var s siteBookings
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("fajl sa rezervacijama je oštećen: %v", err)
	}
	for i := range confirmed {
		if _, ok := s.Codes[codeHash(strconv.Itoa(i))]; !ok {
			return fmt.Errorf("potvrđena rezervacija %d je izgubljena", i)
		}
	}
	ms, _ := filepath.Glob(filepath.Join(dir, "inbox", crashSite, "*.msg"))
	have := map[int]bool{}
	for _, m := range ms {
		i, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(m), ".msg"))
		if err != nil {
			return fmt.Errorf("nepoznat fajl %s", filepath.Base(m))
		}
		b, _ := os.ReadFile(m)
		if !bytes.Equal(b, crashMsg(i)) {
			return fmt.Errorf("poruka %d je nedovršena (%d bajtova)", i, len(b))
		}
		have[i] = true
	}
	for i := range confirmed {
		if !have[i] {
			return fmt.Errorf("poruka vlasniku za potvrđenu rezervaciju %d je izgubljena", i)
		}
	}
	return nil
}

func (t *selfTest) crashes() error {
	// 1) a stop at every stage of a write: the old file stays whole, nothing half-written is left
	dir := filepath.Join(t.root, "prekid-faze")
	os.MkdirAll(dir, 0o700)
	g := &Gateway{dataDir: dir, bookings: openBookings(dir)}
	if err := g.enqueue(crashSite, "000000001", crashMsg(1)); err != nil {
		return err
	}
	for _, stage := range []string{"upisano", "pre-zamene"} {
		durableCrash = func(st string) {
			if st == stage {
				panic("prekid")
			}
		}
		func() {
			defer func() { recover() }()
			g.enqueue(crashSite, "000000002", crashMsg(2))
		}()
		func() {
			defer func() { recover() }()
			b := g.bookings
			b.mu.Lock()
			defer b.mu.Unlock()
			s := b.siteLocked(crashSite)
			b.takeLocked(s, codeHash("x"+stage), bookingCode{Cal: "termini", Slot: time.Now().Add(time.Hour).Unix()})
			b.saveLocked(crashSite)
		}()
		durableCrash = nil
		if _, err := os.Stat(filepath.Join(g.inboxDir(crashSite), "000000002.msg")); err == nil {
			return fmt.Errorf("prekid (%s): ostala je nedovršena poruka (.msg)", stage)
		}
		if b, _ := os.ReadFile(filepath.Join(g.inboxDir(crashSite), "000000001.msg")); !bytes.Equal(b, crashMsg(1)) {
			return fmt.Errorf("prekid (%s): ranija poruka je oštećena", stage)
		}
	}
	tmps := func() []string {
		a, _ := filepath.Glob(filepath.Join(dir, "inbox", "*", "*.tmp"))
		b, _ := filepath.Glob(filepath.Join(dir, "bookings", "*.tmp"))
		return append(a, b...)
	}
	if len(tmps()) == 0 {
		return errors.New("posle prekida nema privremenih fajlova (upis ne ide preko privremenog fajla)")
	}
	// the gateway, when it starts again, removes what the stop left behind
	if _, err := newGateway(gwConfig{dataDir: dir, base: "http://127.0.0.1:1", domain: "moba.test", maxSiteMB: 5, noUserGate: true}); err != nil {
		return err
	}
	if ms := tmps(); len(ms) > 0 {
		return fmt.Errorf("posle pokretanja kapije ostali su nedovršeni upisi: %v", ms)
	}

	// 2) the real thing: a separate process booking as fast as it can, killed (kill -9) again and again
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir = filepath.Join(t.root, "prekid-procesa")
	os.MkdirAll(dir, 0o700)
	confirmed := map[int]bool{}
	next := 0
	for round := 0; round < 12; round++ {
		cmd := exec.Command(exe) // #nosec G204 -- pokreće se sama Moba ili pregledač/izbor foldera sa fiksnim argumentima
		cmd.Env = append(os.Environ(), "MOBA_CRASH_CHILD="+dir+"|"+strconv.Itoa(next))
		stdout, _ := cmd.StdoutPipe()
		cmd.Stderr = nil
		if err := cmd.Start(); err != nil {
			return err
		}
		lines := make(chan string, 1024)
		go func() {
			sc := bufio.NewScanner(stdout)
			for sc.Scan() {
				lines <- sc.Text()
			}
			close(lines)
		}()
		time.Sleep(time.Duration(60+round*17) * time.Millisecond)
		cmd.Process.Signal(syscall.SIGKILL)
		for l := range lines {
			if i, err := strconv.Atoi(strings.TrimPrefix(l, "OK ")); err == nil && strings.HasPrefix(l, "OK ") {
				confirmed[i] = true
				if i >= next {
					next = i + 1
				}
			} else if l != "" {
				return fmt.Errorf("proces: %s", l)
			}
		}
		cmd.Wait()
		next++ // the one being written when killed may or may not be there; never reuse its number
		if err := crashCheck(dir, confirmed); err != nil {
			return fmt.Errorf("posle %d. prekida: %v", round+1, err)
		}
		cleanInterruptedWrites(dir) // as the gateway does when it starts again
	}
	if len(confirmed) < 24 {
		return fmt.Errorf("proces je potvrdio samo %d rezervacija u 12 pokušaja", len(confirmed))
	}
	return nil
}
