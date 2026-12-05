package claudecfg

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/resource"
)

// A Marketplace is a plugin marketplace that claude takes for the user: the name that its own
// marketplace.json gives, as add takes none, and the source that add takes.
type Marketplace struct {
	Name, Source string
	// Key is the values' key that lists the marketplace, which its errors name. ws's own has none.
	Key string
}

// Marketplaces adds each marketplace whose name claude does not list. add clones a git source and
// declares the marketplace in claude's user settings; it needs no claude login.
type Marketplaces []Marketplace

// noRef is a source without its ref. A project may pin a marketplace at a ref, as ws's own
// settings pin the toolkit's. claude then lists it at that ref, and the source is the same.
func noRef(source string) string {
	base, _, _ := strings.Cut(Bare(source), "#")
	return base
}

// check fails where claude lists the marketplace's name from another source, as each run would
// then add it again.
func (mk Marketplace) check(listed []Listed) error {
	for _, l := range listed {
		if l.Name != mk.Name || noRef(l.Source()) == noRef(mk.Source) {
			continue
		}
		fix := "Remove it first"
		if mk.Key != "" {
			fix = "Give that source in " + mk.Key + ", or remove it first"
		}
		return fmt.Errorf("claude lists the marketplace %s from %s, not %s. %s, with claude plugin marketplace remove %s",
			mk.Name, l.Source(), mk.Source, fix, mk.Name)
	}
	return nil
}

// without leaves out mk itself, by its name and source, as the toolkit's own add covers it. A
// second add in one plan would run on a marketplace that claude then lists.
func (ms Marketplaces) without(mk Marketplace) Marketplaces {
	return slices.DeleteFunc(slices.Clone(ms), func(o Marketplace) bool {
		return o.Name == mk.Name && noRef(o.Source) == noRef(mk.Source)
	})
}

// adds plans an add of each marketplace that listed lacks, and checks the source of each other.
func (ms Marketplaces) adds(cli CLI, listed []Listed) ([]resource.Change, error) {
	var changes []resource.Change
	for _, mk := range ms {
		known := false
		for _, l := range listed {
			known = known || l.Name == mk.Name
		}
		if !known {
			changes = append(changes, addMarketplace{cli, mk})
		} else if err := mk.check(listed); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

type addMarketplace struct {
	cli CLI
	mk  Marketplace
}

func (c addMarketplace) String() string {
	return "add the plugin marketplace " + c.mk.Name + " from " + c.mk.Source
}

// Apply adds the marketplace at its default branch or its source's ref. It fails where the
// marketplace names itself otherwise, or where claude then lists another source, as a relative path
// made absolute. The next run's plan would fail on either, so this run fails now.
func (c addMarketplace) Apply(ctx context.Context) error {
	name, err := c.cli.AddMarketplace(ctx, c.mk.Source)
	if err != nil {
		return err
	}
	if name != c.mk.Name {
		err := fmt.Errorf("the marketplace from %s names itself %s, not %s", c.mk.Source, cmp.Or(name, "nothing"), c.mk.Name)
		if c.mk.Key != "" && name != "" {
			err = fmt.Errorf("%w. claude has added it as %s: give that name in %s", err, name, c.mk.Key)
		}
		return err
	}
	listed, err := c.cli.Marketplaces(ctx)
	if err != nil {
		return err
	}
	return c.mk.check(listed)
}
