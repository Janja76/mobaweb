package main

import (
	"encoding/json"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// One program, many deployments. Which gateway a copy of Moba uses by default
// (and, optionally, under which product name) is decided without changing code:
//
//  1. at build time:  go build -ldflags "-X main.defaultGateway=https://mobaweb.net"
//  2. by a file next to the program, moba-config.json (wins over 1):
//     { "gateway": "https://mobaweb.net", "product": "Moba", "support": "https://mobaweb.net/pomoc" }
//
// With a default gateway set ("managed" mode) the user never configures a
// gateway: no local test gateway is started and the address field moves under
// "Napredno".

var defaultGateway = "" // set with -ldflags -X
var defaultProduct = "" // set with -ldflags -X

type Brand struct {
	Gateway string `json:"gateway"`
	Product string `json:"product"`
	Support string `json:"support"`
	Lang    string `json:"lang"` // "en": the panel starts in English (the owner can still switch)
}

var brand = Brand{Product: "Moba"}

func validGatewayURL(s string) (string, bool) {
	s = trimSlash(strings.TrimSpace(s))
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		return "", false
	}
	return s, true
}

func loadBrand() {
	if g, ok := validGatewayURL(defaultGateway); ok {
		brand.Gateway = g
	}
	if p := strings.TrimSpace(defaultProduct); p != "" {
		brand.Product = p
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "moba-config.json"))
	if err != nil {
		return
	}
	var f Brand
	if err := json.Unmarshal(b, &f); err != nil {
		log.Printf("moba-config.json nije ispravan: %v", err)
		return
	}
	if f.Gateway != "" {
		if g, ok := validGatewayURL(f.Gateway); ok {
			brand.Gateway = g
		} else {
			log.Printf("moba-config.json: adresa kapije nije ispravna (%s)", f.Gateway)
		}
	}
	if p := strings.TrimSpace(f.Product); p != "" && len([]rune(p)) <= 40 {
		brand.Product = p
	}
	if f.Lang == "en" {
		brand.Lang = "en"
	}
	if s := strings.TrimSpace(f.Support); strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "mailto:") {
		brand.Support = s
	}
}

func cliDefaultGateway() string {
	if brand.Gateway != "" {
		return brand.Gateway
	}
	return "http://localhost:8080"
}
