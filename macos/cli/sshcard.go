package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/macos/internal/card"
)

// newSSHCardCmd returns ws macos ssh card, the doctor's check of gpg's agent.
func newSSHCardCmd(p enginecli.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "card",
		Short: "print the name of the first card of WS_KEYS that gpg's agent lists",
		Long: "It asks for no PIN and no touch, as it signs nothing. It exits 1 where no agent answers, or the " +
			"agent lists none of the cards.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if p.Euid == 0 {
				return errors.New("run it as yourself, not root")
			}
			home := p.Getenv("HOME")
			if home == "" {
				return errors.New("HOME is not set")
			}
			cards, err := card.Read(p.Getenv)
			if err != nil {
				return err
			}
			key, err := card.Listed(c.Context(), p.Machine, home, cards)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(c.OutOrStdout(), key.Name)
			return err
		},
	}
}
