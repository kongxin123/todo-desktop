package winui

import (
	"net/url"
	"testing"
)

func TestAboutDialogOffersTheProjectSites(t *testing.T) {
	for _, link := range []struct{ name, url string }{
		{"官网", projectWebsiteURL},
		{"GitHub", projectGitHubURL},
	} {
		parsed, err := url.Parse(link.url)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
			t.Errorf("%s link %q is not an absolute HTTPS URL", link.name, link.url)
		}
	}
	if projectWebsiteURL != "https://todo.52safe.top/" {
		t.Errorf("official site = %q", projectWebsiteURL)
	}
	if projectGitHubURL != "https://github.com/kongxin123/todo-desktop" {
		t.Errorf("GitHub link = %q", projectGitHubURL)
	}
}
