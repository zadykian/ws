package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/ubuntu/roles/notify"
)

// sendCap bounds what send reads of its standard input; the bot sends 4000 runes of it at most.
const sendCap = 64 << 10

func newNotifyCmd(p enginecli.Env) *cobra.Command {
	return enginecli.Group("notify", "send the host's failures to its Telegram bot, from "+notify.EnvFile,
		notifySend(p), notifyTest(p))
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
