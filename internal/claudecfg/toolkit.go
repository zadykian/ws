package claudecfg

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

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

// noRef is a source without its ref. A project may pin the marketplace at a ref, as ws's own
// settings do, and claude then lists it at that ref: the toolkit's source is the same.
func noRef(source string) string {
	base, _, _ := strings.Cut(Bare(source), "#")
	return base
}

// Plan reads what claude lists. Without claude, as in a dry run on a new machine, it lists nothing,
// so the plan names every change.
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
	}
	var changes []resource.Change
	known := false
	for _, l := range markets {
		if l.Name != mk.Name {
			continue
		}
		if noRef(l.Source()) != noRef(mk.Source) {
			return nil, fmt.Errorf("claude lists the marketplace %s from %s, not %s. Remove it first, with claude plugin marketplace remove %s",
				mk.Name, l.Source(), mk.Source, mk.Name)
		}
		known = true
	}
	if !known {
		changes = append(changes, addToolkit{t.CLI, mk.Name, mk.Source})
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
	return changes, nil
}

type addToolkit struct {
	cli          CLI
	name, source string
}

func (c addToolkit) String() string {
	return "add the plugin marketplace " + c.name + " from " + c.source
}

// Apply adds the marketplace at its default branch, and fails where it names itself otherwise, as
// the plugins' ids would then name no marketplace.
func (c addToolkit) Apply(ctx context.Context) error {
	name, err := c.cli.AddMarketplace(ctx, c.source)
	if err != nil {
		return err
	}
	if name != c.name {
		return fmt.Errorf("the marketplace from %s names itself %s, not %s", c.source, cmp.Or(name, "nothing"), c.name)
	}
	return nil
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
