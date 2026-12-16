package values

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const twoGuests = `WS_SLOT: 9
WS_INCUS_GUESTS:
  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}
  - {name: build-b, address: 10.100.0.11, cpu: 2, memory: 4096MiB, disk: 1TiB, docker: 100GiB}
`

func TestDefaultGuestsAreMainAndReview(t *testing.T) {
	t.Parallel()
	h, err := ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Guest{
		{Name: MainName, Disk: "25%", Docker: "10%"},
		{Name: ReviewName, Disk: "10%", Docker: "5%"},
	}
	if !slices.Equal(h.Incus.Guests, want) {
		t.Errorf("guests = %+v, want %+v", h.Incus.Guests, want)
	}
}

func TestAGuestListReplacesTheDefaults(t *testing.T) {
	t.Parallel()
	for _, list := range []string{"[]", "null", "~"} {
		h, err := ParseHost([]byte("WS_INCUS_GUESTS: " + list + "\n"))
		if err != nil || len(h.Incus.Guests) != 0 {
			t.Errorf("WS_INCUS_GUESTS: %s gives %+v, %v, want none", list, h.Incus.Guests, err)
		}
	}
	h, err := ParseHost([]byte("WS_INCUS_GUESTS:\n  - {name: lab}\n"))
	if err != nil || len(h.Incus.Guests) != 1 || h.Incus.Guests[0].Name != "lab" {
		t.Errorf("a list of lab gives %+v, %v, want lab alone", h.Incus.Guests, err)
	}
}

func TestParseHostTakesTheGuests(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	good := "name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 90GiB"
	for name, tc := range map[string]struct{ guest, want string }{
		"empty name":           {strings.Replace(good, "name: lab", "name: ''", 1), "name"},
		"a capital":            {strings.Replace(good, "lab", "Lab", 1), "name"},
		"a dot":                {strings.Replace(good, "lab", "a.b", 1), "name"},
		"a slash":              {strings.Replace(good, "lab", "a/b", 1), "name"},
		"a leading digit":      {strings.Replace(good, "lab", "1lab", 1), "name"},
		"a trailing dash":      {strings.Replace(good, "lab", "lab-", 1), "name"},
		"too long for its NIC": {strings.Replace(good, "lab", "abcdefghijklm", 1), "name"},
		"outside the subnet":   {strings.Replace(good, "10.100.0.10", "10.100.1.10", 1), "not in the bridge's subnet"},
		"the bridge's own":     {strings.Replace(good, "10.100.0.10", "10.100.0.1", 1), "the bridge's own"},
		"the broadcast":        {strings.Replace(good, "10.100.0.10", "10.100.0.255", 1), "not a host's address"},
		"a negative CPU":       {strings.Replace(good, "cpu: 4", "cpu: -1", 1), "cpu"},
		"a memory in bytes":    {strings.Replace(good, "8GiB", "8000", 1), "memory"},
		"a disk in tenths":     {strings.Replace(good, "200GiB", "2.5%", 1), "disk"},
		"a memory in percent":  {strings.Replace(good, "8GiB", "50%", 1), "memory"},
		"a zero disk":          {strings.Replace(good, "200GiB", "0GiB", 1), "disk"},
		"a docker over 100%":   {strings.Replace(good, "90GiB", "101%", 1), "docker"},
		"a disk past int64":    {strings.Replace(good, "200GiB", "9999999999TiB", 1), "disk"},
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
	t.Parallel()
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
	t.Parallel()
	for name, refused := range map[string]bool{"f1": true, "f900": true, "f1x": false, "fx": false, "f": false} {
		data := "WS_INCUS_GUESTS:\n  - {name: " + name + ", address: 10.100.0.10, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 1GiB}\n"
		_, err := ParseHost([]byte(data))
		if got := err != nil && strings.Contains(err.Error(), "fork's port"); got != refused {
			t.Errorf("the guest %s: ParseHost = %v, want refused %v", name, err, refused)
		}
	}
}

func TestParseHostRefusesTwoGuestsThatShareANameOrAnAddress(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	g := Guest{Name: "lab"}
	if got := g.File(); got != "/etc/ws/guests/lab/values.yml" {
		t.Errorf("File = %s", got)
	}
	if got := g.Port(); got != "ws-lab" {
		t.Errorf("Port = %s: the NIC's host name", got)
	}
}

func TestReadGuestValuesParsesAGuestsFile(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	g := Guest{Name: "lab"}
	data, v, err := g.Read(m)
	if err != nil || data != nil || v.Nvidia.GPU {
		t.Errorf("a missing file: data = %q, gpu = %t, err = %v, want no data and the defaults", data, v.Nvidia.GPU, err)
	}
	m.Files[g.File()] = []byte("WS_NVIDIA_GPU: true\n")
	data, v, err = g.Read(m)
	if err != nil || string(data) != "WS_NVIDIA_GPU: true\n" || !v.Nvidia.GPU {
		t.Errorf("a file: data = %q, gpu = %t, err = %v", data, v.Nvidia.GPU, err)
	}
	m.Files[g.File()] = []byte("WS_NOPE: 1\n")
	if _, _, err = g.Read(m); err == nil || !strings.Contains(err.Error(), g.File()) {
		t.Errorf("a bad file: err = %v, want it to name the file", err)
	}
}

// No guest runs SigNoz, so the mode's key and SigNoz's are no guest's. A
// guest's file that holds one does not read, as with any unknown key, and the host's load keeps the
// reason. The host's own file takes SigNoz's keys.
func TestAGuestsKeysOfTheModeAreUnknown(t *testing.T) {
	t.Parallel()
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
		if _, err := h.Incus.Guests[slices.IndexFunc(h.Incus.Guests, func(x Guest) bool { return x.Name == "lab" })].Own(); err == nil ||
			!strings.Contains(err.Error(), key) {
			t.Errorf("%s: the guest's own values loaded with the key: %v", line, err)
		}
		if key != "WS_SELF_CONTAINED" {
			if _, err := ParseHost([]byte(line + "\n")); err != nil {
				t.Errorf("%s: ParseHost = %v, want the host's key taken", line, err)
			}
		}
	}
}

