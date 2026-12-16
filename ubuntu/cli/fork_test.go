package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"testing"

	"github.com/zadykian/ws/engine"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire/wiretest"
)

func TestForkListPrintsTheGuestsSubtree(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeReply, reply(t, wire.ListReply{Forks: []wire.Entry{{Name: "lab-1", Parent: "lab", Label: "x", State: "stopped", Dir: "/w"}}}))
	c := newForkCmd(clitest.Env(), sock)
	var out bytes.Buffer
	c.SetArgs([]string{"list"})
	c.SetOut(&out)
	if err := c.Execute(); err != nil || out.String() != "lab-1  lab  x  stopped  /w\n" {
		t.Errorf("fork list = %q, %v", out.String(), err)
	}
}

// A guest without its handle is a fault, which the command says.
func TestForkListWithNoHandleFails(t *testing.T) {
	t.Parallel()
	c := newForkCmd(clitest.Env(), t.TempDir()+"/fork.sock")
	c.SetArgs([]string{"list"})
	c.SetOut(&bytes.Buffer{})
	c.SetErr(&bytes.Buffer{})
	if err := c.Execute(); !errors.Is(err, client.ErrNoHandle) {
		t.Errorf("err = %v, want ErrNoHandle", err)
	}
}

// removeService answers a remove with the reply, and sends back what the request asked.
func removeService(t *testing.T, answer wire.RemoveReply, asked chan<- wire.RemoveRequest) string {
	return wiretest.Serve(t, func(conn net.Conn, req wire.Request) {
		var args wire.RemoveRequest
		_ = json.Unmarshal(req.Args, &args)
		asked <- args
		wiretest.Reply(conn, answer)
	})
}

// fork remove sends the name and its flags, and prints each fork that the service removed, in its
// order.
func TestForkRemovePrintsTheForksRemoved(t *testing.T) {
	t.Parallel()
	asked := make(chan wire.RemoveRequest, 1)
	sock := removeService(t, wire.RemoveReply{Forks: []string{"lab-1-1", "lab-1"}}, asked)
	c := newForkCmd(clitest.Env(), sock)
	var out bytes.Buffer
	c.SetArgs([]string{"remove", "--tree", "lab-1"})
	c.SetOut(&out)
	if err := c.Execute(); err != nil || out.String() != "fork: removed lab-1-1\nfork: removed lab-1\n" {
		t.Errorf("fork remove = %q, %v", out.String(), err)
	}
	select {
	case got := <-asked:
		if got != (wire.RemoveRequest{Name: "lab-1", Tree: true}) {
			t.Errorf("request = %+v, want lab-1 with Tree alone", got)
		}
	default:
		t.Error("the service got no request")
	}
}

// The guard's refusal is exit 3, with the service's words.
func TestForkRemoveExitsWithTheGuardsCode(t *testing.T) {
	t.Parallel()
	sock := forkServer(t, wire.TypeFail, wire.Fail{Code: "guarded", Exit: 3, Message: "lab-1 holds work in /src"})
	c := newForkCmd(clitest.Env(), sock)
	c.SetArgs([]string{"remove", "lab-1"})
	c.SetOut(&bytes.Buffer{})
	c.SetErr(&bytes.Buffer{})
	err := c.Execute()
	var st engine.ExitStatus
	if !errors.As(err, &st) || st.Code != 3 {
		t.Errorf("err = %v, want exit 3", err)
	}
}
