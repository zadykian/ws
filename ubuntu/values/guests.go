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

var (
	// guestName fits a NIC's 15 bytes behind the port prefix. forkPortName is the form of a fork's
	// port there, and forkName of a fork's name, PARENT-N, which no guest's name takes.
	guestName    = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,10}[a-z0-9])?$`)
	forkPortName = regexp.MustCompile(`^f[0-9]+$`)
	forkName     = regexp.MustCompile(`-[0-9]+$`)
	// guestSize is a size that Incus reads as a whole number of binary units.
	guestSize = regexp.MustCompile(`^[1-9][0-9]*(MiB|GiB|TiB)$`)
)

// Guest is a guest that the host runs, with the limits that Incus holds it to. Its other values
// are the guest's own, in its file.
type Guest struct {
	// Name is the guest's name and its hostname. It reaches Incus's commands, a path, and the
	// secrets' profile, so it holds lowercase letters, digits and dashes, and starts with a letter.
	Name string `yaml:"name"`
	// Address is the guest's address on the bridge: its lease and the source it may send from.
	Address string `yaml:"address"`
	// CPU is the number of cores the guest may use.
	CPU int `yaml:"cpu"`
	// Memory is the guest's memory limit, as 8GiB, and Disk its root disk's quota, as 200GiB.
	// Docker is the size of the volume that holds the guest's Docker data, as 100GiB.
	Memory string `yaml:"memory"`
	Disk   string `yaml:"disk"`
	Docker string `yaml:"docker"`

	// own is the guest's own values, and loadErr the reason they did not read, as LoadHost works
	// them out. Both are unset on a guest that no load has read.
	own     *Values
	loadErr error
	// hostSlot is the host's slot, which holds the guest's routed address, as LoadHost sets it.
	hostSlot slot.Slot
	// pushed are the keys that the host adds to the guest's copy of its own file (PushedKeys).
	pushed string
}

// Source is an address that a guest may send from, with the name of the port that carries it.
type Source struct{ Address, Port string }

// Sources are the addresses that the guest may send from. They are its own on the bridge and its
// address in the host's slot. The guest holds the second on eth0, and the tailnet's replies leave
// from it.
func (g Guest) Sources() []Source {
	return []Source{{g.Address, g.Port()}, {g.RoutedAddress(), g.Port()}}
}

// WithHostSlot returns the guest in the host's slot. LoadHost calls it before the guest's own
// values load.
func (g Guest) WithHostSlot(s slot.Slot) Guest {
	g.hostSlot = s
	return g
}

// RoutedAddress is the guest's address in the host's slot, 10.99.H.G with G the last byte of its
// bridge address. The load has refused an address that is no IPv4 one, so a loaded guest always
// has it.
func (g Guest) RoutedAddress() string {
	return g.hostSlot.At(netip.MustParseAddr(g.Address).As4()[3]).String()
}

// Load returns the guest loaded: its own values read on m. A file that fails to read leaves the
// reason, not an error, so that a host runs with one bad guest file where a role does not need it.
func (g Guest) Load(m effect.Machine) Guest {
	_, own, err := g.Read(m)
	if err != nil {
		g.own, g.loadErr = nil, err
		return g
	}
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

// Read returns the guest's own values, as its file holds them on the host, and the file's bytes.
// A missing file gives no bytes and the defaults. A file that does not parse fails, naming it.
func (g Guest) Read(m effect.Machine) ([]byte, Values, error) {
	data, err := m.ReadFile(g.File())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Default(), nil
	}
	if err != nil {
		return nil, Values{}, err
	}
	v, err := Parse(data)
	if err != nil {
		return nil, Values{}, fmt.Errorf("%s: %w", g.File(), err)
	}
	return data, v, nil
}

// guestsCheck refuses a list that no guest could run by: each guest's fields, and no name, address
// or last byte of an address twice. bridge is the bridge's address with its prefix length, whose subnet the guests share.
func guestsCheck(guests []Guest, bridge netip.Prefix) error {
	names, addrs, lasts := map[string]bool{}, map[netip.Addr]bool{}, map[byte]string{}
	for i, g := range guests {
		if err := g.check(bridge); err != nil {
			return fmt.Errorf("WS_INCUS_GUESTS, guest %d: %w", i+1, err)
		}
		ip := netip.MustParseAddr(g.Address)
		switch {
		case names[g.Name]:
			return fmt.Errorf("WS_INCUS_GUESTS holds the name %s twice", g.Name)
		case addrs[ip]:
			return fmt.Errorf("WS_INCUS_GUESTS holds the address %s twice", g.Address)
		}
		last := ip.As4()[3]
		if other, taken := lasts[last]; taken {
			return fmt.Errorf("WS_INCUS_GUESTS: %s and %s both end in .%d, which is their one address in the host's slot", other, g.Name, last)
		}
		names[g.Name], addrs[ip], lasts[last] = true, true, g.Name
	}
	return nil
}

// check refuses a guest that Incus could not run. It names the field.
func (g Guest) check(bridge netip.Prefix) error {
	var problems []string
	if !guestName.MatchString(g.Name) {
		problems = append(problems, fmt.Sprintf("name %q is not 1 to 12 lowercase letters, digits and dashes, starting with a letter and not ending in a dash.", g.Name))
	}
	if forkPortName.MatchString(g.Name) {
		problems = append(problems, fmt.Sprintf("name %q is f and digits, the form of a fork's port name on the host.", g.Name))
	}
	if forkName.MatchString(g.Name) {
		problems = append(problems, fmt.Sprintf("name %q ends in a dash and digits, the form of a fork's name, PARENT-N.", g.Name))
	}
	if p := g.addressProblem(bridge); p != "" {
		problems = append(problems, p)
	}
	if g.CPU < 1 {
		problems = append(problems, fmt.Sprintf("cpu is %d, not a number of cores from 1.", g.CPU))
	}
	for _, f := range []struct{ field, size string }{{"memory", g.Memory}, {"disk", g.Disk}, {"docker", g.Docker}} {
		if !guestSize.MatchString(f.size) {
			problems = append(problems, fmt.Sprintf("%s is %q, not a whole number of MiB, GiB or TiB, as 8GiB.", f.field, f.size))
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

// addressProblem says why the address is no guest's on the bridge, or returns nothing. The bridge
// holds the first address, and the broadcast and the network's own are no host's.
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
