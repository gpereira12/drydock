package main

import (
	"context"
	"drydock/internal/builds"
	"drydock/internal/docker"
	"drydock/internal/domain"
	"drydock/internal/groups"
	"drydock/internal/mcp"
	"drydock/internal/runtime"
	"drydock/internal/services"
	"drydock/internal/terminal"
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

//go:embed build/tray-icon.png
var trayIcon []byte

func init() {
	application.RegisterEvent[domain.BuildLogEvent]("build:log")
	application.RegisterEvent[domain.BuildRecord]("build:status")
}

func main() {
	socketPath := docker.DiscoverSocket()
	engine := docker.NewEngine(socketPath)
	rtManager := runtime.NewColimaManager(socketPath)
	groupStore := groups.NewDefaultStore()

	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		readOnly := false
		for _, arg := range os.Args[2:] {
			if arg == "--read-only" {
				readOnly = true
			}
		}
		srv := mcp.NewServer(engine, rtManager, groupStore, builds.NewRunner(nil, nil), readOnly)
		if err := srv.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}

	var app *application.App
	buildRunner := builds.NewRunner(
		func(ev domain.BuildLogEvent) {
			if app != nil {
				app.Event.Emit("build:log", ev)
			}
		},
		func(rec domain.BuildRecord) {
			if app != nil {
				app.Event.Emit("build:status", rec)
			}
		},
	)

	termBridge, err := terminal.StartBridge()
	if err != nil {
		log.Printf("warning: failed to start terminal bridge: %v", err)
	}

	drydockService := services.NewDrydockService(engine, rtManager, groupStore, buildRunner, termBridge)

	app = application.New(application.Options{
		Name:        "Drydock",
		Description: "Lightweight open-source desktop client for Docker and Colima",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(drydockService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Drydock",
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 640,
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
			TitleBar: application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(9, 9, 11),
		URL:              "/",
	})

	drydockService.SetDirectoryPicker(func() (string, error) {
		return app.Dialog.OpenFile().
			SetTitle("Select Project Directory").
			CanChooseDirectories(true).
			CanChooseFiles(false).
			AttachToWindow(mainWindow).
			PromptForSingleSelection()
	})

	tray := app.SystemTray.New()
	tray.SetTemplateIcon(trayIcon)
	tray.SetTooltip("Drydock")
	trayMenu := app.Menu.New()
	trayMenu.Add("Show Drydock").OnClick(func(ctx *application.Context) {
		mainWindow.Show()
		mainWindow.Focus()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("Quit").OnClick(func(ctx *application.Context) {
		app.Quit()
	})
	tray.SetMenu(trayMenu)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
