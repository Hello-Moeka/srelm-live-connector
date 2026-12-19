//go:build !windows

package clipboard

import "fmt"

func WriteText(_ string) error {
	return fmt.Errorf("clipboard: unsupported platform")
}
