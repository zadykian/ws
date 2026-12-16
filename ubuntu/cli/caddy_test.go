package cli

import (
	"errors"
	"io"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// The build takes its tools from the mise of the host's tree.
func TestCaddyBuildChecksByTheHostsGo(t *testing.T) {
	m := effecttest.NewMachine()
	m.Packages = effecttest.Packages{"caddy": {Version: "2.0.1", Status: "ii"}}
	for line, out := range map[string]string{
		"/usr/local/bin/mise -C /opt/ws/ubuntu/host which go":      "/go/bin/go\n",
		"env GOENV=off GOTOOLCHAIN=local /go/bin/go env GOVERSION": "go1.0.1\n",
		"dpkg-divert --truename /usr/bin/caddy":                    "/usr/bin/caddy\n",
	} {
		m.Results[line] = effecttest.Result{Out: []byte(out)}
	}
	c := newCaddyCmd(enginecli.Env{Machine: m})
	c.SetArgs([]string{"build", "--check"})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.Execute(); !errors.Is(err, enginecli.ErrDue) || !strings.Contains(err.Error(), "build Caddy v2.0.1") {
		t.Errorf("build --check = %v, want the build due", err)
	}
}
