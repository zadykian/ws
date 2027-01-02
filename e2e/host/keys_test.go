package host

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

const (
	// guestDir is main's directory of sockets on the host.
	guestDir = "/run/ws/guests/main"
	// keyDir holds the host's keys and the guests', each sealed by the host's key.
	keyDir = "/var/lib/ws/keys"
	// checkSock is a socket of a unit of the case's, in main's directory.
	checkSock = guestDir + "/check.sock"
)

// connect is the Python that connects to the socket of its argument.
const connect = "import socket, sys; socket.socket(socket.AF_UNIX).connect(sys.argv[1])"

// connects gives the arguments that connect to checkSock as the id, with no group of root's.
func connects(id string) []string {
	return []string{"setpriv", "--reuid=" + id, "--regid=" + id, "--clear-groups", "python3", "-c", connect, checkSock}
}

// sockets checks main's directory of sockets: its id passes it, and another id does not. The guests
// unit's run sets a changed mode and group back.
func sockets(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	e2e.Check(t, "the guest's directory is root's and 0710, with its id as its group",
		statIs(guestDir, "710 0 900001"))
	e2e.Check(t, "the directory above the guests' is root's and 0755", statIs("/run/ws/guests", "755 0 0"))
	e2e.Fatal(t, e2e.Run(ctx, "install", "-d", "-m", "0700", "-g", "0", guestDir).Exits(0))
	if r := e2e.Run(ctx, ws, "ubuntu", "host", "incus", "guests"); r.Exits(0) != nil {
		fmt.Print(r.Stdout + r.Stderr)
	}
	e2e.Check(t, "the guests unit sets the directory back", statIs(guestDir, "710 0 900001"))
	e2e.Fatal(t, e2e.Run(ctx, "systemd-run", "--unit=ws-check-sock", "--socket-property=ListenStream="+checkSock,
		"--socket-property=SocketMode=0666", "/bin/true").Exits(0))
	e2e.Check(t, "the guest's id connects to a socket in its directory", ran(connects("900001")...))
	e2e.Check(t, "another id cannot pass the guest's directory", exits(1, connects("900002")...))
	// /bin/true accepts no connection, so both units may end failed, which a stop keeps: reset them.
	e2e.Fatal(t, e2e.Run(ctx, "systemctl", "stop", "ws-check-sock.socket", "ws-check-sock.service").Exits(0))
	e2e.Fatal(t, e2e.Run(ctx, "systemctl", "reset-failed", "ws-check-sock.*").Exits(0))
}

// statIs is a case whose file has the mode, owner and group of want, as stat -c '%a %u %g' prints
// them.
func statIs(file, want string) func(context.Context) error {
	return printing(want, "stat", "-c", "%a %u %g", file)
}

// guestsList matches a line of ws's list of guests that names main or review at its address,
// running.
var guestsList = regexp.MustCompile(`^(main[[:space:]]+10.99.16.10|review[[:space:]]+10.99.16.11)[[:space:]]+Running`)

// keys checks the host's keys: with no TPM, each is sealed by the host's key, and ws's agent serves
// each guest its own. main reaches the agent by its device ssh-agent, as its id, and holds the .pub
// that the host pushed (ubuntu/roles/incus/README.md#the-link-to-the-agent).
func keys(t *testing.T) {
	t.Helper()
	sign := keyDir + "/guests/main/sign.pub"
	e2e.Check(t, "tpm2-tools is installed", ran("dpkg", "-s", "tpm2-tools"))
	keySeals(t)
	e2e.Check(t, "main's agent lists its signing key", same(sign, "env", "SSH_AUTH_SOCK="+guestDir+"/ssh-agent.sock", "ssh-add", "-L"))
	e2e.Check(t, "each sealed key is 0600", func(ctx context.Context) error {
		if err := e2e.Run(ctx, "find", keyDir, "-name", "*.cred", "!", "-perm", "0600").Empty(); err != nil {
			return err
		}
		return holds(regexp.MustCompile(`.`), "find", keyDir, "-name", "*.cred")(ctx)
	})
	e2e.Check(t, "no file of the keys holds a private key in the clear", exits(1, "grep", "-rqF", "PRIVATE KEY", keyDir))
	e2e.Check(t, "the agent of two guests holds 96 MiB, no swap and 20 lines a burst", unitHolds(agentUnit,
		"LogRateLimitBurst=20", "MemoryMax=100663296", "MemorySwapMax=0"))
	e2e.Check(t, "main's device ssh-agent connects to its own directory as its id", func(ctx context.Context) error {
		return deviceIs(ctx, "main", "ssh-agent", "connect", "unix:"+guestDir+"/ssh-agent.sock",
			"security.uid", "900001", "security.gid", "900001")
	})
	e2e.Check(t, "main's device ssh-agent makes its socket in the guest root's alone, at 0600", func(ctx context.Context) error {
		return deviceIs(ctx, "main", "ssh-agent", "uid", "0", "gid", "0", "mode", "0600")
	})
	e2e.Check(t, "main's agent lists its key in the guest", same(sign,
		inMain("env", "SSH_AUTH_SOCK=/var/lib/ws/handles/ssh-agent.sock", "ssh-add", "-L")...))
	e2e.Check(t, "main holds the host's .pub of its key", same(sign, inMain("cat", "/root/.ssh/ws-sign.pub")...))
	e2e.Check(t, "the image made the guest's directory of handles", ran(inMain("test", "-d", "/var/lib/ws/handles")...))
	e2e.Check(t, "ws lists main at .10 and review at .11, both running", matches(2, guestsList,
		ws, "ubuntu", "host", "guests", "list"))
	guestNames(t)
	guestAgents(t)
	lostSeal(t)
}

