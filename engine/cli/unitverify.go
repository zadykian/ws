package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/kind"
)

// manager is mise's package manager for ws's units: the plugin's name, which prefixes each unit in
// [bootstrap.packages].
const manager = "ws"

// NamesOnly is the variable that makes ws unit read print each unit as unread, with no plan. ws unit
// verify sets it for mise's read, which needs the names alone.
const NamesOnly = "WS_UNIT_READ"

// miseStatus is what mise bootstrap packages status --json prints: each package manager by name,
// whether mise loaded it, and the packages that the config asks of it.
type miseStatus map[string]struct {
	Available bool `json:"available"`
	Packages  []struct {
		Package string `json:"package"`
	} `json:"packages"`
}

// unitVerify returns ws unit verify.
func unitVerify(p Env, ss sides) *cobra.Command {
	return &cobra.Command{
		Use:   "verify",
		Short: "fail where mise's plan lacks a unit of the specs",
		Long: "It reads mise's packages, by mise bootstrap packages status --json, and fails where the ws " +
			"plugin is not loaded or a unit of the specs is not among its packages: mise drops a refused " +
			"plugin's units with no error. It fails too where ws runs outside the side's run directory, " +
			"which mise must run in. It reads the names alone: it sets " + NamesOnly + "=names for mise's read, " +
			"which ws unit read answers with no plan. It changes nothing. Where each unit is there, it prints a line " +
			"that does not change.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			s, err := ss.pick(p.Pwd)
			if err != nil {
				return err
			}
			r, err := loadUnits(c, p, s)
			defer r.term.Flush()
			if err != nil {
				return err
			}
			if why := r.outsideRun(p.Pwd); why != "" {
				return errors.New(why)
			}
			// The variable reaches the plugin's hook through mise, so that the hook reads names alone:
			// the check needs no unit's state.
			text, err := p.Machine.Run(c.Context(), "env", NamesOnly+"=names",
				"mise", "bootstrap", "packages", "status", "--json")
			if notFound(err) {
				return errors.New("mise is not on PATH")
			}
			if err != nil {
				return fmt.Errorf("reading mise's packages: %w", err)
			}
			missing, err := unplanned(text, kind.Names(r.all), r.runDir())
			if err != nil {
				return err
			}
			if len(missing) > 0 {
				return fmt.Errorf("mise's plan lacks %s: add each to [bootstrap.packages], or run mise in %s",
					strings.Join(missing, ", "), r.runDir())
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), "ws units: none missing")
			return err
		},
	}
}

// notFound reports whether err is mise missing: exec's own, or the 127 that env exits with where it
// finds no command.
func notFound(err error) bool {
	var ee *exec.ExitError
	return errors.Is(err, exec.ErrNotFound) || errors.As(err, &ee) && ee.ExitCode() == 127
}

// unplanned returns the units, as mise names them, that mise's status lacks. A ws manager that mise
// did not load is an error, as each unit is then missing. It names runDir too, as a run outside it
// loads no line of ws's.
func unplanned(status []byte, units []string, runDir string) ([]string, error) {
	var st miseStatus
	if err := json.Unmarshal(status, &st); err != nil {
		return nil, fmt.Errorf("reading mise's packages: %w", err)
	}
	ws, ok := st[manager]
	if !ok || !ws.Available {
		return nil, fmt.Errorf("mise has no %s plugin loaded: link /opt/ws/plugins/%s, root's alone, where "+
			"mise finds a system plugin, as setup does, or run mise in %s", manager, manager, runDir)
	}
	planned := map[string]bool{}
	for _, pkg := range ws.Packages {
		planned[pkg.Package] = true
	}
	var missing []string
	for _, u := range units {
		if !planned[u] {
			missing = append(missing, manager+":"+u)
		}
	}
	return missing, nil
}
