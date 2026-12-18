//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework UIKit -framework PhotosUI -framework UniformTypeIdentifiers
void nitrogoPickPhotos(void);
*/
import "C"

import (
	"errors"
	"strings"
	"sync"
)

// The iOS photo picker (photos_ios.m). One pick at a time.

var (
	photoPickMu sync.Mutex
	photoPick   chan []string
)

// pickPhotos shows the system photo and video picker and returns temporary
// copies of what the user picked (none if they cancelled).
func pickPhotos() ([]string, error) {
	photoPickMu.Lock()
	if photoPick != nil {
		photoPickMu.Unlock()
		return nil, errors.New("the photo picker is already open")
	}
	ch := make(chan []string, 1)
	photoPick = ch
	photoPickMu.Unlock()

	C.nitrogoPickPhotos()
	return <-ch, nil
}

//export nitrogoPhotosPicked
func nitrogoPhotosPicked(paths *C.char) {
	var files []string
	for _, p := range strings.Split(C.GoString(paths), "\n") {
		if p != "" {
			files = append(files, p)
		}
	}
	photoPickMu.Lock()
	ch := photoPick
	photoPick = nil
	photoPickMu.Unlock()
	if ch != nil {
		ch <- files
	}
}
