//go:build (!windows && !darwin) || ios

package main

import "os/exec"

func showErrorDialog(title, msg string) {
	for _, c := range [][]string{
		{"zenity", "--error", "--title", title, "--text", msg},
		{"kdialog", "--title", title, "--error", msg},
	} {
		if exec.Command(c[0], c[1:]...).Run() == nil {
			return
		}
	}
}
