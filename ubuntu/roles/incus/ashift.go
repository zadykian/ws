package incus

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
)

const (
	// AshiftParameter is the loaded module's floor of a new vdev's ashift.
	AshiftParameter = "/sys/module/zfs/parameters/zfs_vdev_min_auto_ashift"
	// minAshift is 4 KiB sectors, which an SSD takes best.
	minAshift = 12
)

// Ashift is the step of ws ubuntu host incus ashift. It raises the loaded module's floor to 12, as
// the option of modprobe.d holds from the module's next load alone. With no module loaded, the
// option holds as the pool's create loads it.
func Ashift(m effect.Machine) resource.Resource { return ashift{m: m} }

type ashift struct{ m effect.Machine }

func (a ashift) Plan(context.Context) ([]resource.Change, error) {
	text, err := a.m.ReadFile(AshiftParameter)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil {
		return nil, fmt.Errorf("%s holds %q, no number", AshiftParameter, text)
	}
	if n >= minAshift {
		return nil, nil
	}
	return []resource.Change{raiseAshift{m: a.m, from: n}}, nil
}

type raiseAshift struct {
	m    effect.Machine
	from int
}

func (r raiseAshift) String() string {
	return fmt.Sprintf("raise zfs's ashift floor from %d to %d", r.from, minAshift)
}

func (r raiseAshift) Apply(context.Context) error {
	return r.m.WriteFile(AshiftParameter, []byte(strconv.Itoa(minAshift)+"\n"), 0o644)
}
