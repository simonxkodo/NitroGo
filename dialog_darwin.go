//go:build darwin && !ios

package main

import (
	"os/exec"
	"strings"
)

func showErrorDialog(title, msg string) {
	q := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
	_ = exec.Command("osascript", "-e",
		"display alert "+q(title)+" message "+q(msg)+" as critical").Run()
}
