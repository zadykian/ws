package ikeward

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func newProfile(m *effecttest.Machine) profile {
	return profile{m: m, files: Profile{Sswan: []byte("sswan")}}
}

func lookupOf(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestProfileFromUnset(t *testing.T) {
	t.Parallel()
	p, set := ProfileFrom(lookupOf(map[string]string{PasswordVar: "hunter2"}))
	if set || len(p.Sswan)+len(p.Password) != 0 {
		t.Errorf("ProfileFrom = %v, %v; want nothing, unset", p, set)
	}
}

func TestProfileFromTakesTheSswanWhole(t *testing.T) {
	t.Parallel()
	in := "{\"local\": {\"p12\": \"a2V5\\n\"}}\n"
	p, set := ProfileFrom(lookupOf(map[string]string{SswanVar: in, PasswordVar: "hunter2"}))
	if !set || string(p.Sswan) != in || p.Password != "hunter2" {
		t.Errorf("ProfileFrom = %v, %v; want the .sswan's bytes and the password", p, set)
	}
	p, set = ProfileFrom(lookupOf(map[string]string{SswanVar: ""}))
	if !set || len(p.Sswan) != 0 {
		t.Errorf("ProfileFrom of an empty variable = %v, %v; want set and empty", p, set)
	}
}

func TestWithWritesTheSswanUnderItsNameAndRemovesIt(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	var seen string
	var mode fs.FileMode
	err := newProfile(m).with(t.Context(), func() error {
		seen = string(m.Files[runDir+"/vpnclient.sswan"])
		mode = m.Dirs[runDir]
		return nil
	})
	if err != nil || seen != "sswan" {
		t.Errorf("with = %v, files %q; want the .sswan while f runs", err, seen)
	}
	if !slices.Contains(m.Calls, "root rm -rf -- "+runDir) {
		t.Errorf("calls = %q, lack the removal", m.Calls)
	}
	if mode != 0o700 {
		t.Errorf("mode of %s = %o, want 700", runDir, mode)
	}
	if _, left := m.Dirs[runDir]; left {
		t.Errorf("%s was left", runDir)
	}
}

func TestWithRemovesTheSswanWhereFFailsAndKeepsItsError(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	boom := errors.New("boom")
	if err := newProfile(m).with(t.Context(), func() error { return boom }); !errors.Is(err, boom) {
		t.Errorf("error = %v, want boom", err)
	}
	if _, left := m.Dirs[runDir]; left || len(m.Files) != 0 {
		t.Errorf("left %v and %q", m.Dirs, m.Files)
	}
}

func TestWithTakesAwayWhatALostRunLeft(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Dirs[runDir] = 0o755
	m.Files[runDir+"/old.sswan"] = []byte("old")
	var seen []string
	err := newProfile(m).with(t.Context(), func() error {
		seen = slices.Sorted(maps.Keys(m.Files))
		return nil
	})
	if want := []string{runDir + "/vpnclient.sswan"}; err != nil || !slices.Equal(seen, want) {
		t.Errorf("with = %v, files %q; want %q alone", err, seen, want)
	}
}

// A Ctrl-C ends the context while f runs: the directory still goes, on a context that is live.
func TestWithRemovesTheSswanWhereTheContextEnds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	m := &endedMachine{Machine: effecttest.NewMachine()}
	p := newProfile(m.Machine)
	p.m = m
	if err := p.with(ctx, func() error { cancel(); return ctx.Err() }); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want the context's end", err)
	}
	if last := m.ended[len(m.ended)-1]; last || len(m.Files) != 0 {
		t.Errorf("last removal on an ended context %v, files left %q", last, m.Files)
	}
}

// endedMachine records whether each root command ran on a context that had ended.
type endedMachine struct {
	*effecttest.Machine
	ended []bool
}

func (m *endedMachine) RunRoot(ctx context.Context, name string, args ...string) ([]byte, error) {
	m.ended = append(m.ended, ctx.Err() != nil)
	return m.Machine.RunRoot(ctx, name, args...)
}
