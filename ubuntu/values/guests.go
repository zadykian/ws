package values

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"path"
	"regexp"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/ubuntu/handles"
)

// GuestsDir holds a guest's own values on the host, in a folder of its name.
const GuestsDir = "/etc/ws/guests"

// MainName is the author's guest, and ReviewName the reviewer's, which a host runs by default.
const (
	MainName   = "main"
	ReviewName = "review"
)

var (
	// guestName fits a NIC's 15 bytes behind the port prefix. No guest's name takes the form of a
	// fork's port or of a fork's name, PARENT-N, which handles matches.
	guestName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,10}[a-z0-9])?$`)
)

// Guest is a guest that the host runs, with the limits that Incus holds it to. Its other values
// are the guest's own, in its file.
type Guest struct {
	// Name is the guest's name and its hostname. It reaches Incus's commands, a path, and the
	// secrets' profile, so it holds lowercase letters, digits and dashes, and starts with a letter.
	Name string `yaml:"name"`
	// Address is the guest's address on the bridge: its lease and the source it may send from. Left
	// out, the guest keeps the address that its NIC holds, or a new one takes one by Place.
	Address string `yaml:"address"`
	// CPU is the number of cores the guest may use, and 0, its default, every core.
	CPU int `yaml:"cpu"`
	// Memory is the guest's memory limit, as 8GiB, and empty, its default, none. Disk is its root
	// disk's quota, and Docker the size of the volume that holds its Docker data: bytes, as 200GiB,
	// or a share of the pool, as 25%. They default to shares, as withDefaults gives them.
	Memory string `yaml:"memory"`
	Disk   Size   `yaml:"disk"`
	Docker Size   `yaml:"docker"`

	// own is the guest's own values, and loadErr the reason they did not read, as LoadHost works
	// them out. Both are unset on a guest that no load has read.
	own     *Values
	loadErr error
	// hostSlot is the host's slot, which holds the guest's routed address, as LoadHost sets it.
	hostSlot slot.Slot
	// pushed are the keys that the host adds to the guest's copy of its own file, and pushesReview
	// whether they take reviewKey.
	pushed       string
	pushesReview bool
	// picked is set where Place gave the guest a new address, which Incus holds for no NIC yet.
	picked bool
}

// Picked reports whether Place picked the guest's address, as one that no NIC holds yet.
func (g Guest) Picked() bool { return g.picked }

// withDefaults returns the guest with a size it leaves out as a share of the pool: main's disk 25%
// and Docker 10%, and any other's 10% and 5%. The rest of the pool holds the registry's datasets,
// the snapshots, the claude volumes and the forks.
func (g Guest) withDefaults() Guest {
	disk, docker := Size("10%"), Size("5%")
	if g.Name == MainName {
		disk, docker = "25%", "10%"
	}
	if g.Disk == "" {
		g.Disk = disk
	}
	if g.Docker == "" {
		g.Docker = docker
	}
	return g
}

// Source is an address that a guest may send from, with the name of the port that carries it.
type Source struct{ Address, Port string }

// Sources are the addresses that the guest may send from. They are its own on the bridge and its
// address in the host's slot. The guest holds the second on eth0, and the tailnet's replies leave
// from it.
func (g Guest) Sources() []Source {
	return []Source{{g.Address, g.Port()}, {g.RoutedAddress(), g.Port()}}
}

// WithHostSlot returns the guest in the host's slot.
func (g Guest) WithHostSlot(s slot.Slot) Guest {
	g.hostSlot = s
	return g
}

// RoutedAddress is the guest's address in the host's slot, 10.99.H.G with G the last byte of its
// bridge address. The load refuses an address that is no IPv4 one, and Place fills a left-out one,
// so a placed guest always has it.
func (g Guest) RoutedAddress() string {
	return g.hostSlot.At(netip.MustParseAddr(g.Address).As4()[3]).String()
}

// Load returns the guest loaded: its own values read on m. A file that fails to read leaves the
// reason, not an error, so that a host runs with one bad guest file where a role does not need it.
func (g Guest) Load(m effect.Machine) Guest {
	data, own, err := g.Read(m)
	if err != nil {
		g.own, g.loadErr = nil, err
		return g
	}
	g.pushesReview = takesReviewKey(own, data)
	return g.WithOwn(own)
}

// WithOwn returns the guest with the own values that a read gave.
func (g Guest) WithOwn(own Values) Guest {
	g.own, g.loadErr = &own, nil
	return g
}

// Own returns the guest's own values as the load read them: the defaults where its file is missing.
// It fails with the reason where the file did not read, and where no load has read it.
func (g Guest) Own() (Values, error) {
	switch {
	case g.own != nil:
		return *g.own, nil
	case g.loadErr != nil:
		return Values{}, g.loadErr
	}
	return Values{}, fmt.Errorf("%s: its own values are not loaded", g.Name)
}

// File is the guest's own values on the host, which the host pushes into the guest.
func (g Guest) File() string { return path.Join(GuestsDir, g.Name, "values.yml") }

// Port is the name of the guest's NIC on the host, which the table of sources names.
func (g Guest) Port() string { return handles.PortPrefix + g.Name }

// Read returns the guest's own values, as its file holds them on the host over the guest's
// defaults, and the file's bytes. A missing file gives no bytes and the defaults. A file that does
// not parse fails, naming it.
func (g Guest) Read(m effect.Machine) ([]byte, Values, error) {
	data, err := m.ReadFile(g.File())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, g.ownDefault(), nil
	}
	if err != nil {
		return nil, Values{}, err
	}
	v, err := parseOver(g.ownDefault(), data)
	if err != nil {
		return nil, Values{}, fmt.Errorf("%s: %w", g.File(), err)
	}
	return data, v, nil
}

// guestsCheck refuses a list that no guest could run by: a guest's bad field, or a name, an address
// or an address's last byte twice. It refuses own's last byte too, own being the host's address in
// its slot. bridge is the bridge's address with its prefix length. A left-out address passes, for
// Place to fill.
func guestsCheck(guests []Guest, bridge netip.Prefix, own netip.Addr) error {
	names, addrs, lasts := map[string]bool{}, map[netip.Addr]bool{}, map[byte]string{}
	for i, g := range guests {
		if err := g.check(bridge); err != nil {
			return fmt.Errorf("WS_INCUS_GUESTS, guest %d: %w", i+1, err)
		}
		if names[g.Name] {
			return fmt.Errorf("WS_INCUS_GUESTS holds the name %s twice", g.Name)
		}
		names[g.Name] = true
		if g.Address == "" {
			continue
		}
		ip := netip.MustParseAddr(g.Address)
		if addrs[ip] {
			return fmt.Errorf("WS_INCUS_GUESTS holds the address %s twice", g.Address)
		}
		last := ip.As4()[3]
		if last == own.As4()[3] {
			return fmt.Errorf("WS_INCUS_GUESTS: %s ends in .%d, the host's own address in its slot (%s): give it another address", g.Name, last, own)
		}
		if other, taken := lasts[last]; taken {
			return fmt.Errorf("WS_INCUS_GUESTS: %s and %s both end in .%d, so they share one address in the host's slot", other, g.Name, last)
		}
		addrs[ip], lasts[last] = true, g.Name
	}
	return nil
}

// check refuses a guest that Incus could not run. It names the field.
func (g Guest) check(bridge netip.Prefix) error {
	var problems []string
	if !guestName.MatchString(g.Name) {
		problems = append(problems, fmt.Sprintf("name %q is not 1 to 12 lowercase letters, digits and dashes, starting with a letter and not ending in a dash.", g.Name))
	}
	if handles.IsForkPort(handles.PortPrefix + g.Name) {
		problems = append(problems, fmt.Sprintf("name %q is f and digits, the form of a fork's port name on the host.", g.Name))
	}
	if handles.IsForkName(g.Name) {
		problems = append(problems, fmt.Sprintf("name %q ends in a dash and digits, the form of a fork's name, PARENT-N.", g.Name))
	}
	if g.Name == "host" {
		problems = append(problems, `name "host" is the Mac's name for the host itself, as host.NAME.`)
	}
	if g.Name == "signoz" {
		problems = append(problems, `name "signoz" is SigNoz's own in the host's zone, as signoz.HOST.DOMAIN, at every port.`)
	}
	if p := g.addressProblem(bridge); g.Address != "" && p != "" {
		problems = append(problems, p)
	}
	if g.CPU < 0 {
		problems = append(problems, fmt.Sprintf("cpu is %d, not a number of cores from 1, or 0 for every core.", g.CPU))
	}
	if g.Memory != "" && !validSize(g.Memory) {
		problems = append(problems, fmt.Sprintf("memory is %q, not a whole number of MiB, GiB or TiB, as 8GiB.", g.Memory))
	}
	for _, f := range []struct {
		field string
		size  Size
	}{{"disk", g.Disk}, {"docker", g.Docker}} {
		if !f.size.valid() {
			problems = append(problems, fmt.Sprintf("%s is %q, not a whole number of MiB, GiB or TiB, as 8GiB, or a share of the pool, as 25%%.", f.field, f.size))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(g.label() + strings.Join(problems, " "))
}

// label starts a guest's problems with the guest, where it has a name.
func (g Guest) label() string {
	if g.Name == "" {
		return ""
	}
	return g.Name + ": "
}

// addressProblem says why the address is no guest's on the bridge, or returns nothing.
func (g Guest) addressProblem(bridge netip.Prefix) string {
	ip, err := netip.ParseAddr(g.Address)
	switch {
	case err != nil || !ip.Is4():
		return fmt.Sprintf("address %q is not an IPv4 address, as 10.100.0.10.", g.Address)
	case !bridge.Masked().Contains(ip):
		return fmt.Sprintf("address %s is not in the bridge's subnet %s.", ip, bridge.Masked())
	case ip == bridge.Addr():
		return fmt.Sprintf("address %s is the bridge's own address.", ip)
	case !isHost(ip, bridge.Masked()):
		return fmt.Sprintf("address %s is not a host's address in %s.", ip, bridge.Masked())
	case ip.As4()[3] == 0 || ip.As4()[3] == 255:
		return fmt.Sprintf("address %s ends in .%d: its last byte is the guest's in the host's slot, and a slot's .0 and .255 are no host's.", ip, ip.As4()[3])
	}
	return ""
}
