package updater

import (
	"context"
	"drydock/internal/domain"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Version is the current Drydock version (can be overridden via -ldflags).
var Version = "1.4.0"

// DefaultAPIURL is the GitHub Releases API endpoint for Drydock.
const DefaultAPIURL = "https://api.github.com/repos/gpereira12/drydock/releases/latest"

// Check queries the GitHub Releases API and compares SemVer against currentVersion.
// On network errors or rate-limiting, it fails silently with Available: false.
func Check(ctx context.Context, apiURL, currentVersion string) domain.UpdateInfo {
	if apiURL == "" {
		apiURL = DefaultAPIURL
	}
	if currentVersion == "" {
		currentVersion = Version
	}

	info := domain.UpdateInfo{
		CurrentVersion: strings.TrimPrefix(currentVersion, "v"),
	}

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return info
	}
	req.Header.Set("User-Agent", "Drydock/"+info.CurrentVersion)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return info
	}
	defer func() { _ = resp.Body.Close() }()

	var release struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return info
	}

	latest := strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
	info.LatestVersion = latest
	info.ReleaseURL = release.HTMLURL
	info.Notes = release.Body
	info.Available = IsNewer(info.CurrentVersion, latest)
	return info
}

// IsNewer reports whether latest is strictly greater than current using major.minor.patch SemVer.
func IsNewer(current, latest string) bool {
	c := parseSemVer(current)
	l := parseSemVer(latest)
	for i := 0; i < 3; i++ {
		if l[i] > c[i] {
			return true
		}
		if l[i] < c[i] {
			return false
		}
	}
	return false
}

func parseSemVer(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil && n > 0 {
			out[i] = n
		}
	}
	return out
}
