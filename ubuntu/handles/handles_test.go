package handles

import (
	"strconv"
	"strings"
	"testing"
)

// A guest's devices are six, each with its own name and its own guest end.
func TestEachHandleHasItsOwnDeviceAndGuestEnd(t *testing.T) {
	t.Parallel()
	devices, ends := map[string]bool{}, map[string]bool{}
	for _, h := range All() {
		if devices[h.Device] || ends[h.Listen()] {
			t.Errorf("%s repeats a device or a guest end: %s", h.Device, h.Listen())
		}
		devices[h.Device], ends[h.Listen()] = true, true
		if (h.Socket == "") == (h.Port == "") || (h.HostFile == "") == (h.HostAddr == "") {
			t.Errorf("%s has not one guest end and one host end: %+v", h.Device, h)
		}
	}
	if len(devices) != 6 {
		t.Errorf("%d handles, want 6", len(devices))
	}
}

// The host's end is a file in the guest's directory, or the host's loopback.
func TestTheHostEndIsAFileOrALoopbackAddress(t *testing.T) {
	t.Parallel()
	if got := SSHAgent.Connect("/run/ws/guests/lab"); got != "unix:/run/ws/guests/lab/ssh-agent.sock" {
		t.Errorf("connect %s", got)
	}
	if got := OTLP.Connect("/run/ws/guests/lab"); got != "tcp:127.0.0.1:4319" {
		t.Errorf("connect %s", got)
	}
	if !strings.HasPrefix(GitProxyGit.Listen(), "tcp:127.0.0.1:") {
		t.Errorf("git listens at %s", GitProxyGit.Listen())
	}
}

// Every socket holds a mode, and the collector's is otelcol-contrib's.
func TestEverySocketHoldsItsOwnerAndMode(t *testing.T) {
	t.Parallel()
	for _, h := range All() {
		if h.Socket != "" && h.Mode != "0600" {
			t.Errorf("%s socket mode %q, want 0600", h.Device, h.Mode)
		}
	}
	if OTLP.Owner != 800 || SSHAgent.Owner != 0 {
		t.Errorf("owners %d and %d, want 800 and 0", OTLP.Owner, SSHAgent.Owner)
	}
}

// The fork service's handle is root's and private, and last in the guest's devices.
func TestForkHandleIsRootsAndPrivate(t *testing.T) {
	t.Parallel()
	if Fork.Socket != Dir+"/fork.sock" || Fork.HostFile != "fork.sock" || Fork.Mode != "0600" || Fork.Owner != 0 {
		t.Errorf("Fork = %+v", Fork)
	}
	if all := All(); all[len(all)-1] != Fork {
		t.Errorf("the last handle is %s, want fork", all[len(all)-1].Device)
	}
}

// A device runs its proxy as the guest's id, and a socket in the guest has its owner and mode.
func TestProxyOfEachHandleIsTheGuests(t *testing.T) {
	t.Parallel()
	got := Fork.Proxy("/run/ws/guests/lab", 900001)
	want := map[string]any{
		"type": "proxy", "bind": "instance", "listen": "unix:/var/lib/ws/handles/fork.sock",
		"connect": "unix:/run/ws/guests/lab/fork.sock", "security.uid": "900001", "security.gid": "900001",
		"uid": "0", "gid": "0", "mode": "0600",
	}
	if len(got) != len(want) {
		t.Errorf("Proxy = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("Proxy[%s] = %v, want %v", k, got[k], v)
		}
	}
	port := GitProxyGit.Proxy("/run/ws/guests/lab", 900001)
	if _, ok := port["mode"]; ok || port["listen"] != "tcp:127.0.0.1:14380" {
		t.Errorf("a port's device holds no mode and listens on its port: %v", port)
	}
}

