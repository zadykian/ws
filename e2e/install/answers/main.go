// Command answers writes the installer's answers that the install job checks into DIR: user-data,
// an empty meta-data and cloud-config. Beside them goes a made-up install.sh, whose SHA-256 they
// pin and which the job's checks serve by a stub curl.
//
//	go run ./e2e/install/answers DIR
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zadykian/ws/internal/autoinstall"
)

// tag is the release that the answers install, which the job's checks name too.
const tag = "v0.13.0-rc.1"

// served is the made-up install.sh of the release.
const served = ": the install.sh of a release\n"

// fingerprint is a made-up key's, of the form ssh-keygen -l prints.
const fingerprint = "SHA256:" + "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ"

func main() {
	if len(os.Args) != 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: answers DIR")
		os.Exit(2)
	}
	if err := write(os.Args[1]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "answers:", err)
		os.Exit(1)
	}
}

// write writes the answers of the host lab into dir, which it makes where none exists.
func write(dir string) error {
	sum := sha256.Sum256([]byte(served))
	release := autoinstall.Release{Tag: tag, InstallSum: hex.EncodeToString(sum[:])}
	answers := autoinstall.Answers{ //nolint:gosec // a made-up hash
		Hostname:     "lab",
		PasswordHash: "$6$saltstring$made-up",
		Values:       "WS_SECURITY_MAC_KEY_FINGERPRINT: \"" + fingerprint + "\"\nWS_SLOT: 2\n",
	}
	user, err := autoinstall.UserData(release, answers)
	if err != nil {
		return err
	}
	cloud, err := autoinstall.CloudConfig(release, answers)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // the job names its own directory
		return err
	}
	for name, data := range map[string][]byte{
		"user-data": user, "meta-data": nil, "cloud-config": cloud, "install.sh": []byte(served),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil { //nolint:gosec // as above
			return err
		}
	}
	return nil
}
