package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Load and fairness checks of the gateway (0.10.37), run by the selftest.

// slowRequest opens a connection that announces a body and never sends it:
// it holds a place until the gateway's read deadline closes it.
func slowRequest(gwURL, host, method, p string) (net.Conn, error) {
	c, err := net.Dial("tcp", strings.TrimPrefix(gwURL, "http://"))
	if err != nil {
		return nil, err
	}
	_, err = fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: %s\r\nContent-Type: application/octet-stream\r\nContent-Length: 100000\r\n\r\n", method, p, host, browserUA)
	return c, err
}

// load: n visitors at the same time; every answer must be 200 and complete.
func (t *selfTest) load(n int, paths []string, want map[string]int) (time.Duration, error) {
	var wg sync.WaitGroup
	errs := make(chan error, n)
	start := time.Now()
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p := paths[i%len(paths)]
			req, _ := http.NewRequest("GET", t.gwURL+p, nil)
			req.Host = t.site() + "." + t.domain
			req.Header.Set("User-Agent", browserUA)
			resp, err := stClient.Do(req)
			if err != nil {
				errs <- err
				return
			}
			got, _ := io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				errs <- fmt.Errorf("%s: status %d", p, resp.StatusCode)
			} else if w, ok := want[p]; ok && int(got) != w {
				errs <- fmt.Errorf("%s: stiglo %d od %d bajtova", p, got, w)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		return 0, fmt.Errorf("%d posetilaca odjednom: %v", n, err)
	}
	return time.Since(start), nil
}

