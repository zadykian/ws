package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// failed starts the state of a unit whose plan failed, which the plugin's hook looks for.
const failed = "fails: "

// everyUnit stands for every unit of the side, in place of their names. No unit has it, as each name
// is KIND/NAME. mise's config holds it alone, so ws alone knows which units a side has.
const everyUnit = "units"

// unitArgs takes units, each by its name, or everyUnit alone.
func unitArgs(c *cobra.Command, args []string) error {
	if len(args) > 1 && slices.Contains(args, everyUnit) {
		return errors.New(everyUnit + " names every unit: give it alone")
	}
	return cobra.MinimumNArgs(1)(c, args)
}

func unitRead(p Env, ss sides) *cobra.Command {
	c := &cobra.Command{
		Use:   "read {" + everyUnit + " | UNIT...}",
		Short: "print each unit's state: " + InSync + ", or the first change that write would make",
		Long: "It plans each UNIT and the units it waits on, and applies nothing. Its line for each UNIT " +
			"on stdout gives a state: " + InSync + ", its first change, \"after UNIT\" behind a unit with " +
			"changes, or \"fails: \" and why. \"" + everyUnit + "\" plans every unit of the side and prints one " +
			"line: " + InSync + ", or each unit that is due or that fails, by name.",
		Args: unitArgs,
	}
	wholePlan := c.Flags().Bool("whole-plan", false, "fail each UNIT where they lack a unit of the specs with a change")
	c.RunE = func(c *cobra.Command, names []string) error {
		if names[0] == everyUnit {
			return readEvery(c, p, ss)
		}
		if p.Getenv(NamesOnly) == "1" {
			return unreadEach(c, names)
		}
		s, err := ss.pick(p.Pwd)
		if err != nil && *wholePlan {
			// mise runs in no side's run directory, which loads none of the specs' lines.
			return failEach(c, names, err)
		}
		if err != nil {
			return err
		}
		if err := s.refuse(p); err != nil {
			return err
		}
		r, err := loadUnits(c, p, s)
		defer r.term.Flush()
		if err != nil {
			return err
		}
		if why := r.outsideRun(p.Pwd); *wholePlan && why != "" {
			// Such a run would skip every role, so the read fails each line, in sync or not.
			var sb strings.Builder
			for _, name := range names {
				sb.WriteString(name + "\tfails: " + why + "\n")
			}
			_, err = fmt.Fprint(c.OutOrStdout(), sb.String())
			return err
		}
		var missing []string
		if *wholePlan {
			missing = lacking(r.all, names)
		}
		units, err := r.closure(append(slices.Clone(names), missing...))
		if err != nil {
			return err
		}
		reports, err := step.Read(c.Context(), kind.Steps(units))
		if err != nil {
			return err
		}
		state := map[string]string{}
		for _, rep := range reports {
			state[rep.Step] = unitState(rep)
		}
		var due []string
		// mise reads the lines again before it installs, without those in sync, so a lacking unit
		// in sync passes.
		for _, u := range missing {
			if state[u] != InSync {
				due = append(due, manager+":"+u)
			}
		}
		if len(due) > 0 {
			for _, name := range names {
				state[name] = "fails: mise's plan lacks " + strings.Join(due, ", ") +
					": add each to [bootstrap.packages], or run mise in " + r.runDir()
			}
		}
		var sb strings.Builder
		for _, name := range names {
			sb.WriteString(name + "\t" + state[name] + "\n")
		}
		_, err = fmt.Fprint(c.OutOrStdout(), sb.String())
		return err
	}
	return c
}

// readEvery prints the state of the side's units as one line. Where mise runs in no run directory of
// the side, or the side has no unit, that line fails: such a run would set up nothing and pass.
func readEvery(c *cobra.Command, p Env, ss sides) error {
	say := func(state string) error {
		_, err := fmt.Fprintf(c.OutOrStdout(), "%s\t%s\n", everyUnit, state)
		return err
	}
	s, err := ss.pick(p.Pwd)
	if err != nil {
		return say(failed + err.Error())
	}
	if err := s.refuse(p); err != nil {
		return err
	}
	r, err := loadUnits(c, p, s)
	defer r.term.Flush()
	if err != nil {
		return err
	}
	if why := r.outsideRun(p.Pwd); why != "" {
		return say(failed + why)
	}
	if err := r.holdsUnits(); err != nil {
		return say(failed + err.Error())
	}
	reports, err := step.Read(c.Context(), kind.Steps(r.all))
	if err != nil {
		return err
	}
	return say(sideState(reports))
}

