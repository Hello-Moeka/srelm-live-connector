package browser

import "testing"

func TestValidateURL(t *testing.T) {
	validCases := []string{
		"http://127.0.0.1:17882/?mode=control&token=abc",
		"https://example.com/path?a=1",
		"  http://localhost:8080/  ",
	}
	for _, tc := range validCases {
		got, err := ValidateURL(tc)
		if err != nil {
			t.Fatalf("ValidateURL(%q) unexpected error: %v", tc, err)
		}
		if got == "" {
			t.Fatalf("ValidateURL(%q) returned empty string", tc)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		"javascript:alert(1)",
		"file:///C:/Windows/System32/cmd.exe",
		"http:///no-host",
		"https://",
		"ftp://127.0.0.1/test",
		"not-a-url",
	}
	for _, tc := range invalidCases {
		if _, err := ValidateURL(tc); err == nil {
			t.Fatalf("ValidateURL(%q) expected error, got nil", tc)
		}
	}
}
