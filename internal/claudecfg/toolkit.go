package claudecfg

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
)

// toolkitFile names the toolkit's marketplace, its source and the plugins that both sides take.
//
//go:embed files/toolkit.json
var toolkitFile []byte

type toolkitList struct {
	Marketplace struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	} `json:"marketplace"`
	Plugins []string `json:"plugins"`
}

// Toolkit adds the toolkit's marketplace for the user where claude lists none of its name. It
// installs each plugin that claude does not list as enabled at user scope. An install enables the
// plugin, a disabled one too, and every project of the user then has it on.
type Toolkit struct {
	M   effect.Machine
	CLI CLI
	// Marketplaces are the user's others, which come after the plugins' installs: one that fails
	// leaves the toolkit in place.
	Marketplaces Marketplaces
	// NeedsClaude plans nothing where claude is missing, for a side whose claude comes after this
	// run and which runs the units again then. Else the plan names every change.
	NeedsClaude bool
}

// installed is a plugin as claude lists it, its id being NAME@MARKETPLACE.
type installed struct {
	ID      string `json:"id"`
	Scope   string `json:"scope"`
	Enabled bool   `json:"enabled"`
}

func (c CLI) plugins(ctx context.Context) ([]installed, error) {
	out, err := c.plugin(ctx, "list", "--json")
	if err != nil {
		return nil, err
	}
	var all []installed
	if err := json.Unmarshal(out, &all); err != nil {
		return nil, fmt.Errorf("claude plugin list: %w", err)
	}
	return all, nil
}

// Plan reads what claude lists. Without claude, as in a dry run on a new machine, it lists nothing,
// so the plan names every change, but where it needs claude.
func (t Toolkit) Plan(ctx context.Context) ([]resource.Change, error) {
	var list toolkitList
	if err := json.Unmarshal(toolkitFile, &list); err != nil {
		return nil, err
	}
	mk := list.Marketplace
	var markets []Listed
	var plugins []installed
	if _, err := t.M.Stat(t.CLI.Bin); err == nil {
		if markets, err = t.CLI.Marketplaces(ctx); err != nil {
			return nil, err
		}
		if plugins, err = t.CLI.plugins(ctx); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	} else if t.NeedsClaude {
		return nil, nil
	}
	own := Marketplace{Name: mk.Name, Source: mk.Source}
	changes, err := Marketplaces{own}.adds(t.CLI, markets)
	if err != nil {
		return nil, err
	}
	for _, name := range list.Plugins {
		id := name + "@" + mk.Name
		on := false
		for _, p := range plugins {
			on = on || p.ID == id && p.Scope == "user" && p.Enabled
		}
		if !on {
			changes = append(changes, installPlugin{t.CLI, id})
		}
	}
	others, err := t.Marketplaces.without(own).adds(t.CLI, markets)
	if err != nil {
		return nil, err
	}
	return append(changes, others...), nil
}

type installPlugin struct {
	cli CLI
	id  string
}

func (c installPlugin) String() string {
	return "install and enable the plugin " + c.id + " for the user"
}

// Apply installs the plugin at user scope. claude enables it there, and an installed one it enables
// again; neither asks anything.
func (c installPlugin) Apply(ctx context.Context) error {
	_, err := c.cli.plugin(ctx, "install", "--json", "--scope", "user", c.id)
	return err
}
