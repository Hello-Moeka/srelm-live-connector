//go:build windows

package browser

import (
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"syscall"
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

// OpenURL opens a validated http/https URL in the user's default Windows browser without showing a console window.
func OpenURL(target string) error {
	validated, err := ValidateURL(target)
	if err != nil {
		return err
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", validated)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
