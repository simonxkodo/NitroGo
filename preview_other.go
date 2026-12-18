//go:build !ios

package main

import "errors"

// Only iOS previews received files inside the app: computers open the
// folder in their file manager.
const canPreview = false

func previewFiles([]string) error { return errors.New("no preview on this system") }
