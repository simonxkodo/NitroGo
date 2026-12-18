package nitro

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Config is shared by the command-line and the graphical app.
type Config struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	DownloadDir string `json:"download_dir,omitempty"`
	AutoAccept  bool   `json:"auto_accept,omitempty"`
	// ConvertPhotos (iOS): send photos and videos picked from the photo
	// library as JPEG and H.264 instead of the originals (HEIC, HEVC).
	ConvertPhotos bool `json:"convert_photos,omitempty"`
	// AutoCopyText: put received texts on the clipboard.
	AutoCopyText bool `json:"auto_copy_text,omitempty"`
	// NoUpdateCheck: do not ask GitHub whether a newer version exists.
	NoUpdateCheck bool `json:"no_update_check,omitempty"`
	// NoNotifications: no system notification when something arrives.
	NoNotifications bool     `json:"no_notifications,omitempty"`
	ManualPeers     []string `json:"manual_peers,omitempty"` // "ip" or "ip:port"
	Language        string   `json:"language,omitempty"`     // "" = system language
	Autostart       *bool    `json:"autostart,omitempty"`    // nil until first run of the app
}

var configMu sync.Mutex

// dataDir, when set, replaces the per-user settings folder. Phones have no
// such folder: the app passes its private storage directory.
var dataDir string

// SetDataDir makes the settings live in dir. Call it before LoadConfig.
func SetDataDir(dir string) { dataDir = dir }

// DataDir is the folder holding the settings (and the app's log).
func DataDir() (string, error) {
	if dataDir != "" {
		return dataDir, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "nitrogo"), nil
}

func ConfigPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// defaultDeviceName is the host name, or the kind of device where the
// system does not give a useful one (phones report "localhost").
func defaultDeviceName() string {
	name, _ := os.Hostname()
	if name != "" && name != "localhost" {
		return name
	}
	switch runtime.GOOS {
	case "android":
		return "Android"
	case "ios":
		return "iPhone"
	}
	return "NitroGo"
}

// DefaultDownloadDir is where received files go on a new install:
// ~/Downloads/NitroGo.
func DefaultDownloadDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads", "NitroGo")
}

// legacyDownloadDir is the default of NitroGo 0.1 (~/Downloads/NitroShare,
// as in NitroShare). Installs that already had settings keep it.
func legacyDownloadDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads", "NitroShare")
}

// LoadConfig reads the configuration, filling in and saving defaults (a new
// device id, the host name) on first run.
func LoadConfig() (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()
	var c Config
	path, err := ConfigPath()
	if err != nil {
		return c, err
	}
	changed := false
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &c); err != nil {
			// A damaged settings file must not stop the app: keep a copy
			// for inspection and start again from the defaults.
			_ = os.Rename(path, path+".damaged")
			c = Config{}
			changed = true
		}
	}
	existing := c.UUID != "" // settings from an earlier run
	if c.UUID == "" {
		c.UUID = newUUID()
		changed = true
	}
	if c.Name == "" {
		c.Name = defaultDeviceName()
		changed = true
	}
	if c.DownloadDir == "" {
		// Saved, so that a later change of the default never moves where
		// an install puts files. Earlier installs that did not save it
		// keep the folder they have been using.
		if existing {
			c.DownloadDir = legacyDownloadDir()
		} else {
			c.DownloadDir = DefaultDownloadDir()
		}
		changed = true
	}
	if changed {
		if err := saveLocked(path, c); err != nil {
			return c, err
		}
	}
	return c, nil
}

func SaveConfig(c Config) error {
	configMu.Lock()
	defer configMu.Unlock()
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	return saveLocked(path, c)
}

func saveLocked(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("{%x-%x-%x-%x-%x}", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// HumanBytes formats a size as "1.5 MiB".
func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
