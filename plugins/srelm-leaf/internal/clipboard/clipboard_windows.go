//go:build windows

package clipboard

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	setClipboardData = user32.NewProc("SetClipboardData")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
	globalFree       = kernel32.NewProc("GlobalFree")
	rtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
)

func WriteText(text string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return fmt.Errorf("clipboard: utf16 encode: %w", err)
	}
	byteLen := len(utf16) * 2
	hMem, _, allocErr := globalAlloc.Call(gmemMoveable, uintptr(byteLen))
	if hMem == 0 {
		return fmt.Errorf("clipboard: GlobalAlloc: %v", allocErr)
	}
	ptr, _, lockErr := globalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = globalFree.Call(hMem)
		return fmt.Errorf("clipboard: GlobalLock: %v", lockErr)
	}
	if len(utf16) > 0 {
		_, _, _ = rtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&utf16[0])), uintptr(byteLen))
		runtime.KeepAlive(utf16)
	}
	_, _, _ = globalUnlock.Call(hMem)

	if err := openClipboardWithRetry(5, 15*time.Millisecond, func() (bool, error) {
		ok, _, openErr := openClipboard.Call(0)
		return ok != 0, openErr
	}); err != nil {
		_, _, _ = globalFree.Call(hMem)
		return err
	}
	defer func() { _, _, _ = closeClipboard.Call() }()

	if eok, _, eerr := emptyClipboard.Call(); eok == 0 {
		_, _, _ = globalFree.Call(hMem)
		return fmt.Errorf("clipboard: EmptyClipboard: %v", eerr)
	}
	if res, _, serr := setClipboardData.Call(cfUnicodeText, hMem); res == 0 {
		_, _, _ = globalFree.Call(hMem)
		return fmt.Errorf("clipboard: SetClipboardData: %v", serr)
	}
	return nil
}

func openClipboardWithRetry(attempts int, delay time.Duration, tryOpen func() (bool, error)) error {
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		ok, err := tryOpen()
		if ok {
			return nil
		}
		lastErr = err
		if i < attempts-1 && delay > 0 {
			time.Sleep(delay)
		}
	}
	return fmt.Errorf("clipboard: OpenClipboard: %v", lastErr)
}
