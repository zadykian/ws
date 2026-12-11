package kind

import (
	"errors"
	"fmt"

	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/locale"
	"github.com/zadykian/ws/engine/core/resource/swap"
	"github.com/zadykian/ws/engine/core/resource/timezone"
)

// The states of the system's own settings. Each takes a hint, which ends the refusal of a value
// that only the plan can check, as against the locales glibc lists: how to give another.

// localeState is the locale Name, generated and the system's (locale.Locale).
type localeState struct {
	// Name is the locale, generated where locale -a lacks it, and set as LANG. A name that glibc's
	// SUPPORTED lacks fails the plan. A locale state takes it.
	Name string `toml:"name"`
	// Hint ends the refusal of Name.
	Hint string `toml:"hint"`
}

func (s localeState) resource(e Env) (resource.Resource, error) {
	if s.Name == "" {
		return nil, errors.New("a locale state takes a name")
	}
	return locale.Locale{M: e.M, Name: s.Name, Hint: s.Hint}, nil
}

// timezoneState is the time zone Name (timezone.Zone).
type timezoneState struct {
	// Name is the zone, a path below /usr/share/zoneinfo, which /etc/localtime links to. A name
	// that is no such path fails the load, and one that is no zone file the plan.
	Name string `toml:"name"`
	// Hint ends the refusal of Name.
	Hint string `toml:"hint"`
}

func (s timezoneState) resource(e Env) (resource.Resource, error) {
	if err := timezone.Check(s.Name); err != nil {
		return nil, joinHint(err, s.Hint)
	}
	return timezone.Zone{M: e.M, Name: s.Name, Hint: s.Hint}, nil
}

// swapState is the one swap, a zram device (swap.Zram). The kernel's swap is the host's in a
// container, where zram's generator does nothing, so a spec turns the unit off there.
type swapState struct {
	// SizeMiB is the device's size in MiB, the RAM rounded up to a whole GiB where unset, and no
	// device at 0. A size below 0 fails the load. The plan fails where swapping the other areas
	// off would bring back more than half the memory available.
	SizeMiB *int `toml:"size_mib"`
	// Hint ends the refusal of SizeMiB.
	Hint string `toml:"hint"`
}

func (s swapState) resource(e Env) (resource.Resource, error) {
	if s.SizeMiB != nil && *s.SizeMiB < 0 {
		return nil, joinHint(fmt.Errorf("size_mib %d is no size: it takes a whole number of MiB, or 0 for none", *s.SizeMiB), s.Hint)
	}
	return swap.Zram{M: e.M, U: e.U, SizeMiB: s.SizeMiB}, nil
}

// joinHint ends err with the hint, where the state gives one.
func joinHint(err error, hint string) error {
	if hint == "" {
		return err
	}
	return errors.New(err.Error() + ". " + hint)
}
