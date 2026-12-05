package values

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const twoGuests = `WS_INCUS_GUESTS:
  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}
  - {name: build-b, address: 10.100.0.11, cpu: 2, memory: 4096MiB, disk: 1TiB, docker: 100GiB}
`

func TestNoGuestIsDeclaredByDefault(t *testing.T) {
	h, err := ParseHost(nil)
	if err != nil || len(h.Incus.Guests) != 0 {
		t.Errorf("guests = %+v, err = %v, want none: a host with no list runs none", h.Incus.Guests, err)
	}
}

func TestParseHostTakesTheGuests(t *testing.T) {
	h, err := ParseHost([]byte(twoGuests))
	if err != nil {
		t.Fatal(err)
	}
	want := Guest{Name: "build-b", Address: "10.100.0.11", CPU: 2, Memory: "4096MiB", Disk: "1TiB", Docker: "100GiB"}
	if len(h.Incus.Guests) != 2 || h.Incus.Guests[1] != want {
		t.Errorf("guests = %+v, want two, the second %+v", h.Incus.Guests, want)
	}
}

func TestParseHostRefusesABadGuest(t *testing.T) {
	good := "name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 90GiB"
	for name, tc := range map[string]struct{ guest, want string }{
		"empty name":           {strings.Replace(good, "name: lab", "name: ''", 1), "name"},
		"a capital":            {strings.Replace(good, "lab", "Lab", 1), "name"},
		"a dot":                {strings.Replace(good, "lab", "a.b", 1), "name"},
		"a slash":              {strings.Replace(good, "lab", "a/b", 1), "name"},
		"a leading digit":      {strings.Replace(good, "lab", "1lab", 1), "name"},
		"a trailing dash":      {strings.Replace(good, "lab", "lab-", 1), "name"},
		"too long for its NIC": {strings.Replace(good, "lab", "abcdefghijklm", 1), "name"},
		"no address":           {strings.Replace(good, "address: 10.100.0.10", "address: ''", 1), "address"},
		"outside the subnet":   {strings.Replace(good, "10.100.0.10", "10.100.1.10", 1), "not in the bridge's subnet"},
		"the bridge's own":     {strings.Replace(good, "10.100.0.10", "10.100.0.1", 1), "the bridge's own"},
		"the broadcast":        {strings.Replace(good, "10.100.0.10", "10.100.0.255", 1), "not a host's address"},
		"no CPU":               {strings.Replace(good, "cpu: 4", "cpu: 0", 1), "cpu"},
		"a memory in bytes":    {strings.Replace(good, "8GiB", "8000", 1), "memory"},
		"a disk in percent":    {strings.Replace(good, "200GiB", "50%", 1), "disk"},
		"a zero disk":          {strings.Replace(good, "200GiB", "0GiB", 1), "disk"},
		"no docker":            {strings.Replace(good, ", docker: 90GiB", "", 1), "docker"},
		"a docker in percent":  {strings.Replace(good, "90GiB", "50%", 1), "docker"},
		"a zero docker":        {strings.Replace(good, "90GiB", "0GiB", 1), "docker"},
	} {
		data := "WS_INCUS_GUESTS:\n  - {" + tc.guest + "}\n"
		if _, err := ParseHost([]byte(data)); err == nil || !strings.Contains(err.Error(), "WS_INCUS_GUESTS") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: ParseHost = %v, want WS_INCUS_GUESTS and %q", name, err, tc.want)
		}
	}
}

// A guest named PARENT-N would take the name of a fork, its volume's and its directory.
func TestGuestNamedLikeAForkIsRefused(t *testing.T) {
	for name, refused := range map[string]bool{"a-2": true, "ci-10": true, "a-b": false, "a2": false} {
		data := "WS_INCUS_GUESTS:\n  - {name: " + name + ", address: 10.100.0.10, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 1GiB}\n"
		_, err := ParseHost([]byte(data))
		if got := err != nil && strings.Contains(err.Error(), "a fork's name"); got != refused {
			t.Errorf("the guest %s: ParseHost = %v, want refused %v", name, err, refused)
		}
	}
}

