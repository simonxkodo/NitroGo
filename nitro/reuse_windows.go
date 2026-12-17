//go:build windows

package nitro

import "syscall"

// Like Qt's QUdpSocket::ShareAddress: lets nitrogo and NitroShare listen for
// broadcasts on the same port on one machine.
func setReuseAddr(fd uintptr) error {
	return syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
}
