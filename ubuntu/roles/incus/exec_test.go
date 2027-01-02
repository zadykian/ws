package incus

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/internal/setup"
)

// hanging is a machine whose commands never end by themselves.
type hanging struct{ *effecttest.Machine }

func (hanging) Run(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (hanging) Stream(ctx context.Context, _ effect.StreamSpec, _ string, _ ...string) (int, error) {
	<-ctx.Done()
	return -1, ctx.Err()
}

func (hanging) PassLines(ctx context.Context, _ []byte, _ func(string) bool, _ string, _ ...string) error {
	<-ctx.Done()
	return errors.New("signal: killed")
}

// A guest whose root stalls a command would hold up the guests and the units after it. So each kind
// of work ends at its own limit, which the error names.
func TestEachCommandInAGuestThatHangsEndsAtItsLimit(t *testing.T) {
	t.Parallel()
	m := hanging{effecttest.NewMachine()}
	m.Files["/from"] = nil
	lab := Exec{M: m, Name: "lab"}
	script := func(w Work) func(context.Context) error {
		return func(ctx context.Context) error { _, err := lab.Script(ctx, w, "true"); return err }
	}
	file := Pushed{M: m, Guest: "lab", From: "/from", To: "/to", Mode: "0644"}
	lines := file
	lines.After = "WS_X: 1\n"
	for name, c := range map[string]struct {
		act   func(context.Context) error
		limit time.Duration
	}{
		"a list":          {func(ctx context.Context) error { _, err := lab.Runs(ctx); return err }, time.Minute},
		"a boot":          {lab.WaitReady, 15 * time.Minute},
		"a probe":         {script(Probe), time.Minute},
		"a plan":          {script(Plan), 15 * time.Minute},
		"a read":          {script(Read), 10 * time.Second},
		"a search":        {script(Search), 5 * time.Minute},
		"a file's push":   {push{file}.Apply, 2 * time.Minute},
		"a push of lines": {push{lines}.Apply, 2 * time.Minute},
		"the tree's push": {pushTree{t: Tree{M: m, Guest: "lab", Dir: "/opt/ws"}}.Apply, 2 * time.Minute},
		"the doctor's":    {func(ctx context.Context) error { return errors.New(Inspect(ctx, m, labRunning, inspected)[0].Text) }, 10 * time.Second},
		"a setup's run":   {func(ctx context.Context) error { return setUpAfterBoot(ctx, m) }, time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				err := c.act(t.Context())
				if took := time.Since(start); took != c.limit {
					t.Errorf("it ended after %s, want %s", took, c.limit)
				}
				if err == nil || !strings.Contains(err.Error(), "lab") || !strings.Contains(err.Error(), "did not end in "+c.limit.String()) {
					t.Errorf("err = %v, want lab and the limit of %s named", err, c.limit)
				}
			})
		})
	}
}

// setUpAfterBoot runs lab's setup on m, once lab's boot is over.
func setUpAfterBoot(ctx context.Context, m hanging) error {
	return run{Setup{M: booted{m}, Name: "lab"}}.Apply(ctx)
}

// booted is a machine whose guest's boot is over, and whose setup hangs.
type booted struct{ hanging }

func (booted) Stream(context.Context, effect.StreamSpec, string, ...string) (int, error) {
	return 0, nil
}

// flooding is a machine where lab prints n bytes on each of its streams, then exits with the code.
// It records whether ws stopped the command.
func flooding(n, exit int) (*effecttest.Machine, *bool) {
	m := effecttest.NewMachine()
	stopped := false
	m.Streamers = map[string]effecttest.Streamer{key(inLab("flood")): func(ctx context.Context, spec effect.StreamSpec) (int, error) {
		for _, w := range []io.Writer{spec.Stdout, spec.Stderr} {
			if w != nil {
				_, _ = w.Write(bytes.Repeat([]byte("x"), n))
			}
		}
		stopped = ctx.Err() != nil
		return exit, ctx.Err()
	}}
	return m, &stopped
}

// A cut answer would read as a difference, so an answer past the cap fails and stops the command.
func TestAnAnswerPastItsCapFails(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		work    Work
		printed int
		past    string
	}{
		"at the cap":          {Probe, 65536, ""},
		"past it":             {Probe, 65537, "printed past 65536 bytes"},
		"up to a raised cap":  {Probe.UpTo(65537), 65537, ""},
		"past a raised cap":   {Probe.UpTo(65537), 65538, "printed past 65537 bytes"},
		"no answer of a plan": {Plan, 1 << 20, ""},
	} {
		m, stopped := flooding(c.printed, 0)
		out, err := Exec{M: m, Name: "lab"}.Script(t.Context(), c.work, "flood")
		if c.past == "" {
			if want := min(c.printed, c.work.most); err != nil || len(out) != want || *stopped {
				t.Errorf("%s: %d bytes, err = %v, stopped = %v; want %d bytes", name, len(out), err, *stopped, want)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "the instance lab") || !strings.Contains(err.Error(), c.past) {
			t.Errorf("%s: err = %v, want lab and %q", name, err, c.past)
		}
		if len(out) != 0 || !*stopped {
			t.Errorf("%s: %d bytes, stopped = %v; want none, and the command stopped", name, len(out), *stopped)
		}
	}
}

