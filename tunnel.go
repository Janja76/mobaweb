package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// The tunnel is one long-lived TCP connection that the NODE opens to the gateway
// (so it works behind NAT/CGNAT). Over it the gateway sends HTTP requests and
// the node answers. Frame: type(1) | id(4) | len(4) | payload.

const (
	fChallenge byte = 1 // gateway → node: JSON {nonce, base, domain}
	fHello     byte = 2 // node → gateway: JSON Hello
	fRequest   byte = 3 // gateway → node: raw HTTP request
	fResponse  byte = 4 // node → gateway: raw HTTP response
	fAnnounce  byte = 5 // node → gateway: JSON Announce
	fPing      byte = 6
	fPong      byte = 7
	fWelcome   byte = 8  // gateway → node: JSON {site, url}
	fInbox     byte = 9  // gateway → node: JSON InboxFrame (sealed form submission)
	fInboxAck  byte = 10 // node → gateway: message id, safe to delete
	fUpdated   byte = 11 // gateway → node: a site you hold a copy of has a new version
	fRefused   byte = 12 // gateway → node: JSON Refusal, then the connection closes

	maxFrame     = 128 << 20
	readIdle     = 90 * time.Second
	pingInterval = 30 * time.Second
	tunnelProto  = "moba-tunnel-v1"
)

// protocolVersion is the tunnel protocol spoken by this build. Raise it only
// for incompatible changes; the gateway's -min-protocol rejects older nodes
// with a readable message instead of a silent failure.
const protocolVersion = 1

type Challenge struct {
	Nonce    []byte `json:"nonce"`
	Base     string `json:"base"`
	Domain   string `json:"domain,omitempty"`
	Proto    int    `json:"proto"`              // gateway's protocol version
	Latest   string `json:"latest,omitempty"`   // newest Moba release the gateway knows
	Download string `json:"download,omitempty"` // where to get it
}

type Hello struct {
	PubKey   string   `json:"pubkey"`
	Sig      string   `json:"sig"`
	Replicas []string `json:"replicas"`
	Agent    string   `json:"agent"`
	Proto    int      `json:"proto"`   // node's protocol version (0 = before 0.7)
	Version  string   `json:"version"` // node's Moba version
	City     string   `json:"city,omitempty"`
	HasCity  bool     `json:"has_city,omitempty"` // this node knows about cities (0.9.9+)
	Install  string   `json:"install,omitempty"`  // 0.40.0: random mark of the Moba installation (all its sites send the same)
}

type Announce struct {
	Replicas []string `json:"replicas"`
	City     string   `json:"city,omitempty"`
	HasCity  bool     `json:"has_city,omitempty"`
}

type Refusal struct {
	Message  string `json:"message"`
	Download string `json:"download,omitempty"`
}

type Welcome struct {
	Site string `json:"site"`
	URL  string `json:"url"`
}

type frameConn struct {
	c   net.Conn
	br  *bufio.Reader
	wmu sync.Mutex
}

func newFrameConn(c net.Conn, br *bufio.Reader) *frameConn {
	if br == nil {
		br = bufio.NewReader(c)
	}
	return &frameConn{c: c, br: br}
}

func (f *frameConn) write(t byte, id uint32, p []byte) error {
	if len(p) > maxFrame {
		return errors.New("frame too large")
	}
	var h [9]byte
	h[0] = t
	binary.BigEndian.PutUint32(h[1:5], id)
	binary.BigEndian.PutUint32(h[5:9], uint32(len(p))) // #nosec G115 -- len(p) <= maxFrame, provereno gore
	f.wmu.Lock()
	defer f.wmu.Unlock()
	f.c.SetWriteDeadline(time.Now().Add(60 * time.Second))
	if _, err := f.c.Write(h[:]); err != nil {
		return err
	}
	_, err := f.c.Write(p)
	return err
}

func (f *frameConn) read() (byte, uint32, []byte, error) {
	f.c.SetReadDeadline(time.Now().Add(readIdle))
	var h [9]byte
	if _, err := io.ReadFull(f.br, h[:]); err != nil {
		return 0, 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[5:9])
	if n > maxFrame {
		return 0, 0, nil, errors.New("frame too large")
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(f.br, p); err != nil {
		return 0, 0, nil, err
	}
	return h[0], binary.BigEndian.Uint32(h[1:5]), p, nil
}

func (f *frameConn) Close() error { return f.c.Close() }
