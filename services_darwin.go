//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
void nitrogoRegisterServices(void);
*/
import "C"

import "strings"

// Finder "Services > Send with NitroGo" (declared as NSServices in
// build/darwin/Info.plist). The Objective-C side is in services_darwin.m.

var servicesApp *App

func registerServices(a *App) {
	servicesApp = a
	C.nitrogoRegisterServices()
}

//export nitrogoServiceFiles
func nitrogoServiceFiles(paths *C.char) {
	if servicesApp == nil {
		return
	}
	var files []string
	for _, p := range strings.Split(C.GoString(paths), "\n") {
		if p != "" {
			files = append(files, p)
		}
	}
	// Return to the Services caller at once; the window opens afterwards.
	go servicesApp.requestSend(files)
}
