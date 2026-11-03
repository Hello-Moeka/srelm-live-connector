package main

import (
	"strings"
	"testing"
)

func TestPageHTMLUsesValidCSSAndStatePolling(t *testing.T) {
	if strings.Contains(pageHTML, "%%") {
		t.Fatal("page contains escaped percent signs that are not formatted")
	}
	if strings.Contains(pageHTML, `http-equiv="refresh"`) {
		t.Fatal("page should poll state without reloading")
	}
	for _, want := range []string{
		"left:50%",
		"transform:translate(-50%,-50%)",
		`fetch("/state?token="`,
		"setInterval(refresh, 500)",
	} {
		if !strings.Contains(pageHTML, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}
