package main

import "testing"

func TestCountFlow(t *testing.T) {
  var s State
  s.Add(10)
  if c, l, _ := s.Snapshot(); c != 10 || !l {
    t.Fatalf("want 10/locked, got %d/%v", c, l)
  }
  s.PressUnlock()
  if c, _, _ := s.Snapshot(); c != 9 {
    t.Fatalf("want 9 got %d", c)
  }
  s.Emergency()
  if _, l, h := s.Snapshot(); !l || !h {
    t.Fatalf("want locked+hidden got %v/%v", l, h)
  }
  s.PressUnlock()
  if c, _, _ := s.Snapshot(); c != 9 {
    t.Fatalf("hidden must freeze count, got %d", c)
  }
  s.Resume()
  if c, l, h := s.Snapshot(); c != 9 || !l || h {
    t.Fatalf("want 9/locked/shown got %d/%v/%v", c, l, h)
  }
  for i := 0; i < 9; i++ {
    s.PressUnlock()
  }
  if c, l, _ := s.Snapshot(); c != 0 || l {
    t.Fatalf("want 0/idle got %d/%v", c, l)
  }
}

func TestEndRound(t *testing.T) {
  var s State
  s.Add(5)
  s.Emergency()
  s.EndRound()
  if c, l, h := s.Snapshot(); c != 0 || l || h {
    t.Fatalf("want clean got %d/%v/%v", c, l, h)
  }
}

