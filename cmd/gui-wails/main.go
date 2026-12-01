package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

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
	dir = strings.ToLower(filepath.Clean(dir))
	sum := sha256.Sum256([]byte(dir))
	return "SrelmBilibiliConnector-" + hex.EncodeToString(sum[:8])
}
