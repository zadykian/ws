package otelcol_test

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// machine is a machine with the collector's directories and claude.env holding env, and the
// environment that loads the role's units over it.
func machine(t *testing.T, env string) (*effecttest.Machine, kind.Env) {
	v, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	return machineOf(t, env, v)
}

// hostMachine is machine for the host's values, whose collector alone sends claude's metrics on.
func hostMachine(t *testing.T, env string) (*effecttest.Machine, kind.Env) {
	v, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	return machineOf(t, env, v)
}

// machineOf is machine for a side's own values, such as the host's.
func machineOf(t *testing.T, env string, data any) (*effecttest.Machine, kind.Env) {
	m := effecttest.NewMachine()
	for _, d := range []string{"/etc", "/etc/systemd", "/etc/systemd/system", "/etc/otelcol-contrib"} {
		m.Dirs[d] = 0o755
	}
	if env != "" {
		m.Files[envFile] = []byte(env)
	}
	for _, p := range []string{envFile, config} {
		m.Results[checkLine(t, p)] = effecttest.Result{}
	}
	side := "guest"
	if _, ok := data.(values.Host); ok {
		side = "host"
	}
	return m, kind.Env{M: m, U: &effecttest.Units{}, Out: &effecttest.Out{}, Data: data, Side: side}
}

// secretsRun is e in the secrets task's run, whose env sets the input to endpoint.
func secretsRun(e kind.Env, endpoint string) kind.Env {
	e.Hidden = []string{variable}
	e.LookupEnv = func(k string) (string, bool) { return endpoint, k == variable }
	return e
}