func (t *selfTest) loadLimits() error {
	big, err := os.ReadFile(filepath.Join(t.siteDir(), "veliki.bin"))
	if err != nil {
		return err
	}
	// 1) 10, 50 and 100 visitors at the same time, pages and a large file
	paths := []string{"/", "/veliki.bin", "/onama.html"}
	for _, n := range []int{10, 50, 100} {
		d, err := t.load(n, paths, map[string]int{"/veliki.bin": len(big)})
		if err != nil {
			return err
		}
		if d > 20*time.Second {
			return fmt.Errorf("%d posetilaca: %s, presporo", n, d)
		}
	}
	// 2) memory does not grow with the file size: 40 downloads of the large file
	// must not each load it whole into memory
	runtime.GC()
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	if _, err := t.load(40, []string{"/veliki.bin"}, map[string]int{"/veliki.bin": len(big)}); err != nil {
		return err
	}
	runtime.ReadMemStats(&m1)
	if used, whole := m1.TotalAlloc-m0.TotalAlloc, uint64(40*len(big)); used > whole/3 {
		return fmt.Errorf("40 preuzimanja velikog fajla zauzelo je %d MB memorije (fajl se čita ceo u memoriju)", used>>20)
	}

	// 3) one site flooded: its visitors wait and then get 503; other sites and the gateway still answer
	oldMax, oldWait, oldBody := siteMax, siteWait, bodyReadLimit
	siteMax, siteWait, bodyReadLimit = 6, 300*time.Millisecond, 1500*time.Millisecond
	t.g.limits = newLoadLimits()
	defer func() { siteMax, siteWait, bodyReadLimit = oldMax, oldWait, oldBody; t.g.limits = newLoadLimits() }()
	var conns []net.Conn
	defer func() {
		for _, c := range conns {
			c.Close()
		}
	}()
	host := t.site() + "." + t.domain
	for i := 0; i < siteMax+4; i++ {
		c, err := slowRequest(t.gwURL, host, "POST", "/")
		if err != nil {
			return err
		}
		conns = append(conns, c)
	}
	if err := until(3*time.Second, "zauzeta sva mesta sajta", func() bool { return t.g.limits.siteInUse(t.site()) >= siteMax }); err != nil {
		return err
	}
	a, err := t.page(t.site(), "/")
	if err != nil {
		return err
	}
	if a.code != http.StatusServiceUnavailable || a.hdr.Get("Retry-After") == "" || !strings.Contains(a.body, "preopterećen") {
		return fmt.Errorf("zagušen sajt: očekivan 503 sa Retry-After, stigao %d", a.code)
	}
	s := time.Now()
	if err := expectPage(t, 404, "", "neki-drugi-sajt", "/"); err != nil {
		return fmt.Errorf("drugi sajt dok je jedan zagušen: %v", err)
	}
	if err := expectPage(t, 200, "", "", "/"); err != nil {
		return fmt.Errorf("početna kapije dok je jedan sajt zagušen: %v", err)
	}
	if d := time.Since(s); d > siteWait {
		return fmt.Errorf("drugi sajt je čekao %s zbog zagušenog sajta", d)
	}
	// 4) the slow requests are cut off at the read deadline, and the site serves again
	if err := until(5*time.Second, "spori zahtevi se prekidaju", func() bool { return t.g.limits.siteInUse(t.site()) == 0 }); err != nil {
		return errors.New("spori zahtevi (telo koje nikad ne stigne) drže sajt i posle roka za čitanje")
	}
	if err := expectPage(t, 200, "", t.site(), "/"); err != nil {
		return fmt.Errorf("posle prekida sporih zahteva: %v", err)
	}
	if n := t.g.limits.siteEntries(); n != 0 {
		return fmt.Errorf("posle zahteva ostalo je %d zapisa o sajtovima (izmišljena imena bi punila memoriju)", n)
	}

	// 5) publishing: at most 2 at once from one address, at most 3 in all; the rest get 503
	oldPM, oldPIP, oldPW, oldPR := publishMax.Load(), publishPerIP.Load(), publishWait.Load(), publishReadLimit.Load()
	publishWait.Store(int64(300 * time.Millisecond))
	publishReadLimit.Store(int64(1500 * time.Millisecond))
	defer func() {
		publishMax.Store(oldPM)
		publishPerIP.Store(oldPIP)
		publishWait.Store(oldPW)
		publishReadLimit.Store(oldPR)
	}()
	publishSlow := func(k int) error {
		for i := 0; i < k; i++ {
			c, err := slowRequest(t.gwURL, strings.TrimPrefix(t.gwURL, "http://"), "POST", "/_moba/api/publish")
			if err != nil {
				return err
			}
			conns = append(conns, c)
		}
		return until(3*time.Second, "objave u toku", func() bool { return len(t.g.limits.publish) >= k })
	}
	tryPublish := func() (int, string) {
		resp, err := stClient.Post(t.gwURL+"/_moba/api/publish", "application/gzip", strings.NewReader("x"))
		if err != nil {
			return 0, err.Error()
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode == 503 && resp.Header.Get("Retry-After") == "" {
			return 0, "503 bez Retry-After"
		}
		return resp.StatusCode, string(b)
	}
	publishMax.Store(3)
	publishPerIP.Store(2)
	t.g.limits = newLoadLimits()
	if err := publishSlow(2); err != nil {
		return err
	}
	if code, body := tryPublish(); code != 503 || !strings.Contains(body, "ove adrese") {
		return fmt.Errorf("treća objava sa iste adrese: očekivan 503, stiglo %d %s", code, short(body))
	}
	publishPerIP.Store(10)
	t.g.limits = newLoadLimits()
	if err := publishSlow(3); err != nil {
		return err
	}
	if code, body := tryPublish(); code != 503 || !strings.Contains(body, "druge objave") {
		return fmt.Errorf("četvrta objava odjednom: očekivan 503, stiglo %d %s", code, short(body))
	}
	if err := until(5*time.Second, "spore objave se prekidaju", func() bool { return len(t.g.limits.publish) == 0 }); err != nil {
		return errors.New("spora objava drži mesto i posle roka za čitanje")
	}
	if code, _ := tryPublish(); code != 400 {
		return fmt.Errorf("posle prekida sporih objava: očekivan 400 (loš paket), stiglo %d", code)
	}

	// 6) the real server: limits that keep the tunnels alive (no global read/write timeout)
	srv := gatewayServer(":0", t.g)
	if srv.ReadHeaderTimeout == 0 || srv.IdleTimeout == 0 || srv.MaxHeaderBytes == 0 || srv.ReadTimeout != 0 || srv.WriteTimeout != 0 {
		return errors.New("server kapije nema rokove za zaglavlje i neaktivne veze, ili ima opšti rok koji bi prekinuo tunele")
	}

	// 7) the daily server check mails the operator with the gateway's mail settings
	var mails []string
	orig := sendAlertMail
	sendAlertMail = func(m MailSettings, subject, body string) error {
		mails = append(mails, m.To+"|"+subject+"|"+body)
		return nil
	}
	defer func() { sendAlertMail = orig }()
	dir := filepath.Join(t.root, "nadzor")
	os.MkdirAll(dir, 0o700)
	if err := notifyOperatorDirect(dir, "x", "y"); err == nil || len(mails) != 0 || notifyConfigured(dir) == nil {
		return errors.New("mejl operateru je poslat bez podešavanja")
	}
	os.WriteFile(filepath.Join(dir, "notify.json"), []byte(`{"enabled":true,"host":"smtp.test","port":587,"to":"operater@moba.test","on_contact":false,"on_account":false}`), 0o600)
	if err := notifyConfigured(dir); err != nil {
		return err
	}
	if err := notifyOperatorDirect(dir, "Moba server: problem", "✗ nešto ne valja"); err != nil {
		return err
	}
	if len(mails) != 1 || mails[0] != "operater@moba.test|Moba server: problem|✗ nešto ne valja" {
		return fmt.Errorf("mejl operateru nije kako treba: %q", mails)
	}
	return nil
}

// loadCommand: "moba loadtest" against this gateway (the real one goes over the internet).
func (t *selfTest) loadCommand() error {
	host := strings.TrimPrefix(t.gwURL, "http://")
	_, port, _ := net.SplitHostPort(host)
	o, err := loadOptionsFromArgs("http://"+t.site()+"."+t.domain+":"+port, "http://"+t.domain+":"+port, "/,/veliki.bin", "5,20", time.Second)
	if err != nil {
		return err
	}
	o.dialTo = host
	var out strings.Builder
	res, good := runLoadTest(o, &out)
	if !good || len(res) != 2 || res[1].OK == 0 || res[1].GwProbes == 0 || res[1].GwFail > 0 {
		return fmt.Errorf("proba opterećenja na ispravnom sajtu nije prošla:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "kapija je izdržala") {
		return errors.New("izveštaj probe nema zaključak")
	}
	// errors must not look like a success: a missing page among good ones, and a missing site
	o.paths = []string{"/", "/nema-ove-strane.html"}
	o.levels = []int{3}
	out.Reset()
	if res, good := runLoadTest(o, &out); good || res[0].Errors == 0 || !strings.Contains(out.String(), "nema-ove-strane") {
		return fmt.Errorf("strana koja ne postoji nije prijavljena kao greška:\n%s", out.String())
	}
	o.site = "http://nepostoji-sajt." + t.domain + ":" + port
	o.paths = []string{"/"}
	out.Reset()
	if _, good := runLoadTest(o, &out); good {
		return fmt.Errorf("proba na nepostojećem sajtu prijavljena kao uspešna:\n%s", out.String())
	}
	if _, err := loadOptionsFromArgs("mobaweb.rs", "https://mobaweb.net", "/", "10", time.Second); err == nil {
		return errors.New("prihvaćena neispravna adresa sajta")
	}
	if _, err := loadOptionsFromArgs("https://a.mobaweb.rs", "https://mobaweb.net", "/", "1000", time.Second); err == nil {
		return errors.New("prihvaćeno 1000 posetilaca (najviše 200)")
	}
	return nil
}
