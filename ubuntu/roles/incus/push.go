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
	up, err := running(ctx, p.M, p.Guest)
	if err != nil || !up {
		return []resource.Change{push{p}}, err
	}
	out, err := execIn(ctx, p.M, probeTimeout, p.Guest, SumScript, p.To)
	if code, ok := exitCode(err); ok && code == Missing {
		return []resource.Change{push{p}}, nil
	}
	if err != nil {
		return nil, fromGuest(err)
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

func (c push) Apply(ctx context.Context) error {
	if c.p.Empty || len(c.p.After) > 0 {
		data, err := c.p.read()
		if err != nil {
			return err
		}
		bounded, cancel := context.WithTimeout(ctx, pushTimeout)
		defer cancel()
		_, err = c.p.M.RunInput(bounded, values.Pushed(data, c.p.After), "incus", inGuest(c.p.Guest, writeScript, c.p.To, c.p.Mode)...)
		return fromGuest(err)
	}
	bounded, cancel := context.WithTimeout(ctx, pushTimeout)
	defer cancel()
	return fromGuest(PushWhole(bounded, c.p.M, c.p.Guest, c.p.From, c.p.To, c.p.Mode))
}

// PushWhole pushes the host's file from to the path to in the instance name, as root's with mode.
// It writes beside to, as writeScript does, then moves over it, so a command there finds one file
// whole. The move's output is dropped: the instance's programs could print without end.
func PushWhole(ctx context.Context, m effect.Machine, name, from, to, mode string) error {
	streams, ok := m.(effect.Streams)
	if !ok {
		return errors.New("the machine streams no command")
	}
	beside := to + ".ws-new"
	if _, err := m.Run(ctx, "incus", "file", "push", "--create-dirs", "--uid", "0", "--gid", "0", "--mode", mode,
		from, name+beside); err != nil {
		return err
	}
	exit, err := streams.Stream(ctx, effect.StreamSpec{}, "incus", "exec", name, "--", "mv", "-f", "--", beside, to)
	if err == nil && exit != 0 {
		err = fmt.Errorf("exit %d", exit)
	}
	if err != nil {
		return fmt.Errorf("the move of %s over %s in %s: %w", beside, to, name, err)
	}
	return nil
}
