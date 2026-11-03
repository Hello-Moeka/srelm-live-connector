package main

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	gdiplusInterpolationHighQualityBicubic = 7
	gdiplusPixelOffsetHighQuality          = 4
	gmemMoveable                           = 0x0002
)

type gdiplusStartupInput struct {
	GdiplusVersion           uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

type overlayRasterAssets struct {
	token       uintptr
	chain       uintptr
	chainStream uintptr
	plate       uintptr
	plateStream uintptr
	chainWidth  int32
	chainHeight int32
	plateWidth  int32
	plateHeight int32
	err         error
}

var (
	modGdiplus        = windows.NewLazySystemDLL("gdiplus.dll")
	procGdiplusStart  = modGdiplus.NewProc("GdiplusStartup")
	procGdipLoadImage = modGdiplus.NewProc("GdipLoadImageFromStream")
	procGdipWidth     = modGdiplus.NewProc("GdipGetImageWidth")
	procGdipHeight    = modGdiplus.NewProc("GdipGetImageHeight")
	procGdipDispose   = modGdiplus.NewProc("GdipDisposeImage")
	procGdipCreateDC  = modGdiplus.NewProc("GdipCreateFromHDC")
	procGdipDeleteDC  = modGdiplus.NewProc("GdipDeleteGraphics")
	procGdipInterp    = modGdiplus.NewProc("GdipSetInterpolationMode")
	procGdipPixel     = modGdiplus.NewProc("GdipSetPixelOffsetMode")
	procGdipDrawRect  = modGdiplus.NewProc("GdipDrawImageRectI")

	modOle32         = windows.NewLazySystemDLL("ole32.dll")
	procCreateStream = modOle32.NewProc("CreateStreamOnHGlobal")
	procGlobalAlloc  = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock   = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock = modKernel32.NewProc("GlobalUnlock")
	procGlobalFree   = modKernel32.NewProc("GlobalFree")
	procMoveMemory   = modKernel32.NewProc("RtlMoveMemory")

	overlayRasterOnce   sync.Once
	overlayRasterLoaded overlayRasterAssets
)

func ensureOverlayRasterAssets() overlayRasterAssets {
	overlayRasterOnce.Do(func() {
		input := gdiplusStartupInput{GdiplusVersion: 1}
		status, _, _ := procGdiplusStart.Call(
			uintptr(unsafe.Pointer(&overlayRasterLoaded.token)),
			uintptr(unsafe.Pointer(&input)),
			0,
		)
		if int32(status) != 0 || overlayRasterLoaded.token == 0 {
			overlayRasterLoaded.err = fmt.Errorf("GdiplusStartup status %d", int32(status))
			return
		}

		chainData, err := overlayAssets.ReadFile("assets/chain-overlay-v1.png")
		if err != nil {
			overlayRasterLoaded.err = err
			return
		}
		plateData, err := overlayAssets.ReadFile("assets/counter-plate-v2.png")
		if err != nil {
			overlayRasterLoaded.err = err
			return
		}
		var chainStream, plateStream uintptr
		overlayRasterLoaded.chain, chainStream, overlayRasterLoaded.chainWidth, overlayRasterLoaded.chainHeight, err = loadGdiplusImage(chainData)
		if err != nil {
			overlayRasterLoaded.err = err
			return
		}
		overlayRasterLoaded.chainStream = chainStream
		overlayRasterLoaded.plate, plateStream, overlayRasterLoaded.plateWidth, overlayRasterLoaded.plateHeight, err = loadGdiplusImage(plateData)
		if err != nil {
			overlayRasterLoaded.err = err
		}
		overlayRasterLoaded.plateStream = plateStream
	})
	return overlayRasterLoaded
}

// loadGdiplusImage decodes PNG bytes through an in-memory IStream. No
// temporary files are created, so nothing is left behind in the temp
// directory. The returned stream must stay alive for as long as the image is
// used (GDI+ reads from it lazily), so streams are retained for the process
// lifetime and only the GDI+ image itself is disposed on shutdown.
func loadGdiplusImage(data []byte) (image, stream uintptr, width, height int32, err error) {
	if len(data) == 0 {
		return 0, 0, 0, 0, fmt.Errorf("empty image data")
	}
	held, _, _ := procGlobalAlloc.Call(uintptr(gmemMoveable), uintptr(len(data)))
	if held == 0 {
		return 0, 0, 0, 0, fmt.Errorf("GlobalAlloc failed")
	}
	locked, _, _ := procGlobalLock.Call(held)
	if locked == 0 {
		_, _, _ = procGlobalFree.Call(held)
		return 0, 0, 0, 0, fmt.Errorf("GlobalLock failed")
	}
	_, _, _ = procMoveMemory.Call(locked, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	_, _, _ = procGlobalUnlock.Call(held)

	var stm uintptr
	if status, _, _ := procCreateStream.Call(held, 1, uintptr(unsafe.Pointer(&stm))); status != 0 || stm == 0 {
		_, _, _ = procGlobalFree.Call(held)
		return 0, 0, 0, 0, fmt.Errorf("CreateStreamOnHGlobal status 0x%X", uint32(status))
	}
	// From here the stream owns the HGLOBAL (DeleteOnRelease). It is kept
	// for the process lifetime because the GDI+ image reads from it lazily;
	// the OS reclaims it on exit.
	var img uintptr
	if status, _, _ := procGdipLoadImage.Call(stm, uintptr(unsafe.Pointer(&img))); int32(status) != 0 || img == 0 {
		_, _, _ = procGdipDispose.Call(img)
		return 0, 0, 0, 0, fmt.Errorf("GdipLoadImageFromStream status %d", int32(status))
	}
	var w, h uint32
	if status, _, _ := procGdipWidth.Call(img, uintptr(unsafe.Pointer(&w))); int32(status) != 0 || w == 0 {
		_, _, _ = procGdipDispose.Call(img)
		return 0, 0, 0, 0, fmt.Errorf("GdipGetImageWidth status %d", int32(status))
	}
	if status, _, _ := procGdipHeight.Call(img, uintptr(unsafe.Pointer(&h))); int32(status) != 0 || h == 0 {
		_, _, _ = procGdipDispose.Call(img)
		return 0, 0, 0, 0, fmt.Errorf("GdipGetImageHeight status %d", int32(status))
	}
	return img, stm, int32(w), int32(h), nil
}

// disposeRasterImage disposes one GDI+ image. The backing stream stays alive
// (GDI+ requires it for the image lifetime); both are process-lifetime
// objects reclaimed by the OS on exit.
func disposeRasterImage(image, _ uintptr) {
	if image != 0 {
		_, _, _ = procGdipDispose.Call(image)
	}
}

// disposeOverlayRasterAssets releases the process-wide raster images. It is
// wired into the shutdown path; after disposal the cached handles are zeroed
// so a stray repaint cannot use a freed image.
func disposeOverlayRasterAssets() {
	disposeRasterImage(overlayRasterLoaded.chain, overlayRasterLoaded.chainStream)
	disposeRasterImage(overlayRasterLoaded.plate, overlayRasterLoaded.plateStream)
	overlayRasterLoaded.chain, overlayRasterLoaded.chainStream = 0, 0
	overlayRasterLoaded.plate, overlayRasterLoaded.plateStream = 0, 0
}

func gdiplusGraphics(hdc uintptr) (uintptr, bool) {
	var graphics uintptr
	status, _, _ := procGdipCreateDC.Call(hdc, uintptr(unsafe.Pointer(&graphics)))
	if int32(status) != 0 || graphics == 0 {
		return 0, false
	}
	_, _, _ = procGdipInterp.Call(graphics, gdiplusInterpolationHighQualityBicubic)
	_, _, _ = procGdipPixel.Call(graphics, gdiplusPixelOffsetHighQuality)
	return graphics, true
}

func drawRasterImageRect(hdc, image uintptr, dst rect) bool {
	if image == 0 || dst.Right <= dst.Left || dst.Bottom <= dst.Top {
		return false
	}
	graphics, ok := gdiplusGraphics(hdc)
	if !ok {
		return false
	}
	status, _, _ := procGdipDrawRect.Call(
		graphics,
		image,
		uintptr(int64(dst.Left)),
		uintptr(int64(dst.Top)),
		uintptr(int64(dst.Right-dst.Left)),
		uintptr(int64(dst.Bottom-dst.Top)),
	)
	_, _, _ = procGdipDeleteDC.Call(graphics)
	return int32(status) == 0
}

func drawRasterOverlay(hdc uintptr, width, height int32) bool {
	assets := ensureOverlayRasterAssets()
	if assets.err != nil || assets.chain == 0 || assets.chainWidth <= 0 || assets.chainHeight <= 0 {
		return false
	}
	scaleX := float64(width) / float64(assets.chainWidth)
	scaleY := float64(height) / float64(assets.chainHeight)
	scale := scaleX
	if scaleY > scale {
		scale = scaleY
	}
	drawWidth := int32(float64(assets.chainWidth) * scale)
	drawHeight := int32(float64(assets.chainHeight) * scale)
	left := (width - drawWidth) / 2
	top := (height - drawHeight) / 2
	return drawRasterImageRect(hdc, assets.chain, rect{
		Left:   left,
		Top:    top,
		Right:  left + drawWidth,
		Bottom: top + drawHeight,
	})
}

func drawRasterCounterPlate(hdc uintptr, dst rect) bool {
	assets := ensureOverlayRasterAssets()
	if assets.err != nil || assets.plate == 0 {
		return false
	}
	return drawRasterImageRect(hdc, assets.plate, dst)
}
