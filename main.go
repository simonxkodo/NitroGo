// NitroGo is an app, compatible with NitroShare 0.3.x, for sending files
// between devices on the same network. The same code builds for computers
// (Windows, macOS, Linux) and, with Wails' mobile support, for phones
// (Android, iOS): see platform.go for what differs there.
package main

import (
	"context"
	"embed"
	"log"
	"os"
	"runtime"
	"slices"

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
	// Started by the user (not at login): if NitroGo is already running, this
	// copy hands its files over and quits; let the running one come to the
	// front (Windows). Must happen before application.New, which does the
	// hand-over.
	if !startedHidden() {
		allowForeground()
	}
	setupMobileStorage() // before anything reads the settings or opens the log
	logger := openLog()
	defer recoverFatal()

	svc, err := NewApp()
	if err != nil {
		fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	opts := application.Options{
		Name:         "NitroGo",
		Description:  "Send files between computers, compatible with NitroShare",
		Logger:       logger,
		ErrorHandler: wailsErrorHandler,
		PanicHandler: wailsPanicHandler,
		Services:     []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyRegular,
			// Keep running (and receiving) when the window is closed.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		// Go's signal handlers crash the app on iOS.
		DisableDefaultSignalHandler: runtime.GOOS == "ios",
		OnShutdown:                  func() { svc.goodbye(); stop() },
	}
	if !svc.mobile {
		opts.Services = append(opts.Services, application.NewService(newNotifyService(svc)))
		opts.SingleInstance = &application.SingleInstanceOptions{
			UniqueID: "io.github.simonxkodo.nitrogo",
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				log.Printf("second instance launched, args=%q", d.Args)
				if files := filesFromArgs(d.Args, d.WorkingDir); len(files) > 0 {
					svc.requestSend(files) // right-click "Send with NitroGo", Send To
				} else if !slices.Contains(d.Args, hiddenFlag) {
					svc.showWindow()
				}
			},
		}
	}
	app := application.New(opts)
	svc.app = app

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "NitroGo",
		Width:            900,
		Height:           640,
		MinWidth:         640,
		MinHeight:        480,
		URL:              "/",
		EnableFileDrop:   !svc.mobile,
		Hidden:           startedHidden(), // started at login: menu bar only
		BackgroundColour: application.NewRGB(246, 247, 249),
	})
	svc.win = win

	if !svc.mobile {
		setupDesktop(app, svc, win)
	}

	svc.start(ctx)
	svc.initAutostart()

	log.Printf("running: os=%s lang=%s hidden=%v", runtime.GOOS, svc.lang, startedHidden())
	if err := app.Run(); err != nil {
		fatal(err)
	}
	log.Printf("exiting normally")
}

// setupDesktop wires what only computers have: a window that hides instead
// of closing, drag and drop, files from the file manager, the tray icon.
func setupDesktop(app *application.App, svc *App, win *application.WebviewWindow) {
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
		// Finder "Open With > NitroGo": one event per file.
		app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
			if f := e.Context().Filename(); f != "" {
				svc.requestSend([]string{f})
			}
		})
		registerServices(svc) // Finder "Services > Send with NitroGo"
	}

	// Started with files: right-click "Send with NitroGo" or Send To while
	// NitroGo was not running.
	if wd, err := os.Getwd(); err == nil {
		if files := filesFromArgs(os.Args, wd); len(files) > 0 {
			svc.queueSend(files)
		}
	}

	tray := app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(trayTemplateIcon)
	} else {
		tray.SetIcon(trayIcon)
	}
	tray.SetTooltip("NitroGo")
	menu := app.NewMenu()
	openItem := menu.Add(svc.t("tray.open")).OnClick(func(*application.Context) { svc.showWindow() })
	dirItem := menu.Add(svc.t("tray.openDir")).OnClick(func(*application.Context) { _ = svc.OpenDownloadDir() })
	menu.AddSeparator()
	quitItem := menu.Add(svc.t("tray.quit")).OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)
	svc.onLang = func() {
		openItem.SetLabel(svc.t("tray.open"))
		dirItem.SetLabel(svc.t("tray.openDir"))
		quitItem.SetLabel(svc.t("tray.quit"))
		menu.Update()
	}
	tray.OnClick(svc.showWindow)
}