// A long standard error may hold its cause at its start or at its end, as a plan's error follows its
// lines. So it loses its middle alone, in one write or in many.
func TestALongStandardErrorKeepsItsEnds(t *testing.T) {
	t.Parallel()
	const first, cause = "the first line", "the cause"
	middle := strings.Repeat("x", 100<<10)
	half := func(edge string) string { return strings.Repeat("x", 32768-len(edge)) }
	for name, c := range map[string]struct {
		writes []string
		want   string
	}{
		"at the cap":     {[]string{first, half(first), half(cause), cause}, first + half(first) + half(cause) + cause},
		"past it":        {[]string{first, half(first), "y", half(cause), cause}, first + half(first) + " ... 1 bytes dropped ... " + half(cause) + cause},
		"in one write":   {[]string{first + middle + cause}, first + half(first) + " ... 36887 bytes dropped ... " + half(cause) + cause},
		"in many writes": {append(append([]string{first}, strings.SplitAfter(middle, "x")...), cause), first + half(first) + " ... 36887 bytes dropped ... " + half(cause) + cause},
	} {
		m := effecttest.NewMachine()
		m.Streamers = map[string]effecttest.Streamer{key(inLab("flood")): func(_ context.Context, spec effect.StreamSpec) (int, error) {
			for _, w := range c.writes {
				_, _ = io.WriteString(spec.Stderr, w)
			}
			return 2, nil
		}}
		_, err := Exec{M: m, Name: "lab"}.Script(t.Context(), Plan, "flood")
		var exit *Exit
		if !errors.As(err, &exit) || exit.Code != 2 {
			t.Errorf("%s: err = %.200v, want exit status 2", name, err)
		} else if got := exit.Stderr; got != c.want {
			t.Errorf("%s: %d bytes, %.20q to %q; want %d, %.20q to %q", name,
				len(got), got, got[max(0, len(got)-20):], len(c.want), c.want, c.want[len(c.want)-20:])
		}
	}
}

// A guest takes several files and a tree in a row, so the error of a push names the one that failed.
func TestAPushThatFailsNamesItsPath(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files["/from"] = nil
	m.Results[key(inLab(writeScript, "/to", "0644"))] = effecttest.Result{Err: effecttest.ExitError(1)}
	m.Results[key(inLab(setup.SwapScript, "/opt/ws", pushFlags))] = effecttest.Result{Err: effecttest.ExitError(1)}
	for path, c := range map[string]resource.Change{
		"/to":     push{Pushed{M: m, Guest: "lab", From: "/from", To: "/to", Mode: "0644", After: "WS_X: 1\n"}},
		"/opt/ws": pushTree{t: Tree{M: m, Guest: "lab", Dir: "/opt/ws"}},
	} {
		err := c.Apply(t.Context())
		if want := "the push of " + path + ": the instance lab: "; err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: err = %v, want it to start with %q", path, err, want)
		}
	}
}

// Exit 3 says that the path is missing, and no other status does.
func TestAScriptSaysThatItsPathIsMissing(t *testing.T) {
	t.Parallel()
	for code, missing := range map[int]bool{1: false, 2: false, 3: true, 4: false} {
		m := effecttest.NewMachine()
		m.Results[key(inLab("read", "/a"))] = effecttest.Result{Err: exit(code)}
		if _, err := (Exec{M: m, Name: "lab"}).Script(t.Context(), Probe, "read", "/a"); err == nil || errors.Is(err, errMissing) != missing {
			t.Errorf("exit %d: err = %v, want missing %v", code, err, missing)
		}
	}
}

// A guest's root writes what the operator's terminal prints, by its standard error or through
// incus's own error. The error's text keeps no control character, and its cause stays.
func TestAnErrorThatCarriesAGuestsBytesKeepsNoControlCharacter(t *testing.T) {
	t.Parallel()
	const unsafe = "boom \x1b]52;c;ZXZpbA==\a\nforged\u009b"
	boom := errors.New(unsafe)
	for name, play := range map[string]effecttest.Streamer{
		"on its standard error": func(_ context.Context, spec effect.StreamSpec) (int, error) {
			_, err := io.WriteString(spec.Stderr, unsafe)
			return 1, err
		},
		"in incus's error": func(context.Context, effect.StreamSpec) (int, error) { return -1, boom },
	} {
		m := effecttest.NewMachine()
		m.Streamers = map[string]effecttest.Streamer{key(inLab("true")): play}
		_, err := Exec{M: m, Name: "lab"}.Script(t.Context(), Probe, "true")
		if err == nil || !strings.HasPrefix(err.Error(), "the instance lab") || !strings.Contains(err.Error(), "boom ]52;c;ZXZpbA==forged") {
			t.Errorf("%s: err = %q, want lab named and the text with no control character", name, err)
		}
		if name == "in incus's error" && !errors.Is(err, boom) {
			t.Errorf("%s: err = %v, want it to wrap the cause", name, err)
		}
	}
}
