package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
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

	if err != nil {
		println("Error:", err.Error())
	}
}

func singleInstanceID() string {
	return "SrelmBilibiliConnector"
}
