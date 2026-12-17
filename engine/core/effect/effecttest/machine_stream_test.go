package effecttest_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A streamer plays its command, and a Result stands for one that writes its output and exits.
func TestMachineStream(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Streamers = map[string]effecttest.Streamer{"cat": func(_ context.Context, spec effect.StreamSpec) (int, error) {
		_, err := io.Copy(spec.Stdout, spec.Stdin)
		return 3, err
	}}
	m.Results["sh -c x"] = effecttest.Result{Out: []byte("out"), Err: effecttest.ExitError(7)}
	m.Results["sh -c y"] = effecttest.Result{Err: errors.New("boom")}
	var out bytes.Buffer
	if exit, err := m.Stream(t.Context(), effect.StreamSpec{Stdin: bytes.NewReader([]byte("in")), Stdout: &out}, "cat"); exit != 3 || err != nil || out.String() != "in" {
		t.Errorf("cat = %d, %v, %q", exit, err, out.String())
	}
	out.Reset()
	if exit, err := m.Stream(t.Context(), effect.StreamSpec{Stdout: &out}, "sh", "-c", "x"); exit != 7 || err != nil || out.String() != "out" {
		t.Errorf("x = %d, %v, %q", exit, err, out.String())
	}
	if _, err := m.Stream(t.Context(), effect.StreamSpec{}, "sh", "-c", "y"); err == nil {
		t.Error("a Result's error with no code passed")
	}
	if want := []string{"stream cat", "stream sh -c x", "stream sh -c y"}; !slices.Equal(m.Calls, want) {
		t.Errorf("Calls = %q, want %q", m.Calls, want)
	}
}
