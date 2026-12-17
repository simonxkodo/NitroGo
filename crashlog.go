package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"nitrogo/nitro"
)

// A GUI app has no console: when it fails, nobody sees why. NitroGo writes
// its log to a file and shows fatal errors in a dialog.
//
// Log file: macOS ~/Library/Application Support/nitrogo/nitrogo.log,
// Windows %AppData%\nitrogo\nitrogo.log, Linux ~/.config/nitrogo/nitrogo.log;
// on phones, in the app's private storage.

var logPath string

const maxLogSize = 1 << 20 // the log is started afresh beyond 1 MiB

// openLog sends the Go and Wails logs to the log file (and to stderr, for
// when the app is started from a terminal). It returns the Wails logger.
func openLog() *slog.Logger {
	var w io.Writer = os.Stderr
	if dir, err := nitro.DataDir(); err == nil {
		if os.MkdirAll(dir, 0o755) == nil {
			logPath = filepath.Join(dir, "nitrogo.log")
			flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
			if fi, err := os.Stat(logPath); err == nil && fi.Size() > maxLogSize {
				flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
			}
			if f, err := os.OpenFile(logPath, flags, 0o644); err == nil {
				w = io.MultiWriter(os.Stderr, f)
			} else {
				logPath = ""
			}
		}
	}
	log.SetOutput(w)
	log.SetFlags(log.LstdFlags)
	log.Printf("---- NitroGo %s starting (%s) args=%q", version, time.Now().Format(time.RFC3339), os.Args[1:])
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

// fatal logs err, shows it in a dialog and exits.
func fatal(err error) {
	log.Printf("FATAL: %v", err)
	msg := "NitroGo cannot start:\n\n" + err.Error()
	if logPath != "" {
		msg += "\n\nDetails are in the log file:\n" + logPath
	}
	showErrorDialog("NitroGo", msg)
	os.Exit(1)
}

// recoverFatal turns a panic in main into a logged, visible error.
func recoverFatal() {
	if r := recover(); r != nil {
		log.Printf("PANIC: %v\n%s", r, debug.Stack())
		fatal(fmt.Errorf("unexpected error: %v", r))
	}
}

// wailsErrorHandler logs errors reported by Wails; fatal ones (after which
// Wails exits) are also shown to the user.
func wailsErrorHandler(err error) {
	var fe *application.FatalError
	if errors.As(err, &fe) {
		log.Printf("FATAL (wails): %v", err)
		msg := "NitroGo stopped because of an error:\n\n" + err.Error()
		if logPath != "" {
			msg += "\n\nDetails are in the log file:\n" + logPath
		}
		showErrorDialog("NitroGo", msg)
		return
	}
	log.Printf("ERROR (wails): %v", err)
}

func wailsPanicHandler(p *application.PanicDetails) {
	log.Printf("PANIC (wails): %v\n%s", p.Error, p.FullStackTrace)
	fatal(fmt.Errorf("unexpected error: %v", p.Error))
}
