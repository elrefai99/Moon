package main

import (
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"moon/app"
)

func main() {
	application := &app.Application{}
	err := wails.Run(&options.App{
		Title:     "Moon",
		Width:     1080,
		Height:    760,
		MinWidth:  720,
		MinHeight: 520,
		AssetServer: &assetserver.Options{
			Assets: app.Assets,
		},
		OnStartup:  application.Startup,
		OnShutdown: application.Shutdown,
		Bind:       []interface{}{application},
	})
	if err != nil {
		os.Exit(1)
	}
}
