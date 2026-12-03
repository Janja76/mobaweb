// Caddy for the Moba gateway: the standard modules plus the Cloudflare DNS
// module, built at release from the versions pinned in go.mod/go.sum (the same
// ones instaliraj.sh accepts in CADDY_PIN) and shipped in the signed server
// package, so installing no longer downloads a program from caddyserver.com.
package main

import (
	caddycmd "github.com/caddyserver/caddy/v2/cmd"

	_ "github.com/caddy-dns/cloudflare"
	_ "github.com/caddyserver/caddy/v2/modules/standard"
)

func main() { caddycmd.Main() }