// The Nth mirror's port follows its place in the list, and its debug port stays on the host.
func TestMirrorsPortsFollowTheList(t *testing.T) {
	t.Parallel()
	hs := Mirrors(3)
	if len(hs) != 3 {
		t.Fatalf("%d handles, want 3", len(hs))
	}
	for i, h := range hs {
		n := i + 1
		want := MirrorAddr(n)
		if h.Device != "registry-mirror-"+strconv.Itoa(n) || h.Port != want || h.HostAddr != want || h.Socket != "" || h.HostFile != "" {
			t.Errorf("mirror %d = %+v, want a port %s on both ends", n, h, want)
		}
	}
	if MirrorAddr(1) != "127.0.0.1:14401" || MirrorDebugAddr(1) != "127.0.0.1:14501" {
		t.Errorf("the first mirror: %s, debug %s", MirrorAddr(1), MirrorDebugAddr(1))
	}
	if got := Mirror(7); got.Device != "registry-mirror-7" || got.Port != "127.0.0.1:14407" || got != Mirrors(7)[6] {
		t.Errorf("Mirror(7) = %+v", got)
	}
	if got := Mirrors(0); len(got) != 0 {
		t.Errorf("Mirrors(0) = %v", got)
	}
}

// A mirror's handle leaves All alone, and no mirror's port meets a fixed handle's or another range.
func TestMirrorsLeaveAllAlone(t *testing.T) {
	t.Parallel()
	if len(All()) != 6 {
		t.Errorf("All holds %d handles, want 6", len(All()))
	}
	taken := map[string]bool{}
	for _, h := range All() {
		taken[h.Listen()] = true
	}
	for _, h := range Mirrors(MaxMirrors) {
		if taken["tcp:"+h.Port] {
			t.Errorf("%s meets a fixed handle at %s", h.Device, h.Port)
		}
	}
	if MirrorBase+MaxMirrors >= MirrorDebugBase {
		t.Errorf("the mirrors' ports reach the debug range")
	}
}

// The build cache's handle is one device at a port that no fixed handle or mirror takes. Its ports
// are the mirrors' number 0.
func TestCachePortClearOfMirrors(t *testing.T) {
	t.Parallel()
	h := RegistryCache
	if h.Device != "registry-cache" || h.Port != "127.0.0.1:14400" || h.HostAddr != h.Port || h.Socket != "" || h.HostFile != "" {
		t.Errorf("RegistryCache = %+v, want one port on both ends", h)
	}
	taken := map[string]bool{}
	for _, o := range append(All(), Mirrors(MaxMirrors)...) {
		taken[o.Listen()] = true
	}
	if taken[h.Listen()] || CacheDebugAddr != MirrorDebugAddr(0) || CacheAddr != MirrorAddr(0) {
		t.Errorf("the cache at %s meets another handle, or its ports are not the mirrors' number 0", h.Listen())
	}
	if got := h.Proxy("/run/ws/guests/lab", 900001); got["listen"] != "tcp:127.0.0.1:14400" || got["connect"] != "tcp:127.0.0.1:14400" || got["security.uid"] != "900001" {
		t.Errorf("proxy = %v", got)
	}
}

// A fork's port is a Linux interface's name, 15 bytes at most, for the highest id too.
func TestForkPortFitsAnInterfaceName(t *testing.T) {
	t.Parallel()
	if got := ForkPort(IDBase + 1); got != "ws-f1" {
		t.Errorf("the first id's port is %s, want ws-f1", got)
	}
	if got := ForkPort(IDTop - 1); got != "ws-f99999" || len(got) > 15 {
		t.Errorf("the last id's port is %s", got)
	}
}

func TestSharedVolumesAreTheGuestsName(t *testing.T) {
	t.Parallel()
	if got := ClaudeVolume("lab"); got != "lab-claude" {
		t.Errorf("ClaudeVolume(lab) = %q, want lab-claude", got)
	}
	if got := HistoryVolume("lab"); got != "lab-history" {
		t.Errorf("HistoryVolume(lab) = %q, want lab-history", got)
	}
}

func TestForkFormsMatchTheirBuilders(t *testing.T) {
	t.Parallel()
	if port := ForkPort(IDBase + 7); !IsForkPort(port) {
		t.Errorf("ForkPort gives %q, which IsForkPort refuses", port)
	}
	if IsForkPort(PortPrefix+"a") || IsForkPort(PortPrefix+"f") {
		t.Error("IsForkPort takes a port that ForkPort never builds")
	}
	if name := ForkName("a", 3); name != "a-3" || !IsForkName(name) {
		t.Errorf("ForkName gives %q, which IsForkName must take", name)
	}
	if IsForkName("a") || IsForkName("a-b") {
		t.Error("IsForkName takes a name that ForkName never builds")
	}
}
