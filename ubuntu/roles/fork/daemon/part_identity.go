package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zadykian/ws/ubuntu/handles"
)

// The keys of the seed, which cloud-init reads at a fork's first boot.
const (
	seedKey   = "cloud-init.network-config"
	vendorKey = "cloud-init.vendor-data"
	// forkSeed is DHCP on eth0 alone: a fork has no address in the host's slot, which the parent's holds.
	forkSeed = "version: 2\nethernets:\n  eth0:\n    dhcp4: true\n"
	// forkVendor runs nothing: the parent's would import the account's keys from GitHub again at
	// each fork's first boot, and the fork holds them already.
	forkVendor = "#cloud-config"
)

// identityPart gives a fork its own keys, seed, sockets and machine-id. Its fork device leads to
// its own directory as its id, and its tcp devices take its id. Its other sockets stay as the copy
// took them: its root ancestor's, as that one's id, which alone passes that one's directory.
func identityPart(s *Service) Part {
	return Part{
		Name: "identity",
		Copy: func(_ context.Context, plan *CopyPlan, f Fork) error {
			plan.Config[KeyID] = strconv.Itoa(f.ID)
			plan.Config[KeyParent] = f.Parent
			plan.Config[KeyLabel] = f.Label
			plan.Config[KeySeq] = "0"
			// Copy writes the birth last, so that a fork with none is a create that stopped halfway.
			plan.Config[KeyBorn] = ""
			plan.Config[KeyDirs] = ""
			if f.Dir != "" {
				dirs, err := json.Marshal([]string{f.Dir})
				if err != nil {
					return err
				}
				plan.Config[KeyDirs] = string(dirs)
			}
			for _, k := range []string{KeyGuard, KeyStarted, KeyStopped} {
				plan.Config[k] = ""
			}
			plan.Config[seedKey], plan.Config[vendorKey] = forkSeed, forkVendor
			own := strconv.Itoa(f.ID)
			for name, dev := range plan.Parent.Devices {
				if dev["type"] != "proxy" {
					continue
				}
				switch {
				case name == handles.Fork.Device:
					plan.Set(name, "connect", handles.Fork.Connect(filepath.Join(s.Dir, f.Name)))
				case !strings.HasPrefix(dev["connect"], "tcp:"):
					continue
				}
				plan.Set(name, "security.uid", own)
				plan.Set(name, "security.gid", own)
			}
			return nil
		},
		Created: func(ctx context.Context, f Fork) error { return newMachineID(ctx, s, f.Name) },
	}
}

// newMachineID writes a new /etc/machine-id into the stopped fork: a clone keeps its parent's, and
// cloud-init makes none.
func newMachineID(ctx context.Context, s *Service, name string) error {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	bounded, cancel := context.WithTimeout(ctx, editLimit)
	defer cancel()
	_, err := s.M.RunInput(bounded, []byte(hex.EncodeToString(id)+"\n"), "incus", "file", "push",
		"--uid", "0", "--gid", "0", "--mode", "0444", "-", name+"/etc/machine-id")
	return err
}
