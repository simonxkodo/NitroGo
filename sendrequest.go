package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// "Send with NitroGo" from the system: the Windows right-click menu and Send
// To, macOS Open With and Services. The files are collected, the window is
// shown and the user picks the device to send them to.
//
// One request can arrive in pieces: Windows starts NitroGo once per selected
// file (the copies forward their file to the running one), and macOS reports
// files opened with NitroGo one at a time. Pieces arriving close together are
// merged.

const sendRequestWindow = 2 * time.Second

// filesFromArgs returns the existing files and folders among a program's
// arguments (args[0] is the program itself; flags are skipped). Relative
// paths are resolved against wd.
func filesFromArgs(args []string, wd string) []string {
	var out []string
	for _, a := range args[min(1, len(args)):] {
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		if !filepath.IsAbs(a) && wd != "" {
			a = filepath.Join(wd, a)
		}
		if _, err := os.Stat(a); err == nil {
			out = append(out, filepath.Clean(a))
		}
	}
	return out
}

// requestSend queues files to send and asks the user where.
func (a *App) requestSend(paths []string) {
	files := a.queueSend(paths)
	if len(files) == 0 {
		return
	}
	if a.app != nil {
		a.app.Event.Emit("send-request", files)
	}
	a.showWindow()
}

// queueSend adds files to the pending request and returns all of them. It
// does not touch the window, so it is safe before the app runs: the frontend
// fetches the queue with PendingSend when it starts.
func (a *App) queueSend(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	a.mu.Lock()
	if time.Since(a.pendingAt) > sendRequestWindow {
		a.pending = nil
	}
	for _, p := range paths {
		if !slices.Contains(a.pending, p) {
			a.pending = append(a.pending, p)
		}
	}
	a.pendingAt = time.Now()
	files := slices.Clone(a.pending)
	a.mu.Unlock()
	return files
}

// PendingSend returns the files of the current request, for a window that
// was not yet listening when the "send-request" event was sent. The list is
// not cleared: files of the same request may still be arriving, and every
// "send-request" event carries the complete list.
func (a *App) PendingSend() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.pending)
}
