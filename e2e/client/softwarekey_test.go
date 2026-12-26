package client

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/zadykian/ws/internal/e2e"
)

// softwareKey makes an Ed25519 key with no passphrase in gpg's agent, as the runner has no card, and
// returns its public key's type and base64. gpg is the image's own, before the first setup. The key
// is a file below ~/.gnupg, so the agent of setup's gnupg serves it to ssh too.
func softwareKey(ctx context.Context) (string, error) {
	const bin, user = "/opt/homebrew/bin/", "ws client job"
	if _, err := os.Stat(bin + "gpg"); err != nil {
		if err := shown(ctx, "brew", "install", "gnupg").Exits(0); err != nil {
			return "", err
		}
	}
	made := e2e.Run(ctx, bin+"gpg", "--batch", "--passphrase", "", "--quick-gen-key", user, "ed25519", "auth", "never")
	if err := made.Exits(0); err != nil {
		return "", err
	}
	listed := e2e.Run(ctx, bin+"gpg", "--batch", "--with-colons", "--with-keygrip", "--list-secret-keys", user)
	if err := listed.Exits(0); err != nil {
		return "", err
	}
	// gpg prints a key's grip as the tenth field of a line of its own.
	_, after, found := strings.Cut(listed.Stdout, "\ngrp:::::::::")
	grip, _, ended := strings.Cut(after, ":")
	if !found || !ended {
		return "", fmt.Errorf("gpg lists no keygrip of %s: %s", user, listed.Text())
	}
	exported := e2e.Run(ctx, bin+"gpg", "--batch", "--export-ssh-key", user)
	if err := exported.Exits(0); err != nil {
		return "", err
	}
	fields := strings.Fields(exported.Stdout)
	if len(fields) < 2 {
		return "", fmt.Errorf("gpg exports no ssh key of %s: %s", user, exported.Text())
	}
	for _, args := range [][]string{
		{bin + "gpg-connect-agent", "KEYATTR " + grip + " Use-for-ssh: true", "/bye"},
		// The image's agent ends before its gnupg goes, so that setup starts its own.
		{bin + "gpgconf", "--kill", "all"},
	} {
		if err := e2e.Run(ctx, args...).Exits(0); err != nil {
			return "", err
		}
	}
	return fields[0] + " " + fields[1], nil
}
