package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine"
	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/fault"
	"github.com/zadykian/ws/ubuntu/roles/notify"
)

// unitName is a unit that the OnFailure drop-ins cover, as systemd names it: a mount's escapes
// keep their backslash, and the root's is -.mount.
var unitName = regexp.MustCompile(`^[A-Za-z0-9:_.@\\-]+\.(service|socket|mount)$`)

// sendCap bounds what send reads of its standard input; the bot sends 4000 runes of it at most.
const sendCap = 64 << 10

func newNotifyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("notify", "send the host's failures to its Telegram bot, from "+notify.EnvFile,
		notifySend(p), notifyTest(p), notifyUnit(p), notifyDoctor(p))
}

// notifySend returns ws ubuntu host notify send, which posts its standard input.
func notifySend(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "send",
		Short: "send standard input to the host's bot, the host's name first",
		Long: "It reads 64 KiB of standard input, and sends 4000 characters at most, the host's name first. It exits 1 where " +
			notify.EnvFile + " is missing, as on a host with no token, or where the send fails.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			b, err := loadBot(p)
			if err != nil {
				return err
			}
			text, err := io.ReadAll(io.LimitReader(c.InOrStdin(), sendCap))
			if err != nil {
				return err
			}
			if strings.TrimSpace(string(text)) == "" {
				return errors.New("nothing to send: standard input is empty")
			}
			return b.Send(c.Context(), strings.TrimRight(string(text), "\n"))
		},
	}
}

// notifyTest returns ws ubuntu host notify test, which proves the bot by one message.
func notifyTest(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "test",
		Short: "send one message to the host's bot, to prove its token and chat",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			b, err := loadBot(p)
			if err != nil {
				return err
			}
			return b.Send(c.Context(), "a test of ws's notifier")
		},
	}
}

// notifyUnit returns ws ubuntu host notify unit, which ws-notify@.service runs for a failed unit.
func notifyUnit(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "unit UNIT",
		Short: "send that a service, socket or mount failed, with systemd's result",
		Long: "ws-notify@.service runs it for each failed unit, by the OnFailure drop-ins. The message names the " +
			"unit and its result, as exit-code or signal, and holds no line of its log, which may hold a secret.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			unit := args[0]
			if !unitName.MatchString(unit) {
				return fmt.Errorf("%q is no service, socket or mount", unit)
			}
			b, err := loadBot(p)
			if err != nil {
				return err
			}
			result := "result unknown"
			if out, err := p.Machine.Run(c.Context(), "systemctl", "show", "-P", "Result", "--", unit); err == nil && strings.TrimSpace(string(out)) != "" {
				result = strings.TrimSpace(string(out))
			}
			return b.Send(c.Context(), fmt.Sprintf("%s failed (%s)", unit, result))
		},
	}
}

// notifyDoctor returns ws ubuntu host notify doctor, which the doctor's timer runs.
func notifyDoctor(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "run the doctor, print its report, and send a change of its verdict to the host's bot",
		Long: "It runs ws ubuntu host doctor --json, prints the report, and sends the host's bot a change of what " +
			"failed, by the checks' files in " + fault.Dir + ". " + notify.StateFile + " keeps what it last sent, so the same " +
			"fail sends once. It exits 0 on any verdict, and 1 where the doctor gave no report.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid != 0 {
				return errors.New("run it as root")
			}
			if err := ubuntu(p.Machine); err != nil {
				return err
			}
			if err := fault.Clear(c.Context(), p.Machine); err != nil {
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "the last run's subjects may stand: %v\n", err)
			}
			out, code, err := doctorRun(c.Context(), p, true)
			if _, werr := c.OutOrStdout().Write(out); werr != nil {
				return werr
			}
			faults, checked := notify.Verdict(out, code)
			if err != nil {
				faults, checked = []notify.Fault{{Name: notify.NoReport}}, false
				_, _ = fmt.Fprintf(c.ErrOrStderr(), "the doctor gave no report: %v\n", err)
			}
			addSubjects(c.ErrOrStderr(), p, faults)
			_, _ = fmt.Fprintln(c.ErrOrStderr(), verdictLine(faults))
			if err := sendVerdict(c, p, faults, checked); err != nil {
				return err
			}
			if len(faults) == 1 && faults[0].Name == notify.NoReport {
				return engine.ExitStatus{Code: 1}
			}
			return nil
		},
	}
}

// addSubjects gives each fault the subjects that its check wrote. A failed read leaves the name
// alone, as the message must still go.
func addSubjects(w io.Writer, p enginecli.Env, faults []notify.Fault) {
	for i := range faults {
		subjects, err := fault.Read(p.Machine, faults[i].Name)
		if err != nil {
			_, _ = fmt.Fprintf(w, "the check %s goes with no subject: %v\n", faults[i].Name, err)
			continue
		}
		faults[i].Subjects = subjects
	}
}

// sendVerdict sends faults where they differ from the last verdict sent, and keeps them once sent.
// A failed send keeps the old verdict, so that the next run sends again, and fails nothing.
func sendVerdict(c *cobra.Command, p enginecli.Env, faults []notify.Fault, checked bool) error {
	b, ok, err := notify.Load(p.Machine, notify.HostName(p.Machine))
	if err != nil {
		return err
	}
	if !ok {
		_, err := fmt.Fprintf(c.ErrOrStderr(), "no bot: %s is missing, so nothing is sent\n", notify.EnvFile)
		return err
	}
	change, err := notify.Changed(p.Machine, faults, checked)
	if err != nil || change.None() {
		return err
	}
	if err := b.Send(c.Context(), notify.Message(faults, change)); err != nil {
		_, err = fmt.Fprintf(c.ErrOrStderr(), "the verdict goes unsent, and the next run sends it: %v\n", err)
		return err
	}
	if err := notify.Keep(p.Machine, change.Stand); err != nil {
		return err
	}
	_, err = fmt.Fprintln(c.ErrOrStderr(), "the verdict is sent to the host's bot")
	return err
}

// verdictLine is the verdict in one line of the journal's, which CI's case reads.
func verdictLine(faults []notify.Fault) string {
	if len(faults) == 0 {
		return "the doctor passes"
	}
	return "the doctor fails: " + strings.Join(notify.Names(faults), ", ")
}

// loadBot reads the host's bot, as root on Ubuntu. A host with no file has no bot, which fails.
func loadBot(p enginecli.Env) (notify.Bot, error) {
	if p.Euid != 0 {
		return notify.Bot{}, errors.New("run it as root")
	}
	if err := ubuntu(p.Machine); err != nil {
		return notify.Bot{}, err
	}
	b, ok, err := notify.Load(p.Machine, notify.HostName(p.Machine))
	if err != nil {
		return notify.Bot{}, err
	}
	if !ok {
		return notify.Bot{}, fmt.Errorf("no bot: %s is missing, as the host's secrets hold no %s", notify.EnvFile, notify.TokenVar)
	}
	return b, nil
}
