package main

import (
	"html"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// hiddenFlag is passed when NitroGo is started at login: it then starts in
// the menu bar / notification area without opening its window.
const hiddenFlag = "--hidden"

func startedHidden() bool { return slices.Contains(os.Args[1:], hiddenFlag) }

// launchAgentLabel names the macOS LaunchAgent; it matches the bundle id.
const launchAgentLabel = "io.github.simonxkodo.nitrogo"

// launchAgentArgs is the command a macOS LaunchAgent runs at login. Inside a
// .app bundle it goes through "open", so that macOS launches the app as an
// app (Dock, permissions) and in the background (-g).
func launchAgentArgs(exe string) []string {
	if i := strings.Index(exe, ".app/Contents/MacOS/"); i >= 0 {
		return []string{"/usr/bin/open", "-g", "-a", exe[:i+len(".app")], "--args", hiddenFlag}
	}
	return []string{exe, hiddenFlag}
}

func launchAgentPlist(args []string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>` + launchAgentLabel + `</string>
    <key>ProgramArguments</key>
    <array>
`)
	for _, a := range args {
		b.WriteString("        <string>" + html.EscapeString(a) + "</string>\n")
	}
	b.WriteString(`    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>ProcessType</key>
    <string>Interactive</string>
</dict>
</plist>
`)
	return b.String()
}

func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}