// sideState is the reports of a side's units as one line: InSync, or each unit that is due with its
// first change. Where a plan failed, it names each unit that failed and why.
func sideState(reports []step.Report) string {
	var due, fails []string
	for _, r := range reports {
		state := unitState(r)
		if why, ok := strings.CutPrefix(state, failed); ok {
			fails = append(fails, r.Step+" "+why)
		} else if state != InSync {
			due = append(due, r.Step+" "+state)
		}
	}
	switch {
	case len(fails) > 0:
		return failed + strings.Join(fails, "; ")
	case len(due) > 0:
		return fmt.Sprintf("%d due: %s", len(due), strings.Join(due, "; "))
	}
	return InSync
}

// unreadEach prints each unit as unread, not in sync, so that a plan that meets it shows a change
// on each unit and never exits 0.
func unreadEach(c *cobra.Command, names []string) error {
	var sb strings.Builder
	for _, name := range names {
		sb.WriteString(name + "\tunread: " + NamesOnly + "=1\n")
	}
	_, err := fmt.Fprint(c.OutOrStdout(), sb.String())
	return err
}

func failEach(c *cobra.Command, names []string, why error) error {
	var sb strings.Builder
	for _, name := range names {
		sb.WriteString(name + "\tfails: " + why.Error() + "\n")
	}
	_, err := fmt.Fprint(c.OutOrStdout(), sb.String())
	return err
}

// sameDir reports whether a and b name one directory, through any link. A path that does not
// resolve is compared as written.
func sameDir(a, b string) bool {
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return resolve(a) == resolve(b)
}

// lacking returns each unit of all that names lacks. With names every line of mise's plan, such a
// unit is one that no run sets up, as mise plans the lines alone. The check sits in the read, as a
// call of mise from within mise's read would call the hook again.
func lacking(all []kind.Unit, names []string) []string {
	var missing []string
	for _, u := range kind.Names(all) {
		if !slices.Contains(names, u) {
			missing = append(missing, u)
		}
	}
	return missing
}

// unitState is a unit's report as one line: what it waits on, why its plan failed, the first
// change it would make, or InSync. A failure goes before the changes, as mise must fail the plan.
func unitState(r step.Report) string {
	if r.After != "" {
		return "after " + r.After
	}
	if r.Err != nil {
		line, _, _ := strings.Cut(r.Err.Error(), "\n")
		return failed + line
	}
	if len(r.Changes) == 0 {
		return InSync
	}
	line, _, _ := strings.Cut(r.Changes[0].Text, "\n")
	if more := len(r.Changes) - 1; more > 0 {
		line += fmt.Sprintf(" (+%d more)", more)
	}
	return line
}

func unitWrite(p Env, ss sides) *cobra.Command {
	c := &cobra.Command{
		Use:   "write {" + everyUnit + " | UNIT...}",
		Short: "apply the units, in the order they run",
		Long: "\"" + everyUnit + "\" is every unit of the side. The UNITs run in the order of the specs, whatever the order given. A unit that a UNIT waits " +
			"on is left out unless named, and each UNIT behind a unit that still has changes is skipped " +
			"and fails the write.",
		Args: unitArgs,
	}
	dry := c.Flags().Bool("dry-run", false, "plan the units and apply none")
	c.RunE = func(c *cobra.Command, names []string) error {
		s, err := ss.pick(p.Pwd)
		if err != nil {
			return err
		}
		if err := s.refuse(p); err != nil {
			return err
		}
		r, err := loadUnits(c, p, s)
		defer r.term.Flush()
		if err != nil {
			return err
		}
		if names[0] == everyUnit {
			if err := r.holdsUnits(); err != nil {
				return err
			}
			names = kind.Names(r.all)
		}
		units, err := r.closure(names)
		if err != nil {
			return err
		}
		w := &written{Observer: step.Printer{Out: r.out}, named: map[string]bool{}}
		for _, n := range names {
			w.named[n] = true
		}
		_, err = step.RunWith(c.Context(), kind.Steps(units), step.Options{Observer: w, Check: *dry,
			LeftOut: func(name string) bool { return !w.named[name] }})
		if err != nil {
			return err
		}
		verb, done := "changed", "none"
		if *dry {
			verb = "would change"
		}
		if len(w.changed) > 0 {
			done = strings.Join(w.changed, ", ")
		}
		r.out.Say("%s: %s", verb, done)
		if len(w.behind) > 0 && !*dry {
			return fmt.Errorf("skipped %s: write the unit it waits on too", strings.Join(w.behind, ", "))
		}
		return nil
	}
	return c
}

// written follows a write: the named units that changed, and those that a unit left out kept
// back. A tool that called the write would count those done, so they fail it.
type written struct {
	step.Observer
	named   map[string]bool
	changed []string
	behind  []string
}

func (w *written) Observe(e step.Event) {
	switch {
	case e.Kind == step.Done && !e.LeftOut && len(e.Changes) > 0:
		w.changed = append(w.changed, e.Step)
	case e.Kind == step.Skipped && e.After != "" && w.named[e.Step]:
		w.behind = append(w.behind, e.Step+" (after "+e.After+")")
	}
	w.Observer.Observe(e)
}
