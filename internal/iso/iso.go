// Package iso pins Ubuntu Server's ISO, which installs a bare-metal server.
package iso

import (
	_ "embed"
	"strings"
)

// pin is the ISO's line of the release's SHA256SUMS, as sha256sum writes one.
//
//go:embed ubuntu.sha256
var pin string

// release is the directory that Ubuntu keeps the point release in.
const release = "26.04"

// Image is a pinned ISO: the name of its file, and its SHA-256 in hex.
type Image struct{ Name, SHA256 string }

// Pinned returns the ISO that ws pins.
func Pinned() Image {
	sum, name, _ := strings.Cut(strings.TrimSpace(pin), "  ")
	return Image{Name: name, SHA256: sum}
}

// URL is where Ubuntu serves the ISO until the next point release comes out.
func (i Image) URL() string { return "https://releases.ubuntu.com/" + release + "/" + i.Name }

// OldURL is where Ubuntu serves the ISO from then on.
func (i Image) OldURL() string {
	return "https://old-releases.ubuntu.com/releases/" + release + "/" + i.Name
}
