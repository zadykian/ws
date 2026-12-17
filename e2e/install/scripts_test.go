package install

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zadykian/ws/internal/e2e"
)

// ufwStub stands in for ufw in the firewall's late command, so that it loads no rule.
const ufwStub = "#!/bin/sh\nexit 0\n"

// curlStub serves %[1]s/install.sh. A request that does not follow redirects gets an empty file
// and a success, as GitHub's release address answers it.
const curlStub = `#!/bin/sh
follow=
while [ $# -gt 0 ]; do
    case $1 in
    --location | -[a-zA-Z]*L*) follow=1 ;;
    -o) out=$2; shift ;;
    esac
    shift
done
if [ -n "$follow" ]; then
    cat '%[1]s/install.sh' >"$out"
else
    : >"$out"
fi
`

// firewall runs the late command that sets the firewall, first, against the stub ufw, on a
// ufw.conf of the temporary directory. It fails where the file has no ENABLED.
func (a answers) firewall(ctx context.Context) error {
	if err := a.write("bin/ufw", ufwStub, 0o755); err != nil {
		return err
	}
	conf := filepath.Join(a.tmp, "ufw.conf")
	sed := e2e.Run(ctx, "sed", "s#/etc/ufw/ufw.conf#"+conf+"#g", filepath.Join(a.tmp, "late-0.sh"))
	if err := sed.Exits(0); err != nil {
		return err
	}
	if err := a.write("firewall.sh", sed.Stdout, 0o600); err != nil {
		return err
	}
	if err := a.write("ufw.conf", "# /etc/ufw/ufw.conf\nENABLED=no\nLOGLEVEL=low\n", 0o600); err != nil {
		return err
	}
	if err := a.stubbed(ctx, "firewall.sh").Exits(0); err != nil {
		return fmt.Errorf("the late command that sets the firewall fails: %w", err)
	}
	got, err := os.ReadFile(conf) //nolint:gosec // the test's own file
	if err != nil {
		return err
	}
	if err := e2e.Equal(string(got), "# /etc/ufw/ufw.conf\nENABLED=yes\nLOGLEVEL=low\n"); err != nil {
		return fmt.Errorf("the firewall does not turn ufw on at boot alone: %w", err)
	}
	if err := a.write("ufw.conf", "LOGLEVEL=low\n", 0o600); err != nil {
		return err
	}
	return refused(a.stubbed(ctx, "firewall.sh"), "the firewall passes a ufw.conf with no ENABLED")
}

// fetch runs the one late command that fetches install.sh against the stub curl.
func (a answers) fetch(ctx context.Context, late []string) error {
	if err := a.write("bin/curl", fmt.Sprintf(curlStub, a.dir), 0o755); err != nil {
		return err
	}
	var fetches []string
	for _, script := range late {
		text, err := os.ReadFile(script) //nolint:gosec // the test's own file
		if err != nil {
			return err
		}
		if strings.Contains(string(text), "releases/download") {
			fetches = append(fetches, script)
		}
	}
	if len(fetches) != 1 {
		return fmt.Errorf("not one late command fetches install.sh: got %q", fetches)
	}
	if err := a.stubbed(ctx, filepath.Base(fetches[0])).Exits(0); err != nil {
		return fmt.Errorf("the late command that fetches install.sh fails: does its curl follow redirects? %w", err)
	}
	return nil
}

