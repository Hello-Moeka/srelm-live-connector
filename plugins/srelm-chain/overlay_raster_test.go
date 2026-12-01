package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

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
	data, err := overlayAssets.ReadFile("assets/chain-generated-seamless-strip-v2.png")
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

func TestMemoryStreamImageLoadReleasesInvalidStream(t *testing.T) {
	if _, _, _, _, err := loadGdiplusImage([]byte("not a png")); err == nil {
		t.Fatal("invalid image data must fail")
	}
}

func TestChainImageIsPreparedForOpaqueColorKey(t *testing.T) {
	raw, err := overlayAssets.ReadFile("assets/chain-generated-seamless-strip-v2.png")
	if err != nil {
		t.Fatal(err)
	}
	original, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	partialAlpha := 0
	for y := original.Bounds().Min.Y; y < original.Bounds().Max.Y; y++ {
		for x := original.Bounds().Min.X; x < original.Bounds().Max.X; x++ {
			_, _, _, alpha := original.At(x, y).RGBA()
			if alpha > 0 && alpha < 0xffff {
				partialAlpha++
			}
		}
	}
	if partialAlpha == 0 {
		t.Fatal("fixture has no antialiased pixels; color-key preprocessing test is not meaningful")
	}

	preparedData, err := prepareChainImageForColorKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := png.Decode(bytes.NewReader(preparedData))
	if err != nil {
		t.Fatal(err)
	}
	keyPixels := 0
	visiblePixels := 0
	for y := prepared.Bounds().Min.Y; y < prepared.Bounds().Max.Y; y++ {
		for x := prepared.Bounds().Min.X; x < prepared.Bounds().Max.X; x++ {
			pixel := color.NRGBAModel.Convert(prepared.At(x, y)).(color.NRGBA)
			if pixel.A != 255 {
				t.Fatalf("prepared pixel (%d,%d) alpha=%d, want opaque color-key-safe pixel", x, y, pixel.A)
			}
			if pixel.R == 255 && pixel.G == 0 && pixel.B == 255 {
				keyPixels++
			} else {
				visiblePixels++
			}
		}
	}
	if keyPixels == 0 || visiblePixels == 0 {
		t.Fatalf("prepared image key/visible pixels = %d/%d, want both", keyPixels, visiblePixels)
	}
}

func TestRasterChainHasNoMagentaPurpleFringe(t *testing.T) {
	const width, height = 640, 360
	info := bitmapInfo{Header: bitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width:       width,
		Height:      -height,
		Planes:      1,
		BitCount:    32,
		Compression: 0,
	}}
	procCreateDIBSection := modGdi32.NewProc("CreateDIBSection")
	procGdiFlush := modGdi32.NewProc("GdiFlush")
	var bits uintptr
	bitmap, _, _ := procCreateDIBSection.Call(
		0,
		uintptr(unsafe.Pointer(&info)),
		0,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if bitmap == 0 || bits == 0 {
		t.Fatal("create 32-bit DIB section")
	}
	defer func() {
		_, _, _ = procDeleteObj.Call(bitmap)
	}()
	hdc, _, _ := procCreateMemDC.Call(0)
	if hdc == 0 {
		t.Fatal("create DIB memory DC")
	}
	defer func() {
		_, _, _ = procDeleteDC.Call(hdc)
	}()
	oldBitmap, _, _ := procSelectObj.Call(hdc, bitmap)
	if oldBitmap == 0 || oldBitmap == ^uintptr(0) {
		t.Fatal("select DIB into memory DC")
	}
	defer func() {
		_, _, _ = procSelectObj.Call(hdc, oldBitmap)
	}()

	key := overlayTransparentKey()
	fillOverlayRect(hdc, rect{Right: width, Bottom: height}, key)
	if !drawRasterOverlay(hdc, width, height) {
		t.Fatal("draw raster chain into DIB")
	}
	_, _, _ = procGdiFlush.Call()

	rawPixels := make([]byte, width*height*4)
	_, _, _ = procMoveMemory.Call(
		uintptr(unsafe.Pointer(&rawPixels[0])),
		bits,
		uintptr(len(rawPixels)),
	)
	purpleFringe := 0
	visiblePixels := 0
	var samples []string
	for offset := 0; offset < len(rawPixels); offset += 4 {
		pixel := binary.LittleEndian.Uint32(rawPixels[offset:])
		if pixel&0x00ffffff == key {
			continue
		}
		visiblePixels++
		red := pixel & 0xff
		green := (pixel >> 8) & 0xff
		blue := (pixel >> 16) & 0xff
		if red > 150 && blue > 150 && green < 80 {
			purpleFringe++
			if len(samples) < 8 {
				index := offset / 4
				samples = append(samples, fmt.Sprintf("(%d,%d)=#%06X", index%width, index/width, pixel&0xffffff))
			}
		}
	}
	if visiblePixels == 0 {
		t.Fatal("raster chain produced no visible DIB pixels")
	}
	if purpleFringe != 0 {
		t.Fatalf("raster chain contains %d magenta-purple fringe pixels: %s", purpleFringe, strings.Join(samples, ", "))
	}
}
