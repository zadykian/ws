package iso

import (
	"regexp"
	"strings"
	"testing"
)

// TestPinnedReadsThePin holds the pin to the form that sha256sum -c reads, and its name to the
// release whose directory the URLs name.
func TestPinnedReadsThePin(t *testing.T) {
	t.Parallel()
	got := Pinned()
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(got.SHA256) {
		t.Errorf("SHA-256 = %q, want 64 hex digits", got.SHA256)
	}
	if !regexp.MustCompile(`^ubuntu-` + regexp.QuoteMeta(release) + `(\.[0-9]+)?-live-server-amd64\.iso$`).MatchString(got.Name) {
		t.Errorf("name = %q, want an ISO of Ubuntu Server %s", got.Name, release)
	}
	if want := got.SHA256 + "  " + got.Name + "\n"; pin != want {
		t.Errorf("the pin = %q, want one line, %q", pin, want)
	}
	for _, url := range []string{got.URL(), got.OldURL()} {
		if !strings.HasPrefix(url, "https://") || !strings.HasSuffix(url, "/"+release+"/"+got.Name) {
			t.Errorf("URL %q does not end in the release's directory and the ISO", url)
		}
	}
}
