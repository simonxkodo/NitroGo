//go:build !unix && !windows

package nitro

func setReuseAddr(fd uintptr) error { return nil }
