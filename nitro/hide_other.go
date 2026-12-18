//go:build !windows

package nitro

import "os/exec"

func hideWindow(*exec.Cmd) {}
