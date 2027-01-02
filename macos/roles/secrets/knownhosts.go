package secrets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/sshcfg"
	"github.com/zadykian/ws/macos/values"
)

// KnownHosts is ssh's known_hosts of the user whose home is home. The Mac's ssh config checks a
// server's host key there under host.NAME, its HostKeyAlias.
func KnownHosts(home string) string {
	return path.Join(home, ".ssh", "known_hosts")
}

// HostKey returns the ed25519 key of host, a server's host.NAME, in home's known_hosts, as
// "ssh-ed25519 BASE64". It asks ssh-keygen -F, which matches a hashed entry too. A missing file or
// entry gives "". A @revoked or @cert-authority line is no host key, and two keys stop it, as ssh
// would trust either.
func HostKey(ctx context.Context, m effect.Machine, home, host string) (string, error) {
	if err := checkAlias(host); err != nil {
		return "", err
	}
	file := KnownHosts(home)
	if _, err := m.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", fmt.Errorf("cannot stat %s: %w", file, err)
	}
	out, err := find(ctx, m, file, host)
	if err != nil {
		return "", err
	}
	key, err := ed25519Key(out)
	if err != nil {
		return "", fmt.Errorf("%s holds %s: %w", file, host, err)
	}
	return key, nil
}

// find is what ssh-keygen -F prints of known in file, or nothing where no line matches it. It reads
// past a line that it cannot parse, as ssh does.
func find(ctx context.Context, m effect.Machine, file, known string) ([]byte, error) {
	out, err := m.Run(ctx, "ssh-keygen", "-F", known, "-f", file)
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ssh-keygen cannot read %s: %w", file, err)
	}
	return out, nil
}

// checkAlias refuses any host but a server's host.NAME, the one name that known_hosts files a
// host's key under.
func checkAlias(host string) error {
	if !values.IsHostAlias(host) {
		return fmt.Errorf("%s is not a server's host: %s, NAME %s", host, sshcfg.HostOf("NAME"), values.NameForm)
	}
	return nil
}

