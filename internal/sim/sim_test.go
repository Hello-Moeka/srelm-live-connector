package sim

import (
  "testing"

  "lockchain-base/internal/events"
)

func TestScript10Valid(t *testing.T) {
  s := Script10()
  if len(s) != 10 {
    t.Fatalf("want 10 got %d", len(s))
  }
  for _, e := range s {
    if err := events.Validate(e); err != nil {
      t.Fatal(err)
    }
  }
}
