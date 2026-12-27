package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/setup"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
	"github.com/zadykian/ws/ubuntu/work"
)

// UpdateSetups is the setup that ws update ends in on Ubuntu, the guest's or the host's. The side's
// env in the miserc, which a setup wrote, picks it. A machine with no miserc has run none, so the
// update runs no setup there.
func UpdateSetups() enginecli.Setups { return updateSetups(daemon.RootSocket) }

// updateSetups is UpdateSetups where the host's own socket of the fork service is socket.
func updateSetups(socket string) enginecli.Setups {
	names := []string{"ws ubuntu guest setup", "ws ubuntu host setup"}
	return enginecli.Setups{
		Names: names,
		Pick: func(m effect.Machine, cutWork bool) ([]string, error) {
			envs, err := setup.SideEnvs(m)
			if err != nil || len(envs) == 0 {
				return nil, err
			}
			if len(envs) != 1 || (envs[0] != "guest" && envs[0] != "host") {
				return nil, fmt.Errorf("%s names the envs %v, not guest or host alone: "+
					"run %s to write it again", setup.MisercPath, envs, strings.Join(names, " or "))
			}
			args := []string{"ubuntu", envs[0], "setup"}
			if cutWork && envs[0] == "host" {
				args = append(args, "--"+enginecli.CutWorkFlag)
			}
			return args, nil
		},
		// A machine of no side has had no setup, so nothing there is ws's to cut.
		Idle: func(ctx context.Context, m effect.Machine) error {
			envs, err := setup.SideEnvs(m)
			if err != nil || len(envs) == 0 {
				return err
			}
			if slices.Contains(envs, "guest") {
				return busy(work.Guest(m))
			}
			return busy(work.Host(ctx, m, socket))
		},
	}
}
