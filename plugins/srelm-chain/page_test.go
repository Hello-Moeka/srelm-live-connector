package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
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
		`class="chain-cross"`,
		`class="counter-shell"`,
		`url("/assets/chain-overlay-v1.png")`,
		`url("/assets/counter-plate-v2.png")`,
		"prefers-reduced-motion:reduce",
		`fetch("/state?token="`,
		"setInterval(refresh, 500)",
	} {
		if !strings.Contains(pageHTML, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}

func TestOverlayAssetsAreEmbeddedPNGs(t *testing.T) {
	for _, path := range []string{
		"/assets/chain-overlay-v1.png",
		"/assets/counter-plate-v2.png",
	} {
		rec := httptest.NewRecorder()
		overlayAssetHandler(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "image/png" {
			t.Fatalf("%s content type = %q, want image/png", path, got)
		}
		if !bytes.HasPrefix(rec.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
			t.Fatalf("%s is not a PNG", path)
		}
	}
}

func TestOverlayAssetHandlerRejectsUnknownAsset(t *testing.T) {
	rec := httptest.NewRecorder()
	overlayAssetHandler(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.png", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset status = %d, want 404", rec.Code)
	}
}
