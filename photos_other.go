//go:build !ios

package main

import "errors"

// Only iOS needs a separate photo picker: elsewhere the file picker already
// shows photos and videos.
func pickPhotos(convert bool) ([]string, error) {
	return nil, errors.New("the photo picker is only available on iOS")
}
