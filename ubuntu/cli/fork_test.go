package cli

import (
	"bytes"
	"errors"
	"testing"

	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

func TestForkListPrintsTheGuestsSubtree(t *testing.T) {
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
	c := newForkCmd(clitest.Env(), t.TempDir()+"/fork.sock")
	c.SetArgs([]string{"list"})
	c.SetOut(&bytes.Buffer{})
	c.SetErr(&bytes.Buffer{})
	if err := c.Execute(); !errors.Is(err, client.ErrNoHandle) {
		t.Errorf("err = %v, want ErrNoHandle", err)
	}
}
