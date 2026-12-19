//go:build !windows

package main

import (
	"fmt"
	"strings"
)

func isProcessElevated() bool {
	return false
}

func formatShellExecuteArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		parts = append(parts, quoteWindowsArg(arg))
	}
	return strings.Join(parts, " ")
}

func quoteWindowsArg(arg string) string {
	if len(arg) == 0 {
		return `""`
	}
	var b strings.Builder
	needQuote := false
	for i := 0; i < len(arg); i++ {
		if arg[i] == ' ' || arg[i] == '\t' {
			needQuote = true
			break
		}
	}
	if needQuote {
		b.WriteByte('"')
	}
	backslashes := 0
	for i := 0; i < len(arg); i++ {
		switch arg[i] {
		case '\\':
			backslashes++
		case '"':
			for j := 0; j < backslashes*2+1; j++ {
				b.WriteByte('\\')
			}
			b.WriteByte('"')
			backslashes = 0
		default:
			for j := 0; j < backslashes; j++ {
				b.WriteByte('\\')
			}
			b.WriteByte(arg[i])
			backslashes = 0
		}
	}
	if needQuote {
		for j := 0; j < backslashes*2; j++ {
			b.WriteByte('\\')
		}
		b.WriteByte('"')
	} else {
		for j := 0; j < backslashes; j++ {
			b.WriteByte('\\')
		}
	}
	return b.String()
}

func launchElevatedSelf(string, []string) error {
	return fmt.Errorf("当前系统不支持一键以管理员身份重启")
}
