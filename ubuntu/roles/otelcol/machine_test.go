package otelcol_test

import (
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// hostMachine is a host with the collector's directories and claude.env holding env, and the
// env that gives the role's units its values.
func hostMachine(t *testing.T, env string) (*effecttest.Machine, kind.Env) {
	m := machine()
	if env != "" {
		m.Files[envFile] = []byte(env)
	}
	for _, p := range []string{envFile, config} {
		m.Results[checkLine(t, p)] = effecttest.Result{}
	}
	return m, kind.Env{U: &effecttest.Units{}, Data: values.DefaultHost(), Side: "host"}
}

// machine is a machine with the directories that the collector's files go in.
func machine() *effecttest.Machine {
	m := effecttest.NewMachine()
	for _, d := range []string{"/etc", "/etc/systemd", "/etc/systemd/system", "/etc/otelcol-contrib"} {
		m.Dirs[d] = 0o755
	}
	return m
}

// secretsRun is e in the secrets task's run, whose env sets the input to endpoint.
func secretsRun(e kind.Env, endpoint string) kind.Env {
	e.Hidden = []string{variable}
	e.LookupEnv = func(k string) (string, bool) { return endpoint, k == variable }
	return e
}
