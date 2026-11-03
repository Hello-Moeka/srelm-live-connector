//go:build windows

package main

import (
	"fmt"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type windowPaintStats struct {
	Containers int
}

func applyWalkChildClipping(root win.HWND) (windowPaintStats, error) {
	var stats windowPaintStats
	if root == 0 {
		return stats, fmt.Errorf("invalid window handle")
	}

	changed, err := setWindowStyleBit(root, win.WS_CLIPCHILDREN, true)
	if err != nil {
		return stats, err
	}
	if changed {
		stats.Containers++
	}

	var firstErr error
	callback := windows.NewCallback(func(hwnd win.HWND, _ uintptr) uintptr {
		className, classErr := windowClassName(hwnd)
		if classErr != nil {
			if firstErr == nil {
				firstErr = classErr
			}
			return 1
		}
		if !shouldClipWalkContainer(className) {
			return 1
		}
		changed, styleErr := setWindowStyleBit(hwnd, win.WS_CLIPCHILDREN, true)
		if styleErr != nil {
			if firstErr == nil {
				firstErr = styleErr
			}
			return 1
		}
		if changed {
			stats.Containers++
		}
		return 1
	})

	win.SetLastError(0)
	if !win.EnumChildWindows(root, callback, 0) {
		if errCode := win.GetLastError(); errCode != 0 && firstErr == nil {
			firstErr = fmt.Errorf("EnumChildWindows failed: %w", windows.Errno(errCode))
		}
	}
	if stats.Containers > 0 {
		win.SetWindowPos(
			root,
			0,
			0,
			0,
			0,
			0,
			win.SWP_FRAMECHANGED|win.SWP_NOACTIVATE|win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER,
		)
	}
	return stats, firstErr
}

func setWindowStyleBit(hwnd win.HWND, bit uint32, enabled bool) (bool, error) {
	style := uint32(win.GetWindowLong(hwnd, win.GWL_STYLE))
	next := style
	if enabled {
		next |= bit
	} else {
		next &^= bit
	}
	if next == style {
		return false, nil
	}

	win.SetLastError(0)
	if win.SetWindowLong(hwnd, win.GWL_STYLE, int32(next)) == 0 {
		if errCode := win.GetLastError(); errCode != 0 {
			return false, fmt.Errorf("SetWindowLong(GWL_STYLE) failed: %w", windows.Errno(errCode))
		}
	}
	return true, nil
}

func windowClassName(hwnd win.HWND) (string, error) {
	buf := make([]uint16, 256)
	count, err := win.GetClassName(hwnd, &buf[0], len(buf))
	if err != nil {
		return "", err
	}
	if count <= 0 {
		return "", fmt.Errorf("GetClassName returned no class name")
	}
	return windows.UTF16ToString(buf[:count]), nil
}

func shouldClipWalkContainer(className string) bool {
	switch className {
	case `\o/ Walk_Dialog_Class`,
		`\o/ Walk_Composite_Class`,
		`\o/ Walk_GroupBox_Class`,
		`\o/ Walk_ScrollView_Class`,
		`\o/ Walk_TabPage_Class`,
		`\o/ Walk_TabWidget_Class`:
		return true
	default:
		return false
	}
}
