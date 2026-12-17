// NitroGo is a desktop app, compatible with NitroShare 0.3.x, for sending
// files between computers on the same network.
package main

import (
	"context"
	"embed"
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

var version = "dev"

//go:embed all:frontend
var assets embed.FS

//go:embed build/tray.png
var trayIcon []byte

//go:embed build/tray-template.png
var trayTemplateIcon []byte

func main() {
	svc, err := NewApp()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	app := application.New(application.Options{
		Name:        "NitroGo",
		Description: "Invia file tra computer, compatibile con NitroShare",
		Services:    []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
			// Keep running (and receiving) when the window is closed.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "io.github.simonxkodo.nitrogo",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { svc.showWindow() },
		},
		OnShutdown: stop,
	})
	svc.app = app

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "NitroGo",
		Width:            900,
		Height:           640,
		MinWidth:         640,
		MinHeight:        480,
		URL:              "/",
		EnableFileDrop:   true,
		BackgroundColour: application.NewRGB(246, 247, 249),
	})
	svc.win = win

	// Closing the window hides it: the app keeps receiving files and stays
	// reachable from the menu bar / notification area.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})

	// Files dropped on a device card are sent to that device; dropped
	// anywhere else, the frontend asks where to send them.
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		if len(files) == 0 {
			return
		}
		if t := e.Context().DropTargetDetails(); t != nil && t.Attributes["data-peer"] != "" {
			if _, err := svc.SendPaths(t.Attributes["data-peer"], files); err != nil {
				app.Event.Emit("error", err.Error())
			}
			return
		}
		app.Event.Emit("dropped", files)
	})

	if runtime.GOOS == "darwin" {
		app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
			svc.showWindow()
		})
	}

	tray := app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(trayTemplateIcon)
	} else {
		tray.SetIcon(trayIcon)
	}
	tray.SetTooltip("NitroGo")
	menu := app.NewMenu()
	menu.Add("Apri NitroGo").OnClick(func(*application.Context) { svc.showWindow() })
	menu.Add("Apri la cartella dei file ricevuti").OnClick(func(*application.Context) { _ = svc.OpenDownloadDir() })
	menu.AddSeparator()
	menu.Add("Esci da NitroGo").OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(svc.showWindow)

	svc.start(ctx)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
