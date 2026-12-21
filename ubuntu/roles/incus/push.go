package incus

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/ubuntu/values"
)

// Pushed keeps a file of the host in a guest, as root's. It pushes the file where the guest's copy
// differs by its SHA-256, or is missing. The owner and the mode are set as the push writes them,
// and are not read again. A guest that does not run is not read, and the push is due.
type Pushed struct {
	M     effect.Machine
	Guest string
	// From is the file on the host, and To its path in the guest.
	From, To string
	// Mode is the file's mode in the guest, as 0755.
	Mode string
	// Optional leaves the guest's copy alone where the host holds no file.
	Optional bool
	// Empty reads a file that the host lacks as empty, so the copy is After alone, or empty: a key
	// that the host stops adding then leaves the guest too. The push writes it through incus exec.
	Empty bool
	// MadeBy names the host's unit that makes From, which a missing file's error names.
	MadeBy string
	// After are lines that the guest's copy holds after From's, as the host's resolver in a
	// guest's values. A push with none copies From unchanged.
	After string
}

// SumScript prints the SHA-256 of the file $1, and exits with Missing where the instance lacks it.
const SumScript = `test -e "$1" || exit 3; sha256sum -- "$1"`

// writeScript writes its input to $1 with the mode $2, as root's, through a file beside it, so that
// the guest never reads half of it.
const writeScript = `set -e
umask 077
mkdir -p -- "$(dirname "$1")"
cat >"$1.ws-new"
chown 0:0 "$1.ws-new"
chmod "$2" "$1.ws-new"
mv -f -- "$1.ws-new" "$1"`

// Plan plans the push where the guest's copy differs.
func (p Pushed) Plan(ctx context.Context) ([]resource.Change, error) {
	want, err := p.read()
	if errors.Is(err, fs.ErrNotExist) && p.Optional {
		return nil, nil
	}
	if errors.Is(err, fs.ErrNotExist) && p.MadeBy != "" {
		return nil, fmt.Errorf("the host lacks %s for the guest %s, which the host's unit %s makes: run ws ubuntu host setup",
			p.From, p.Guest, p.MadeBy)
	}
	if err != nil {
		return nil, err
	}
	want = values.Pushed(want, p.After)
	guest := Exec{M: p.M, Name: p.Guest}
	up, err := guest.Runs(ctx)
	if err != nil || !up {
		return []resource.Change{push{p}}, err
	}
	out, err := guest.Script(ctx, Probe, SumScript, p.To)
	if errors.Is(err, errMissing) {
		return []resource.Change{push{p}}, nil
	}
	if err != nil {
		return nil, err
	}
	if have, _, _ := strings.Cut(string(out), " "); have != fmt.Sprintf("%x", sha256.Sum256(want)) {
		return []resource.Change{push{p}}, nil
	}
	return nil, nil
}

// read reads From, or gives no bytes for a missing From where the push is Empty.
func (p Pushed) read() ([]byte, error) {
	data, err := p.M.ReadFile(p.From)
	if errors.Is(err, fs.ErrNotExist) && p.Empty {
		return nil, nil
	}
	return data, err
}

type push struct{ p Pushed }

func (c push) String() string {
	return fmt.Sprintf("push %s to %s in the guest %s, mode %s", c.p.From, c.p.To, c.p.Guest, c.p.Mode)
}

// pushed returns the error of a push by script with its path named, as a guest takes several.
func pushed(path string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("the push of %s: %w", path, err)
}

func (c push) Apply(ctx context.Context) error {
	guest := Exec{M: c.p.M, Name: c.p.Guest}
	if c.p.Empty || len(c.p.After) > 0 {
		data, err := c.p.read()
		if err != nil {
			return err
		}
		_, err = guest.Script(ctx, Push.fed(values.Pushed(data, c.p.After)), writeScript, c.p.To, c.p.Mode)
		return pushed(c.p.To, err)
	}
	return guest.PushFile(ctx, c.p.From, c.p.To, c.p.Mode)
}

// PushFile pushes the host's file from to the path to in the instance, as root's with mode. It
// writes beside to, as writeScript does, then moves over it, so a command there finds one file
// whole.
func (e Exec) PushFile(ctx context.Context, from, to, mode string) error {
	return e.within(ctx, Push, func(ctx context.Context) error {
		beside := to + ".ws-new"
		if _, err := e.M.Run(ctx, "incus", "file", "push", "--create-dirs", "--uid", "0", "--gid", "0", "--mode", mode,
			from, e.Name+beside); err != nil {
			return err
		}
		if _, err := e.stream(ctx, Push, "mv", "-f", "--", beside, to); err != nil {
			return fmt.Errorf("the move of %s over %s: %w", beside, to, err)
		}
		return nil
	})
}
