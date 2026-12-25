package browser

import (
	"context"
	"encoding/json"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const tabReuseTimeout = 2 * time.Second

// normalizeURLForTabMatch applies minimal, safe-by-default URL normalization
// for exact tab matching without stripping query params or non-empty fragments:
//   - trims surrounding whitespace
//   - strips a trailing empty fragment ("#") while preserving non-empty fragments
//   - ensures bare http/https origins have a trailing "/" (matching Chrome's tab URLs)
func normalizeURLForTabMatch(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return ""
	}

	if idx := strings.IndexByte(u, '#'); idx != -1 && idx == len(u)-1 {
		u = u[:idx]
	}

	// Ensure bare http(s) origins (e.g. "https://example.com" or "https://example.com?a=1")
	// include the root "/" so they match Chrome's canonical tab URL.
	for _, prefix := range []string{"https://", "http://"} {
		if strings.HasPrefix(u, prefix) {
			rest := u[len(prefix):]
			slashIdx := strings.IndexByte(rest, '/')
			queryIdx := strings.IndexByte(rest, '?')
			fragIdx := strings.IndexByte(rest, '#')

			// Find earliest delimiter after host[:port]
			delim := len(rest)
			if queryIdx != -1 && queryIdx < delim {
				delim = queryIdx
			}
			if fragIdx != -1 && fragIdx < delim {
				delim = fragIdx
			}

			if slashIdx == -1 || slashIdx > delim {
				u = prefix + rest[:delim] + "/" + rest[delim:]
			}
			break
		}
	}

	return u
}

func findBrowserInfo(config BrowserConfig) *browserInfo {
	var browsers []browserInfo
	if err := json.Unmarshal(browsersJsonData, &browsers); err != nil {
		slog.Info("Error parsing browsers.json", "error", err)
		return nil
	}

	var pathBaseName string
	if config.AppType == "path" {
		pathBaseName = strings.TrimSuffix(filepath.Base(config.Name), ".app")
	}

	for i := range browsers {
		b := &browsers[i]
		if b.ID == config.Name || b.AppName == config.Name || (pathBaseName != "" && b.AppName == pathBaseName) {
			return b
		}
	}
	return nil
}

func buildChromiumFocusTabScript(appName string) (string, bool) {
	if appName == "" || strings.ContainsAny(appName, "\"\r\n\\") {
		return "", false
	}

	script := `on normalizeURL(u)
	if u is missing value then return ""
	set s to u as text
	if s ends with "#" then
		set AppleScript's text item delimiters to "#"
		set parts to text items of s
		set AppleScript's text item delimiters to ""
		if (count of parts) is 2 then
			return item 1 of parts
		end if
	end if
	return s
end normalizeURL

on run argv
	set targetURL to item 1 of argv
	set shouldActivate to (item 2 of argv) is "true"

	if application "` + appName + `" is not running then
		return "NOT_RUNNING"
	end if

	tell application "` + appName + `"
		repeat with w in windows
			set tabURLs to URL of every tab of w
			repeat with tabIdx from 1 to count of tabURLs
				if my normalizeURL(item tabIdx of tabURLs) is targetURL then
					set active tab index of w to tabIdx
					if shouldActivate then
						try
							if minimized of w then set minimized of w to false
						end try
					end if
					set index of w to 1
					if shouldActivate then
						activate
					end if
					return "FOUND"
				end if
			end repeat
		end repeat
	end tell

	return "NOT_FOUND"
end run`

	return script, true
}

// tryFocusExistingTab looks for an already-open tab matching config.URL in a
// running Chromium browser and focuses it. Returns true if an existing tab was
// focused; otherwise returns false so LaunchBrowser falls back to opening a new tab.
func tryFocusExistingTab(config BrowserConfig, openInBackground bool) bool {
	matchedBrowser := findBrowserInfo(config)
	if matchedBrowser == nil {
		slog.Debug("Skipping existing tab check: browser not found in browsers.json", "name", config.Name, "appType", config.AppType)
		return false
	}

	if matchedBrowser.Type != "Chromium" {
		slog.Debug("Skipping existing tab check: unsupported browser type", "name", matchedBrowser.AppName, "type", matchedBrowser.Type)
		return false
	}

	script, ok := buildChromiumFocusTabScript(matchedBrowser.AppName)
	if !ok {
		slog.Warn("Skipping existing tab check: unsafe browser app name", "appName", matchedBrowser.AppName)
		return false
	}

	normalizedURL := normalizeURLForTabMatch(config.URL)
	if normalizedURL == "" {
		return false
	}

	shouldActivate := "true"
	if openInBackground {
		shouldActivate = "false"
	}

	ctx, cancel := context.WithTimeout(context.Background(), tabReuseTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "osascript", "-e", script, "--", normalizedURL, shouldActivate)
	output, err := cmd.CombinedOutput()
	if err != nil {
		slog.Warn("Existing tab check failed, falling back to normal launch",
			"browser", matchedBrowser.AppName,
			"error", err,
			"output", strings.TrimSpace(string(output)),
		)
		return false
	}

	result := strings.TrimSpace(string(output))
	slog.Debug("Existing tab check completed", "browser", matchedBrowser.AppName, "result", result, "url", normalizedURL)

	if result == "FOUND" {
		slog.Info("Focused existing browser tab", "browser", matchedBrowser.AppName, "url", normalizedURL)
		return true
	}

	return false
}
