// Package setup holds the first steps of setting a machine up, which the server and the Mac
// share. They are mise at the release ws pins, and the files in /etc/mise that name the machine's
// side and trust ws's tree. Each step is a resource, so that a plan reports it before any write.
package setup

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/fetch"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/engine/core/step"
)

// MisePath is where ws puts mise's binary.
const MisePath = "/usr/local/bin/mise"

// The release's archive waits beside MisePath, and unpacks into a directory there, so that the
// binary's move into place is a rename. Both are hidden, and go once mise is in place.
var (
	miseArchive = path.Join(path.Dir(MisePath), ".mise.tar.zst")
	miseStaging = path.Join(path.Dir(MisePath), ".mise.staging")
)

// MiseRelease is a release of mise: its version and the SHA-256 of its .tar.zst for each target,
// in hex.
type MiseRelease struct {
	Version string
	Sums    map[string]string
}

// PinnedMise is the release ws installs. Where mise moves, take the sums of the .tar.zst assets
// from the release's SHASUMS256.txt. The targets are the release's asset names. The archive is a
// quarter of the binary's size.
var PinnedMise = MiseRelease{
	Version: "2026.11.9",
	Sums: map[string]string{
		"linux-x64":   "f2887952a7781272fdbe083f20eca4f903d876b370814f915eb24f015e1c2207",
		"linux-arm64": "dc066300a1f15fdff07109713331751884c6e11fb80ba18dad4953038436725b",
		"macos-arm64": "6c4022b0ff79d2e3ab8a9fca6bd2229c0b8ee4dc7b7394ecf17144f6879d5460",
	},
}

// URL returns where the release's .tar.zst for the target is downloaded.
func (r MiseRelease) URL(target string) string {
	return fmt.Sprintf("https://github.com/jdx/mise/releases/download/v%s/mise-v%s-%s.tar.zst", r.Version, r.Version, target)
}

// MiseBinary is mise at MisePath, at the version of its Release. Where mise --version names that
// version, it plans the removal of what a run cut short left beside it alone. Else it plans the
// download of the release's .tar.zst for Target, checked against the SHA-256 that the release
// holds. Then it plans the move of the archive's binary into place, as a first run and a drift of
// the pin both need.
type MiseBinary struct {
	M       effect.Machine
	Release MiseRelease
	// Target names the release's archive for this machine, as linux-x64.
	Target string
}

// Plan reads mise's version, and plans the download and the install where it differs.
func (b MiseBinary) Plan(ctx context.Context) ([]resource.Change, error) {
	sum, ok := b.Release.Sums[b.Target]
	if !ok {
		return nil, fmt.Errorf("no SHA-256 of mise %s is pinned for %s", b.Release.Version, b.Target)
	}
	if out, err := b.M.Run(ctx, MisePath, "--version"); err == nil &&
		strings.HasPrefix(string(out), b.Release.Version+" ") {
		var changes []resource.Change
		for _, left := range []string{miseArchive, miseStaging} {
			more, err := file.Absent{M: b.M, Path: left}.Plan(ctx)
			if err != nil {
				return nil, err
			}
			changes = append(changes, more...)
		}
		return changes, nil
	}
	changes, err := fetch.Download{M: b.M, URL: b.Release.URL(b.Target), Path: miseArchive, SHA256: sum, Mode: 0o644}.Plan(ctx)
	if err != nil {
		return nil, err
	}
	return append(changes, installMise{b.M}), nil
}

// installMise moves the binary of the archive, checked by its download, into place.
type installMise struct{ m effect.Machine }

func (installMise) String() string {
	return fmt.Sprintf("install mise from %s as %s", miseArchive, MisePath)
}

func (installMise) Kind() step.ChangeKind { return step.Install }

// Apply unpacks the archive into a fresh miseStaging, moves its bin/mise over MisePath as root's at
// 0755, and removes miseStaging and the archive.
func (c installMise) Apply(ctx context.Context) error {
	if _, err := c.m.RunRoot(ctx, "rm", "-rf", "--", miseStaging); err != nil {
		return err
	}
	if err := c.m.Unpack(ctx, miseArchive, miseStaging, 1); err != nil {
		return fmt.Errorf("mise's archive %s: %w", miseArchive, err)
	}
	if _, err := c.m.RunRoot(ctx, "mv", "-f", "--", path.Join(miseStaging, "bin", "mise"), MisePath); err != nil {
		return err
	}
	if err := c.m.Chown(MisePath, 0, 0); err != nil {
		return err
	}
	if err := c.m.Chmod(MisePath, 0o755); err != nil {
		return err
	}
	_, err := c.m.RunRoot(ctx, "rm", "-rf", "--", miseStaging, miseArchive)
	return err
}