const (
	// agentUnit is the service of every guest's ssh agent.
	agentUnit = "ws-ssh-agent.service"
	// reviewAgent is review's socket of it on the host.
	reviewAgent = "SSH_AUTH_SOCK=/run/ws/guests/review/ssh-agent.sock"
)

// guestAgents holds review to its own key, where main's is in the same process.
func guestAgents(t *testing.T) {
	t.Helper()
	e2e.Check(t, "review's agent lists review's key alone", same(keyDir+"/guests/review/sign.pub", "env", reviewAgent, "ssh-add", "-L"))
	// ssh-add -T signs by the key of a .pub, and checks the signature.
	e2e.Check(t, "review's agent refuses to sign by main's key", exits(1, "env", reviewAgent, "ssh-add", "-T", keyDir+"/guests/main/sign.pub"))
	journal := []string{"journalctl", "-u", agentUnit, "-o", "cat", "--no-pager"}
	refused := holds(regexp.MustCompile(`^guest=review refused a request of type 13$`), journal...)
	// journald takes the line a moment after the refusal.
	e2e.Check(t, "the journal names review in the refusal", func(ctx context.Context) error {
		return e2e.Poll(ctx, 10*time.Second, e2e.Step, refused)
	})
	// x/crypto logs the same refusal before the agent does, so its line would stand by now.
	e2e.Check(t, "the journal holds no line of x/crypto's, which names no guest", lacks(regexp.MustCompile(`agent [0-9]+: `), journal...))
}

// lostSeal takes main's seal away under the service, whose start fails then, and puts it back. The
// service comes back by its own restart, which a guest's signature waits for.
func lostSeal(t *testing.T) {
	t.Helper()
	e2e.Script(t, "the agent fails its start without main's seal, and signs again once it is back", func(t *testing.T) {
		ctx := t.Context()
		seal := keyDir + "/guests/main/sign.cred"
		away := seal + ".away"
		e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
			if _, err := os.Stat(away); err == nil {
				e2e.Error(t, os.Rename(away, seal))
			}
			// The notifier's units may be failed by its limit an hour, which the doctor would tell.
			e2e.Error(t, e2e.Run(ctx, "systemctl", "reset-failed", agentUnit, "ws-notify@*").Exits(0))
		})
		e2e.Fatal(t, os.Rename(seal, away))
		// A restart of a simple service may exit 0 before its start fails.
		e2e.Fatal(t, e2e.Run(ctx, "systemctl", "restart", agentUnit).Ended())
		// 243 is systemd's EXIT_CREDENTIALS.
		e2e.Fatal(t, e2e.Poll(ctx, e2e.Bound, e2e.Step, printing("243", "systemctl", "show", "-P", "ExecMainStatus", agentUnit)))
		e2e.Fatal(t, os.Rename(away, seal))
		e2e.Fatal(t, e2e.Run(ctx, "env", "SSH_AUTH_SOCK="+guestDir+"/ssh-agent.sock", "ssh-add", "-T",
			keyDir+"/guests/main/sign.pub").Exits(0))
		e2e.Fatal(t, printing("active", "systemctl", "is-active", agentUnit)(ctx))
	})
}
