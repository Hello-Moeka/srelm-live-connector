package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tempLockchainLeftovers(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	var found []string
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "lockchain-overlay-") {
			found = append(found, entry.Name())
		}
	}
	return found
}

func TestMemoryStreamImageLoadLeavesNoTempFiles(t *testing.T) {
	before := tempLockchainLeftovers(t)
	// GDI+ must be started before any image load, exactly as the process
	// does through ensureOverlayRasterAssets.
	if assets := ensureOverlayRasterAssets(); assets.err != nil {
		t.Fatalf("ensure raster assets: %v", assets.err)
	}
	data, err := overlayAssets.ReadFile("assets/chain-overlay-v1.png")
	if err != nil {
		t.Fatal(err)
	}
	image, stream, width, height, err := loadGdiplusImage(data)
	if err != nil {
		t.Fatalf("memory stream load: %v", err)
	}
	if image == 0 || stream == 0 || width <= 0 || height <= 0 {
		disposeRasterImage(image, stream)
		t.Fatalf("bad image handle=%v stream=%v %dx%d", image != 0, stream != 0, width, height)
	}
	disposeRasterImage(image, stream)
	for _, name := range tempLockchainLeftovers(t) {
		known := false
		for _, old := range before {
			if old == name {
				known = true
				break
			}
		}
		if !known {
			t.Fatalf("temp residue left behind: %s", filepath.Join(os.TempDir(), name))
		}
	}
}

func TestMemoryStreamImageLoadRejectsEmpty(t *testing.T) {
	if _, _, _, _, err := loadGdiplusImage(nil); err == nil {
		t.Fatal("empty image data must fail")
	}
}
