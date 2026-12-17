//go:build !darwin || ios

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// On Windows (registry Run key) and Linux (XDG autostart) Wails passes the
// arguments, so NitroGo starts hidden at login.
func setAutostart(app *application.App, on bool) error {
	if on {
		return app.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{hiddenFlag}})
	}
	return app.Autostart.Disable()
}
