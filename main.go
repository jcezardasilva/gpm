// GPM — Gamepad Manager for Windows.
//
// Runs in the system tray, watches USB/Bluetooth game controllers and opens
// the management window when one connects or disconnects.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"gpm/internal/profiles"
)

//go:embed all:frontend
var embedded embed.FS

//go:embed assets/brand/tray-light.ico
var trayLight []byte

//go:embed assets/brand/tray-dark.ico
var trayDark []byte

func main() {
	show := flag.Bool("show", false, "open the window at startup")
	flag.Parse()

	path, err := profiles.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	store, err := profiles.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	slog.Info("profiles", "path", path)

	frontend, err := fs.Sub(embedded, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	svc := &GPMService{store: store}
	app := application.New(application.Options{
		Name:        "GPM",
		Description: "Gerenciador de gamepads",
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(frontend)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.gpm.gamepad-manager",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				svc.showWindow("")
			},
		},
	})
	svc.app = app
	svc.testers = svc.newTesters()
	svc.testers.SetActive(*show)

	svc.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "GPM — Gerenciador de Gamepads",
		Width:            1080,
		Height:           720,
		MinWidth:         760,
		MinHeight:        520,
		URL:              "/",
		Hidden:           !*show,
		BackgroundColour: application.NewRGB(0x11, 0x13, 0x18),
	})
	// Closing only hides: the app keeps running in the tray.
	svc.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		svc.testers.SetActive(false)
		svc.window.Hide()
		e.Cancel()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayLight)
	tray.SetDarkModeIcon(trayDark)
	tray.SetTooltip("GPM — Gerenciador de Gamepads")
	tray.OnClick(func() { svc.showWindow("") })

	menu := app.NewMenu()
	menu.Add("Abrir GPM").OnClick(func(*application.Context) { svc.showWindow("") })
	autostart := menu.AddCheckbox("Iniciar com o Windows", svc.GetSettings().Autostart)
	autostart.OnClick(func(ctx *application.Context) {
		on := ctx.ClickedMenuItem().Checked()
		if err := svc.SetAutostart(on); err != nil {
			slog.Error("autostart", "err", err)
			ctx.ClickedMenuItem().SetChecked(!on)
		}
		app.Event.Emit("settings:changed", svc.GetSettings())
	})
	menu.AddSeparator()
	menu.Add("Sair").OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if err := svc.startWatching(); err != nil {
			slog.Error("device watcher", "err", err)
		}
		app.Event.Emit("devices:changed", svc.ListDevices())
	})
	app.OnShutdown(svc.shutdown)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
