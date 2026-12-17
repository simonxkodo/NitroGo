//go:build !unix && !windows

package main

func setReuseAddr(fd uintptr) error { return nil }
