//go:build darwin && !ios

package main

import "os/exec"

// systemLanguage returns the first language in System Settings → General →
// Language & Region. Apps opened from Finder get no LANG variable.
func systemLanguage() string {
	if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
		if l := parseAppleLanguages(string(out)); l != "" {
			return l
		}
	}
	return envLanguage()
}
