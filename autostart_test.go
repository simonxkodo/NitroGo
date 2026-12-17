package main

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"
)

func TestLaunchAgentArgs(t *testing.T) {
	got := launchAgentArgs("/Applications/NitroGo.app/Contents/MacOS/NitroGo")
	want := []string{"/usr/bin/open", "-g", "-a", "/Applications/NitroGo.app", "--args", "--hidden"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bundle: got %q", got)
	}
	got = launchAgentArgs("/Users/me/go/bin/nitrogo-gui")
	if !reflect.DeepEqual(got, []string{"/Users/me/go/bin/nitrogo-gui", "--hidden"}) {
		t.Fatalf("plain binary: got %q", got)
	}
}

// The plist must stay well-formed even with odd characters in the path.
func TestLaunchAgentPlist(t *testing.T) {
	args := launchAgentArgs("/Users/me/Apps & <Tools>/NitroGo.app/Contents/MacOS/NitroGo")
	p := launchAgentPlist(args)
	d := xml.NewDecoder(strings.NewReader(p))
	d.Strict = true
	var strs []string
	inArray := false
	for {
		tok, err := d.Token()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			t.Fatalf("invalid XML: %v\n%s", err, p)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			if e.Name.Local == "array" {
				inArray = true
			}
		case xml.EndElement:
			if e.Name.Local == "array" {
				inArray = false
			}
		case xml.CharData:
			if inArray && strings.TrimSpace(string(e)) != "" {
				strs = append(strs, string(e))
			}
		}
	}
	if !reflect.DeepEqual(strs, args) {
		t.Fatalf("ProgramArguments = %q, want %q", strs, args)
	}
	for _, s := range []string{"<key>RunAtLoad</key>", "<true/>", launchAgentLabel} {
		if !strings.Contains(p, s) {
			t.Errorf("plist lacks %s", s)
		}
	}
}
