package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ownerOnline (0.13.31): the gateway counts how long the owner's Moba was
// connected, split by days, with the running connection included; the owner
// sees the share of the last 30 days, counted only since counting started.
func (t *selfTest) ownerOnline() error {
	dir := filepath.Join(t.root, "na-mrezi")
	os.MkdirAll(dir, 0o700)
	s := openOwnerStats(dir)
	loc := time.Local
	t0 := time.Date(2026, 11, 20, 23, 30, 0, 0, loc)
	s.onFrom = t0.Add(-time.Hour).Unix()
	s.Online("sajt", true, t0)
	s.Online("sajt", false, t0.Add(time.Hour)) // over midnight: half on each day
	if a, b := s.data["sajt"]["2026-11-20"], s.data["sajt"]["2026-11-21"]; a == nil || b == nil || a.On != 1800 || b.On != 1800 {
		return fmt.Errorf("vreme preko ponoći: %+v %+v", a, b)
	}
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, loc)
	r := s.reportAt("sajt", 30, now)
	if r.OnlineSec != 3600 || r.WindowSec != int64(13*3600+1800) {
		return fmt.Errorf("na mreži %d od %d s", r.OnlineSec, r.WindowSec)
	}
	if d := r.Days[len(r.Days)-1]; d.Day != "2026-11-21" || d.On != 1800 {
		return fmt.Errorf("današnji dan: %+v", d)
	}
	// connected now: the running part counts, and a minute tick does not count it twice
	s.Online("sajt", true, now.Add(-30*time.Minute))
	if r := s.reportAt("sajt", 30, now); r.OnlineSec != 3600+1800 {
		return fmt.Errorf("sa vezom koja traje: %d", r.OnlineSec)
	}
	s.tickOnline(now)
	if r := s.reportAt("sajt", 30, now); r.OnlineSec != 3600+1800 {
		return fmt.Errorf("posle otkucaja: %d", r.OnlineSec)
	}
	// counting began later than the 30 days: only that part is the window
	s.onFrom = now.Add(-2 * time.Hour).Unix()
	if r := s.reportAt("sajt", 30, now); r.WindowSec != 7200 || r.OnlineSec > r.WindowSec {
		return fmt.Errorf("prozor od početka brojanja: %d od %d", r.OnlineSec, r.WindowSec)
	}
	// kept on disk with the beginning of counting
	s.dirty = true
	s.save()
	s2 := openOwnerStats(dir)
	if d := s2.data["sajt"]["2026-11-21"]; d == nil || d.On != 3600 || s2.onFrom != s.onFrom {
		return fmt.Errorf("posle ponovnog pokretanja: %+v, od %d", d, s2.onFrom)
	}

	// the real gateway: the connected owner of the self-test is online
	rep := t.g.ownerStats.Report(t.site(), 30)
	if rep.WindowSec <= 0 || rep.OnlineSec <= 0 || rep.OnlineSec > rep.WindowSec {
		return fmt.Errorf("kapija: na mreži %d od %d s", rep.OnlineSec, rep.WindowSec)
	}
	t.g.ownerStats.mu.Lock()
	_, live := t.g.ownerStats.live[t.site()]
	t.g.ownerStats.mu.Unlock()
	if !live {
		return errors.New("povezan vlasnik se ne broji")
	}
	// a Moba that connects and goes away: counting starts and stops
	ps := &session{site: "probni-na-mrezi"}
	t.g.register(ps)
	t.g.ownerStats.mu.Lock()
	_, on := t.g.ownerStats.live[ps.site]
	t.g.ownerStats.mu.Unlock()
	t.g.unregister(ps)
	t.g.ownerStats.mu.Lock()
	_, still := t.g.ownerStats.live[ps.site]
	t.g.ownerStats.mu.Unlock()
	t.g.ownerStats.Forget(ps.site)
	if !on || still {
		return fmt.Errorf("povezivanje i odlazak: broji se %v, posle odlaska %v", on, still)
	}
	return nil
}
