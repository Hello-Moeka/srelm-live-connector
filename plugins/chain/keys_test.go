package main

import "testing"

func TestParseVK(t *testing.T) {
  for in, want := range map[string]uint32{"Space": 0x20, "F12": 0x7B, "a": 0x41, "5": 0x35, "Escape": 0x1B} {
    got, err := ParseVK(in)
    if err != nil || got != want {
      t.Fatalf("%s: got %x err %v", in, got, err)
    }
  }
  if _, err := ParseVK("Nope"); err == nil {
    t.Fatal("want error")
  }
}

