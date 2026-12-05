package setup

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/zadykian/ws/engine/core/effect"
)

// StatusDiffers asks mise's bootstrap status, in the config that args name, for what its plan leaves
// out, as a [dotfiles] merge. --missing exits 1 for a difference and for an error alike, so --json
// tells them apart: a difference prints its report first, and an error prints none.
func StatusDiffers(ctx context.Context, m effect.Machine, out effect.Out, args ...string) (bool, error) {
	status := append(slices.Clip(args), "bootstrap", "status", "--missing")
	stdout, err := m.Run(ctx, MisePath, append(slices.Clip(status), "--json")...)
	if err == nil {
		return false, nil
	}
	var exit interface{ ExitCode() int }
	var report map[string]json.RawMessage
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || json.Unmarshal(stdout, &report) != nil {
		return false, err
	}
	out.Say("mise's status differs from the config, which its plan does not cover:")
	// The table names what differs. Its exit is the difference again.
	_ = m.PassInput(ctx, nil, MisePath, status...)
	return true, nil
}
