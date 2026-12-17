// Command dnstoken seals the DNS token of the host job's Caddy into FILE, as the runner. The token
// comes in WS_CI_DNS_TOKEN, the secret of the environment dns, which this step alone reads. So no
// later step holds it in the clear. TestCases takes the file after the first setup, which runs
// with no token (.github/workflows/README.md#the-dns-token-of-ci).
//
//	go run ./e2e/host/dnstoken FILE
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if len(os.Args) != 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: dnstoken FILE")
		os.Exit(2)
	}
	token := os.Getenv("WS_CI_DNS_TOKEN")
	if err := os.Unsetenv("WS_CI_DNS_TOKEN"); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "dnstoken:", err)
		os.Exit(1)
	}
	if err := seal(token, os.Args[1]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "dnstoken:", err)
		os.Exit(1)
	}
}

// seal encrypts token by the runner's host key into file. The token reaches systemd-creds on its
// standard input, never in an argument.
func seal(token, file string) error {
	if token == "" {
		return errors.New("the secret WS_CI_DNS_TOKEN is empty")
	}
	cmd := exec.Command( //nolint:gosec // the job names the file
		"sudo", "systemd-creds", "encrypt", "--with-key=host", "--name=ws-dns-token", "-", file)
	cmd.Stdin = strings.NewReader(token)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
