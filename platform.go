package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"nitrogo/nitro"
)

// The same code runs on computers and, through Wails' mobile support, on
// phones. Phones differ in a few ways handled here: no per-user settings
// folder, fixed places where received files can go, no tray, no start at
// login, no second windows.

// androidAppID is the applicationId in build/android/app/build.gradle.
const androidAppID = "com.kodobeat.nitrogo"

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
		// Android 10 and older: Download needs a permission the app does
		// not ask for. The app's own folder in shared storage needs none
		// and file managers can open it.
		own := filepath.Join(root, "Android", "data", androidAppID, "files", "NitroGo")
		if canWriteDir(own) {
			return own, "Android/data/" + androidAppID + "/files/NitroGo"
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

// discardPickedFiles deletes the temporary copies made by a phone's file
// picker (Android: <cache>/wails-picker/<n>/<name>; iOS: the app's tmp
// Inbox). Only paths inside the system's temporary or cache folders are
// touched, so a file the user owns can never be deleted by mistake.
func discardPickedFiles(paths []string) {
	for _, p := range paths {
		if !isTemporaryPath(p) {
			continue
		}
		_ = os.RemoveAll(p)
		// Each pick has its own folder: <cache>/wails-picker/<n> on Android,
		// <tmp>/nitrogo-photos/<id> for the iOS photo picker.
		dir := filepath.Dir(p)
		if parent := filepath.Base(filepath.Dir(dir)); parent == "wails-picker" || parent == "nitrogo-photos" {
			_ = os.Remove(dir) // only succeeds once it is empty
		}
	}
}

func isTemporaryPath(p string) bool {
	p = filepath.ToSlash(filepath.Clean(p))
	for _, marker := range []string{"/wails-picker/", "/nitrogo-photos/", "/tmp/", "/cache/", "/Caches/", "-Inbox/"} {
		if strings.Contains(p, marker) {
			return true
		}
	}
	return false
}
