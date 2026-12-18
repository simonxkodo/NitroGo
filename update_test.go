package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.3.0", "0.2.0", true},
		{"0.10.0", "0.9.9", true}, // numbers, not text
		{"v1.0", "0.9.9", true},
		{"0.2.0", "0.2.0", false},
		{"0.2.0", "0.3.0", false},
		{"0.3.0-beta", "0.2.1", true},
		{"latest", "0.2.0", false},
		{"0.3.0", "dev", false},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
	for v, want := range map[string]bool{"0.2.0": true, "1.0.0": true, "dev": false, "0.0.57": false} {
		if checksUpdates(v) != want {
			t.Errorf("checksUpdates(%q) = %v", v, !want)
		}
	}
}

func TestLatestRelease(t *testing.T) {
	answer, status := `{"tag_name":"0.3.0","draft":false,"prerelease":false,"html_url":"x"}`, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent: GitHub refuses requests without one")
		}
		w.WriteHeader(status)
		w.Write([]byte(answer))
	}))
	defer srv.Close()
	defer func(old string) { latestReleaseAPI = old }(latestReleaseAPI)
	latestReleaseAPI = srv.URL

	if v, err := latestRelease(context.Background()); err != nil || v != "0.3.0" {
		t.Fatalf("got %q, %v", v, err)
	}
	answer = `{"tag_name":"v0.4.0"}`
	if v, _ := latestRelease(context.Background()); v != "0.4.0" {
		t.Errorf("tag with v: got %q", v)
	}
	// A private repository, or no release yet: GitHub answers 404.
	status = 404
	if _, err := latestRelease(context.Background()); err == nil {
		t.Error("404 taken as a release")
	}
}

func TestNotificationTexts(t *testing.T) {
	if got := preview("riga uno\n\n  riga   due", 200); got != "riga uno riga due" {
		t.Errorf("preview: %q", got)
	}
	if got := preview("àèìòù àèìòù", 5); got != "àèìòù…" {
		t.Errorf("preview cut: %q", got)
	}
	four := []string{"/d/a.txt", "/d/b.pdf", "/d/c.jpg", "/d/e.png"}
	if got := fileList(four, 3, "it"); got != "a.txt, b.pdf, c.jpg, e.png" {
		t.Errorf("four files: %q", got)
	}
	if got := fileList(append(four, "/d/f.zip"), 3, "it"); got != "a.txt, b.pdf, c.jpg e altri 2" {
		t.Errorf("five files: %q", got)
	}
}
