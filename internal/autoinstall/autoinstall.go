// Package autoinstall writes the answers that bring a new host to its first boot with ufw and ws: the
// installer's user-data, or a cloud VM's cloud-config. The Mac writes them for a host, so the package names
// neither side.
package autoinstall

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"text/template"

	"golang.org/x/crypto/bcrypt"

	"github.com/zadykian/ws/engine/core/check"
	"github.com/zadykian/ws/internal/loginkeys"
)

//go:embed answers.yaml.tmpl
var answersText string

var answers = parse()

// sha256Hex is a SHA-256 as sha256sum prints it.
var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Release is the release that the answers install: its tag, and its install.sh's SHA-256.
type Release struct{ Tag, InstallSum string }

// ReleaseOf returns the release of a ws whose version and stamped sum are given. A build of no
// release has no tag that a download names, or no sum: ReleaseOf refuses it.
func ReleaseOf(version, sum string) (Release, error) {
	if !check.Release(version) || !sha256Hex.MatchString(sum) {
		return Release{}, fmt.Errorf("this ws is %s, no release's build: the answers install a release, "+
			"so run a ws that install.sh installed", version)
	}
	return Release{Tag: version, InstallSum: sum}, nil
}

// Answers are the host's own.
type Answers struct {
	// Hostname is the host's name, and PasswordHash the bcrypt hash of root's console password.
	Hostname, PasswordHash string
	// Keys log root in from the first boot. The first setup writes root's keys from Values, so a list
	// that is not ws's own goes there too, as WS_KEYS.
	Keys loginkeys.List
	// Values is the text of the host's /etc/ws/values.yml.
	Values string
}

// bcryptCost makes each guess at the hash about a quarter of a second, and each login too.
const bcryptCost = 12

// HashPassword returns pw's bcrypt hash, which cloud-init gives to chpasswd, so that the console
// takes pw. bcrypt reads 72 bytes at most, so a longer pw is refused.
func HashPassword(pw []byte) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(pw, bcryptCost)
	if err != nil {
		return "", fmt.Errorf("root's password: %w: choose a shorter one", err)
	}
	return string(hash), nil
}

// UserData returns the installer's user-data, which NoCloud reads from a volume labelled CIDATA.
func UserData(r Release, a Answers) ([]byte, error) {
	return render("autoinstall", r, a, false)
}

// CloudConfig returns a cloud VM's cloud-config: the installer's user-data at the top, and its late
// commands in runcmd, as no installer runs there.
func CloudConfig(r Release, a Answers) ([]byte, error) {
	return render("machine", r, a, true)
}

func render(name string, r Release, a Answers, cloud bool) ([]byte, error) {
	if _, err := ReleaseOf(r.Tag, r.InstallSum); err != nil {
		return nil, err
	}
	if a.Hostname == "" || a.PasswordHash == "" || len(a.Keys) == 0 || a.Values == "" {
		return nil, errors.New("the answers need the host's name, root's password hash, its keys and its values")
	}
	var b bytes.Buffer
	b.WriteString("#cloud-config\n")
	err := answers.ExecuteTemplate(&b, name, struct {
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
