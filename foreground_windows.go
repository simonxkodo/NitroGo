package main

import "syscall"

// allowForeground lets any process bring its window to the front once.
//
// Windows only lets the foreground process (or one it just started) do that;
// others get a flashing taskbar button instead. When the user picks "Send
// with NitroGo" with NitroGo already running, Explorer starts a second copy,
// which passes the files to the running one and quits: the running one is in
// the background and could not come to the front. The second copy, started
// by the user's click, has the right and hands it on before quitting.
func allowForeground() {
	const asfwAny = 0xFFFFFFFF // ASFW_ANY: any process
	proc := syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow")
	_, _, _ = proc.Call(uintptr(asfwAny))
}
