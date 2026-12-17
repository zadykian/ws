package cli

import (
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// ghRepo is the line by which round finds the current directory's repository.
const ghRepo = "gh repo view --json nameWithOwner --jq .nameWithOwner"

// roundService answers review with a note and answer, and sends back each request's operation
// and pull request.
func roundService(t *testing.T, asked chan<- string, answer func(net.Conn)) string {
	return wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		var args wire.ReviewRequest
		_ = json.Unmarshal(req.Args, &args)
		asked <- req.Op + " " + args.PR
		_ = wire.WriteFrame(conn, wire.TypeNote, []byte("round of "+args.PR+": waiting, 1 ahead"))
		answer(conn)
	})
}

// runRound runs ws ubuntu guest review round on the machine's gh, at the service of socket.
func runRound(m *effecttest.Machine, socket string, args ...string) (int, string, string) {
	e := clitest.Env()
	e.Machine = m
	return clitest.Run(e, []*cobra.Command{newReviewCmd(e, socket)}, "", append([]string{"review", "round"}, args...)...)
}

// A pull request is OWNER/REPO#N, or N in the repository that gh finds where ws runs. Either asks
// the service for a round, prints the reply's output, and exits with the round's code.
func TestReviewRoundAsksForTheRoundOfThePullRequest(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		arg, gh, want string
	}{
		{"acme/ws#7", "", "review acme/ws#7"},
		{"7", "Acme/ws.go\n", "review Acme/ws.go#7"},
	} {
		asked := make(chan string, 1)
		sock := roundService(t, asked, func(conn net.Conn) {
			wiretest.Reply(conn, wire.ReviewReply{Exit: 65, Out: "PR is closed\n"})
		})
		m := effecttest.NewMachine()
		m.Results[ghRepo] = effecttest.Result{Out: []byte(c.gh)}
		status, out, errs := runRound(m, sock, c.arg)
		if got := <-asked; got != c.want {
			t.Errorf("%s: asked %q, want %q", c.arg, got, c.want)
		}
		if status != 65 || out != "PR is closed\n" || !strings.Contains(errs, "waiting, 1 ahead") {
			t.Errorf("%s: status %d, out %q, errs %q, want 65, the round's output and the note", c.arg, status, out, errs)
		}
	}
}

// A posted round exits 0 with its text on stdout.
func TestReviewRoundPrintsThePostedRound(t *testing.T) {
	t.Parallel()
	sock := roundService(t, make(chan string, 1), func(conn net.Conn) {
		wiretest.Reply(conn, wire.ReviewReply{Out: "round 1 of 5 at 0123abc: APPROVED\nopen threads: 0\n"})
	})
	status, out, _ := runRound(effecttest.NewMachine(), sock, "acme/ws#7")
	if status != 0 || out != "round 1 of 5 at 0123abc: APPROVED\nopen threads: 0\n" {
		t.Errorf("status %d, out %q, want 0 and the round", status, out)
	}
}

// The service's refusal exits with its code and says why, as a host with no reviewer does.
func TestReviewRoundExitsWithTheServicesRefusal(t *testing.T) {
	t.Parallel()
	sock := roundService(t, make(chan string, 1), func(conn net.Conn) {
		wiretest.Fail(conn, wire.Fail{Code: "no-review", Exit: wire.ExitUnavailable, Message: "no guest takes WS_REVIEW"})
	})
	status, out, errs := runRound(effecttest.NewMachine(), sock, "acme/ws#7")
	if status != 69 || out != "" || !strings.Contains(errs, "no guest takes WS_REVIEW") {
		t.Errorf("status %d, out %q, errs %q, want 69 and the refusal", status, out, errs)
	}
}

// A pull request that does not read, or a number where gh finds no repository, exits 64 and asks
// the service nothing.
func TestReviewRoundRefusesABadPullRequest(t *testing.T) {
	t.Parallel()
	asked := make(chan string, 1)
	sock := roundService(t, asked, func(conn net.Conn) { wiretest.Reply(conn, wire.ReviewReply{}) })
	for arg, want := range map[string]string{"acme/ws": "not a pull request", "0": "not a pull request",
		"7": "gh does not find"} {
		m := effecttest.NewMachine()
		m.Results[ghRepo] = effecttest.Result{Err: errors.New("no git remotes found")}
		if status, _, errs := runRound(m, sock, arg); status != 64 || !strings.Contains(errs, want) {
			t.Errorf("%s: status %d, errs %q, want 64 and %q", arg, status, errs, want)
		}
	}
	select {
	case got := <-asked:
		t.Errorf("asked %q, want no call", got)
	default:
	}
}

// A call that the service drops with no answer exits 75, so the skill runs it again and joins the
// round. A guest with no fork service exits 69, which the skill reports.
func TestReviewRoundExitsForACallWithNoAnswer(t *testing.T) {
	t.Parallel()
	dropped := roundService(t, make(chan string, 1), func(net.Conn) {})
	missing := filepath.Join(t.TempDir(), "fork.sock")
	for sock, want := range map[string]int{dropped: wire.ExitTempFail, missing: wire.ExitUnavailable} {
		if status, _, errs := runRound(effecttest.NewMachine(), sock, "acme/ws#7"); status != want {
			t.Errorf("%s: status %d, errs %q, want %d", sock, status, errs, want)
		}
	}
}
