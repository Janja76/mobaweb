package main

import (
	"net"
	"net/http"
	"strings"
)

// When the domain goes through Cloudflare (orange cloud), every request
// reaches Caddy from a Cloudflare address, so without this all visitors would
// look like a handful of Cloudflare servers: the limits per address (trial
// accounts, forms, admin login) would then hit unrelated people together.
// Cloudflare puts the visitor's address in CF-Connecting-IP; it is used only
// when the request really came from a Cloudflare address, so nobody can set
// it by talking to the server directly.
//
// Source: https://www.cloudflare.com/ips/ (last change there: Sep 28, 2023).
var cloudflareNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
		"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
		"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
		"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
		"2a06:98c0::/29", "2c0f:f248::/32",
	} {
		if _, n, err := net.ParseCIDR(c); err == nil {
			out = append(out, n)
		}
	}
	return out
}()

func isCloudflare(ip string) bool {
	p := net.ParseIP(strings.TrimSpace(ip))
	if p == nil {
		return false
	}
	for _, n := range cloudflareNets {
		if n.Contains(p) {
			return true
		}
	}
	return false
}

// visitorBehindCloudflare: the visitor's address when the request came
// through Cloudflare, otherwise "".
func visitorBehindCloudflare(r *http.Request, from string) string {
	if !isCloudflare(from) {
		return ""
	}
	cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))
	if net.ParseIP(cf) == nil {
		return ""
	}
	return cf
}
