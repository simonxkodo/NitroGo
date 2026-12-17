package main

import (
	"os"
	"strings"
)

// supportedLanguages are the languages of the user interface; the first one
// is the fallback.
var supportedLanguages = []string{"en", "it", "es", "pt"}

// resolveLanguage picks the UI language: the one chosen in the settings, or
// else the system language if supported, or else English.
func resolveLanguage(setting string) string {
	if isSupported(setting) {
		return setting
	}
	sys := systemLanguageHint
	if sys == "" {
		sys = systemLanguage()
	}
	if l := normalizeLanguage(sys); l != "" {
		return l
	}
	return supportedLanguages[0]
}

// systemLanguageHint is the system language as reported by the web view. It
// is used on phones, where the Go side has no way to ask the system.
var systemLanguageHint string

func isSupported(l string) bool {
	for _, s := range supportedLanguages {
		if s == l {
			return true
		}
	}
	return false
}

// normalizeLanguage turns "it-IT", "it_IT.UTF-8" or "it" into "it", and
// returns "" for unsupported languages.
func normalizeLanguage(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_.@"); i >= 0 {
		tag = tag[:i]
	}
	if isSupported(tag) {
		return tag
	}
	return ""
}

// parseAppleLanguages reads the output of "defaults read -g AppleLanguages",
// a property list such as ( "it-IT", "en-IT" ), and returns the first entry.
func parseAppleLanguages(out string) string {
	for _, f := range strings.FieldsFunc(out, func(r rune) bool {
		return r == '(' || r == ')' || r == ',' || r == '\n' || r == ' ' || r == '\t'
	}) {
		if f = strings.Trim(f, `"`); f != "" {
			return f
		}
	}
	return ""
}

// envLanguage reads the POSIX locale variables, in order of precedence.
func envLanguage() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := os.Getenv(v); l != "" && l != "C" && l != "POSIX" {
			return l
		}
	}
	return ""
}
