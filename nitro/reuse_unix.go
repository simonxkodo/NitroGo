//go:build unix

package nitro

import "syscall"

// Like Qt's QUdpSocket::ShareAddress: lets nitrogo and NitroShare listen for
// broadcasts on the same port on one machine.
func setReuseAddr(fd uintptr) error {
	return syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
}
