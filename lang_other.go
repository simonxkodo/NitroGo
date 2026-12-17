//go:build (!darwin && !windows) || ios

package main

func systemLanguage() string { return envLanguage() }
