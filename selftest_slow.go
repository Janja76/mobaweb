package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"time"
)

// slowOwner (0.19.0): when the owner's computer does not answer (its internet
// is gone), visitors do not wait: the gateway gives its verified copy after at
// most cachedWait, then skips that computer for slowPause; an answer clears it.
func (t *selfTest) slowOwner() error {
	t.g.mu.Lock()
	s := t.g.owners[t.site()]
	t.g.mu.Unlock()
	if s == nil {
		return errors.New("vlasnik nije povezan")
	}
	s.slowUntil.Store(time.Now().Add(slowPause).UnixNano())
	start := time.Now()
	a, err := t.page(t.site(), "/")
	if err := expect(a, err, 200, ""); err != nil {
		return err
	}
	if by := a.hdr.Get("X-Moba-Served-By"); by == "owner" || by == "" || time.Since(start) > 2*time.Second { // a neighbour or the gateway's copy
		return fmt.Errorf("spor računar: stranicu je dao „%s“ posle %v", by, time.Since(start))
	}
	// an answer from the computer clears it
	resp, err := s.roundTripWait(httptest.NewRequest("GET", "/", nil), nil, t.site(), "/", false, cachedWait)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if s.slow() {
		return errors.New("računar koji je odgovorio i dalje se preskače")
	}
	if a, err := t.page(t.site(), "/"); err != nil || a.hdr.Get("X-Moba-Served-By") != "owner" {
		return fmt.Errorf("posle odgovora stranicu daje „%s“", a.hdr.Get("X-Moba-Served-By"))
	}
	// a computer that does not answer: the wait ends, and it is marked slow
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go io.Copy(io.Discard, c2)
	dead := &session{fc: newFrameConn(c1, nil), site: "x", pending: map[uint32]chan []byte{}, closed: make(chan struct{})}
	start = time.Now()
	if _, err := dead.roundTripWait(httptest.NewRequest("GET", "/", nil), nil, "x", "/", false, 300*time.Millisecond); err == nil {
		return errors.New("računar koji ne odgovara je „odgovorio“")
	}
	if d := time.Since(start); d > 2*time.Second || !dead.slow() {
		return fmt.Errorf("čekanje %v, preskače se: %v", d, dead.slow())
	}
	return nil
}
