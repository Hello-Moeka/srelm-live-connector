//go:build !windows

package browser

import (
	"fmt"
	"net/url"
	"runtime"
	"strings"
)

// ValidateURL ensures target is an absolute http or https URL with a non-empty host.
func ValidateURL(target string) (string, error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return "", fmt.Errorf("browser: empty url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("browser: invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("browser: unsupported url scheme %q", u.Scheme)
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("browser: missing url host")
	}
	return u.String(), nil
}

// OpenURL validates target and reports unsupported platform outside Windows.
func OpenURL(target string) error {
	if _, err := ValidateURL(target); err != nil {
		return err
	}
	return fmt.Errorf("browser open unsupported on %s", runtime.GOOS)
}
