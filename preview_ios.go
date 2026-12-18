//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework UIKit -framework QuickLook
#include <stdlib.h>
void nitrogoPreview(char *paths, int start);
*/
import "C"

import (
	"strings"
	"unsafe"
)

const canPreview = true

// previewFiles opens the system preview (Quick Look) on the files.
func previewFiles(paths []string) error {
	cs := C.CString(strings.Join(paths, "\n"))
	defer C.free(unsafe.Pointer(cs))
	C.nitrogoPreview(cs, 0)
	return nil
}
