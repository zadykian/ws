package host

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's checks 13 and 14. With no TPM, the host's key seals each key and secret. The
// provider's agent swaps to no file, where a sealed value could land in the clear.

// sealKinds names the key of a systemd-creds header by the ID that starts it, as systemd's source
// defines each. The runner has no TPM, so its seals are host's.
var sealKinds = map[string]string{
	"5a1c6a86df9d4096b1d5a65e0862f19a": "host",
	"93a894094874449090caf2fc93cab553": "host+tpm2",
	"af4950a849134eb1a73846304ff30c05": "host+tpm2",
	"1414258818a240cd900bce862db5c7b9": "host+tpm2",
	"afbfeaaceb6a4a3795419d135c47f37b": "host+tpm2",
}

// sealedByHost is a case whose credential, a file of systemd-creds in Base64, the host's key
// sealed.
func sealedByHost(file string) func(context.Context) error {
	return func(context.Context) error {
		data, err := os.ReadFile(file) //nolint:gosec // a sealed credential, read for its header alone
		if err != nil {
			return err
		}
		header := make([]byte, base64.StdEncoding.DecodedLen(len(data)))
		n, _ := base64.StdEncoding.Decode(header, data)
		id := hex.EncodeToString(header[:min(n, 16)])
		got, known := sealKinds[id]
		if !known {
			got = "the header " + id
		}
		if got != "host" {
			return fmt.Errorf("%s is sealed by %s, not host", file, got)
		}
		return nil
	}
}

// keySeals checks that the host's key sealed the host's deploy key and each guest's signing key,
// and that the deploy key is P-256.
func keySeals(t *testing.T) {
	t.Helper()
	e2e.Check(t, "13 the host's deploy key is sealed by the host's key", sealedByHost(keyDir+"/host/deploy.cred"))
	for _, guest := range []string{"main", "review"} {
		e2e.Check(t, "13 the key of "+guest+" is sealed by the host's key",
			sealedByHost(keyDir+"/guests/"+guest+"/sign.cred"))
	}
	e2e.Check(t, "14 the host's deploy key is P-256",
		holds(regexp.MustCompile(`^256 SHA256:.*\(ECDSA\)$`), "ssh-keygen", "-lf", keyDir+"/host/deploy.pub"))
}

// secretsSeals checks that the host's key sealed the secrets key and each input that the task
// sealed. An empty input has no credential, so one that is missing is no case.
func secretsSeals(t *testing.T) {
	t.Helper()
	e2e.Check(t, "13 the secrets key is sealed by host", sealedByHost("/var/lib/ws/secrets-key/secrets-key.cred"))
	for _, name := range []string{"ws-github-app-private-key", "ws-git-tokens", "ws-github-review-app-private-key",
		"ws-review-claude-token", "ws-dns-token"} {
		file := filepath.Join(secretsCreds, name)
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			continue
		}
		e2e.Check(t, "13 "+name+" is sealed by host", sealedByHost(file))
	}
}

// noAgentSwap holds where the provider's agent swaps to no file: its last ResourceDisk.EnableSwap
// is n, and no swap file stands. A host with no agent holds it.
func noAgentSwap(context.Context) error {
	data, err := os.ReadFile("/etc/waagent.conf")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	swap := ""
	for line := range strings.Lines(string(data)) {
		if key, value, found := strings.Cut(strings.TrimSuffix(line, "\n"), "="); found &&
			strings.HasPrefix(key, "ResourceDisk.EnableSwap") {
			swap = value
		}
	}
	if swap != "n" {
		return fmt.Errorf("waagent.conf's last ResourceDisk.EnableSwap is %q, want n", swap)
	}
	if _, err := os.Stat("/mnt/swapfile"); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("/mnt/swapfile stands: %w", err)
	}
	return nil
}
