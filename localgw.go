package main

import (
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

// LocalGateway is the test gateway that a double-click starts on this
// computer. By default it listens only on 127.0.0.1; "Dostupno u kućnoj
// mreži" re-opens it on all interfaces so phones on the same Wi-Fi can reach it.
type LocalGateway struct {
	g   *Gateway
	mu  sync.Mutex
	srv *http.Server
	lan bool
	url string
	ip  string
}

const localGWPort = "8080"

func startLocalGateway(dataDir string, lan bool, ip string) (*LocalGateway, error) {
	g, err := newGateway(gwConfig{dataDir: dataDir, base: "http://localhost:" + localGWPort, maxSiteMB: defaultMaxSiteMB})
	if err != nil {
		return nil, err
	}
	lg := &LocalGateway{g: g}
	if err := lg.SetLAN(lan, ip); err != nil && lan {
		log.Printf("kućna mreža nije dostupna (%v), kapija radi samo lokalno", err)
		if err := lg.SetLAN(false, ""); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return lg, nil
}

// SetLAN (re)opens the listener. Existing tunnels are hijacked connections,
// so they survive the switch.
func (lg *LocalGateway) SetLAN(lan bool, want string) error {
	lg.mu.Lock()
	defer lg.mu.Unlock()
	listen, base := "127.0.0.1:"+localGWPort, "http://localhost:"+localGWPort
	if lan {
		cands := lanCandidates()
		if len(cands) == 0 {
			return errors.New("računar nije povezan na kućnu mrežu")
		}
		ip := cands[0]
		for _, c := range cands {
			if c == want {
				ip = c
			}
		}
		lg.ip = ip
		listen, base = "0.0.0.0:"+localGWPort, "http://"+ip+":"+localGWPort
	}
	if lg.srv != nil && lg.lan == lan && lg.url == base {
		return nil
	}
	if lg.srv != nil {
		lg.srv.Close()
		lg.srv = nil
	}
	var l net.Listener
	var err error
	for i := 0; i < 20; i++ { // the old listener may need a moment to release the port
		if l, err = net.Listen("tcp", listen); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	lg.g.setBase(base)
	srv := &http.Server{Handler: lg.g, ReadHeaderTimeout: 15 * time.Second}
	go srv.Serve(l)
	lg.srv, lg.lan, lg.url = srv, lan, base
	log.Printf("probna kapija: %s (%s)", base, map[bool]string{true: "kućna mreža", false: "samo ovaj računar"}[lan])
	return nil
}

func (lg *LocalGateway) Status() (lan bool, url string) {
	lg.mu.Lock()
	defer lg.mu.Unlock()
	return lg.lan, lg.url
}

// lanCandidates lists this computer's home-network addresses, best first:
// the address of the default route (the adapter that really reaches the
// router), then other private IPv4s, with virtual adapters last
// (VirtualBox host-only is 192.168.56.x and on Windows is just "Ethernet 2").
func lanCandidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(ip string) {
		if ip != "" && !seen[ip] {
			seen[ip] = true
			out = append(out, ip)
		}
	}
	if ip := net.ParseIP(os.Getenv("MOBA_LAN_IP")); ip != nil && ip.To4() != nil {
		add(ip.String()) // manual override
	}
	// No packet is sent: "connecting" UDP only asks the OS which source
	// address it would use towards the internet.
	if c, err := net.Dial("udp4", "8.8.8.8:80"); err == nil {
		if ua, ok := c.LocalAddr().(*net.UDPAddr); ok && ua.IP.To4() != nil && ua.IP.IsPrivate() {
			add(ua.IP.String())
		}
		c.Close()
	}
	type cand struct {
		ip    string
		score int
	}
	var rest []cand
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			rest = append(rest, cand{ip.String(), scoreLAN(ifc.Name, ip)})
		}
	}
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].score > rest[j].score })
	for _, c := range rest {
		add(c.ip)
	}
	return out
}

func scoreLAN(iface string, ip net.IP) int {
	score := 1
	if ip[0] == 192 && ip[1] == 168 {
		score = 3
	} else if ip[0] == 10 {
		score = 2
	}
	// 192.168.56.x is VirtualBox host-only by default
	if isVirtualIface(iface) || (ip[0] == 192 && ip[1] == 168 && ip[2] == 56) {
		score -= 3
	}
	return score
}

func isVirtualIface(name string) bool {
	for _, s := range []string{"vEthernet", "VirtualBox", "VMware", "docker", "br-", "veth", "Hyper-V", "WSL", "tailscale", "ZeroTier", "wg"} {
		if len(name) >= len(s) && containsFold(name, s) {
			return true
		}
	}
	return false
}

func containsFold(s, sub string) bool {
	ls, lsub := []rune(s), []rune(sub)
	for i := 0; i+len(lsub) <= len(ls); i++ {
		ok := true
		for j := range lsub {
			a, b := ls[i+j], lsub[j]
			if a >= 'A' && a <= 'Z' {
				a += 32
			}
			if b >= 'A' && b <= 'Z' {
				b += 32
			}
			if a != b {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
