package install

import (
	"context"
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

// stubbed runs the script of the temporary directory by sh -e, with the stubs first on its PATH.
func (a answers) stubbed(ctx context.Context, script string) e2e.Result {
	path := "PATH=" + filepath.Join(a.tmp, "bin") + ":" + os.Getenv("PATH")
	return e2e.Cmd{Args: []string{"env", path, "sh", "-e", filepath.Join(a.tmp, script)}, Show: io.Discard}.Run(ctx)
}

// write writes text to the file of the temporary directory.
func (a answers) write(name, text string, mode os.FileMode) error {
	return os.WriteFile(filepath.Join(a.tmp, name), []byte(text), mode)
}
