package main

import "testing"

func TestNormalizeLanguage(t *testing.T) {
	cases := map[string]string{
		"it-IT": "it", "it_IT.UTF-8": "it", "IT": "it", "en-US": "en", "en": "en",
		"de-DE": "", "": "", "C": "", "it@euro": "it",
		"es-ES": "es", "es-419": "es", "pt-BR": "pt", "pt_PT.UTF-8": "pt",
	}
	for in, want := range cases {
		if got := normalizeLanguage(in); got != want {
			t.Errorf("normalizeLanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseAppleLanguages(t *testing.T) {
	out := "(\n    \"it-IT\",\n    \"en-IT\"\n)\n"
	if got := parseAppleLanguages(out); got != "it-IT" {
		t.Fatalf("got %q", got)
	}
	if got := parseAppleLanguages("(\n    en\n)\n"); got != "en" {
		t.Fatalf("unquoted: got %q", got)
	}
	if got := parseAppleLanguages(""); got != "" {
		t.Fatalf("empty: got %q", got)
	}
}

func TestResolveLanguage(t *testing.T) {
	if got := resolveLanguage("it"); got != "it" {
		t.Fatalf("explicit setting: got %q", got)
	}
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "de_DE.UTF-8")
	if got := resolveLanguage(""); got != "en" {
		t.Fatalf("unsupported system language should fall back to English, got %q", got)
	}
	t.Setenv("LANG", "it_IT.UTF-8")
	if got := resolveLanguage(""); got != "it" {
		t.Fatalf("Italian system: got %q", got)
	}
}

func TestMessagesComplete(t *testing.T) {
	for key := range messages["en"] {
		for _, l := range supportedLanguages {
			if messages[l][key] == "" {
				t.Errorf("message %q missing in %q", key, l)
			}
		}
	}
	for _, l := range supportedLanguages {
		for key := range messages[l] {
			if messages["en"][key] == "" {
				t.Errorf("message %q in %q is not in English", key, l)
			}
		}
	}
}
