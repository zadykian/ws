package otelcol_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/engine/core/step"
)

// The secrets task's run takes the endpoint from its input, and its plan shows the change that the
// run makes, never the value. A run without the task reads claude.env itself, so it keeps the file
// and plans nothing. An empty input removes the file.
func TestAPlanTakesTheRunsEndpoint(t *testing.T) {
	t.Parallel()
	m, e := hostMachine(t, "")
	if _, err := step.Run(t.Context(), kind.Steps(collector(t, m, secretsRun(e, "https://c.example:4317"))), &effecttest.Out{}, false); err != nil {
		t.Fatal(err)
	}
	e.Hidden = []string{variable}
	for _, c := range []struct {
		env  map[string]string
		want []string
	}{
		{map[string]string{}, nil},
		{map[string]string{variable: "https://c.example:4317"}, nil},
		{map[string]string{variable: "https://d.example:4317"}, []string{"write " + envFile + " (content not shown)"}},
		{map[string]string{variable: ""}, []string{"remove " + envFile, "write " + config}},
	} {
		e.LookupEnv = func(k string) (string, bool) {
			v, ok := c.env[k]
			return v, ok
		}
		p, err := collector(t, m, e)[0].Step.Plan(t.Context())
		if err != nil {
			t.Fatalf("env %q: %v", c.env, err)
		}
		var got []string
		for _, ch := range p.Changes {
			line := step.Headline(ch)
			if strings.Contains(step.PendingOf(ch).Text, "d.example") {
				t.Errorf("env %q: the plan shows the endpoint in %q", c.env, line)
			}
			if !strings.Contains(line, "restart") {
				got = append(got, line)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("env %q: plan = %q, want %q", c.env, got, c.want)
		}
	}
	if !strings.Contains(string(m.Files[envFile]), "c.example") {
		t.Error("a plan wrote claude.env")
	}
}
