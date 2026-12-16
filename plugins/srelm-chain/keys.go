package main

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Mouse buttons are exposed as virtual key codes outside the Win32 VK range
// (which tops out at 0xFF) so keyboard and mouse bindings can never collide.
const (
	VKMouseLeft   = 0x1001
	VKMouseRight  = 0x1002
	VKMouseMiddle = 0x1003
)

var (
	vkUnlock    atomic.Uint32
	vkEmergency atomic.Uint32
)

func init() {
	vkUnlock.Store(0x20)
	vkEmergency.Store(0x7B)
}

// IsMouseVK reports whether vk is one of the synthetic mouse button codes.
func IsMouseVK(vk uint32) bool {
	return vk == VKMouseLeft || vk == VKMouseRight || vk == VKMouseMiddle
}

// normalizeHookVK maps Win32 WH_KEYBOARD_LL physical modifier codes (left/right
// Shift, Ctrl, Alt) and numpad digits to the canonical VK codes produced by ParseVK.
func normalizeHookVK(vk uint32) uint32 {
	switch vk {
	case 0xA0, 0xA1: // VK_LSHIFT, VK_RSHIFT
		return 0x10
	case 0xA2, 0xA3: // VK_LCONTROL, VK_RCONTROL
		return 0x11
	case 0xA4, 0xA5: // VK_LMENU, VK_RMENU
		return 0x12
	}
	if vk >= 0x60 && vk <= 0x69 { // VK_NUMPAD0..VK_NUMPAD9
		return 0x30 + (vk - 0x60)
	}
	return vk
}

func ParseVK(name string) (uint32, error) {
	n := strings.ToUpper(strings.TrimSpace(name))
	// Accept "Mouse Left", "mouse-left" and "MOUSE_LEFT" spellings.
	n = strings.ReplaceAll(n, " ", "")
	n = strings.ReplaceAll(n, "-", "")
	n = strings.ReplaceAll(n, "_", "")
	if len(n) == 1 {
		c := n[0]
		if (c >= 65 && c <= 90) || (c >= 48 && c <= 57) {
			return uint32(c), nil
		}
	}
	if v, ok := vkTable[n]; ok {
		return v, nil
	}
	return 0, fmt.Errorf("unknown key: %s", name)
}

var vkTable = map[string]uint32{
	"SPACE": 0x20, "ENTER": 0x0D, "ESCAPE": 0x1B, "ESC": 0x1B, "TAB": 0x09,
	"BACKSPACE": 0x08, "SHIFT": 0x10, "CTRL": 0x11, "ALT": 0x12,
	"LEFT": 0x25, "UP": 0x26, "RIGHT": 0x27, "DOWN": 0x28,
	"F1": 0x70, "F2": 0x71, "F3": 0x72, "F4": 0x73, "F5": 0x74, "F6": 0x75,
	"F7": 0x76, "F8": 0x77, "F9": 0x78, "F10": 0x79, "F11": 0x7A, "F12": 0x7B,
	"MOUSELEFT": VKMouseLeft, "MOUSEL": VKMouseLeft,
	"MOUSERIGHT": VKMouseRight, "MOUSER": VKMouseRight,
	"MOUSEMIDDLE": VKMouseMiddle, "MOUSEM": VKMouseMiddle, "MOUSEMID": VKMouseMiddle,
}
