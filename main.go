package main

import (
	"embed"
	"log"
	"os"
	"strings"

	"github.com/probewire/probewire/internal/diag"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func hasTrayFlag(args []string) bool {
	for _, arg := range args {
		if strings.EqualFold(arg, "--tray") || strings.EqualFold(arg, "-tray") || strings.EqualFold(arg, "--minimized") {
			return true
		}
	}
	return false
}

func main() {
	startHidden := hasTrayFlag(os.Args[1:])

	app := NewApp()
	defer func() {
		if r := recover(); r != nil {
			diag.LogPanic(app.engine.Store.Dir(), "main", r)
		}
	}()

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
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.handwaterpump.probewire.singleinstance",
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				// Ignore duplicate silent autostart launches; focus on any interactive launch.
				if hasTrayFlag(data.Args) {
					return
				}
				app.ShowAndFocus()
			},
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
