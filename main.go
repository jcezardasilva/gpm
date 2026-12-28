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
	"github.com/wailsapp/wails/v3/pkg/updater"

	"gpm/internal/msix"
	"gpm/internal/profiles"
)

//go:embed all:frontend
var embedded embed.FS

//go:embed assets/brand/tray-light.ico
var trayLight []byte

//go:embed assets/brand/tray-dark.ico
var trayDark []byte

func main() {
	// When updating, the app runs once more just to replace its own file.
	updater.HandleHelperMode()

	show := flag.Bool("show", false, "open the window at startup")
	flag.Parse()
	if msix.Packaged() {
		// Its Start menu entry has no --show: only the login opens it hidden.
		atLogin, err := msix.StartedWithWindows()
		if err != nil {
			slog.Warn("activation", "err", err)
		}
		*show = *show || !atLogin
	}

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
	svc.initUpdates()
	if svc.GetUpdate().UpdatedFrom != "" {
		*show = true // the user was using it when it restarted
	}
	svc.steam.OnApplied = func(n int) { app.Event.Emit("steam:applied", n) }
	svc.steam.OnError = func(err error) { app.Event.Emit("steam:error", err.Error()) }
	svc.testers = svc.newTesters()
	svc.overlay.mainVisible.Store(*show)
	svc.updateReading()

	svc.customTitleBar.Store(store.Settings().CustomTitleBar)
	svc.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "GPM — Gerenciador de Gamepads",
		Width:            1080,
		Height:           720,
		MinWidth:         760,
		MinHeight:        520,
		URL:              "/",
		Frameless:        store.Settings().CustomTitleBar,
		Hidden:           !*show,
		BackgroundColour: application.NewRGB(0x11, 0x13, 0x18),
	})
	// Closing only hides: the app keeps running in the tray.
	svc.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		svc.overlay.mainVisible.Store(false)
		svc.updateReading()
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
	overlayItem := menu.AddCheckbox("Overlay na tela", svc.GetSettings().Overlay)
	inputsItem := menu.AddCheckbox("Mostrar botões no overlay", svc.GetSettings().OverlayInputs)
	debugItem := menu.AddCheckbox("Modo debug (gravar botões)", false)
	overlayItem.OnClick(func(ctx *application.Context) {
		if err := svc.SetOverlay(ctx.ClickedMenuItem().Checked()); err != nil {
			slog.Error("overlay", "err", err)
		}
	})
	inputsItem.OnClick(func(ctx *application.Context) {
		if err := svc.SetOverlayInputs(ctx.ClickedMenuItem().Checked()); err != nil {
			slog.Error("overlay inputs", "err", err)
		}
	})
	debugItem.OnClick(func(ctx *application.Context) {
		on := ctx.ClickedMenuItem().Checked()
		if on && !svc.GetSettings().Overlay {
			if err := svc.SetOverlay(true); err != nil {
				slog.Error("overlay", "err", err)
			}
		}
		if err := svc.SetDebug(on); err != nil {
			slog.Error("debug mode", "err", err)
		} else if !on {
			svc.showWindow("") // the report is shown there
		}
	})
	svc.onSettings = func(v SettingsView) {
		overlayItem.SetChecked(v.Overlay)
		inputsItem.SetChecked(v.OverlayInputs)
		debugItem.SetChecked(v.Debug)
	}
	menu.AddSeparator()
	autostart := menu.AddCheckbox("Iniciar com o Windows", svc.GetSettings().Autostart)
	autostart.OnClick(func(ctx *application.Context) {
		on := ctx.ClickedMenuItem().Checked()
		if err := svc.SetAutostart(on); err != nil {
			slog.Error("autostart", "err", err)
			ctx.ClickedMenuItem().SetChecked(!on)
		}
		app.Event.Emit("settings:changed", svc.GetSettings())
	})
	updateItem := menu.Add("Procurar atualizações")
	updateItem.SetEnabled(svc.GetUpdate().Supported)
	updateItem.SetHidden(svc.GetUpdate().Store)
	updateItem.OnClick(func(*application.Context) {
		svc.showWindow("")
		app.Event.Emit("ui:show-updates", nil)
		if svc.GetUpdate().State != "available" {
			go svc.checkUpdate(true)
		}
	})
	svc.updates.onChange = func(v UpdateView) {
		if v.Latest != "" {
			updateItem.SetLabel("Atualizar para a versão " + v.Latest)
		} else {
			updateItem.SetLabel("Procurar atualizações")
		}
	}
	menu.AddSeparator()
	menu.Add("Sair").OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if err := svc.startWatching(); err != nil {
			slog.Error("device watcher", "err", err)
		}
		app.Event.Emit("devices:changed", svc.ListDevices())
		if svc.GetSettings().Overlay {
			svc.applyOverlay()
		}
	})
	app.OnShutdown(svc.shutdown)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
