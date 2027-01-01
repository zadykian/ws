package secrets

import (
	"context"
	"fmt"
	"io"

	"github.com/zadykian/ws/engine/core/effect"
)

// HostKeys changes what the secrets repository holds for a host. ws macos servers enroll registers
// its deploy key, and ws macos servers remove deletes it and gives the fleet a new key.
type HostKeys struct {
	M      effect.Machine
	Getenv func(string) string
	// Out takes what the change says, the pull request's link among it.
	Out io.Writer
	// KeyFile is fnox's age key file, whose stub the Nano's PIN and touch open.
	KeyFile string
	// Confirm shows what Deploy takes from other hosts, where it takes a deploy key. Its error stops
	// Deploy, and nothing changes. nil asks nothing.
	Confirm func(context.Context, Taking) error
}

// deleteKey deletes the deploy key k of the repository and says so.
func (h HostKeys) deleteKey(ctx context.Context, repo Repo, k DeployKey) error {
	if err := deleteDeployKey(ctx, h.M, GH, repo.Slug(), k.ID); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(h.Out, "deleted the deploy key %s of %s\n", k.Title, repo.Slug())
	return nil
}
