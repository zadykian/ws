package otelcol_test

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// A guest sends claude's metrics through its host alone. Its run writes no claude.env, endpoint or
// not, and removes one that it finds. Its config has no pipeline of claude's.
func TestAGuestWritesNoClaudeEnv(t *testing.T) {
	t.Parallel()
	for name, e := range map[string]func(kind.Env) kind.Env{
		"a run with the file":     func(e kind.Env) kind.Env { return e },
		"a run with the endpoint": func(e kind.Env) kind.Env { return secretsRun(e, "https://d.example:4317") },
	} {
		m, env := machine(t, variable+"=https://c.example:4317\n")
		env = e(env)
		if _, err := step.Run(t.Context(), kind.Steps(collector(t, env)), env.Out, false); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, ok := m.Files[envFile]; ok {
			t.Errorf("%s: a guest keeps claude.env", name)
		}
		for _, part := range []string{"filter/claude", "otlp_grpc/claude", "metrics/claude", "resource/claude", "attributes/claude"} {
			if strings.Contains(string(m.Files[config]), part) {
				t.Errorf("%s: a guest's config holds %s", name, part)
			}
		}
	}
}
