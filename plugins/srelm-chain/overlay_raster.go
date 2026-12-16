package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	gdiplusInterpolationHighQualityBicubic = 7
	gdiplusInterpolationNearestNeighbor    = 5
	gdiplusPixelOffsetHighQuality          = 4
	gmemMoveable                           = 0x0002
	overlayKeyAlphaThreshold               = 32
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
	chainWidth  int32
	chainHeight int32
	err         error
}

var (
	modGdiplus        = windows.NewLazySystemDLL("gdiplus.dll")
	procGdiplusStart  = modGdiplus.NewProc("GdiplusStartup")
	procGdiplusStop   = modGdiplus.NewProc("GdiplusShutdown")
	procGdipLoadImage = modGdiplus.NewProc("GdipLoadImageFromStream")
	procGdipWidth     = modGdiplus.NewProc("GdipGetImageWidth")
	procGdipHeight    = modGdiplus.NewProc("GdipGetImageHeight")
	procGdipDispose   = modGdiplus.NewProc("GdipDisposeImage")
	procGdipCreateDC  = modGdiplus.NewProc("GdipCreateFromHDC")
	procGdipDeleteDC  = modGdiplus.NewProc("GdipDeleteGraphics")
	procGdipInterp    = modGdiplus.NewProc("GdipSetInterpolationMode")
	procGdipPixel     = modGdiplus.NewProc("GdipSetPixelOffsetMode")
	procGdipDrawRect  = modGdiplus.NewProc("GdipDrawImageRectI")
	procGdipDrawPts   = modGdiplus.NewProc("GdipDrawImagePointsI")

	modOle32         = windows.NewLazySystemDLL("ole32.dll")
	procCreateStream = modOle32.NewProc("CreateStreamOnHGlobal")
	procGlobalAlloc  = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock   = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock = modKernel32.NewProc("GlobalUnlock")
	procGlobalFree   = modKernel32.NewProc("GlobalFree")
	procMoveMemory   = modKernel32.NewProc("RtlMoveMemory")

	overlayRasterMu     sync.Mutex
	overlayRasterInit   bool
	overlayRasterLoaded overlayRasterAssets
)

func prepareChainImageForColorKey(data []byte) ([]byte, error) {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode chain PNG: %w", err)
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("chain PNG has invalid bounds %v", bounds)
	}
	prepared := image.NewNRGBA(image.Rect(0, 0, width, height))
	key := color.NRGBA{R: 255, G: 0, B: 255, A: 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pixel := color.NRGBAModel.Convert(source.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			if pixel.A < overlayKeyAlphaThreshold {
				pixel = key
			} else {
				pixel.A = 255
			}
			prepared.SetNRGBA(x, y, pixel)
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, prepared); err != nil {
		return nil, fmt.Errorf("encode color-key chain PNG: %w", err)
	}
	return encoded.Bytes(), nil
}

func ensureOverlayRasterAssets() overlayRasterAssets {
	overlayRasterMu.Lock()
	defer overlayRasterMu.Unlock()
	if overlayRasterInit && overlayRasterLoaded.err == nil && overlayRasterLoaded.chain != 0 {
		return overlayRasterLoaded
	}
	disposeOverlayRasterAssetsLocked()

	var loaded overlayRasterAssets
	input := gdiplusStartupInput{GdiplusVersion: 1}
	status, _, _ := procGdiplusStart.Call(
		uintptr(unsafe.Pointer(&loaded.token)),
		uintptr(unsafe.Pointer(&input)),
		0,
	)
	if int32(status) != 0 || loaded.token == 0 {
		loaded.err = fmt.Errorf("GdiplusStartup status %d", int32(status))
		overlayRasterLoaded = loaded
		return loaded
	}

	rawChainData, err := overlayAssets.ReadFile("assets/chain-generated-seamless-strip-v2.png")
	if err != nil {
		loaded.err = err
		_, _, _ = procGdiplusStop.Call(loaded.token)
		loaded.token = 0
		overlayRasterLoaded = loaded
		return loaded
	}
	chainData, err := prepareChainImageForColorKey(rawChainData)
	if err != nil {
		loaded.err = err
		_, _, _ = procGdiplusStop.Call(loaded.token)
		loaded.token = 0
		overlayRasterLoaded = loaded
		return loaded
	}
	var chainStream uintptr
	loaded.chain, chainStream, loaded.chainWidth, loaded.chainHeight, err = loadGdiplusImage(chainData)
	if err != nil {
		loaded.err = err
		_, _, _ = procGdiplusStop.Call(loaded.token)
		loaded.token = 0
		overlayRasterLoaded = loaded
		return loaded
	}
	loaded.chainStream = chainStream
	overlayRasterLoaded = loaded
	overlayRasterInit = true
	return overlayRasterLoaded
}

