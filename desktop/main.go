// Command chitragit-desktop is the ChitraGit desktop app: a window over the
// same archive, engine and lock the CLI and TUI use.
package main

import (
	"context"
	"embed"
	"flag"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/TTox-Tech/chitragit/desktop/internal/gui"
)

//go:embed all:frontend
var assets embed.FS

// Desktop is the bound service. The page calls its methods by name, for
// example "main.Desktop.Info".
type Desktop struct{ *gui.Service }

func (d Desktop) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	d.Start(ctx)
	return nil
}

func (d Desktop) ServiceShutdown() error {
	d.Stop()
	return nil
}

func main() {
	archive := flag.String("archive", "", "archive folder (default: search upward from the working folder)")
	flag.Parse()

	app := application.New(application.Options{
		Name:        "ChitraGit",
		Description: "Keeps every repo in your archive synced, safe and accounted for",
		Services:    []application.Service{application.NewService(&Desktop{gui.New(*archive)})},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(frontendFS())},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "ChitraGit",
		Width:            1100,
		Height:           720,
		MinWidth:         720,
		MinHeight:        480,
		URL:              "/",
		BackgroundColour: application.NewRGB(0x0A, 0x0C, 0x10),
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
