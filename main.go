package main

import (
	"embed"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	startHidden := false
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(arg, "--tray") || strings.EqualFold(arg, "-tray") || strings.EqualFold(arg, "--minimized") {
			startHidden = true
		}
	}

	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "ProbeWire",
		Width:            1360,
		Height:           840,
		MinWidth:         620,
		MinHeight:        480,
		StartHidden:      startHidden,
		DisableResize:    false,
		BackgroundColour: &options.RGBA{R: 30, G: 30, B: 30, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
