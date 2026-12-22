package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageHTMLUsesValidCSSAndLowLatencyStateStream(t *testing.T) {
	if strings.Contains(pageHTML, "%%") {
		t.Fatal("page contains escaped percent signs that are not formatted")
	}
	if strings.Contains(pageHTML, `http-equiv="refresh"`) {
		t.Fatal("page should poll state without reloading")
	}
	for _, want := range []string{
		`class="chain-field"`,
		`class="lock-plate"`,
		`url("/assets/chain-generated-seamless-strip-v2.png")`,
		`background-repeat:repeat-x`,
		`background-size:auto 100%`,
		`function splitCounterTextInto`,
		`function counterLayout`,
		`Math.min(width - 32, width * 0.60, height * 0.32, 500)`,
		`Math.min(width - 40, height * 0.50, 500)`,
		"prefers-reduced-motion:reduce",
		`fetch("/state" + query`,
		`new EventSource("/events" + query)`,
		`eventSource.addEventListener("state"`,
		"setInterval(pollState, 1000)",
		"startPolling",
		`id="avgSpeedText"`,
		`id="etaText"`,
		"renderPace",
	} {
		if !strings.Contains(pageHTML, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}

func TestOverlayAssetsAreEmbeddedPNGs(t *testing.T) {
	useTestToken(t, "test-asset-token")
	for _, path := range []string{
		"/assets/chain-generated-seamless-strip-v2.png",
	} {
		rec := httptest.NewRecorder()
		overlayAssetHandler(rec, httptest.NewRequest(http.MethodGet, path+"?token=test-asset-token", nil))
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
	useTestToken(t, "test-asset-token")
	rec := httptest.NewRecorder()
	overlayAssetHandler(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.png?token=test-asset-token", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset status = %d, want 404", rec.Code)
	}
}