// A guest named f and digits would take a fork's port name on the host, ws-fN.
func TestGuestNamedLikeAForkPortIsRefused(t *testing.T) {
	for name, refused := range map[string]bool{"f1": true, "f900": true, "f1x": false, "fx": false, "f": false} {
		data := "WS_INCUS_GUESTS:\n  - {name: " + name + ", address: 10.100.0.10, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 1GiB}\n"
		_, err := ParseHost([]byte(data))
		if got := err != nil && strings.Contains(err.Error(), "fork's port"); got != refused {
			t.Errorf("the guest %s: ParseHost = %v, want refused %v", name, err, refused)
		}
	}
}

func TestParseHostRefusesTwoGuestsThatShareANameOrAnAddress(t *testing.T) {
	for name, data := range map[string]string{
		"a name":     strings.Replace(twoGuests, "build-b", "lab", 1),
		"an address": strings.Replace(twoGuests, "10.100.0.11", "10.100.0.10", 1),
	} {
		if _, err := ParseHost([]byte(data)); err == nil || !strings.Contains(err.Error(), "twice") {
			t.Errorf("two guests with the same %s: ParseHost = %v, want it said twice", name, err)
		}
	}
}

func TestAGuestsOwnValuesLieOnTheHostByItsName(t *testing.T) {
	g := Guest{Name: "lab"}
	if got := g.File(); got != "/etc/ws/guests/lab/values.yml" {
		t.Errorf("File = %s", got)
	}
	if got := g.Port(); got != "ws-lab" {
		t.Errorf("Port = %s: the NIC's host name", got)
	}
}

func TestReadGuestValuesParsesAGuestsFile(t *testing.T) {
	m := effecttest.NewMachine()
	g := Guest{Name: "lab"}
	data, v, err := g.Read(m)
	if err != nil || data != nil || v.Tunnel.Port != 51820 {
		t.Errorf("a missing file: data = %q, port = %d, err = %v, want no data and the defaults", data, v.Tunnel.Port, err)
	}
	m.Files[g.File()] = []byte("WS_TUNNEL_PORT: 51822\n")
	data, v, err = g.Read(m)
	if err != nil || string(data) != "WS_TUNNEL_PORT: 51822\n" || v.Tunnel.Port != 51822 {
		t.Errorf("a file: data = %q, port = %d, err = %v", data, v.Tunnel.Port, err)
	}
	m.Files[g.File()] = []byte("WS_NOPE: 1\n")
	if _, _, err = g.Read(m); err == nil || !strings.Contains(err.Error(), g.File()) {
		t.Errorf("a bad file: err = %v, want it to name the file", err)
	}
}

// No guest runs SigNoz or ends its own tunnel, so the mode's key and SigNoz's are no guest's. A
// guest's file that holds one does not read, as with any unknown key, and the host's load keeps the
// reason. The host's own file takes SigNoz's keys.
func TestAGuestsKeysOfTheModeAreUnknown(t *testing.T) {
	m := effecttest.NewMachine()
	m.Files["/etc/ws/values.yml"] = []byte(twoGuests)
	g := Guest{Name: "lab"}
	for _, line := range []string{"WS_SELF_CONTAINED: true", "WS_SELF_CONTAINED: false", "WS_SIGNOZ_URL: http://127.0.0.1:3301",
		"WS_SIGNOZ_RETENTION_DAYS: 30", "WS_SIGNOZ_STORAGE_CAP_GIB: 512",
		"WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT: 25", "WS_SIGNOZ_DASHBOARDS: [host]"} {
		key, _, _ := strings.Cut(line, ":")
		m.Files[g.File()] = []byte(line + "\n")
		if _, _, err := g.Read(m); err == nil || !strings.Contains(err.Error(), g.File()) || !strings.Contains(err.Error(), "field "+key) {
			t.Errorf("%s: Read = %v, want the key refused, naming the guest's file", line, err)
		}
		h, err := LoadHost(m, "/etc/ws/values.yml")
		if err != nil {
			t.Fatalf("%s: LoadHost = %v, want the reason kept on the guest", line, err)
		}
		if _, err := h.Incus.Guests[slices.IndexFunc(h.Incus.Guests, func(x Guest) bool { return x.Name == "lab" })].Resolved(); err == nil ||
			!strings.Contains(err.Error(), key) {
			t.Errorf("%s: the guest's tunnel resolved with the key: %v", line, err)
		}
		if key != "WS_SELF_CONTAINED" {
			if _, err := ParseHost([]byte(line + "\n")); err != nil {
				t.Errorf("%s: ParseHost = %v, want the host's key taken", line, err)
			}
		}
	}
}
