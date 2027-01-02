package registry

import (
	"os"
	"strings"
	"testing"
)

// The unit opens no unix socket, so a guest that breaks the proxy finds none of the host's, and it
// dials no private address.
func TestServiceOpensNoUnixSocketAndDialsNoPrivateAddress(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("files/ws-registry@.service")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "\nRestrictAddressFamilies=AF_INET AF_INET6\n") || strings.Contains(text, "AF_UNIX") {
		t.Errorf("the unit's address families are not the internet's alone:\n%s", text)
	}
	for _, want := range []string{"\nIPAddressDeny=", " 10.0.0.0/8 ", " 172.16.0.0/12 ", " 192.168.0.0/16 ", " 169.254.0.0/16 "} {
		if !strings.Contains(text, want) {
			t.Errorf("the unit lacks %q", want)
		}
	}
}

// A mirror's unit waits for the mirrors' mount and writes below it alone.
func TestServiceWritesTheMirrorsMountAlone(t *testing.T) {
	t.Parallel()
	unit, err := os.ReadFile("files/ws-registry@.service")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\nRequiresMountsFor=" + MirrorsMount + "\n", "\nReadWritePaths=" + MirrorsMount + "\n", "\nProtectSystem=strict\n"} {
		if !strings.Contains(string(unit), want) {
			t.Errorf("the unit lacks %q", want)
		}
	}
	if n := strings.Count(string(unit), "\nReadWritePaths="); n != 1 {
		t.Errorf("the unit holds %d lines of ReadWritePaths, want the mirrors' mount alone", n)
	}
}