// keep runs the line that keeps the Mac's key on files of the temporary directory. Of two made-up
// keys and a comment, the value's line alone stays, and a value that no line has changes nothing.
func (a answers) keep(ctx context.Context, script string) error {
	if err := a.write("keep.sh", script, 0o600); err != nil {
		return err
	}
	keep := filepath.Join(a.tmp, "keep.sh")
	if err := run(ctx, "sh", "-n", keep); err != nil {
		return fmt.Errorf("the line that keeps the Mac's key does not parse: %w", err)
	}
	if err := run(ctx, "sed", "-i", "-e", "s#/etc/ws/values.yml#"+a.tmp+"/values.yml#",
		"-e", "s#/root/.ssh/authorized_keys#"+a.tmp+"/authorized_keys#", keep); err != nil {
		return err
	}
	for _, name := range []string{"mac", "other"} {
		if err := run(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", filepath.Join(a.tmp, name)); err != nil {
			return err
		}
	}
	mac, err := a.read("mac.pub")
	if err != nil {
		return err
	}
	other, err := a.read("other.pub")
	if err != nil {
		return err
	}
	all := "# the account's keys\n" + other + "\nno-pty " + mac + "\n"
	fingerprint := strings.Fields(e2e.Run(ctx, "ssh-keygen", "-lf", filepath.Join(a.tmp, "mac.pub")).Stdout)
	if len(fingerprint) < 2 {
		return errors.New("ssh-keygen printed no fingerprint of the Mac's key")
	}
	value := "WS_SECURITY_MAC_KEY_FINGERPRINT: "
	for _, c := range []struct{ values, of string }{
		{"---\n" + value + "'" + fingerprint[1] + "'\n", ""},
		// The double quotes that servers add writes are no part of the value either.
		{value + `"` + fingerprint[1] + "\"\n", ", for a value in double quotes"},
		// A tab and a comment after the value are no part of it.
		{"---\n" + value + fingerprint[1] + "\t# the Mac\n", ", for a value with a comment"},
	} {
		got, err := a.kept(ctx, all, c.values)
		if err != nil {
			return fmt.Errorf("the line that keeps the Mac's key fails%s: %w", c.of, err)
		}
		if err := e2e.Equal(strings.TrimRight(got, "\n"), "no-pty "+mac); err != nil {
			return fmt.Errorf("the first boot keeps another line than the Mac's%s: %w", c.of, err)
		}
	}
	got, err := a.kept(ctx, all, "---\n"+value+"SHA256:"+strings.Repeat("0", 43)+"\n")
	if err != nil {
		return fmt.Errorf("the line that keeps the Mac's key fails on a value that no line has: %w", err)
	}
	if err := e2e.Equal(got, all); err != nil {
		return fmt.Errorf("the first boot changed root's keys, though no line has the value: %w", err)
	}
	if _, err := os.Stat(filepath.Join(a.tmp, "authorized_keys.ws")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("the first boot left its file beside root's keys")
	}
	return nil
}

// kept writes keys as root's and values as ws's values, runs the line that keeps the Mac's key, and
// returns the keys that it left.
func (a answers) kept(ctx context.Context, keys, values string) (string, error) {
	if err := a.write("authorized_keys", keys, 0o600); err != nil {
		return "", err
	}
	if err := a.write("values.yml", values, 0o600); err != nil {
		return "", err
	}
	if err := run(ctx, "sh", "-e", filepath.Join(a.tmp, "keep.sh")); err != nil {
		return "", err
	}
	left, err := os.ReadFile(filepath.Join(a.tmp, "authorized_keys"))
	return string(left), err
}

// stubbed runs the script of the temporary directory by sh -e, with the stubs first on its PATH.
func (a answers) stubbed(ctx context.Context, script string) e2e.Result {
	path := "PATH=" + filepath.Join(a.tmp, "bin") + ":" + os.Getenv("PATH")
	return e2e.Cmd{Args: []string{"env", path, "sh", "-e", filepath.Join(a.tmp, script)}, Show: io.Discard}.Run(ctx)
}

// write writes text to the file of the temporary directory.
func (a answers) write(name, text string, mode os.FileMode) error {
	return os.WriteFile(filepath.Join(a.tmp, name), []byte(text), mode)
}

// read reads the file of the temporary directory, less its trailing newlines, as $(cat) does.
func (a answers) read(name string) (string, error) {
	text, err := os.ReadFile(filepath.Join(a.tmp, name)) //nolint:gosec // the test's own file
	return string(bytes.TrimRight(text, "\n")), err
}
