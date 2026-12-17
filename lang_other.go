//go:build !darwin && !windows

package main

func systemLanguage() string { return envLanguage() }
