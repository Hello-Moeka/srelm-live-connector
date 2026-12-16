//go:build windows

package plugin

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// configurePluginCmd hides console windows for CLI/Console-subsystem plugins
// launched from the GUI host so no black conhost window flashes or stays open.
func configurePluginCmd(c *exec.Cmd) {
	if c == nil {
		return
	}
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.HideWindow = true
	c.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}
