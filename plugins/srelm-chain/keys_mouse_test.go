package main

import "testing"

func TestParseVKSupportsMouseButtons(t *testing.T) {
	for in, want := range map[string]uint32{
		"MouseLeft": VKMouseLeft, "mouse left": VKMouseLeft, "MOUSE_LEFT": VKMouseLeft,
		"MouseRight": VKMouseRight, "mouse-right": VKMouseRight,
		"MouseMiddle": VKMouseMiddle, "MOUSE_MIDDLE": VKMouseMiddle,
		"Space": 0x20, "F12": 0x7B,
	} {
		got, err := ParseVK(in)
		if err != nil || got != want {
			t.Fatalf("%q: got %#x err %v, want %#x", in, got, err, want)
		}
	}
}

func TestMouseVKCodesDoNotCollideWithKeyboard(t *testing.T) {
	for _, vk := range []uint32{VKMouseLeft, VKMouseRight, VKMouseMiddle} {
		if !IsMouseVK(vk) {
			t.Fatalf("%#x must be a mouse code", vk)
		}
		if vk <= 0xFF {
			t.Fatalf("%#x overlaps the Win32 keyboard VK range", vk)
		}
	}
	if IsMouseVK(0x20) || IsMouseVK(0x7B) {
		t.Fatal("keyboard codes must not be mouse codes")
	}
}
