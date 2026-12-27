package autoinstall

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"text/template"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/loginkeys"
)

//go:embed answers.yaml.tmpl
var answersText string

var answers = parse()

// sha256Hex is a SHA-256 as sha256sum prints it.
var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// releasesAddress holds no character that the answers' shell script or YAML list would read.
var releasesAddress = regexp.MustCompile(`^https?://[A-Za-z0-9.:/_-]+$`)

// Release is the release that the answers install: its tag, and its install.sh's SHA-256. Releases
// is the address that serves install.sh and what it downloads, empty for GitHub's.
type Release struct{ Tag, InstallSum, Releases string }

// Address is where the answers fetch install.sh from: Releases, or GitHub's.
func (r Release) Address() string { return cmp.Or(r.Releases, check.DefaultReleases) }

// PlainHTTP reports whether Releases is an http:// address, which alone lets the fetch off HTTPS.
func (r Release) PlainHTTP() bool { return strings.HasPrefix(r.Releases, "http://") }

// ReleaseOf returns the release of a ws whose version and stamped sum are given, from releases:
// WS_RELEASES_URL's address, or GitHub's, which it holds as none. A build of no release has no tag
// that a download names, or no sum: ReleaseOf refuses it.
func ReleaseOf(version, sum, releases string) (Release, error) {
	if !check.Release(version) || !sha256Hex.MatchString(sum) {
		return Release{}, fmt.Errorf("this ws is %s, no release's build: the answers install a release, "+
			"so run a ws that install.sh installed", version)
	}
	// The fetch adds its own slash, so one at the address's end goes.
	if releases = strings.TrimRight(releases, "/"); releases == check.DefaultReleases {
		releases = ""
	}
	if releases == "" {
		return Release{Tag: version, InstallSum: sum}, nil
	}
	u, err := url.Parse(releases)
	if err != nil || u.Hostname() == "" || !releasesAddress.MatchString(releases) {
		return Release{}, fmt.Errorf("WS_RELEASES_URL is %q, and the answers take an http or https URL "+
			"with a host, of letters, digits and .:/-_ alone", releases)
	}
	if loopback(u.Hostname()) {
		return Release{}, fmt.Errorf("WS_RELEASES_URL is %q, a loopback address, which the new host reads "+
			"as itself", releases)
	}
	if net.ParseIP(u.Hostname()) == nil && shortAddress.MatchString(u.Hostname()) {
		return Release{}, fmt.Errorf("WS_RELEASES_URL is %q, whose host ends in a number, which the new host "+
			"may read as itself: write an address as four decimal parts with no leading zero", releases)
	}
	return Release{Tag: version, InstallSum: sum, Releases: releases}, nil
}

// shortAddress matches a host whose last label is a number, such as 127.1 or 2130706433. Such a
// host is an address to curl, loopback's among them, and none to net.ParseIP.
var shortAddress = regexp.MustCompile(`(^|\.)(0[xX][0-9a-fA-F]*|[0-9]+)\.?$`)

// loopback reports whether host names the machine that asks: localhost, a name under it, or an
// address of 127.0.0.0/8. So does the address of all zeros, which Linux connects to itself.
func loopback(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsUnspecified()
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

// Answers are the host's own.
type Answers struct {
	// Hostname is the host's name, and PasswordHash root's console password as HashPassword writes it.
	Hostname, PasswordHash string
	// Keys log root in from the first boot. Its setup then writes root's keys from Values, so a list
	// that is not ws's own goes there too, as WS_KEYS.
	Keys loginkeys.List
	// Values is the text of the host's /etc/ws/values.yml.
	Values string
}

// UserData returns the installer's user-data, which NoCloud reads from a volume labelled CIDATA.
func UserData(r Release, a Answers) ([]byte, error) {
	return render("autoinstall", r, a, false)
}

// CloudConfig returns a cloud VM's cloud-config: the installer's user-data at the top, and its late
// commands first in runcmd, as no installer runs there.
func CloudConfig(r Release, a Answers) ([]byte, error) {
	return render("machine", r, a, true)
}

func render(name string, r Release, a Answers, cloud bool) ([]byte, error) {
	r, err := ReleaseOf(r.Tag, r.InstallSum, r.Releases)
	if err != nil {
		return nil, err
	}
	if a.Hostname == "" || a.PasswordHash == "" || len(a.Keys) == 0 || a.Values == "" {
		return nil, errors.New("the answers need the host's name, root's password hash, its keys and its values")
	}
	var b bytes.Buffer
	b.WriteString("#cloud-config\n")
	err = answers.ExecuteTemplate(&b, name, struct {
		Release
		Answers
		Cloud bool
	}{r, a, cloud})
	if err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

// parse reads the template, whose include renders a named template to text, so that indent may
// shift it under a key.
func parse() *template.Template {
	t := template.New("answers")
	return template.Must(t.Funcs(template.FuncMap{
		"quote": quote,
		"indent": func(n int, s string) string {
			lines := strings.Split(s, "\n")
			for i, l := range lines {
				if l != "" {
					lines[i] = strings.Repeat(" ", n) + l
				}
			}
			return strings.Join(lines, "\n")
		},
		"include": func(name string, data any) (string, error) {
			var b strings.Builder
			err := t.ExecuteTemplate(&b, name, data)
			return b.String(), err
		},
	}).Parse(answersText))
}

// quote is s as a JSON string, which YAML reads back as s.
func quote(s string) (string, error) {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(s); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}
