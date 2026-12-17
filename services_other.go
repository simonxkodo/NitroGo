//go:build !darwin || ios

package main

// macOS Services exist only on macOS.
func registerServices(*App) {}
