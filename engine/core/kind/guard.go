package kind

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// guardSpec is a unit of the kind guard: a check that plans nothing. It fails where a unit after it
// would lock the machine out, or would act on what a role refuses. A unit that would close a login
// waits on it by its after.
type guardSpec struct {
	base
	// LoginKey is a user who must hold a key that sshd takes, in Home/.ssh/authorized_keys, before
	// SSH by key alone. A key behind a command= option does not count, as cloud-init's lines for
	// root. It goes with home, and takes no command.
	LoginKey string `toml:"login_key"`
	// Home is LoginKey's home, a clean absolute path below /, read through no link. The plan fails
	// on every machine where the system gives the user another home, as the file kind writes below
	// that one.
	Home string `toml:"home"`
	// Command is a role's own check, run as root on every machine, containers too: an argv whose
	// program is an absolute path. Exit 0 passes and says each line of its output once a run; any
	// other fails the plan with its error and output. One of self gets the variables that the side
	// hides. It takes no login_key or home.
	Command []string `toml:"command"`
}

func (s guardSpec) parts(e Env, _ fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	var r resource.Resource
	switch {
	case len(s.Command) > 0 && s.LoginKey == "" && s.Home == "":
		if !path.IsAbs(s.Command[0]) {
			return nil, fmt.Errorf("command %q: its program is no absolute path", s.Command[0])
		}
		r = commandCheck{m: handTo(e.M, e.Self, e.Hidden, s.Command[0]), out: e.Out, argv: s.Command, said: new(bool)}
	case s.LoginKey != "" && len(s.Command) == 0:
		if err := checkUser("login_key", s.LoginKey); err != nil {
			return nil, err
		}
		if !path.IsAbs(s.Home) || path.Clean(s.Home) != s.Home || s.Home == "/" {
			return nil, fmt.Errorf("home %q is not a clean absolute path below /", s.Home)
		}
		r = keyCheck{m: e.M, sys: e.System, user: account.User{Name: s.LoginKey, Home: s.Home}}
	default:
		return nil, errors.New("a guard takes one of login_key with home and command")
	}
	return func(context.Context) ([]resource.Resource, error) { return []resource.Resource{r}, nil }, nil
}

// InContainer reports whether the machine is a container: Docker, Podman and systemd leave these
// marks. A container may boot systemd and run sshd, so the key guard does not skip one.
func InContainer(m effect.Machine) bool {
	for _, p := range []string{"/.dockerenv", "/run/.containerenv", "/run/systemd/container"} {
		if _, err := m.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// TPMDevice is the kernel's resource manager of the TPM, which many processes share at once.
const TPMDevice = "/dev/tpmrm0"

// HasTPM reports whether the machine has a TPM 2.0 that its processes may share.
func HasTPM(m effect.Machine) bool {
	_, err := m.Stat(TPMDevice)
	return err == nil
}

// keyCheck fails where SSH by key alone would let the user in by no key. With passwords off, sshd
// takes only the keys in the user's authorized_keys, and lets each of them in.
type keyCheck struct {
	m    effect.Machine
	sys  System
	user account.User
}

// Plan fails, on every machine, where the home is not the user's in the system's accounts. sshd
// reads the keys there, and the units of the user's files write there. It fails where
// authorized_keys, or a directory above it, is a link, as the user owns the home and root reads
// the file.
func (k keyCheck) Plan(ctx context.Context) ([]resource.Change, error) {
	home, err := k.sys.home(ctx, k.m, k.user.Name)
	if err != nil {
		return nil, err
	}
	if home != k.user.Home {
		return nil, fmt.Errorf("home %s is not %s's home, %s: name that home, or none",
			k.user.Home, k.user.Name, home)
	}
	file := path.Join(k.user.Home, ".ssh/authorized_keys")
	keys, err := k.user.ReadHome(k.m, ".ssh/authorized_keys")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	lines := readKeys(keys)
	ok := slices.ContainsFunc(lines, keyLine.login)
	if !ok && slices.ContainsFunc(lines, func(l keyLine) bool { return l.forced }) {
		return nil, fmt.Errorf("%s holds only keys behind a forced command, so SSH by key alone would let no one "+
			"in: delete those lines, then import the account's keys", file)
	}
	if !ok {
		return nil, fmt.Errorf("%s holds no key, so SSH by key alone would let no one in: put the account's keys there first", file)
	}
	return nil, k.usable(file)
}

// usable fails where sshd would pass the file over, which root's cp leaves behind. sshd reads it as
// the user, and takes it only from that user or root, with no other able to write it. The home's
// owner is the user.
func (k keyCheck) usable(file string) error {
	home, err := k.m.RootAttrs(k.user.Home)
	if err != nil {
		return err
	}
	got, err := k.m.RootAttrs(file)
	if err != nil {
		return err
	}
	theirs := got.UID == home.UID || got.UID == 0 && got.Mode&0o004 != 0
	if theirs && got.Mode&0o022 == 0 {
		return nil
	}
	return fmt.Errorf("sshd would pass over %s, owner %d, mode %o, so SSH by key alone would let "+
		"no one in: give it to %s's owner, with mode 600", file, got.UID, got.Mode, k.user.Home)
}

// commandCheck is a role's own check: a command that fails where a later unit would act on what the
// role refuses.
type commandCheck struct {
	m    effect.Machine
	out  effect.Out
	argv []string
	// said keeps the lines to one telling a process, as a run plans a unit more than once.
	said *bool
}

// Plan runs the command as root. A pass says each line of its output. A failure fails the plan with
// the command's error, which holds its standard error, and its output.
func (c commandCheck) Plan(ctx context.Context) ([]resource.Change, error) {
	out, err := c.m.RunRoot(ctx, c.argv[0], c.argv[1:]...)
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return nil, fmt.Errorf("%w: %s", err, text)
		}
		return nil, err
	}
	if !*c.said {
		for line := range strings.Lines(text) {
			if line = strings.TrimSpace(line); line != "" {
				c.out.Say("%s", line)
			}
		}
		*c.said = true
	}
	return nil, nil
}
