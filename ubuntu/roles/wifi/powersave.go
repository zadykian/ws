// Package wifi keeps a host's wireless links out of power save, which delays each packet that comes
// in. netplan, networkd and wpa_supplicant set none of it: the kernel's switch is iw's.
package wifi

import (
	"context"
	"fmt"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/resource"
)

// PowerSave is the step of ws ubuntu host wifi: power save off on each wireless link there now.
// The role's udev rule turns it off on each link that the kernel adds after, at a boot too.
func PowerSave(m effect.Machine) resource.Resource { return powerSave{m: m} }

type powerSave struct{ m effect.Machine }

// iw prints a link's power save as one of these.
const (
	saveOn  = "Power save: on"
	saveOff = "Power save: off"
)

func (p powerSave) Plan(ctx context.Context) ([]resource.Change, error) {
	links, err := kind.WirelessLinks(p.m)
	if err != nil {
		return nil, err
	}
	var changes []resource.Change
	for _, link := range links {
		out, err := p.m.Run(ctx, "iw", "dev", link, "get", "power_save")
		if err != nil {
			return nil, fmt.Errorf("iw reads no power save of %s: %w", link, err)
		}
		switch text := strings.TrimSpace(string(out)); text {
		case saveOff:
		case saveOn:
			changes = append(changes, saveOffOn{m: p.m, link: link})
		default:
			return nil, fmt.Errorf("iw prints %q for the power save of %s, neither on nor off", text, link)
		}
	}
	return changes, nil
}

// saveOffOn turns power save off on one link.
type saveOffOn struct {
	m    effect.Machine
	link string
}

func (s saveOffOn) String() string { return "turn power save off on " + s.link }

func (s saveOffOn) Apply(ctx context.Context) error {
	if _, err := s.m.RunRoot(ctx, "iw", "dev", s.link, "set", "power_save", "off"); err != nil {
		return fmt.Errorf("iw sets no power save on %s: %w", s.link, err)
	}
	return nil
}
