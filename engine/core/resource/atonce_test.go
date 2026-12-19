package resource_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
)

// made is a part that the fake machine holds where "test NAME" passes. Its change streams
// "make NAME", which a test can hold.
type made struct {
	m    *effecttest.Machine
	name string
}

func (p made) Plan(ctx context.Context) ([]resource.Change, error) {
	if _, err := p.m.Run(ctx, "test", p.name); err == nil {
		return nil, nil
	}
	return []resource.Change{making(p)}, nil
}

type making made

func (c making) String() string { return "make " + c.name }

func (c making) Apply(ctx context.Context) error {
	code, err := c.m.Stream(ctx, effect.StreamSpec{}, "make", c.name)
	if err == nil && code != 0 {
		err = fmt.Errorf("exit %d", code)
	}
	return err
}

// partsMachine is a fake machine that holds none of the parts names, and makes each.
func partsMachine(names ...string) *effecttest.Machine {
	m := effecttest.NewMachine()
	m.Streamers = map[string]effecttest.Streamer{}
	m.After = map[string]map[string]effecttest.Result{}
	for _, n := range names {
		m.Results["make "+n] = effecttest.Result{}
		m.After["make "+n] = map[string]effecttest.Result{"test " + n: {}}
	}
	return m
}

// twoChains is main and review, of two parts each, on m.
func twoChains(m *effecttest.Machine, outs *resource.Outs) resource.AtOnce {
	return resource.AtOnce{
		{Name: "main", Out: outs.Named("main"), Parts: []resource.Resource{made{m, "main-1"}, made{m, "main-2"}}},
		{Name: "review", Out: outs.Named("review"), Parts: []resource.Resource{made{m, "review-1"}, made{m, "review-2"}}},
	}
}

// meet starts a stream, then waits for the other chain's to start. Two chains that ran one after
// the other would never meet.
func meet(mine, theirs chan struct{}) effecttest.Streamer {
	return func(ctx context.Context, _ effect.StreamSpec) (int, error) {
		close(mine)
		select {
		case <-theirs:
			return 0, nil
		case <-ctx.Done():
			return -1, ctx.Err()
		case <-time.After(10 * time.Second):
			return -1, errors.New("the other chain's first part never started")
		}
	}
}

// count is how many times m's calls hold call.
func count(m *effecttest.Machine, call string) int {
	n := 0
	for _, c := range m.Calls {
		if c == call {
			n++
		}
	}
	return n
}

// saidBy is what out said of the chain name, in order.
func saidBy(out *effecttest.Out, name string) []string {
	var said []string
	for _, l := range out.Lines {
		if strings.HasPrefix(l, "say: "+name+": ") {
			said = append(said, l)
		}
	}
	return said
}

func applyAll(t *testing.T, a resource.AtOnce) error {
	t.Helper()
	changes, err := a.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	return changes[0].Apply(t.Context())
}

func TestAtOnceRunsEachChainBesideTheOthers(t *testing.T) {
	t.Parallel()
	m := partsMachine("main-1", "main-2", "review-1", "review-2")
	mainUp, reviewUp := make(chan struct{}), make(chan struct{})
	m.Streamers["make main-1"] = meet(mainUp, reviewUp)
	m.Streamers["make review-1"] = meet(reviewUp, mainUp)
	out := &effecttest.Out{}
	if err := applyAll(t, twoChains(m, resource.NewOuts(out))); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main", "review"} {
		want := []string{"say: " + name + ": make " + name + "-1", "say: " + name + ": make " + name + "-2"}
		if got := saidBy(out, name); !slices.Equal(got, want) {
			t.Errorf("%s said %q, want %q", name, got, want)
		}
		// The first part's plan holds, as nothing before it changed; the second plans once the
		// first has applied, and not before.
		if got := count(m, "run test "+name+"-1"); got != 1 {
			t.Errorf("%s-1 planned %d times, want 1", name, got)
		}
		after := slices.Index(m.Calls[slices.Index(m.Calls, "stream make "+name+"-1"):], "run test "+name+"-2")
		if got := count(m, "run test "+name+"-2"); got != 1 || after < 0 {
			t.Errorf("%s-2 planned %d times, after %s-1's apply %t; want once, after", name, got, name, after >= 0)
		}
	}
}

func TestAFailedChainLetsTheOthersFinish(t *testing.T) {
	t.Parallel()
	m := partsMachine("main-1", "main-2", "review-1", "review-2")
	m.Results["make review-1"] = effecttest.Result{Err: errors.New("boom")}
	out := &effecttest.Out{}
	err := applyAll(t, twoChains(m, resource.NewOuts(out)))
	if err == nil || err.Error() != "review: boom" {
		t.Errorf("err = %v, want review: boom", err)
	}
	if got, want := saidBy(out, "main"), []string{"say: main: make main-1", "say: main: make main-2"}; !slices.Equal(got, want) {
		t.Errorf("main said %q, want %q", got, want)
	}
	if !slices.Contains(m.Calls, "stream make main-2") || slices.Contains(m.Calls, "stream make review-2") {
		t.Errorf("calls %q: want main's parts both made and review-2 not", m.Calls)
	}
	if got := saidBy(out, "review"); got != nil {
		t.Errorf("review said %q, want nothing", got)
	}
}

