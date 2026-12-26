package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/kind"
	fans "github.com/zadykian/ws/ubuntu/roles/fans/daemon"
	"github.com/zadykian/ws/ubuntu/values"
)

// fansConfig is the config of ws ubuntu host fans, which the fans role writes.
const fansConfig = "/etc/ws/fans.json"

// newFansCmd returns ws ubuntu host fans: the board's fans on the curves of the config, until
// SIGTERM or SIGINT, then back on the board's own curves. Its log goes to stderr, the journal's.
func newFansCmd(p enginecli.Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fans [CONFIG]",
		Short: "drive the board's fans on the curves of CONFIG until SIGTERM",
		Long:  "CONFIG is the file that the fans role writes, " + fansConfig + " by default.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path := fansConfig
			if len(args) == 1 {
				path = args[0]
			}
			cfg, err := readFans(p.Machine, path)
			if err != nil {
				return err
			}
			return fansRun(c.Context(), cfg, c.ErrOrStderr())
		},
	}
	cmd.AddCommand(newFansCheckCmd(p))
	return cmd
}

// newFansCheckCmd returns ws ubuntu host fans check, which the doctor's check fans runs.
func newFansCheckCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "fail where the board's fan driver is not loaded, or a header or a hwmon sensor cannot be read",
		Long: "It reads each header and each hwmon sensor that " + fansConfig + " names, prints a line for each " +
			"that fails, and exits 1 where any does. It leaves the GPU's sensor to ws ubuntu host nvidia check. " +
			"A board of another vendor than WS_FANS_BOARD_VENDOR passes with a note.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			v, err := values.ReadHost(p.Machine, hostVars)
			if err != nil {
				return err
			}
			// The when of the role's units (ubuntu/roles/fans/units.toml.tmpl).
			off, err := kind.Off(c.Context(), p.Machine, "host", map[string]string{"board_vendor": v.Fans.BoardVendor})
			if err != nil {
				return err
			}
			if off != "" {
				return offNote(c.OutOrStdout(), "fans", off)
			}
			cfg, err := readFans(p.Machine, fansConfig)
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("%w: run ws ubuntu host setup, which writes it", err)
			}
			if err != nil {
				return err
			}
			problems, err := fans.Unreadable(p.Machine, cfg)
			if err != nil {
				return err
			}
			return verdict(c.OutOrStdout(), problems, "fans: the board's driver is loaded, and each header and hwmon sensor reads")
		},
	}
}

// readFans reads the daemon's config at path, and names the path where the daemon would refuse it.
func readFans(m effect.Machine, path string) (fans.Config, error) {
	data, err := m.ReadFile(path)
	if err != nil {
		return fans.Config{}, err
	}
	cfg, err := fans.Parse(data)
	if err != nil {
		return fans.Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// fansRun reads the GPUs by nvidia-smi and runs the daemon until a signal.
func fansRun(ctx context.Context, cfg fans.Config, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	log := func(line string) { _, _ = fmt.Fprintln(stderr, line) }
	return fans.OnHost(ctx, cfg, log)
}
