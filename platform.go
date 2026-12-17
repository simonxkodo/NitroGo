package main

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"nitrogo/nitro"
)

// The same code runs on computers and, through Wails' mobile support, on
// phones. Phones differ in a few ways handled here: no per-user settings
// folder, fixed places where received files can go, no tray, no start at
// login, no second windows.

func isMobile() bool { return runtime.GOOS == "android" || runtime.GOOS == "ios" }

// setupMobileStorage points the settings at the app's private storage.
// On computers it does nothing.
func setupMobileStorage() {
	if !isMobile() {
		return
	}
	if dir := application.Mobile.StoragePath(); dir != "" {
		nitro.SetDataDir(dir)
	}
}

// mobileDownloadDir returns where received files are saved on a phone, and
// how to describe that place to the user.
//
//   - iOS: the app's Documents folder, shown by the Files app under
//     "On My iPhone" (UIFileSharingEnabled in Info.plist).
//   - Android: Download/NitroGo in shared storage, which apps may write to
//     without permissions from Android 11; otherwise the app's own storage.
func mobileDownloadDir() (dir, where string) {
	switch runtime.GOOS {
	case "ios":
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Documents"), "Files › On My iPhone › NitroGo"
	case "android":
		root := os.Getenv("EXTERNAL_STORAGE")
		if root == "" {
			root = "/storage/emulated/0"
		}
		shared := filepath.Join(root, "Download", "NitroGo")
		if canWriteDir(shared) {
			return shared, "Download/NitroGo"
		}
		private := filepath.Join(application.Mobile.StoragePath(), "Received")
		return private, private
	}
	return "", ""
}

// canWriteDir reports whether files can be created in dir, creating it if
// needed.
func canWriteDir(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".nitrogo-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	return os.Remove(name) == nil
}
