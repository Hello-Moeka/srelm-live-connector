//go:build !windows

package clipboard

import "errors"

func WriteText(string) error {
	return errors.New("clipboard: unsupported platform")
}
