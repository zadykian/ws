// Command answers writes the installer's answers for two jobs of e2e.yml into DIR.
//
// For install, it writes user-data, an empty meta-data and cloud-config of a made-up release.
// Beside them goes its install.sh, whose SHA-256 they pin and which the job's checks serve by a stub
// curl.
//
//	go run ./e2e/install/answers DIR
//
// For metal, whose host the real installer sets up, it writes user-data and meta-data. They install
// the release TAG, whose install.sh has the SHA-256 SUM, and let in the public key of the file KEY
// alone. root's console password, made here, goes into the file password. Where WS_RELEASES_URL is
// set, to the runner's address, the release comes from there, and from GitHub's with none set.
//
//	go run ./e2e/install/answers DIR TAG SUM KEY
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zadykian/ws/internal/autoinstall"
	"github.com/zadykian/ws/internal/loginkeys"
)

// labTag is the release that the install job's answers install, which its checks name too.
const labTag = "v0.13.0-rc.1"

// served is the made-up install.sh of the release.
const served = ": the install.sh of a release\n"

func main() {
	var files map[string][]byte
	var err error
	switch len(os.Args) {
	case 2:
		files, err = madeUp()
	case 5:
		files, err = metal(os.Getenv("WS_RELEASES_URL"), os.Args[2], os.Args[3], os.Args[4])
	default:
		_, _ = fmt.Fprintln(os.Stderr, "usage: answers DIR [TAG SUM KEY], with TAG from WS_RELEASES_URL, or from GitHub where it is unset")
		os.Exit(2)
	}
	if err == nil {
		err = write(os.Args[1], files)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "answers:", err)
		os.Exit(1)
	}
}

// madeUp gives the answers of the host lab, for the made-up release.
func madeUp() (map[string][]byte, error) {
	sum := sha256.Sum256([]byte(served))
	release := autoinstall.Release{Tag: labTag, InstallSum: hex.EncodeToString(sum[:])}
	answers := autoinstall.Answers{ //nolint:gosec // a made-up hash
		Hostname:     "lab",
		PasswordHash: "$6$saltstring$made-up",
		Keys:         loginkeys.Default(),
		Values:       "WS_SLOT: 2\n",
	}
	user, err := autoinstall.UserData(release, answers)
	if err != nil {
		return nil, err
	}
	cloud, err := autoinstall.CloudConfig(release, answers)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"user-data": user, "meta-data": nil, "cloud-config": cloud, "install.sh": []byte(served),
	}, nil
}

// metal gives the answers of the host metal, for the release tag, its install.sh's sum and the
// public key of the file. The release comes from releases, or from GitHub's where that is empty.
func metal(releases, tag, sum, file string) (map[string][]byte, error) {
	text, err := os.ReadFile(file) //nolint:gosec // the job names the file
	if err != nil {
		return nil, err
	}
	line := strings.TrimSpace(string(text))
	password := rand.Text()
	hash, err := autoinstall.HashPassword([]byte(password))
	if err != nil {
		return nil, err
	}
	// The first setup writes root's keys from the values, so the list goes there too. The switch
	// keeps ws's night upgrade off the job, in the host and in each guest, which takes the host's.
	user, err := autoinstall.UserData(autoinstall.Release{Tag: tag, InstallSum: sum}, autoinstall.Answers{
		Hostname:     "metal",
		PasswordHash: hash,
		Keys:         loginkeys.List{{Name: "ci", Line: line}},
		Values:       "WS_SLOT: 0\nWS_KEYS: [{name: ci, key: " + line + "}]\nWS_NIGHTLY_UPGRADES_ENABLED: false\n",
	})
	if err != nil {
		return nil, err
	}
	if user, err = fromRunner(user, releases, tag); err != nil {
		return nil, err
	}
	if user, err = hubMirror(user); err != nil {
		return nil, err
	}
	return map[string][]byte{"user-data": user, "meta-data": nil, "password": []byte(password)}, nil
}

// runnerAddress is the runner's server as QEMU's guest reaches it, which metal.yml's step writes.
var runnerAddress = regexp.MustCompile(`^http://[0-9.]+:[0-9]+$`)

// fromRunner has the answers install the release from releases, the runner's address over plain
// HTTP, where ws's own name GitHub's. Each text must stand once, so that a change of ws's answers
// fails here. The update after takes no address: install.sh left ws at this tag.
func fromRunner(user []byte, releases, tag string) ([]byte, error) {
	if releases == "" {
		return user, nil
	}
	if !runnerAddress.MatchString(releases) {
		return nil, fmt.Errorf("WS_RELEASES_URL is %q, not the runner's http://ADDRESS:PORT", releases)
	}
	file := "/download/" + tag + "/install.sh\n"
	install := "WS_VERSION=" + tag + ` sh "$dir/install.sh"` + "\n"
	for _, swap := range [][2]string{
		{"curl -fsSL --proto =https --tlsv1.2 -o \"$dir/install.sh\"", "curl -fsSL --proto =http,https --tlsv1.2 -o \"$dir/install.sh\""},
		{" https://github.com/zadykian/ws/releases" + file, " " + releases + file},
		{install, "WS_RELEASES_URL=" + releases + " " + install},
	} {
		if n := bytes.Count(user, []byte(swap[0])); n != 1 {
			return nil, fmt.Errorf("the answers hold %q %d times, not once", swap[0], n)
		}
		user = bytes.Replace(user, []byte(swap[0]), []byte(swap[1]), 1)
	}
	return user, nil
}

// hubHosts has Docker pull Docker Hub's images from Google's mirror first, as e2e/host's runner does
// (.github/workflows/host.md#docker-hubs-limit).
const hubHosts = `server = "https://registry-1.docker.io"

[host."https://mirror.gcr.io"]
  capabilities = ["pull", "referrers"]
`

// hubMirror adds the file of hubHosts to the first boot's files, which ws's answers hold none of.
// The first boot pulls before anyone can log in, so no later step may write it.
func hubMirror(user []byte) ([]byte, error) {
	const list = "\n    write_files:\n"
	head, tail, found := strings.Cut(string(user), list)
	if !found || strings.Contains(tail, list) {
		return nil, fmt.Errorf("the answers hold no single %q", strings.TrimSpace(list))
	}
	content, err := json.Marshal(hubHosts)
	if err != nil {
		return nil, err
	}
	return []byte(head + list + `      - path: /etc/docker/certs.d/docker.io/hosts.toml
        owner: root:root
        permissions: "0644"
        content: ` + string(content) + "\n" + tail), nil
}

// write writes the files into dir, which it makes where none exists.
func write(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // the job names its own directory
		return err
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil { //nolint:gosec // as above
			return err
		}
	}
	return nil
}
