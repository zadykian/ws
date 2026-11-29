package kind

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
)

// guardSpec is a unit of the kind guard: a check that plans nothing. It fails where a unit after it
// would lock the machine out, or would act on what a role refuses. It takes LoginKey with Home, and
// Fingerprint with its Hint where one key alone may log in, or Command.
type guardSpec struct {
	base
	// LoginKey is a user who must hold a key that sshd takes, in Home/.ssh/authorized_keys, before
	// SSH by key alone.
	LoginKey string `toml:"login_key"`
	Home     string `toml:"home"`
	// Fingerprint is the one key that may let a login in, by its SHA-256 as ssh-keygen -l prints
	// it. Set and empty, it fails the plan, as a value left unset keeps no key. Hint ends its
	// refusals.
	Fingerprint *string `toml:"fingerprint"`
	Hint        string  `toml:"hint"`
	// Command is a role's own check, run as root on every machine, containers too: an argv whose
	// program is an absolute path. Its exit 0 passes, and any other fails the plan.
	Command []string `toml:"command"`
}

func (s guardSpec) parts(e Env, _ fs.FS) (func(context.Context) ([]resource.Resource, error), error) {
	if s.Fingerprint == nil && s.Hint != "" {
		return nil, errors.New("hint goes with fingerprint")
	}
	if s.Fingerprint != nil && s.LoginKey == "" {
		return nil, errors.New("fingerprint goes with login_key")
	}
	if s.Fingerprint != nil && *s.Fingerprint != "" && !fingerprintForm.MatchString(*s.Fingerprint) {
		return nil, fmt.Errorf("fingerprint %q is not SHA256: and 43 characters of base64, as ssh-keygen -l prints it", *s.Fingerprint)
	}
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
		r = keyCheck{m: e.M, sys: e.System, user: account.User{Name: s.LoginKey, Home: s.Home}, print: s.Fingerprint, hint: s.Hint}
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

// HasTPM reports whether the machine has a TPM 2.0 that its processes may share: the device of
// the kernel's resource manager is there.
func HasTPM(m effect.Machine) bool {
	_, err := m.Stat(TPMDevice)
	return err == nil
}

// fingerprintForm is a key's SHA-256 as ssh-keygen -l prints it: unpadded base64 of 32 bytes.
var fingerprintForm = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// keyCheck fails where SSH by key alone would let the user in by no key, or, with print, by a key
// of another fingerprint. With passwords off, sshd takes only the keys in the user's authorized_keys.
type keyCheck struct {
	m     effect.Machine
	sys   System
	user  account.User
	print *string
	hint  string
}

// Plan fails where the home is not the user's in the system's accounts, on every machine. sshd reads
// the keys there, and the units of the user's files write there. It fails where authorized_keys, or
// a directory above it, is a link: the user owns the home and root reads the file. It also fails
// where the file is missing, holds no key that lets a login in, or is one sshd won't use, on every
// machine. A key behind a forced command does not count. With print, it fails where print is empty,
// or a key that lets a login in has another fingerprint.
func (k keyCheck) Plan(ctx context.Context) ([]resource.Change, error) {
	home, err := k.sys.home(ctx, k.m, k.user.Name)
	if err != nil {
		return nil, err
	}
	if home != k.user.Home {
		return nil, fmt.Errorf("home %s is not %s's home, %s, as the system's accounts give it: "+
			"name that home, or none", k.user.Home, k.user.Name, home)
	}
	file := path.Join(k.user.Home, ".ssh/authorized_keys")
	keys, err := k.user.ReadHome(k.m, ".ssh/authorized_keys")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	logins, forced := loginKeys(keys)
	ok := len(logins) > 0
	if !ok && forced > 0 {
		return nil, fmt.Errorf("%s holds only keys behind a forced command, which refuses the login, so SSH by key "+
			"alone would let no one in: delete those lines, then import the account's keys", file)
	}
	if !ok {
		return nil, fmt.Errorf("%s holds no key, so SSH by key alone would let no one in: put the account's keys there first", file)
	}
	if err := k.alone(file, logins); err != nil {
		return nil, err
	}
	return nil, k.usable(file)
}

// alone fails where print is set and a login is by a key of another fingerprint, or print is empty.
func (k keyCheck) alone(file string, logins []loginKey) error {
	switch {
	case k.print == nil:
		return nil
	case *k.print == "":
		return joinHint(fmt.Errorf("the guard of %s names no fingerprint, so it knows no key to keep", file), k.hint)
	}
	for _, l := range logins {
		if fingerprintOf(l.key) != *k.print {
			return joinHint(fmt.Errorf("line %d of %s lets a login in by a key of another fingerprint than %s: "+
				"delete that line, so that the key of %s alone lets a login in", l.line, file, *k.print, *k.print), k.hint)
		}
	}
	return nil
}

// loginKey is a line of authorized_keys that lets a login in: its number and its key, the type, the
// base64 and any comment.
type loginKey struct {
	line int
	key  string
}

// loginKeys returns each line of the file that lets a login in, and how many keys it holds that a
// forced command takes over.
func loginKeys(keys []byte) (logins []loginKey, forced int) {
	n := 0
	for line := range strings.Lines(string(keys)) {
		n++
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		switch opts, key, valid := keyOptions(line); {
		case !valid:
		case slices.ContainsFunc(opts, isCommand):
			forced++
		default:
			logins = append(logins, loginKey{n, key})
		}
	}
	return logins, forced
}

// fingerprintOf is the SHA-256 of a key's data, as ssh-keygen -l prints it, or "" where its base64
// does not decode.
func fingerprintOf(key string) string {
	data, err := base64.StdEncoding.DecodeString(strings.Fields(key)[1])
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// isCommand reports whether the option is command="...": the name is not case sensitive.
func isCommand(opt string) bool {
	name, _, _ := strings.Cut(opt, "=")
	return strings.EqualFold(name, "command")
}

// keyOptions reads a line of authorized_keys as sshd does. The options come before the key type and
// are split by commas. A value may be quoted, with a quote escaped by a backslash inside it. A line
// that starts with a key type has none. key is the rest of the line. It reports false for a line
// that holds no key after its options, or whose quote is not closed.
func keyOptions(line string) (opts []string, key string, valid bool) {
	if isKeyType(line) {
		return nil, line, hasBlob(line)
	}
	var cur strings.Builder
	quoted := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quoted && c == '\\' && i+1 < len(line) && line[i+1] == '"':
			cur.WriteString(`\"`)
			i++
		case c == '"':
			quoted = !quoted
			cur.WriteByte(c)
		case !quoted && (c == ' ' || c == '\t'):
			rest := strings.TrimSpace(line[i:])
			return append(opts, cur.String()), rest, isKeyType(rest) && hasBlob(rest)
		case !quoted && c == ',':
			opts, cur = append(opts, cur.String()), strings.Builder{}
		default:
			cur.WriteByte(c)
		}
	}
	return nil, "", false
}

// isKeyType reports whether the text starts with a key type, such as ssh-ed25519, ecdsa-sha2-nistp256
// or sk-ssh-ed25519@openssh.com.
func isKeyType(text string) bool {
	return strings.HasPrefix(text, "ssh-") || strings.HasPrefix(text, "ecdsa-") || strings.HasPrefix(text, "sk-")
}

// hasBlob reports whether a key type is followed by the key itself.
func hasBlob(line string) bool { return len(strings.Fields(line)) >= 2 }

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