func TestParseHostRefusesGuestsWithOneLastByteOrAnEdgeOne(t *testing.T) {
	t.Parallel()
	bridge := "WS_INCUS_BRIDGE_ADDRESS: 10.100.0.1/16\nWS_SLOT: 9\n"
	for name, tc := range map[string]struct{ guests, want string }{
		"one last byte": {"  - {name: lab, address: 10.100.0.10, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 100GiB}\n" +
			"  - {name: build, address: 10.100.1.10, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 100GiB}\n", "both end in .10"},
		"last byte 0":   {"  - {name: lab, address: 10.100.1.0, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 100GiB}\n", "ends in .0"},
		"last byte 255": {"  - {name: lab, address: 10.100.1.255, cpu: 1, memory: 1GiB, disk: 1GiB, docker: 100GiB}\n", "ends in .255"},
	} {
		if _, err := ParseHost([]byte(bridge + "WS_INCUS_GUESTS:\n" + tc.guests)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: ParseHost = %v, want %q", name, err, tc.want)
		}
	}
}

// Each reader of a loaded guest takes its routed address as set: the load refuses a host that
// could leave one empty.
func TestLoadHostRefusesWhatWouldLeaveAGuestNoRoutedAddress(t *testing.T) {
	t.Parallel()
	guest := "WS_INCUS_GUESTS:\n  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}\n"
	for name, tc := range map[string]struct{ data, want string }{
		"a slot past the last":           {"WS_SLOT: 16\n" + guest, "WS_SLOT is 16"},
		"a negative slot":                {"WS_SLOT: -1\n" + guest, "WS_SLOT is -1"},
		"an address that does not parse": {"WS_SLOT: 9\n" + strings.Replace(guest, "10.100.0.10", "ten", 1), "is not an IPv4 address"},
		"an IPv6 address":                {"WS_SLOT: 9\n" + strings.Replace(guest, "10.100.0.10", "fd00::10", 1), "is not an IPv4 address"},
	} {
		m := guestMachine(nil)
		m.Files["/etc/ws/values.yml"] = []byte(tc.data)
		if _, err := LoadHost(m, "/etc/ws/values.yml"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: LoadHost = %v, want %q", name, err, tc.want)
		}
	}
}

func TestAGuestHoldsAnAddressInTheHostsSlot(t *testing.T) {
	t.Parallel()
	m := guestMachine(nil)
	m.Files["/etc/ws/values.yml"] = []byte(twoGuests)
	h, err := LoadHost(m, "/etc/ws/values.yml")
	if err != nil {
		t.Fatal(err)
	}
	var routed []string
	for _, g := range h.Incus.Guests {
		routed = append(routed, g.RoutedAddress())
	}
	if !slices.Equal(routed, []string{"10.99.9.10", "10.99.9.11"}) {
		t.Errorf("routed = %v, want the last bytes of the bridge addresses in slot 9", routed)
	}
	want := []Source{{"10.100.0.10", "ws-lab"}, {"10.99.9.10", "ws-lab"}}
	if got := h.Incus.Guests[0].Sources(); !slices.Equal(got, want) {
		t.Errorf("Sources = %v, want %v", got, want)
	}
}

func TestAGuestOfANameAloneTakesItsDefaults(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_GUESTS:\n  - {name: main, address: 10.100.0.10}\n  - {name: lab, address: 10.100.0.11, disk: 8GiB}\n"))
	if err != nil {
		t.Fatal(err)
	}
	main, lab := h.Incus.Guests[0], h.Incus.Guests[1]
	if main.CPU != 0 || main.Memory != "" || main.Disk != "25%" || main.Docker != "10%" {
		t.Errorf("main = %+v, want no caps, 25%% and 10%%", main)
	}
	if lab.Disk != "8GiB" || lab.Docker != "5%" {
		t.Errorf("lab = disk %q, docker %q, want its 8GiB and 5%%", lab.Disk, lab.Docker)
	}
}

func TestDefaultsCountInTheSharesSum(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_INCUS_GUESTS:\n  - {name: main, address: 10.100.0.10}\n  - {name: lab, address: 10.100.0.11}\n"))
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, s := range h.sizes() {
		n, _ := s.Share()
		sum += n
	}
	if sum != 60 {
		t.Errorf("the shares sum to %d%%, want 25+10 for main, 10+5 for lab and 5+5 for the registry", sum)
	}
	data := "WS_INCUS_GUESTS:\n  - {name: main, address: 10.100.0.10, disk: 90%}\n"
	if _, err := ParseHost([]byte(data)); err == nil || !strings.Contains(err.Error(), "give 110% of the pool") {
		t.Errorf("ParseHost = %v, want main's 90%% beside its default 10%% and the registry's refused", err)
	}
}
