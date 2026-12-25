package browser

import (
	"strings"
	"testing"
)

func TestNormalizeURLForTabMatch(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain URL unchanged",
			in:   "https://example.com/path/to/page?a=1&b=2",
			want: "https://example.com/path/to/page?a=1&b=2",
		},
		{
			name: "strips trailing empty hash",
			in:   "https://example.com/page#",
			want: "https://example.com/page",
		},
		{
			name: "preserves non-empty hash fragment",
			in:   "https://example.com/page#section-2",
			want: "https://example.com/page#section-2",
		},
		{
			name: "preserves hash fragment ending in hash",
			in:   "https://example.com/page#foo#",
			want: "https://example.com/page#foo#",
		},
		{
			name: "adds root slash for bare origin",
			in:   "https://example.com",
			want: "https://example.com/",
		},
		{
			name: "bare origin with trailing empty hash",
			in:   "https://example.com#",
			want: "https://example.com/",
		},
		{
			name: "bare origin with query",
			in:   "https://example.com?foo=bar",
			want: "https://example.com/?foo=bar",
		},
		{
			name: "bare origin with fragment",
			in:   "https://example.com#top",
			want: "https://example.com/#top",
		},
		{
			name: "preserves path trailing slash",
			in:   "https://example.com/dir/",
			want: "https://example.com/dir/",
		},
		{
			name: "trims surrounding whitespace",
			in:   "  https://example.com/page#  ",
			want: "https://example.com/page",
		},
		{
			name: "non-http scheme strips trailing empty hash",
			in:   "file:///tmp/index.html#",
			want: "file:///tmp/index.html",
		},
		{
			name: "empty string",
			in:   "   ",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeURLForTabMatch(tc.in)
			if got != tc.want {
				t.Errorf("normalizeURLForTabMatch(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestFindBrowserInfo(t *testing.T) {
	tests := []struct {
		name     string
		cfg      BrowserConfig
		wantName string
		wantType string
		wantNil  bool
	}{
		{
			name:     "match by app name",
			cfg:      BrowserConfig{Name: "Google Chrome", AppType: "appName"},
			wantName: "Google Chrome",
			wantType: "Chromium",
		},
		{
			name:     "match by bundle ID",
			cfg:      BrowserConfig{Name: "com.google.Chrome", AppType: "bundleId"},
			wantName: "Google Chrome",
			wantType: "Chromium",
		},
		{
			name:     "match by app path",
			cfg:      BrowserConfig{Name: "/Applications/Google Chrome.app", AppType: "path"},
			wantName: "Google Chrome",
			wantType: "Chromium",
		},
		{
			name:     "match Safari",
			cfg:      BrowserConfig{Name: "Safari", AppType: "appName"},
			wantName: "Safari",
			wantType: "Safari",
		},
		{
			name:    "unknown browser",
			cfg:     BrowserConfig{Name: "NonExistentBrowser", AppType: "appName"},
			wantNil: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := findBrowserInfo(tc.cfg)
			if tc.wantNil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("expected browserInfo, got nil")
			}
			if got.AppName != tc.wantName || got.Type != tc.wantType {
				t.Errorf("got (%q, %q), want (%q, %q)", got.AppName, got.Type, tc.wantName, tc.wantType)
			}
		})
	}
}

func TestBuildChromiumFocusTabScript(t *testing.T) {
	script, ok := buildChromiumFocusTabScript("Google Chrome")
	if !ok {
		t.Fatal("expected valid script for Google Chrome")
	}
	if !strings.Contains(script, `if application "Google Chrome" is not running`) {
		t.Error("expected running check in script")
	}
	if !strings.Contains(script, `tell application "Google Chrome"`) {
		t.Error("expected tell block in script")
	}
	if !strings.Contains(script, "set targetURL to item 1 of argv") {
		t.Error("expected argv URL handling in script")
	}

	for _, bad := range []string{"", `Chrome"`, "Chrome\nEvil", `Chrome\Evil`} {
		if _, ok := buildChromiumFocusTabScript(bad); ok {
			t.Errorf("expected buildChromiumFocusTabScript(%q) to reject unsafe name", bad)
		}
	}
}
