package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// 0.39.1: a page without findings goes to the panel as [], not null
func TestSEONoNull(t *testing.T) {
	rep := &SEOReport{Pages: []SEOPage{{Path: "a.html"}, {Path: "b.html", Issues: []SEOIssue{{Code: "noindex", Level: "vazno"}}}}, Top: []SEOIssue{}, Site: []SEOIssue{}}
	seoNoNull(rep)
	b, _ := json.Marshal(rep)
	if strings.Contains(string(b), "null") || !strings.Contains(string(b), `"issues":[]`) {
		t.Fatal(string(b))
	}
}
