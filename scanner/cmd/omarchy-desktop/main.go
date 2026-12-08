package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	if err := wails.Run(&options.App{
		Title: "Omarchy Migration",
		Width: 1180, Height: 820, MinWidth: 900, MinHeight: 640,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: options.NewRGB(12, 12, 12),
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
	}); err != nil {
		log.Fatal(err)
	}
}
