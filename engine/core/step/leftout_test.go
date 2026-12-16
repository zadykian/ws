package step_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/step"
)

func TestRunWithLeavesStepsOut(t *testing.T) {
	t.Parallel()
	x := []step.Change{change("x")}
	var log []string
	steps := []step.Step{
		&fake{name: "a", todo: x, log: &log},
		&fake{name: "b", waitsOn: "a", todo: x, log: &log},
		&fake{name: "c", todo: x, log: &log},
		&fake{name: "d", log: &log},
	}
	var ev []step.Event
	o := step.Options{
		Observer: observerFunc(func(e step.Event) { ev = append(ev, e) }),
		LeftOut:  func(name string) bool { return name == "a" || name == "d" },
	}
	changed, err := step.RunWith(context.Background(), steps, o)
	if err != nil || !changed {
		t.Fatalf("changed, err = %v, %v", changed, err)
	}
	wantLog := []string{"plan a", "plan c", "apply c", "plan c", "plan d"}
	if !slices.Equal(log, wantLog) {
		t.Errorf("log = %q, want %q", log, wantLog)
	}
	last := map[string]step.Event{}
	for _, e := range ev {
		last[e.Step] = e
	}
	if e := last["a"]; e.Kind != step.Done || !e.LeftOut || len(e.Changes) != 1 {
		t.Errorf("a ends %+v, want Done, LeftOut, with its change", e)
	}
	if e := last["b"]; e.Kind != step.Skipped || e.After != "a" || e.LeftOut {
		t.Errorf("b ends %+v, want Skipped after a", e)
	}
	if e := last["c"]; e.Kind != step.Done || e.LeftOut {
		t.Errorf("c ends %+v, want Done, applied", e)
	}
	if e := last["d"]; !e.LeftOut || len(e.Changes) != 0 {
		t.Errorf("d ends %+v, want LeftOut with no change", e)
	}
}

func TestRunWithLeaveOutPrintsLikeNone(t *testing.T) {
	t.Parallel()
	var log []string
	out := &effecttest.Out{}
	steps := []step.Step{&fake{name: "a", todo: []step.Change{change("x")}, log: &log}}
	o := step.Options{Observer: step.Printer{Out: out}, LeftOut: func(string) bool { return true }}
	if _, err := step.RunWith(context.Background(), steps, o); err != nil {
		t.Fatal(err)
	}
	if got := out.Lines; len(got) != 0 {
		t.Errorf("printed %q, want nothing", got)
	}
}

func TestRunWithCheckLeavesStepsOut(t *testing.T) {
	t.Parallel()
	var log []string
	x := []step.Change{change("x")}
	steps := []step.Step{
		&fake{name: "a", todo: x, log: &log},
		&fake{name: "b", todo: []step.Change{change("y")}, log: &log},
		&fake{name: "c", waitsOn: "a", todo: x, log: &log},
		&fake{name: "d", waitsOn: "a", todo: x, log: &log},
	}
	var ev []step.Event
	out := &effecttest.Out{}
	printer := step.Printer{Out: out}
	o := step.Options{Check: true, LeftOut: func(name string) bool { return name != "b" && name != "c" },
		Observer: observerFunc(func(e step.Event) { ev = append(ev, e); printer.Observe(e) })}
	changed, err := step.RunWith(context.Background(), steps, o)
	if err != nil || !changed {
		t.Fatalf("changed, err = %v, %v", changed, err)
	}
	if want := []string{"plan a", "plan b"}; !slices.Equal(log, want) {
		t.Errorf("log = %q, want %q", log, want)
	}
	if want := []string{"say: b: y", "say: c: after a"}; !slices.Equal(out.Lines, want) {
		t.Errorf("printed %q, want %q", out.Lines, want)
	}
	last := map[string]step.Event{}
	for _, e := range ev {
		last[e.Step] = e
	}
	if e := last["a"]; e.Kind != step.Done || !e.LeftOut || len(e.Changes) != 1 {
		t.Errorf("a ends %+v, want Done, LeftOut, with its change", e)
	}
	if e := last["d"]; e.Kind != step.Skipped || !e.LeftOut {
		t.Errorf("d ends %+v, want Skipped and LeftOut", e)
	}
}

func TestRunWithCountsNoChangeLeftOut(t *testing.T) {
	t.Parallel()
	x := []step.Change{change("x")}
	for _, check := range []bool{false, true} {
		var log []string
		steps := []step.Step{
			&fake{name: "a", todo: x, log: &log},
			&fake{name: "b", waitsOn: "a", todo: x, log: &log},
			&fake{name: "c", log: &log},
		}
		o := step.Options{Check: check, LeftOut: func(name string) bool { return name == "a" }}
		changed, err := step.RunWith(context.Background(), steps, o)
		if err != nil || changed {
			t.Errorf("check %v: changed, err = %v, %v, want no change", check, changed, err)
		}
	}
}

type observerFunc func(step.Event)

func (f observerFunc) Observe(e step.Event) { f(e) }

func TestALeftOutPlanThatFailsStopsNoRun(t *testing.T) {
	t.Parallel()
	var log []string
	x := []step.Change{change("x")}
	steps := []step.Step{
		&fake{name: "broken", planErr: errors.New("no file"), log: &log},
		&fake{name: "behind", waitsOn: "broken", todo: x, log: &log},
		&fake{name: "chosen", todo: x, log: &log},
	}
	out := &effecttest.Out{}
	o := step.Options{Observer: step.Printer{Out: out}, LeftOut: func(name string) bool { return name == "broken" }}
	changed, err := step.RunWith(context.Background(), steps, o)
	if err != nil || !changed {
		t.Fatalf("changed, err = %v, %v", changed, err)
	}
	want := []string{"warn: left out: broken: planning: no file", "say: behind: after broken", "say: chosen: applying 1 change(s)"}
	if !slices.Equal(out.Lines, want) {
		t.Errorf("printed %q, want %q", out.Lines, want)
	}
}

func TestACutPlanStopsTheRunThoughItsStepIsLeftOut(t *testing.T) {
	t.Parallel()
	ctx, cut := context.WithCancel(context.Background())
	cut()
	var log []string
	steps := []step.Step{
		&fake{name: "a", planErr: context.Canceled, log: &log},
		&fake{name: "b", log: &log},
	}
	_, err := step.RunWith(ctx, steps, step.Options{LeftOut: func(string) bool { return true }})
	if !errors.Is(err, context.Canceled) || len(log) != 1 {
		t.Errorf("err = %v, log = %q", err, log)
	}
}
