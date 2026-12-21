package host

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// sealedDir is the directory of the host's sealed credentials, where Caddy's DNS token goes.
const sealedDir = "/etc/credstore.encrypted"

// caddyOff checks the host that the first setup left with no DNS token, as on a new host's first
// boot. The token that e2e/host/dnstoken sealed then takes its place last, as a run under the
// secrets puts it, so the second setup starts Caddy.
func (r *runner) caddyOff(t *testing.T) {
	t.Helper()
	e2e.Check(t, "the first setup says that Caddy is off for lack of a token", func(context.Context) error {
		for line := range strings.Lines(r.log) {
			if strings.Contains(line, "service/caddy: off on this machine") && strings.Contains(line, sealedDir+"/ws-dns-token") {
				return nil
			}
		}
		return errors.New("the first setup printed no line that service/caddy is off for lack of " + sealedDir + "/ws-dns-token")
	})
	e2e.Check(t, "Caddy is stopped, off the boot and on no port", caddyStopped)
	ctx := t.Context()
	e2e.Fatal(t, e2e.Run(ctx, "install", "-d", "-m", "700", sealedDir).Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "install", "-m", "600", *sealed, sealedDir+"/ws-dns-token").Exits(0))
}

// caddyStopped holds where caddy.service is inactive and disabled, and no socket is Caddy's.
func caddyStopped(ctx context.Context) error {
	if err := prints(ctx, "inactive", "systemctl", "show", "-P", "ActiveState", "caddy.service"); err != nil {
		return err
	}
	if err := prints(ctx, "disabled", "systemctl", "show", "-P", "UnitFileState", "caddy.service"); err != nil {
		return err
	}
	return lacks(regexp.MustCompile(regexp.QuoteMeta(`"caddy"`)), "ss", "-Hlntup")(ctx)
}
