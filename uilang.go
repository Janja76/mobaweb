package main

import "sync/atomic"

// uiLang: the language the owner chose in the panel ("sr" or "en"); the tray
// menu and the desktop notices follow it.
var uiLang atomic.Value

func uiEN() bool {
	v, _ := uiLang.Load().(string)
	return v == "en"
}

// tr picks the Serbian or the English text.
func tr(sr, en string) string {
	if uiEN() {
		return en
	}
	return sr
}

func setUILang(l string) {
	if l != "en" {
		l = "sr"
	}
	uiLang.Store(l)
}
