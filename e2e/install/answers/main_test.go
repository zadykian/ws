package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMetal wants the release, its sum, the key and the mirror's file in the metal job's answers, and
// the password in no form but its hash.
func TestMetal(t *testing.T) {
	t.Parallel()
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl ci"
	file := filepath.Join(t.TempDir(), "key.pub")
	if err := os.WriteFile(file, []byte(key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := strings.Repeat("ab", 32)
	files, err := metal("", "v1.2.3", sum, file)
	if err != nil {
		t.Fatal(err)
	}
	user := string(files["user-data"])
	for _, part := range []string{
		"/releases/download/v1.2.3/install.sh", sum, "\n      - path: /etc/docker/certs.d/docker.io/hosts.toml\n",
		"WS_KEYS: [{name: ci, key: " + key + "}]",
	} {
		if !strings.Contains(user, part) {
			t.Errorf("the answers hold no %q:\n%s", part, user)
		}
	}
	password := string(files["password"])
	if password == "" || strings.Contains(user, password) {
		t.Errorf("the password %q is empty, or the answers hold it", password)
	}
	// The job's address, the runner's as the machine reaches it.
	const address = "http://10.0.2.2:8000"
	if files, err = metal(address, "v1.2.3", sum, file); err != nil {
		t.Fatal(err)
	}
	user = string(files["user-data"])
	for _, part := range []string{
		"    " + address + "/download/v1.2.3/install.sh\n", "WS_RELEASES_URL=" + address + ` WS_VERSION=v1.2.3 sh "$dir/install.sh"`,
	} {
		if !strings.Contains(user, part) {
			t.Errorf("from %s, the answers hold no %q:\n%s", address, part, user)
		}
	}
	if _, err := metal("http://127.0.0.1:8000", "v1.2.3", sum, file); err == nil {
		t.Error("metal took a loopback address")
	}
}

// TestHubMirror wants the mirror's file as the one line block that the answers gain, and answers
// with no one list of files refused.
func TestHubMirror(t *testing.T) {
	t.Parallel()
	const head, tail = "a:\n    write_files:\n", "      - path: /x\n"
	got, err := hubMirror([]byte(head + tail))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(got); !strings.HasPrefix(text, head+"      - path: /etc/docker/") || !strings.HasSuffix(text, "\n"+tail) {
		t.Errorf("got %q", text)
	}
	for _, user := range []string{"a:\n", head + head} {
		if _, err := hubMirror([]byte(user)); err == nil {
			t.Errorf("%q passes, want an error", user)
		}
	}
}
