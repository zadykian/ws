package cli

import (
	"path"
	"strconv"

	"github.com/spf13/cobra"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/cli/clitest"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

// fakeProcess returns an Env that touches nothing of the test's own.
func fakeProcess() enginecli.Env { return clitest.Env() }

func withEnv(p enginecli.Env, env map[string]string) enginecli.Env { return clitest.WithEnv(p, env) }

func runWs(p enginecli.Env, args ...string) (status int, stdout, stderr string) {
	return clitest.Run(p, []*cobra.Command{Command(p)}, "", args...)
}

func oneServer(m *effecttest.Machine) {
	writeWsValues(m, slotted("0"))
}

// slotted is a server's file at slot s. Its public port is its slot's, so two servers clash on a
// shared slot alone.
func slotted(s string) string {
	n, _ := strconv.Atoi(s)
	return values.Text("WS_SLOT", s, "WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", strconv.Itoa(22000+n))
}

func writeWsValues(m *effecttest.Machine, server string) {
	m.Files["/etc/ws/servers/srv/values.yml"] = []byte(server)
	m.Dirs["/etc/ws/servers"], m.Dirs["/etc/ws/servers/srv"] = 0o755, 0o755
}

// withServerDirs makes a directory of each server file that m holds, as a machine's directory
// listing needs.
func withServerDirs(m *effecttest.Machine) *effecttest.Machine {
	for f := range m.Files {
		if dir := path.Dir(f); path.Base(f) == "values.yml" {
			m.Dirs[dir], m.Dirs[path.Dir(dir)] = 0o755, 0o755
		}
	}
	return m
}

// exitError is a command's error with its exit status.
type exitError int

func (e exitError) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exitError) ExitCode() int { return int(e) }
