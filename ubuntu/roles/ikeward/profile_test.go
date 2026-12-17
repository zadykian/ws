package ikeward

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/internal/ikewardinstall"
)

func newProfile(m *effecttest.Machine) profile {
	return profile{m: m, files: Profile{P12: []byte("p12"), Sswan: []byte("sswan")}}
}

func lookupOf(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestProfileFromUnset(t *testing.T) {
	t.Parallel()
	p, set, err := ProfileFrom(lookupOf(map[string]string{ikewardinstall.PasswordVar: "hunter2"}))
	if set || err != nil || len(p.P12)+len(p.Sswan)+len(p.Password) != 0 {
		t.Errorf("ProfileFrom = %v, %v, %v; want nothing, unset", p, set, err)
	}
}

func TestProfileFromDecodes(t *testing.T) {
	t.Parallel()
	// base64 without -w0 wraps at 76 columns; the decode takes both forms.
	p12 := []byte(strings.Repeat("\x00\xffkey", 30))
	enc := base64.StdEncoding.EncodeToString(p12)
	for _, in := range []string{enc, enc[:76] + "\n" + enc[76:] + "\n"} {
		p, set, err := ProfileFrom(lookupOf(map[string]string{ikewardinstall.P12Var: in, ikewardinstall.SswanVar: "{\"x\": 1}", ikewardinstall.PasswordVar: "hunter2"}))
		if !set || err != nil || string(p.P12) != string(p12) || string(p.Sswan) != `{"x": 1}` || p.Password != "hunter2" {
			t.Errorf("ProfileFrom = %v, %v; want the decoded profile", set, err)
		}
	}
	p, set, err := ProfileFrom(lookupOf(map[string]string{ikewardinstall.P12Var: "", ikewardinstall.SswanVar: ""}))
	if !set || err != nil || len(p.P12)+len(p.Sswan) != 0 {
		t.Errorf("ProfileFrom of empty variables = %v, %v; want set and empty", set, err)
	}
}

func TestProfileFromBadBase64NamesTheVariable(t *testing.T) {
	t.Parallel()
	_, set, err := ProfileFrom(lookupOf(map[string]string{ikewardinstall.P12Var: "not-base64-secret!", ikewardinstall.SswanVar: "s"}))
	if !set || err == nil || !strings.Contains(err.Error(), ikewardinstall.P12Var) {
		t.Fatalf("ProfileFrom = %v, %v; want an error naming %s", set, err, ikewardinstall.P12Var)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("error %q holds the value", err)
	}
}

func TestWithWritesTheFilesUnderTheirNamesAndRemovesThem(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	var seen string
	var mode fs.FileMode
	err := newProfile(m).with(t.Context(), func() error {
		seen = string(m.Files[runDir+"/vpnclient.p12"]) + string(m.Files[runDir+"/vpnclient.sswan"])
		mode = m.Dirs[runDir]
		return nil
	})
	if err != nil || seen != "p12sswan" {
		t.Errorf("with = %v, files %q; want the two files while f runs", err, seen)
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

func TestWithRemovesTheFilesWhereFFailsAndKeepsItsError(t *testing.T) {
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
	m.Files[runDir+"/old.p12"] = []byte("old")
	var seen []string
	err := newProfile(m).with(t.Context(), func() error {
		seen = slices.Sorted(maps.Keys(m.Files))
		return nil
	})
	if want := []string{runDir + "/vpnclient.p12", runDir + "/vpnclient.sswan"}; err != nil || !slices.Equal(seen, want) {
		t.Errorf("with = %v, files %q; want %q alone", err, seen, want)
	}
}

// A Ctrl-C ends the context while f runs: the directory still goes, on a context that is live.
func TestWithRemovesTheFilesWhereTheContextEnds(t *testing.T) {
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
