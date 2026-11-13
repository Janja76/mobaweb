package main

import (
	"net"
	"testing"
)

func TestScoreLAN(t *testing.T) {
	home := scoreLAN("Ethernet", net.ParseIP("192.168.1.124").To4())
	vbox := scoreLAN("Ethernet 2", net.ParseIP("192.168.56.1").To4())
	hyperv := scoreLAN("vEthernet (WSL)", net.ParseIP("172.28.16.1").To4())
	if !(home > vbox && home > hyperv) {
		t.Fatalf("home %d, vbox %d, hyper-v %d", home, vbox, hyperv)
	}
}
