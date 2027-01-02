package metal

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// firstBootLine is the wait of ws macos servers enroll for a new host's boot, whose text is
// macos/cli/serversenrollboot.go's. firstRunLine runs the first setup, by serversenrollrun.go's text.
const (
	firstBootLine = `! command -v cloud-init >/dev/null || cloud-init status --wait >/dev/null
[ -x /usr/local/bin/ws ] || exit 127`
	firstRunLine = `u=ws-first-setup.service; t=$(date +%s)
[ -n "$(systemctl show -P FragmentPath "$u")" ] ||
    systemd-run -q --no-block --unit="$u" -p Type=oneshot -p RemainAfterExit=yes \
        -p After=apt-daily-upgrade.service -E HOME=/root -E NEEDRESTART_SUSPEND=1 \
        /usr/local/bin/ws ubuntu host setup --cut-work
journalctl -f -o cat -u "$u" --since "@$t" & j=$!
systemctl start --no-block "$u"; s=$?
until w=$(systemctl show -P Job "$u" 2>/dev/null) && [ -z "$w" ]; do sleep 1; done
[ "$(systemctl show -P Result "$u")" = success ] || s=1
sleep 2; kill "$j"; exit "$s"`
)

// hubHosts has Docker pull Docker Hub's images from Google's mirror first, as e2e/host's runner does
// (.github/workflows/host.md#docker-hubs-limit).
const hubHosts = `server = "https://registry-1.docker.io"

[host."https://mirror.gcr.io"]
  capabilities = ["pull", "referrers"]
`

// enrolls is a case whose line, one of enroll's, passes over one login, by root's own login shell.
func (m *machine) enrolls(bound time.Duration, line string) func(context.Context) error {
	return func(ctx context.Context) error {
		return e2e.Cmd{Args: append(m.ssh[:len(m.ssh):len(m.ssh)], line), Bound: m.left(bound), Show: os.Stdout}.Run(ctx).Exits(0)
	}
}

// pullsByMirror writes Docker's file of hubHosts, which the first setup's pulls read.
func (m *machine) pullsByMirror(ctx context.Context) error {
	const file = "/etc/docker/certs.d/docker.io/hosts.toml"
	return e2e.Cmd{Args: append(m.ssh[:len(m.ssh):len(m.ssh)], "install -D -m 0644 /dev/stdin "+file),
		Stdin: strings.NewReader(hubHosts), Bound: m.left(e2e.Bound)}.Run(ctx).Exits(0)
}
