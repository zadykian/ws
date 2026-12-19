package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// oversize sends a frame whose length is past the bound, which must close the connection at once.
// The service cuts an idle one after 10 seconds, so a wait of 5 tells them apart. python3 is
// cloud-init's, so main's image has it.
const oversize = `import socket, struct
s = socket.socket(socket.AF_UNIX)
s.settimeout(5)
s.connect("/var/lib/ws/handles/fork.sock")
s.sendall(struct.pack(">BI", 1, 0x7fffffff))
try:
    assert s.recv(1) == b"", "the service kept the connection"
except ConnectionResetError:
    pass`

// forkList holds the cases of the service's first part. The service restarts last, and its restart
// waits for the ready signal, so main reaches it again.
func forkList(t *testing.T) {
	const dir = "/run/ws/guests/main"
	e2e.Check(t, "ws-forks.service is active", ran("systemctl", "is-active", "--quiet", "ws-forks.service"))
	e2e.Check(t, "the plan is empty beside the service", hostPlan)
	e2e.Must(t, "the service holds WS_FORKS's running", func(ctx context.Context) error {
		r := hostForks(ctx, "reload")
		if err := r.Exits(0); err != nil {
			return err
		}
		n := 0
		for line := range strings.Lines(r.Stdout) {
			if strings.Contains(line, "running 4, total 16, depth 2") {
				n++
			}
		}
		if err := e2e.Equal(n, 1); err != nil {
			return fmt.Errorf("lines of the reload that hold running 4, total 16, depth 2: %w", err)
		}
		return nil
	})
	e2e.Check(t, "main's device fork connects to its own directory as its id", devices("main", "fork",
		"connect", "unix:"+dir+"/fork.sock", "security.uid", "900001", "security.gid", "900001"))
	e2e.Check(t, "main's device fork makes its socket in the guest root's alone, at 0600",
		devices("main", "fork", "uid", "0", "gid", "0", "mode", "0600"))
	e2e.Check(t, "main's socket of the service is open to all and root's",
		printing("666 0", "stat", "-c", "%a %u", dir+"/fork.sock"))
	e2e.Check(t, "main's directory still admits its id alone", printing("710 0 900001", "stat", "-c", "%a %u %g", dir))
	e2e.Check(t, "main lists no fork", empty(inMain(ws, "ubuntu", "guest", "fork", "list")...))
	e2e.Check(t, "the host lists no fork", empty(ws, "ubuntu", "host", "forks", "list"))
	e2e.Check(t, "a frame past the bound closes the connection", ran(inMain("python3", "-c", oversize)...))
	e2e.Must(t, "the service restarts", ran("systemctl", "restart", "ws-forks.service"))
	e2e.Check(t, "main lists no fork after the restart", empty(inMain(ws, "ubuntu", "guest", "fork", "list")...))
}
