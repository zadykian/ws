package cli

import (
	"context"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/roles/wifi"
)

// newWifiCmd returns ws ubuntu host wifi, which the wifi role's unit runs.
func newWifiCmd(p enginecli.Env) *cobra.Command {
	return procedure("wifi", "turn power save off on each wireless link",
		"It reads each link's power save by iw, and turns it off where on. The wifi role's udev rule turns "+
			"it off on each link that the kernel adds after.",
		func(context.Context, effect.Out) ([]resource.Resource, error) {
			return []resource.Resource{wifi.PowerSave(p.Machine)}, nil
		})
}
