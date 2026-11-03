package main

import (
	"fmt"
	"strings"
	"sync/atomic"
)

var (
	vkUnlock    atomic.Uint32
	vkEmergency atomic.Uint32
)

func init() {
	vkUnlock.Store(0x20)
	vkEmergency.Store(0x7B)
}

func ParseVK(name string) (uint32, error) {
	n := strings.ToUpper(strings.TrimSpace(name))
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
}
