package nitro

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// safeRelPath turns a relative name received from the network into a path
// that is safe to create under the download directory.
//
//   - It refuses absolute paths, drive letters and ".." components, so a peer
//     cannot write outside the download directory (NitroShare 0.3.x does not
//     check this).
//   - With windowsRules it replaces characters that Windows cannot store
//     (: * ? " < > | and control characters), strips trailing dots and spaces
//     and renames reserved device names (CON, NUL, COM1...). Without this a
//     file named "Notes: draft.txt" sent from a Mac fails on Windows.
func safeRelPath(name string, windowsRules bool) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("invalid item name %q", name)
	}
	if len(name) >= 2 && name[1] == ':' {
		return "", fmt.Errorf("invalid item name %q", name)
	}
	var parts []string
	for _, p := range strings.Split(name, "/") {
		switch p {
		case "", ".":
			continue
		case "..":
			return "", fmt.Errorf("item name %q escapes the download directory", name)
		}
		p = cleanComponent(p, windowsRules)
		if p == "" {
			return "", fmt.Errorf("invalid item name %q", name)
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "", errors.New("empty item name")
	}
	return filepath.Join(parts...), nil
}

var windowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func cleanComponent(p string, windowsRules bool) string {
	var b strings.Builder
	for _, r := range p {
		switch {
		case r < 0x20 || r == 0x7f:
			b.WriteRune('_')
		case windowsRules && strings.ContainsRune(`:*?"<>|`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	s := b.String()
	if windowsRules {
		s = strings.TrimRight(s, ". ")
		base := strings.ToUpper(s)
		if i := strings.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
		if windowsReserved[strings.TrimSpace(base)] {
			s = "_" + s
		}
	}
	if s == "." || s == ".." {
		return ""
	}
	return s
}

// uniquePath returns path if nothing exists there, otherwise
// "name (1).ext", "name (2).ext", ...
func uniquePath(path string) string {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return path
	}
	dir, file := filepath.Split(path)
	ext := filepath.Ext(file)
	stem := strings.TrimSuffix(file, ext)
	for i := 1; ; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}
