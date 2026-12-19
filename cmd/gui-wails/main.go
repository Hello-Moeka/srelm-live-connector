package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"lockchain-base/internal/updater"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	waitPID, afterUpdate := parseLaunchFlags(os.Args[1:])
	if waitPID > 0 {
		_ = updater.WaitForProcessExit(waitPID, 20*time.Second)
	}

	app := NewApp()
	app.afterUpdate = afterUpdate

	exitCode := runApplication(func() error {
		return wails.Run(&options.App{
			Title:     appName,
			Width:     1180,
			Height:    780,
			MinWidth:  980,
			MinHeight: 660,
			AssetServer: &assetserver.Options{
				Assets: assets,
			},
			BackgroundColour:                 &options.RGBA{R: 244, G: 246, B: 248, A: 1},
			OnStartup:                        app.startup,
			OnShutdown:                       app.shutdown,
			OnBeforeClose:                    app.onBeforeClose,
			EnableFraudulentWebsiteDetection: false,
			SingleInstanceLock: &options.SingleInstanceLock{
				UniqueId: singleInstanceID(),
				OnSecondInstanceLaunch: func(options.SecondInstanceData) {
					app.showWindow()
				},
			},
			Bind: []interface{}{
				app,
			},
		})
	})
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func runApplication(run func() error) int {
	if run == nil {
		fmt.Fprintln(os.Stderr, "Error: application runner is nil")
		return 1
	}
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

func singleInstanceID() string {
	return singleInstanceIDForDir(executableDir())
}

func singleInstanceIDForDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "SrelmBilibiliConnector"
	}
	if absolute, err := filepath.Abs(dir); err == nil {
		dir = absolute
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	dir = strings.ToLower(filepath.Clean(dir))
	sum := sha256.Sum256([]byte(dir))
	return "SrelmBilibiliConnector-" + hex.EncodeToString(sum[:8])
}

func parseLaunchFlags(args []string) (waitPID int, afterUpdate bool) {
	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		switch {
		case arg == "--after-update":
			afterUpdate = true
		case arg == "--wait-pid" && i+1 < len(args):
			if pid, err := strconv.Atoi(strings.TrimSpace(args[i+1])); err == nil && pid > 0 {
				waitPID = pid
			}
			i++
		case strings.HasPrefix(arg, "--wait-pid="):
			val := strings.TrimPrefix(arg, "--wait-pid=")
			if pid, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && pid > 0 {
				waitPID = pid
			}
		}
	}
	return waitPID, afterUpdate
}
