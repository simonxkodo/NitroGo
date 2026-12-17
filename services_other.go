//go:build !darwin

package main

// macOS Services exist only on macOS.
func registerServices(*App) {}
