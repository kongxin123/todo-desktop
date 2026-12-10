package updates_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"todo-desktop/internal/updates"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func releaseClient(t *testing.T, status int, body string) *http.Client {
	t.Helper()
	return &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		const endpoint = "https://api.github.com/repos/kongxin123/todo-desktop/releases/latest"
		if req.Method != http.MethodGet || req.URL.String() != endpoint || req.Body != nil ||
			req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("update check must only request public release metadata")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
}

func TestCheckComparesStableVersions(t *testing.T) {
	for _, tc := range []struct {
		name, current, latest, page string
	}{
		{"new minor", "v0.9.9", "v0.10.0", "https://github.com/kongxin123/todo-desktop/releases/tag/v0.10.0"},
		{"new patch", "v0.9.1", "v0.9.10", "https://github.com/kongxin123/todo-desktop/releases/tag/v0.9.10"},
		{"already current", "v0.9.0", "v0.9.0", ""},
		{"do not downgrade", "v1.0.0", "v0.10.0", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":"TaskCalendar-ImGui-%s-windows-x64.zip","state":"uploaded","size":42}]}`, tc.latest, tc.latest)
			got, err := updates.Check(t.Context(), tc.current, releaseClient(t, http.StatusOK, body))
			if err != nil || got != (updates.Result{Latest: tc.latest, ReleaseURL: tc.page}) {
				t.Fatalf("Check(%q) = %+v, %v; want latest %s, release page %q", tc.current, got, err, tc.latest, tc.page)
			}
		})
	}
}

func TestCheckDoesNotOfferInvalidReleases(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"limited", http.StatusTooManyRequests, `{}`},
		{"invalid JSON", http.StatusOK, `{"tag_name":`},
		{"invalid tag", http.StatusOK, `{"tag_name":"v999.1.2/../../other"}`},
		{"prerelease", http.StatusOK, `{"tag_name":"v1.0.0","prerelease":true}`},
		{"draft", http.StatusOK, `{"tag_name":"v1.0.0","draft":true}`},
		{"no Windows package", http.StatusOK, `{"tag_name":"v1.0.0","assets":[{"name":"other.zip","state":"uploaded","size":42}]}`},
		{"empty Windows package", http.StatusOK, `{"tag_name":"v1.0.0","assets":[{"name":"TaskCalendar-ImGui-v1.0.0-windows-x64.zip","state":"uploaded","size":0}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := updates.Check(t.Context(), "v0.9.0", releaseClient(t, tc.status, tc.body))
			if err == nil || r.ReleaseURL != "" {
				t.Fatalf("Check = %+v, %v; want a failed check and no download page", r, err)
			}
		})
	}
}

func TestCheckRejectsInvalidCurrentVersionWithoutNetwork(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid current version should not make a request")
		return nil, context.Canceled
	})}
	if _, err := updates.Check(t.Context(), "v0.09.0", client); err == nil {
		t.Fatal("expected a version error")
	}
}
