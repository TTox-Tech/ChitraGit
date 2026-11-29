// Command chitragit-desktop is the ChitraGit desktop app: a window over the
// same archive, engine and lock the CLI and TUI use.
package main

import (
	"context"
	"embed"
	"flag"
	"log"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/TTox-Tech/chitragit/desktop/internal/gui"
)

//go:embed all:frontend
var assets embed.FS

// Desktop is the bound service. The page calls its methods by name, for
// example "main.Desktop.Info".
type Desktop struct {
	*gui.Service
	app      *application.App
	quitting atomic.Bool
}

func (d *Desktop) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	d.Start(ctx)
	return nil
}

func (d *Desktop) ServiceShutdown() error {
	d.Stop()
	return nil
}

// StopAndQuit stops the running sync safely (repos already running finish
// their current step), then quits. The page calls it when the user
// confirms closing the window during a sync.
func (d *Desktop) StopAndQuit() {
	d.quitting.Store(true)
	go func() {
		d.StopAndWait(time.Minute)
		d.app.Quit()
	}()
}

// closing keeps the window open while a sync runs and asks the page to
// confirm, so a stray click never cuts a run short.
func (d *Desktop) closing(e *application.WindowEvent) {
	if d.quitting.Load() || !d.SyncState().Running {
		return
	}
	e.Cancel()
	d.app.Event.Emit("app:close-requested")
}

func main() {
	archive := flag.String("archive", "", "archive folder (default: search upward from the working folder)")
	flag.Parse()

	desk := &Desktop{Service: gui.New(*archive)}
	app := application.New(application.Options{
		Name:        "ChitraGit",
		Description: "Keeps every repo in your archive synced, safe and accounted for",
		Services:    []application.Service{application.NewService(desk)},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(frontendFS())},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	desk.app = app
	desk.SetEmitter(func(name string, data any) { app.Event.Emit(name, data) })
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "ChitraGit",
		Width:            1100,
		Height:           720,
		MinWidth:         720,
		MinHeight:        480,
		URL:              "/",
		BackgroundColour: application.NewRGB(0x0A, 0x0C, 0x10),
	})
	win.RegisterHook(events.Common.WindowClosing, desk.closing)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
