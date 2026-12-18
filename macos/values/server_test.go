package values

import (
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
)

// loadNamed returns the values of the server called name, as a command for one server reads them.
func loadNamed(m effect.Machine, name string) (Conf, error) { return ReadFleet(m, dirPath).Load(name) }

const dirPath = "/h/.config/ws/servers"

// slotted is a server's file at slot s. Its public port is its slot's, so two servers clash on a
// shared slot alone.
func slotted(s string) string {
	n, _ := strconv.Atoi(s)
	return Text("WS_SLOT", s) + way("203.0.113.7", strconv.Itoa(22000+n))
}

func TestServerPathIsBelowTheDirectory(t *testing.T) {
	t.Parallel()
	if got, want := ServerPath(dirPath, "box"), "/h/.config/ws/servers/box/values.yml"; got != want {
		t.Errorf("ServerPath = %q, want %q", got, want)
	}
}

func TestLoadReadsTheServersFile(t *testing.T) {
	t.Parallel()
	m := machineWith("ws")
	server := ServerPath(dirPath, FirstServer)
	m.Files[server] = []byte(Text(
		"WS_TARGET", "cloud",
		"WS_PUBLIC_ADDRESS", "r.example",
		"WS_PUBLIC_SSH_PORT", "22",
	))
	c, err := loadNamed(m, FirstServer)
	if err != nil {
		t.Fatal(err)
	}
	if c.Target != "cloud" || c.PublicAddress != "r.example" || c.PublicSSHPort != "22" {
		t.Errorf("Load = %+v", c)
	}
}

func TestLoadKeepsADefaultWhereAFileHasNoLine(t *testing.T) {
	t.Parallel()
	m := machineWith("ws")
	server := ServerPath(dirPath, FirstServer)
	m.Files[server] = []byte(way("203.0.113.7", "22022"))
	c, err := loadNamed(m, FirstServer)
	if err != nil || c.Target != "lan" {
		t.Errorf("Load = %+v, %v; want the defaults", c, err)
	}
}

func TestLoadRefusesASlotThatAnotherServerHolds(t *testing.T) {
	t.Parallel()
	m := machineWith("ws", "lab")
	server := ServerPath(dirPath, "ws")
	m.Files[server] = []byte(slotted("1"))
	m.Files[ServerPath(dirPath, "lab")] = []byte(slotted("1"))
	_, err := loadNamed(m, "ws")
	if want := server + ": WS_SLOT=1 is server lab's too"; err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("err = %v, want %q first", err, want)
	}
}