// hostKeyForm is an ed25519 host key, the .pub's first two fields.
var hostKeyForm = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]+={0,2}$`)

// lineKey is the ed25519 key of a known_hosts line, HOST TYPE KEY, or "". A comment and a line that
// a marker such as @revoked starts give "".
func lineKey(line string) string {
	f := strings.Fields(line)
	if len(f) < 3 || strings.HasPrefix(f[0], "#") || strings.HasPrefix(f[0], "@") || f[1] != "ssh-ed25519" {
		return ""
	}
	return f[1] + " " + f[2]
}

// ed25519Key takes the one ed25519 key of a known_hosts text, as lineKey reads each line.
func ed25519Key(text []byte) (string, error) {
	var key string
	for line := range strings.Lines(string(text)) {
		k := lineKey(line)
		if k == "" {
			continue
		}
		if !hostKeyForm.MatchString(k) {
			return "", errors.New("an ed25519 key that is not of ssh's form")
		}
		if key != "" && key != k {
			return "", errors.New("two ed25519 keys: keep the server's one")
		}
		key = k
	}
	return key, nil
}

// RecordHostKey appends the line of host, a server's host.NAME, with key to home's known_hosts,
// made in an .ssh of 0700 where missing. The file ends 0600, and a failed write keeps the old one
// whole. A link is left to the maintainer, who chose where it points.
func RecordHostKey(m effect.Machine, home, host, key string) error {
	if err := checkAlias(host); err != nil {
		return err
	}
	if !hostKeyForm.MatchString(key) {
		return fmt.Errorf("the host key of %s is not ssh-ed25519 BASE64", host)
	}
	file := KnownHosts(home)
	info, err := m.Stat(file)
	var text []byte
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := makeDirs(m, path.Dir(file)); err != nil {
			return err
		}
	case err != nil:
		return fmt.Errorf("cannot stat %s: %w", file, err)
	case info.Link != "":
		return fmt.Errorf("%s is a link to %s: append the line %s %s there by hand", file, info.Link, host, key)
	default:
		if text, err = m.ReadFile(file); err != nil {
			return fmt.Errorf("cannot read %s: %w", file, err)
		}
	}
	if len(text) > 0 && text[len(text)-1] != '\n' {
		text = append(text, '\n')
	}
	text = append(text, host+" "+key+"\n"...)
	if err := m.WriteAtomic(file, text, effect.Attrs{UID: -1, GID: -1, Mode: 0o600}); err != nil {
		return fmt.Errorf("cannot write %s: %w", file, err)
	}
	return nil
}

// Forget drops from home's known_hosts the lines of the server name's host and of its guests, as a
// new machine under the name offers other keys. A link is left to the maintainer, who chose where
// it points. byHand then names the lines to delete there.
func Forget(ctx context.Context, m effect.Machine, home, name string) (byHand string, err error) {
	file, host := KnownHosts(home), sshcfg.HostOf(name)
	info, err := m.Stat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("cannot stat %s: %w", file, err)
	case info.Link != "":
		return fmt.Sprintf("%s is a link to %s: delete the lines of %s and of its guests, GUEST.%s, there",
			file, info.Link, host, name), nil
	}
	text, err := m.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %w", file, err)
	}
	for _, known := range knownNames(text, name) {
		// -R fails on a file with any line that it cannot parse, even where known is not in it.
		lines, err := find(ctx, m, file, known)
		if err != nil {
			return "", err
		}
		if len(lines) == 0 {
			continue
		}
		if _, err := m.Run(ctx, "ssh-keygen", "-R", known, "-f", file); err != nil {
			return "", fmt.Errorf("cannot drop %s from %s: %w: where ssh-keygen names an invalid line, delete it",
				known, file, err)
		}
	}
	return "", nil
}

// EndConnections ends the Mac's ssh connections to the server name's host and to each guest that
// known_hosts names, through a link too. Past the removal one left open would answer for a new server
// of that name. No failure counts: ssh fails where none is open.
func EndConnections(ctx context.Context, m effect.Machine, home, name string) {
	text, _ := m.ReadFile(KnownHosts(home))
	for _, known := range knownNames(text, name) {
		args := []string{"-O", "exit"}
		if rest, ok := strings.CutPrefix(known, "["); ok {
			bare, port, _ := strings.Cut(rest, "]:")
			args, known = append(args, "-p", port), bare
		}
		_, _ = m.Run(ctx, "ssh", append(args, known)...)
	}
}

// knownNames lists the names that the server name leaves in known_hosts. Its host's and its default
// guests' come first, which ssh-keygen finds hashed too, then each other plain name under .NAME. It
// lists no pattern, but -R drops one that matches a listed name. A marked line stays.
func knownNames(text []byte, name string) []string {
	names := []string{sshcfg.HostOf(name), sshcfg.MainGuest + "." + name, sshcfg.ReviewGuest + "." + name}
	for line := range strings.Lines(string(text)) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") || strings.HasPrefix(fields[0], "@") {
			continue
		}
		for _, known := range strings.Split(fields[0], ",") {
			bare := known
			if rest, ok := strings.CutPrefix(bare, "["); ok {
				bare, _, _ = strings.Cut(rest, "]")
			}
			if strings.HasSuffix(bare, "."+name) && !strings.ContainsAny(bare, "*?!") && !slices.Contains(names, known) {
				names = append(names, known)
			}
		}
	}
	return names
}

// ScanHostKey reads the ed25519 host key that the server at host and port offers, as
// "ssh-ed25519 BASE64". Nothing proves it the server's yet: the maintainer compares its
// fingerprint at the server's console.
func ScanHostKey(ctx context.Context, m effect.Machine, host string, port int) (string, error) {
	if host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, " \t\n") {
		return "", fmt.Errorf("%q is not a host to scan", host)
	}
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("%d is not a port", port)
	}
	at := host + ":" + strconv.Itoa(port)
	out, err := m.Run(ctx, "ssh-keyscan", "-t", "ed25519", "-p", strconv.Itoa(port), host)
	if err != nil {
		return "", fmt.Errorf("ssh-keyscan cannot read the host key at %s: %w", at, err)
	}
	key, err := ed25519Key(out)
	switch {
	case err != nil:
		return "", fmt.Errorf("the scan of %s gives %w", at, err)
	case key == "":
		return "", fmt.Errorf("the server at %s offers no ed25519 host key", at)
	}
	return key, nil
}

// Fingerprint is ssh-keygen -l's line of key, such as "256 SHA256:... no comment (ED25519)", which
// the server's console prints for its own key. The key goes in on stdin, as no file holds it.
func Fingerprint(ctx context.Context, m effect.Machine, key string) (string, error) {
	out, err := m.RunInput(ctx, []byte(key+"\n"), "ssh-keygen", "-l", "-f", "-")
	if err != nil {
		return "", fmt.Errorf("ssh-keygen cannot read the host key: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 1 || lines[0] == "" {
		return "", errors.New("ssh-keygen -l gives no single fingerprint for the host key")
	}
	return lines[0], nil
}