// loadGdiplusImage decodes PNG bytes through an in-memory IStream. No
// temporary files are created, so nothing is left behind in the temp
// directory. The returned stream must stay alive for as long as the image is
// used (GDI+ reads from it lazily), then both are released together.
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
		if stm != 0 {
			releaseCOMStream(stm)
		} else {
			_, _, _ = procGlobalFree.Call(held)
		}
		return 0, 0, 0, 0, fmt.Errorf("CreateStreamOnHGlobal status 0x%X", uint32(status))
	}
	// From here the stream owns the HGLOBAL (DeleteOnRelease). It stays alive
	// with the image because GDI+ may read from it lazily.
	var img uintptr
	if status, _, _ := procGdipLoadImage.Call(stm, uintptr(unsafe.Pointer(&img))); int32(status) != 0 || img == 0 {
		if img != 0 {
			_, _, _ = procGdipDispose.Call(img)
		}
		releaseCOMStream(stm)
		return 0, 0, 0, 0, fmt.Errorf("GdipLoadImageFromStream status %d", int32(status))
	}
	var w, h uint32
	if status, _, _ := procGdipWidth.Call(img, uintptr(unsafe.Pointer(&w))); int32(status) != 0 || w == 0 {
		_, _, _ = procGdipDispose.Call(img)
		releaseCOMStream(stm)
		return 0, 0, 0, 0, fmt.Errorf("GdipGetImageWidth status %d", int32(status))
	}
	if status, _, _ := procGdipHeight.Call(img, uintptr(unsafe.Pointer(&h))); int32(status) != 0 || h == 0 {
		_, _, _ = procGdipDispose.Call(img)
		releaseCOMStream(stm)
		return 0, 0, 0, 0, fmt.Errorf("GdipGetImageHeight status %d", int32(status))
	}
	return img, stm, int32(w), int32(h), nil
}

func releaseCOMStream(stream uintptr) {
	if stream == 0 {
		return
	}
	pointerSize := unsafe.Sizeof(uintptr(0))
	var vtable uintptr
	_, _, _ = procMoveMemory.Call(
		uintptr(unsafe.Pointer(&vtable)),
		stream,
		pointerSize,
	)
	if vtable == 0 {
		return
	}
	var release uintptr
	_, _, _ = procMoveMemory.Call(
		uintptr(unsafe.Pointer(&release)),
		vtable+2*pointerSize,
		pointerSize,
	)
	if release != 0 {
		_, _, _ = syscall.SyscallN(release, stream)
	}
}

// disposeRasterImage disposes one GDI+ image and its backing stream in the
// required order.
func disposeRasterImage(image, stream uintptr) {
	if image != 0 {
		_, _, _ = procGdipDispose.Call(image)
	}
	releaseCOMStream(stream)
}

// disposeOverlayRasterAssets releases the process-wide raster images. It is
// wired into the shutdown path; after disposal the cached handles are zeroed
// so a stray repaint cannot use a freed image.
func disposeOverlayRasterAssets() {
	overlayRasterMu.Lock()
	defer overlayRasterMu.Unlock()
	disposeOverlayRasterAssetsLocked()
}

func disposeOverlayRasterAssetsLocked() {
	disposeRasterImage(overlayRasterLoaded.chain, overlayRasterLoaded.chainStream)
	overlayRasterLoaded.chain, overlayRasterLoaded.chainStream = 0, 0
	if overlayRasterLoaded.token != 0 {
		_, _, _ = procGdiplusStop.Call(overlayRasterLoaded.token)
		overlayRasterLoaded.token = 0
	}
	overlayRasterLoaded.chainWidth = 0
	overlayRasterLoaded.chainHeight = 0
	overlayRasterLoaded.err = nil
	overlayRasterInit = false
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

type gdiplusPoint struct {
	X int32
	Y int32
}

func drawRasterImagePoints(graphics, image uintptr, points *[3]gdiplusPoint) bool {
	if graphics == 0 || image == 0 || points == nil {
		return false
	}
	status, _, _ := procGdipDrawPts.Call(
		graphics,
		image,
		uintptr(unsafe.Pointer(&points[0])),
		3,
	)
	return int32(status) == 0
}

func drawRasterOverlay(hdc uintptr, width, height int32) bool {
	assets := ensureOverlayRasterAssets()
	if assets.err != nil || assets.chain == 0 || assets.chainWidth <= 0 || assets.chainHeight <= 0 {
		return false
	}
	graphics, ok := gdiplusGraphics(hdc)
	if !ok {
		return false
	}
	defer func() {
		_, _, _ = procGdipDeleteDC.Call(graphics)
	}()
	_, _, _ = procGdipInterp.Call(graphics, gdiplusInterpolationNearestNeighbor)

	panel := counterPlateRect(width, height)
	aspect := float64(assets.chainWidth) / float64(assets.chainHeight)
	drawn := false
	for _, rail := range chainRails(width, height, panel) {
		ux := math.Cos(rail.angle)
		uy := math.Sin(rail.angle)
		px := -uy
		py := ux
		tileWidth := float64(rail.beamHeight) * aspect
		if tileWidth < 1 {
			continue
		}
		for offset := 0.0; offset < rail.length; offset += tileWidth {
			centerX := rail.startX + ux*offset
			centerY := rail.startY + uy*offset
			halfHeight := float64(rail.beamHeight) / 2
			topLeft := gdiplusPoint{
				X: int32(math.Round(centerX - px*halfHeight)),
				Y: int32(math.Round(centerY - py*halfHeight)),
			}
			topRight := gdiplusPoint{
				X: int32(math.Round(centerX + ux*tileWidth - px*halfHeight)),
				Y: int32(math.Round(centerY + uy*tileWidth - py*halfHeight)),
			}
			bottomLeft := gdiplusPoint{
				X: int32(math.Round(centerX + px*halfHeight)),
				Y: int32(math.Round(centerY + py*halfHeight)),
			}
			points := [3]gdiplusPoint{topLeft, topRight, bottomLeft}
			if drawRasterImagePoints(graphics, assets.chain, &points) {
				drawn = true
			}
		}
	}
	return drawn
}
