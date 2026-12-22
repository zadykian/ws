// Package fetch downloads what ws pins: a file, an archive unpacked into a tree, and the machine's
// architecture for the release asset to take.
package fetch

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
)

// Download is a file fetched from a URL. Its SHA-256, in hex, is pinned: the file is renamed into
// place only where the body matches.
type Download struct {
	M      effect.Machine
	URL    string
	Path   string
	SHA256 string
	Mode   fs.FileMode
	// UID and GID are the owner, root's by default.
	UID, GID int
}

func (d Download) attrs() effect.Attrs {
	return effect.Attrs{UID: d.UID, GID: d.GID, Mode: d.Mode.Perm()}
}

type fetch struct{ d Download }

func (c fetch) String() string { return fmt.Sprintf("download %s to %s", c.d.URL, c.d.Path) }

// downloadTries and retryWait space the fetch's tries, as a server can fail for a moment. A test
// shortens the wait.
const downloadTries = 5

var retryWait = 10 * time.Second

// Apply fetches the file again after a failure, except a wrong SHA-256, which a new try won't
// mend. The error is the last try's, with the earlier ones' kept.
func (c fetch) Apply(ctx context.Context) error {
	var errs []error
	for try := 1; try <= downloadTries; try++ {
		err := c.d.M.Download(ctx, c.d.URL, c.d.Path, c.d.SHA256, c.d.attrs())
		if err == nil {
			return nil
		}
		if errors.Is(err, effect.ErrSHA256) {
			return err
		}
		errs = append(errs, err)
		if try == downloadTries {
			break
		}
		select {
		case <-ctx.Done():
			return errors.Join(append(errs, ctx.Err())...)
		case <-time.After(retryWait):
		}
	}
	return errors.Join(errs...)
}

// Plan plans a download where the file is missing or its sum differs. It reads the content after the
// path's type, so that a link fails whatever it leads to.
func (d Download) Plan(ctx context.Context) ([]resource.Change, error) {
	attrs, err := file.Owned{M: d.M, Path: d.Path, Mode: d.Mode, UID: d.UID, GID: d.GID}.Plan(ctx)
	if errors.Is(err, fs.ErrNotExist) {
		return []resource.Change{fetch{d}}, nil
	}
	if err != nil {
		return nil, err
	}
	body, err := d.M.ReadRootFile(d.Path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(body)) != d.SHA256 {
		return []resource.Change{fetch{d}}, nil
	}
	return attrs, nil
}
