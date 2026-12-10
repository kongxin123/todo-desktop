// Package updates compares the running build with the project's public Windows release.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	latestReleaseURL = "https://api.github.com/repos/kongxin123/todo-desktop/releases/latest"
	releasePage      = "https://github.com/kongxin123/todo-desktop/releases/tag/"
	maxReleaseBytes  = 1 << 20
	checkTimeout     = 8 * time.Second
)

var ErrNoWindowsPackage = errors.New("new release has no Windows x64 ZIP")

var releaseClient = &http.Client{
	// Do not follow a moved endpoint or send requests to an unexpected host.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type Result struct {
	Latest     string
	ReleaseURL string // Empty unless a newer release has a Windows x64 ZIP.
}

// Check reads public release metadata. The running version is compared locally
// and is never sent to GitHub. A nil client uses the default release client.
func Check(ctx context.Context, current string, client *http.Client) (Result, error) {
	installed, ok := versionParts(current)
	if !ok {
		return Result{}, errors.New("invalid running version")
	}
	if client == nil {
		client = releaseClient
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseURL, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("release request returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBytes+1))
	if err != nil {
		return Result{}, err
	}
	if len(body) > maxReleaseBytes {
		return Result{}, errors.New("release response is too large")
	}
	var release struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name  string `json:"name"`
			State string `json:"state"`
			Size  int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return Result{}, fmt.Errorf("invalid release response: %w", err)
	}
	latest, ok := versionParts(release.TagName)
	if !ok || release.Draft || release.Prerelease {
		return Result{}, errors.New("no valid stable release version")
	}
	if !newer(latest, installed) {
		return Result{Latest: release.TagName}, nil
	}
	zip := "TaskCalendar-ImGui-" + release.TagName + "-windows-x64.zip"
	for _, asset := range release.Assets {
		if asset.Name == zip && asset.State == "uploaded" && asset.Size > 0 {
			return Result{Latest: release.TagName, ReleaseURL: releasePage + release.TagName}, nil
		}
	}
	return Result{}, ErrNoWindowsPackage
}

func versionParts(tag string) ([3]uint64, bool) {
	var version [3]uint64
	value, ok := strings.CutPrefix(tag, "v")
	if !ok {
		return version, false
	}
	parts := strings.SplitN(value, ".", 4)
	if len(parts) != len(version) {
		return version, false
	}
	for i, part := range parts {
		if len(part) > 1 && part[0] == '0' {
			return version, false
		}
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return version, false
		}
		version[i] = n
	}
	return version, true
}

func newer(latest, installed [3]uint64) bool {
	for i := range latest {
		if latest[i] != installed[i] {
			return latest[i] > installed[i]
		}
	}
	return false
}
