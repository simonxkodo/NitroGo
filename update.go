package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The update check asks GitHub, once at start and then once a day, which
// is the latest release. It sends nothing about the user: a plain GET with
// the app version in the User-Agent. If a newer version exists the window
// shows a small "Update available" label; nothing is downloaded.
const latestReleaseURL = "https://github.com/simonxkodo/NitroGo/releases/latest"

// A variable for the tests.
var latestReleaseAPI = "https://api.github.com/repos/simonxkodo/NitroGo/releases/latest"

// checksUpdates: only for published versions. Test builds of main are
// numbered 0.0.N and local builds "dev": every release would look newer.
func checksUpdates(v string) bool {
	return parseVersion(v) != nil && !strings.HasPrefix(v, "0.0.")
}

// parseVersion reads "1.2.3" or "v1.2.3" (a suffix like "-beta" is
// ignored); nil if it is not a version.
func parseVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return nil
	}
	out := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil
		}
		out[i] = n
	}
	return out
}

// newerVersion reports whether version a is newer than b.
func newerVersion(a, b string) bool {
	va, vb := parseVersion(a), parseVersion(b)
	if va == nil || vb == nil {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

// latestRelease returns the version of the latest published release.
func latestRelease(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseAPI, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "NitroGo/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var rel struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&rel); err != nil {
		return "", err
	}
	if rel.Draft || rel.Prerelease || parseVersion(rel.Tag) == nil {
		return "", fmt.Errorf("no usable release (%q)", rel.Tag)
	}
	return strings.TrimPrefix(rel.Tag, "v"), nil
}

// checkUpdates runs until ctx ends: a first check shortly after start (not
// at once, so as not to slow it down), then one a day, since the app stays
// open in the menu bar / notification area for weeks.
func (a *App) checkUpdates(ctx context.Context) {
	if !checksUpdates(version) {
		return
	}
	wait := 20 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = 24 * time.Hour
		a.mu.Lock()
		off := a.cfg.NoUpdateCheck
		a.mu.Unlock()
		if off {
			continue
		}
		latest, err := latestRelease(ctx)
		if err != nil {
			// No network, GitHub unreachable: try again in an hour, quietly.
			wait = time.Hour
			continue
		}
		if !newerVersion(latest, version) {
			continue
		}
		a.mu.Lock()
		changed := a.update != latest
		a.update = latest
		a.mu.Unlock()
		if changed && a.app != nil {
			a.app.Event.Emit("update", latest)
		}
	}
}

// OpenUpdate opens the page of the latest release in the browser.
func (a *App) OpenUpdate() error {
	return a.app.Browser.OpenURL(latestReleaseURL)
}
