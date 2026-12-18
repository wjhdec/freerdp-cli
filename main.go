package main

import (
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"gopkg.in/natefinch/lumberjack.v2"

	"github.com/wjhdec/freerdp-cli/internal/api"
	"github.com/wjhdec/freerdp-cli/internal/cliargs"
	"github.com/wjhdec/freerdp-cli/internal/desktop"
	"github.com/wjhdec/freerdp-cli/internal/platform"
	"github.com/wjhdec/freerdp-cli/internal/secret"
	"github.com/wjhdec/freerdp-cli/internal/store"
)

var gitCommit = "dev"

func main() {
	title := fmt.Sprintf("FreeRDP CLI %s (%s)", mygo.App.Version(), gitCommit)
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(title)
		return
	}

	// A second launch focuses the window of the first one instead of opening
	// another copy of the catalog.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	paths, err := platform.Resolve()
	if err != nil {
		log.Fatalf("无法确定数据目录: %v", err)
	}
	logger := newLogger(paths.LogDir)
	svc := newService(paths, logger)
	app := desktop.New(svc, logger)
	// A shortcut launches the app with --connect and waits for the catalog.
	if id, ok := cliargs.Connect(os.Args[1:]); ok {
		app.QueueConnect(id)
	}
	api.Observe(svc, app.SessionUpdated, app.CatalogChanged)
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		if win := mygo.FocusedWindow(); win != nil {
			win.Show()
			win.Focus()
		}
		if id, ok := cliargs.Connect(args); ok {
			app.QueueConnect(id)
		}
	})

	mygo.App.WhenReady(func() {
		api.Start(svc)
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           title,
			Width:           1200,
			Height:          780,
			MinWidth:        900,
			MinHeight:       600,
			BackgroundColor: "light-dark(#f4f6fa, #0d0f14)",
			StateKey:        "main",
			Content:         ui.View(app.View),
		})
		app.Attach(win)
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { api.Stop(svc) })

	if err := mygo.App.Run(); err != nil {
		logger.Error("应用退出", "err", err)
		os.Exit(1)
	}
}

func newService(paths platform.Paths, logger *slog.Logger) *api.Service {
	st, err := store.Open(paths.DBPath)
	if err != nil {
		logger.Error("打开数据库失败", "err", err)
		os.Exit(1)
	}

	return api.New(api.Deps{
		Store:   st,
		Secrets: secret.New("freerdp-cli", paths.VaultPath),
		Paths:   paths,
		Logger:  logger,
		Close:   st.Close,
	})
}

func newLogger(dir string) *slog.Logger {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	rotator := &lumberjack.Logger{
		Filename:   filepath.Join(dir, "freerdp-cli.log"),
		MaxSize:    5,
		MaxBackups: 3,
		MaxAge:     14,
		LocalTime:  true,
	}
	writer := io.MultiWriter(os.Stderr, rotator)
	return slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo}))
}
