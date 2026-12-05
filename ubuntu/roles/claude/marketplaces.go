package claude

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/values"
)

// Marketplaces adds claude's plugin marketplaces for the user. claude plugin marketplace add takes
// a source and no name: a marketplace bears the name its own marketplace.json gives. So it adds
// each name claude does not list, and fails where the marketplace added names itself otherwise, as
// each run would add it again. add clones a git source and declares the marketplace in claude's
// user settings; it needs no claude login.
type Marketplaces struct {
	M    effect.Machine
	User account.User
	List []values.Marketplace
}

// userCLI runs claude as the user, from its native install, in the home and from a cleared env.
func userCLI(m effect.Machine, user account.User) claudecfg.CLI {
	return claudecfg.CLI{Bin: user.Home + "/.local/bin/claude", Output: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return user.Output(ctx, m, name, args...)
	}}
}

func (p Marketplaces) cli() claudecfg.CLI { return userCLI(p.M, p.User) }

type addMarketplace struct {
	p  Marketplaces
	mk values.Marketplace
}

func (c addMarketplace) String() string {
	return "add the plugin marketplace " + c.mk.Name + " from " + c.mk.Source
}

// Apply adds the marketplace. It lists the marketplaces after, as claude lists some sources in
// another form than add took them, such as a relative path made absolute. The next run's check
// would fail on such a one, so this run fails now.
func (c addMarketplace) Apply(ctx context.Context) error {
	cli := c.p.cli()
	name, err := cli.AddMarketplace(ctx, c.mk.Source)
	if err != nil {
		return err
	}
	if name != c.mk.Name {
		return fmt.Errorf("the marketplace from %s names itself %s, not %s. claude has added it as %s: give that name in WS_CLAUDE_MARKETPLACES",
			c.mk.Source, name, c.mk.Name, name)
	}
	all, err := cli.Marketplaces(ctx)
	if err != nil {
		return err
	}
	return claudecfg.CheckSource(all, c.mk.Name, c.mk.Source)
}

// Plan lists the marketplaces claude knows, checks each known one against its source, and plans an
// add for each other. Without claude, as in a dry run on a new machine, it lists none, so the plan
// names every marketplace.
func (p Marketplaces) Plan(ctx context.Context) ([]resource.Change, error) {
	cli := p.cli()
	var all []claudecfg.Listed
	if _, err := p.M.Stat(cli.Bin); err == nil {
		if all, err = cli.Marketplaces(ctx); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var changes []resource.Change
	for _, mk := range p.List {
		known := false
		for _, l := range all {
			known = known || l.Name == mk.Name
		}
		if !known {
			changes = append(changes, addMarketplace{p, mk})
		} else if err := claudecfg.CheckSource(all, mk.Name, mk.Source); err != nil {
			return nil, err
		}
	}
	return changes, nil
}