func TestAtOncesPlanNamesEachChainsFirstChangeInTheChainsOrder(t *testing.T) {
	t.Parallel()
	m := partsMachine("main-2", "review-1", "review-2")
	m.Results["test main-1"] = effecttest.Result{}
	a := twoChains(m, resource.NewOuts(&effecttest.Out{}))
	changes, err := a.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	if got, want := step.Headline(changes[0]), "at once, from each chain's first change: main: make main-2; review: make review-1"; got != want {
		t.Errorf("headline = %q, want %q", got, want)
	}
	if got := count(m, "run test review-2"); got != 0 {
		t.Errorf("review-2 read %d times before review-1 applied, want none", got)
	}
	if err := changes[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if changes, err := a.Plan(t.Context()); err != nil || changes != nil {
		t.Errorf("settled: plan = %v, %v; want none", changes, err)
	}
}

// after is a part whose read fails until the part named applies, as a guest's setup reads only
// once the guest runs.
type after struct {
	m    *effecttest.Machine
	name string
}

func (p after) Plan(ctx context.Context) ([]resource.Change, error) {
	if _, err := p.m.Run(ctx, "test", p.name); err != nil {
		return nil, errors.New("read before " + p.name + " applied")
	}
	return nil, nil
}

func TestAPartReadsOnceThePartBeforeItApplies(t *testing.T) {
	t.Parallel()
	m := partsMachine("main-1")
	a := resource.AtOnce{{Name: "main", Out: resource.NewOuts(&effecttest.Out{}).Named("main"),
		Parts: []resource.Resource{made{m, "main-1"}, after{m, "main-1"}}}}
	if err := applyAll(t, a); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Calls, "stream make main-1") {
		t.Errorf("calls %q lack main-1 made", m.Calls)
	}
}

func TestAChainWhoseReadFailsLetsTheOthersFinish(t *testing.T) {
	t.Parallel()
	m := partsMachine("review-1")
	out := &effecttest.Out{}
	outs := resource.NewOuts(out)
	a := resource.AtOnce{
		{Name: "main", Out: outs.Named("main"), Parts: []resource.Resource{failing{}}},
		{Name: "review", Out: outs.Named("review"), Parts: []resource.Resource{made{m, "review-1"}, failing{}}},
	}
	changes, err := a.Plan(t.Context())
	if err != nil || len(changes) != 1 {
		t.Fatalf("plan = %v, %v; want one change", changes, err)
	}
	if got, want := step.Headline(changes[0]), "at once, from each chain's first change: main: its read failed; review: make review-1"; got != want {
		t.Errorf("headline = %q, want %q", got, want)
	}
	if err := changes[0].Apply(t.Context()); err == nil || err.Error() != "main: boom\nreview: boom" {
		t.Errorf("err = %v, want each chain's error", err)
	}
	if got, want := saidBy(out, "review"), []string{"say: review: make review-1"}; !slices.Equal(got, want) {
		t.Errorf("review said %q, want %q", got, want)
	}
}

func TestAReadThatFailsWhereNoChainHasAChangeFailsThePlan(t *testing.T) {
	t.Parallel()
	m := partsMachine()
	m.Results["test review-1"] = effecttest.Result{}
	a := resource.AtOnce{
		{Name: "main", Parts: []resource.Resource{failing{}}},
		{Name: "review", Parts: []resource.Resource{made{m, "review-1"}}},
	}
	if changes, err := a.Plan(t.Context()); err == nil || err.Error() != "main: boom" || changes != nil {
		t.Errorf("plan = %v, %v; want none and main's error", changes, err)
	}
}

func TestEachNamedLineStartsWithItsName(t *testing.T) {
	t.Parallel()
	out := &effecttest.Out{}
	lab := resource.NewOuts(out).Named("lab")
	lab.Say("said %d%%", 1)
	lab.Warn("warned")
	lab.Raw("raw")
	lab.ByHand("by hand")
	lab.Diff("f", []byte("a\n"), []byte("b\n"))
	want := []string{"say: lab: said 1%", "warn: lab: warned", "raw: lab: raw", "by hand: lab: by hand"}
	for line := range strings.SplitSeq(strings.TrimSuffix(effect.Diff("f", []byte("a\n"), []byte("b\n")), "\n"), "\n") {
		want = append(want, "raw: lab: "+line)
	}
	if !slices.Equal(out.Lines, want) {
		t.Errorf("lines = %q, want %q", out.Lines, want)
	}
}

// Under the race detector, a line printed without the shared lock fails the test.
func TestNamedLinesPrintedAtOnceStayWhole(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	outs := resource.NewOuts(effect.NewTerminal(&buf))
	const lines = 200
	var wg sync.WaitGroup
	for _, name := range []string{"main", "review"} {
		o := outs.Named(name)
		wg.Go(func() {
			for i := range lines {
				o.Raw("line %d of %s", i, name)
			}
		})
	}
	wg.Wait()
	next := map[string]int{}
	for line := range strings.Lines(buf.String()) {
		name, _, _ := strings.Cut(line, ": ")
		if want := fmt.Sprintf("%s: line %d of %s\n", name, next[name], name); line != want {
			t.Fatalf("line %q, want %q", line, want)
		}
		next[name]++
	}
	if next["main"] != lines || next["review"] != lines {
		t.Errorf("lines = %v, want %d of each", next, lines)
	}
}
