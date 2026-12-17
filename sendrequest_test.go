package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestFilesFromArgs(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	os.WriteFile(a, nil, 0o644)
	os.Mkdir(filepath.Join(dir, "Folder"), 0o755)

	got := filesFromArgs([]string{`C:\Program\NitroGo.exe`, "--hidden", a, "Folder", "missing.txt", ""}, dir)
	want := []string{a, filepath.Join(dir, "Folder")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := filesFromArgs([]string{"NitroGo.exe"}, dir); len(got) != 0 {
		t.Fatalf("no files: got %q", got)
	}
	if got := filesFromArgs(nil, dir); len(got) != 0 {
		t.Fatalf("no args: got %q", got)
	}
}

// Windows starts one copy per selected file: pieces arriving close together
// form one request; a later one starts a new request.
func TestQueueSendMerges(t *testing.T) {
	a := &App{}
	a.queueSend([]string{"/x/1"})
	a.queueSend([]string{"/x/2", "/x/1"})
	if got := a.queueSend([]string{"/x/3"}); !reflect.DeepEqual(got, []string{"/x/1", "/x/2", "/x/3"}) {
		t.Fatalf("merged: got %q", got)
	}
	a.pendingAt = time.Now().Add(-sendRequestWindow - time.Second)
	if got := a.queueSend([]string{"/y/1"}); !reflect.DeepEqual(got, []string{"/y/1"}) {
		t.Fatalf("new request: got %q", got)
	}
	// The window may read the request while files are still arriving:
	// later pieces must still join it.
	if got := a.PendingSend(); !reflect.DeepEqual(got, []string{"/y/1"}) {
		t.Fatalf("PendingSend: got %q", got)
	}
	if got := a.queueSend([]string{"/y/2"}); !reflect.DeepEqual(got, []string{"/y/1", "/y/2"}) {
		t.Fatalf("after PendingSend: got %q", got)
	}
}

// Picked files are deleted after sending on phones; nothing outside the
// temporary folders may ever be deleted.
func TestDiscardPickedFiles(t *testing.T) {
	root := t.TempDir()
	// A real user file, in a folder that is not temporary.
	docs := filepath.Join(root, "Documents")
	os.MkdirAll(docs, 0o755)
	keep := filepath.Join(docs, "tesi.pdf")
	os.WriteFile(keep, []byte("x"), 0o644)
	// An Android picker copy.
	pick := filepath.Join(root, "cache", "wails-picker", "123", "foto.jpg")
	os.MkdirAll(filepath.Dir(pick), 0o755)
	os.WriteFile(pick, []byte("x"), 0o644)

	if isTemporaryPath("/storage/emulated/0/Download/NitroGo/tesi.pdf") || isTemporaryPath("/Users/me/Documents/tesi.pdf") {
		t.Fatal("user folders must not count as temporary")
	}
	// t.TempDir() itself lives under /tmp: check the rule on plain strings.
	if !isTemporaryPath("/data/user/0/com.kodobeat.nitrogo/cache/wails-picker/123/foto.jpg") ||
		!isTemporaryPath("/private/var/mobile/Containers/Data/Application/X/tmp/com.kodobeat.nitrogo-Inbox/foto.jpg") {
		t.Fatal("picker copies must count as temporary")
	}
	discardPickedFiles([]string{pick})
	if _, err := os.Stat(pick); err == nil {
		t.Fatal("picker copy not deleted")
	}
	if _, err := os.Stat(filepath.Dir(pick)); err == nil {
		t.Fatal("picker folder not deleted")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("a user file was deleted")
	}
}
