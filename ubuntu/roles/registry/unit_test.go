package registry

import (
	"io/fs"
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

// A mirror's unit waits for the mirrors' mount and writes below it alone. The cache's drop-in resets
// that list to its own mount, and lets the unit dial the loopback alone.
func TestServiceWritesItsOwnMountAlone(t *testing.T) {
	t.Parallel()
	read := func(name string) string {
		data, err := fs.ReadFile(os.DirFS("files"), name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	unit, drop := read("ws-registry@.service"), read("ws-registry-cache.conf")
	for _, want := range []string{"\nRequiresMountsFor=" + MirrorsMount + "\n", "\nReadWritePaths=" + MirrorsMount + "\n", "\nProtectSystem=strict\n"} {
		if !strings.Contains(unit, want) {
			t.Errorf("the unit lacks %q", want)
		}
	}
	for _, want := range []string{"\nRequiresMountsFor=" + CacheMount + "\n", "\nReadWritePaths=\nReadWritePaths=" + CacheMount + "\n", "\nIPAddressDeny=any\n", "\nIPAddressAllow=localhost\n"} {
		if !strings.Contains(drop, want) {
			t.Errorf("the cache's drop-in lacks %q:\n%s", want, drop)
		}
	}
	if strings.Contains(unit, CacheMount) || strings.Contains(drop, MirrorsMount) {
		t.Errorf("a unit names the other's mount:\n%s\n%s", unit, drop)
	}
}
