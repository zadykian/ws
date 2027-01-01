package kind

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource/fetch"
)

// pin is a release's file, pinned by its version and by the SHA-256 of each architecture's file.
type pin struct {
	// Version is the pinned version.
	Version string `toml:"version"`
	// URL is the file's https URL, {version} and {arch} standing for Version and the
	// architecture.
	URL string `toml:"url"`
	// SHA256 is the file's SHA-256 by the machine's architecture, as dpkg names it, or uname -m on
	// macOS. One file that every architecture shares has its sum under "all".
	SHA256 map[string]string `toml:"sha256"`
}

// checkPin refuses a pin that lacks a field, or whose url or sums no download could take.
func (p pin) checkPin() error {
	if p.Version == "" || p.URL == "" || len(p.SHA256) == 0 {
		return errors.New("a pin takes a version, a url and a sha256 for each architecture")
	}
	if err := checkURL(p.URL); err != nil {
		return err
	}
	return checkSums(p.SHA256)
}

// pinned is the pin's file on m. archNames maps the machine's name of an architecture to the
// URL's. One that it lacks stays as the machine names it.
func (p pin) pinned(m effect.Machine, archNames map[string]string) fetch.PinnedFile {
	url := func(version, arch string) string {
		if name, ok := archNames[arch]; ok {
			arch = name
		}
		return strings.NewReplacer("{version}", version, "{arch}", arch).Replace(p.URL)
	}
	return fetch.PinnedFile{M: m, Version: p.Version, URL: url, SHA256: p.SHA256}
}

// checkURL refuses a pin's url that is not https, as the kinds that download share one rule.
func checkURL(url string) error {
	if !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("url %q is no https URL", url)
	}
	return nil
}

// checkSums refuses a pin that is no SHA-256 in lowercase hex, naming its architecture.
func checkSums(sums map[string]string) error {
	for arch, sum := range sums {
		if len(sum) != 64 || strings.Trim(sum, "0123456789abcdef") != "" {
			return errors.New("sha256 of " + arch + " is not 64 lowercase hex digits")
		}
	}
	return nil
}
