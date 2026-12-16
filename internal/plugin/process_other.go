//go:build !windows

package plugin

import "os/exec"

func configurePluginCmd(_ *exec.Cmd) {}
