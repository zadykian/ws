package values

import (
	"strconv"
	"testing"
)

const dirPath = "/h/.config/ws/servers"

// slotted is a server's file at slot s. Its public port is its slot's, so two servers clash on a
// shared slot alone.
func slotted(s string) string {
	n, _ := strconv.Atoi(s)
	return Text("WS_SLOT", s) + way("203.0.113.7", strconv.Itoa(22000+n))
}

func TestServerPathIsBelowTheDirectory(t *testing.T) {
	t.Parallel()
	if got, want := ServerPath(dirPath, "hub"), "/h/.config/ws/servers/hub/values.yml"; got != want {
		t.Errorf("ServerPath = %q, want %q", got, want)
	}
}

func TestFleetReadsAServersFile(t *testing.T) {
	t.Parallel()
	m := machineWith("srv")
	server := ServerPath(dirPath, "srv")
	m.Files[server] = []byte(Text(
		"WS_SLOT", "2",
		"WS_PUBLIC_ADDRESS", "r.example",
		"WS_PUBLIC_SSH_PORT", "22",
	))
	s, _ := ReadFleet(m, dirPath).Server("srv")
	if want := (Conf{Slot: "2", PublicAddress: "r.example", PublicSSHPort: "22"}); s.Err != nil || s.Conf != want {
		t.Errorf("Conf = %+v, Err = %v; want %+v", s.Conf, s.Err, want)
	}
}

func TestFleetKeepsADefaultWhereAFileHasNoLine(t *testing.T) {
	t.Parallel()
	m := machineWith("srv")
	server := ServerPath(dirPath, "srv")
	m.Files[server] = []byte(way("203.0.113.7", "22022"))
	s, _ := ReadFleet(m, dirPath).Server("srv")
	if s.Err != nil || s.Conf.Slot != "0" {
		t.Errorf("Conf = %+v, Err = %v; want the defaults", s.Conf, s.Err)
	}
}
