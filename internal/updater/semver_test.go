package updater

import "testing"

func TestParseSemVerAndCompare(t *testing.T) {
	v, err := ParseSemVer("v1.2.10", false)
	if err != nil {
		t.Fatalf("ParseSemVer failed: %v", err)
	}
	if v.String() != "1.2.10" {
		t.Fatalf("got %s, want 1.2.10", v.String())
	}

	if _, err := ParseSemVer("1.0", false); err == nil {
		t.Fatal("strict mode must reject two-segment version")
	}
	two, err := ParseSemVer("1.0", true)
	if err != nil {
		t.Fatalf("allowTwoSegments failed: %v", err)
	}
	if two.String() != "1.0.0" {
		t.Fatalf("got %s, want 1.0.0", two.String())
	}

	cmp, err := CompareVersionStrings("1.0", "1.0.1", true)
	if err != nil || cmp >= 0 {
		t.Fatalf("expected 1.0 < 1.0.1, got cmp=%d err=%v", cmp, err)
	}
	cmp, err = CompareVersionStrings("1.2.11", "1.2.10", false)
	if err != nil || cmp <= 0 {
		t.Fatalf("expected 1.2.11 > 1.2.10, got cmp=%d err=%v", cmp, err)
	}
	cmp, err = CompareVersionStrings("1.3.0-alpha.1", "1.3.0", false)
	if err != nil || cmp >= 0 {
		t.Fatalf("expected 1.3.0-alpha.1 < 1.3.0, got cmp=%d err=%v", cmp, err)
	}
	cmp, err = CompareVersionStrings("1.3.0-alpha.2", "1.3.0-alpha.10", false)
	if err != nil || cmp >= 0 {
		t.Fatalf("expected 1.3.0-alpha.2 < 1.3.0-alpha.10, got cmp=%d err=%v", cmp, err)
	}
}
