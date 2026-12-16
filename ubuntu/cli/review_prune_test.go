package cli

import (
	"bytes"
	"encoding/json"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

// review prune takes the guest's own forks of rounds alone. It removes a closed pull request's
// fork with force and with its own forks, and leaves a busy one for the next run.
func TestReviewPruneRemovesTheRoundsForksOfClosedPullRequests(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var asked []wire.RemoveRequest
	sock := wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		switch req.Op {
		case wire.OpList:
			wiretest.Reply(conn, wire.ListReply{Forks: []wire.Entry{
				{Name: "review-1", Label: "r-ws-7-abcdefgh", Depth: 1},
				{Name: "review-2", Label: "r-ws-8-abcdefgh", Depth: 1},
				{Name: "review-3", Label: "scratch", Depth: 1},
				{Name: "review-1-1", Label: "r-ws-9-abcdefgh", Depth: 2},
			}})
		case wire.OpRemove:
			var args wire.RemoveRequest
			_ = json.Unmarshal(req.Args, &args)
			mu.Lock()
			asked = append(asked, args)
			mu.Unlock()
			switch {
			case args.Name == "review-2":
				wiretest.Fail(conn, wire.Fail{Code: "busy", Exit: wire.ExitTempFail, Message: "review-2 is being removed already"})
			case args.Name == "review-1" && !args.Tree:
				wiretest.Fail(conn, wire.Fail{Code: "has-forks", Exit: wire.ExitGuarded, Message: "review-1 holds forks of its own: review-1-1"})
			default:
				wiretest.Reply(conn, wire.RemoveReply{Forks: []string{args.Name}})
			}
		}
	})
	p := clitest.Env()
	m := p.Machine.(*effecttest.Machine)
	for name, pr := range map[string]string{"review-1": "acme/ws#7", "review-2": "acme/ws#8", "review-3": "acme/ws#1", "review-1-1": "acme/ws#9"} {
		m.Files["/forks/"+name+"/var/lib/ws/review/pr"] = []byte(pr + "\n")
	}
	m.Starts["gh api graphql"] = effecttest.Result{Out: []byte(`{"data":{"p0":{"pullRequest":{"state":"MERGED"}},"p1":{"pullRequest":{"state":"CLOSED"}}}}`)}

	c := newReviewCmd(p, sock)
	var out, errs bytes.Buffer
	c.SetArgs([]string{"prune"})
	c.SetOut(&out)
	c.SetErr(&errs)
	if err := c.Execute(); err != nil {
		t.Fatalf("review prune: %v, %q", err, errs.String())
	}
	if out.String() != "removed review-1 (acme/ws#7)\n" || !strings.Contains(errs.String(), "review-2 (acme/ws#8) stays for the next run") {
		t.Errorf("out %q, errs %q", out.String(), errs.String())
	}
	want := []wire.RemoveRequest{{Name: "review-1", Force: true, Tree: true}, {Name: "review-2", Force: true, Tree: true}}
	if !slices.Equal(asked, want) {
		t.Errorf("removals %+v, want %+v", asked, want)
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.Contains(c, "review-3") || strings.Contains(c, "review-1-1") }) {
		t.Errorf("calls %q read a fork of no round", m.Calls)
	}
}
