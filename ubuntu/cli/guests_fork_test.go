package cli

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	enginecli "github.com/zadykian/ws/engine/cli"
	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/guestremoval"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// fakeForks is the fork service as guests remove sees it: its forks, their checks' replies by name,
// and the calls it took. made holds the forks that the guest makes before each list, by its count,
// and fails the errors of the calls that name a fork.
type fakeForks struct {
	entries   []wire.Entry
	listErr   error
	reloadErr error
	checks    map[string]wire.RemoveReply
	made      map[int][]wire.Entry
	fails     map[string]error
	lists     int
	reloads   int
	removed   []string
}

func (f *fakeForks) Reload(context.Context) error {
	f.reloads++
	return f.reloadErr
}

func (f *fakeForks) List(context.Context) ([]wire.Entry, error) {
	f.lists++
	f.entries = append(f.entries, f.made[f.lists]...)
	return slices.Clone(f.entries), f.listErr
}

func (f *fakeForks) Remove(_ context.Context, req wire.RemoveRequest) (wire.RemoveReply, error) {
	if err := f.fails[req.Name]; err != nil {
		return wire.RemoveReply{}, err
	}
	reply, ok := f.checks[req.Name]
	if !ok {
		reply.Forks = []string{req.Name}
	}
	if !req.Check {
		if !req.Force || !req.Tree {
			return wire.RemoveReply{}, errors.New("a guest's removal takes its forks by force and whole")
		}
		f.removed = append(f.removed, reply.Forks...)
		f.entries = slices.DeleteFunc(f.entries, func(e wire.Entry) bool { return slices.Contains(reply.Forks, e.Name) })
		reply.Commands, reply.Guarded = nil, nil
	}
	return reply, nil
}

// removeOldForks runs guests remove old over the fork service, with the answer.
func removeOldForks(m *effecttest.Machine, u effect.Units, forks guestremoval.Forks, answer string) (string, string, error) {
	c := newGuestsCmd(enginecli.Env{Machine: m}, u, forks, noForks)
	var out, errs bytes.Buffer
	c.SetArgs([]string{"remove", "old"})
	c.SetIn(strings.NewReader(answer))
	c.SetOut(&out)
	c.SetErr(&errs)
	err := c.Execute()
	return out.String(), errs.String(), err
}

// A guest's end takes its listener of the fork service with it: remove asks the service to read the
// directories again once the guest's is gone. A service that is down only warns.
func TestGuestsRemoveReloadsTheForkService(t *testing.T) {
	t.Parallel()
	forks := &fakeForks{}
	if _, _, err := removeOldForks(removeMachine(), &effecttest.Units{}, forks, "yes\n"); err != nil || forks.reloads != 1 {
		t.Errorf("err = %v, asked %d times, want once", err, forks.reloads)
	}
	out, errs, err := removeOldForks(removeMachine(), &effecttest.Units{}, &fakeForks{reloadErr: errors.New("down")}, "yes\n")
	if err != nil || !strings.Contains(errs, "warning: the fork service did not drop") {
		t.Errorf("a down service: out %q, errs %q, err %v", out, errs, err)
	}
}

// oldsForks is a service that holds old's forks old-1, with old-1-1 below it, and old-2. old-1-1
// holds work in /src, and the guard could not check old-2.
func oldsForks() *fakeForks {
	return &fakeForks{
		entries: []wire.Entry{{Name: "old-1", Parent: "old"}, {Name: "old-1-1", Parent: "old-1"}, {Name: "old-2", Parent: "old"}, {Name: "b-1", Parent: "b"}},
		checks: map[string]wire.RemoveReply{
			"old-1": {Forks: []string{"old-1", "old-1-1"}, Guarded: []wire.Work{{Name: "old-1-1", Repos: []wire.Repo{{Path: "/src", Commits: 1, Changed: []string{"a.go"}}}}}},
			"old-2": {Forks: []string{"old-2"}, Guarded: []wire.Work{{Name: "old-2", Unchecked: true, Fault: "its start failed"}}},
		},
	}
}

// A guest with forks asks once, naming them and the work they hold as a guest's fork remove does.
// Its yes removes them, each subtree whole, before the guest.
func TestGuestsRemoveAsksOnceForItsForks(t *testing.T) {
	t.Parallel()
	m, forks := removeMachine(), oldsForks()
	out, errs, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || strings.Count(errs, "? (yes/no)") != 1 ||
		!strings.Contains(errs, "and its forks old-1, old-1-1, old-2, whose work goes too: old-1-1 holds work in /src "+
			"(1 commits no remote holds; changed a.go); old-2 is unchecked: its start failed?") {
		t.Fatalf("errs %q, err %v, want one question naming the forks, old-1-1's work and old-2's fault", errs, err)
	}
	if strings.Join(forks.removed, " ") != "old-1 old-1-1 old-2" || !strings.Contains(out, "removed the fork old-1-1\n") {
		t.Errorf("removed %q, out %q, want old's forks", forks.removed, out)
	}
	if i := strings.Index(out, "removed the fork old-2"); i < 0 || i > strings.Index(out, "deleted the guest old") {
		t.Errorf("out %q, want the forks removed before the guest", out)
	}
}

// The question says which forks run a command, also where none holds work.
func TestGuestsRemoveNamesTheCommandsOfItsForks(t *testing.T) {
	t.Parallel()
	for work, want := range map[bool]string{
		false: "its forks old-1, old-1-1, old-2, none of which holds work; old-1 runs 2 commands; old-2 runs 1 commands?",
		true:  "old-2 is unchecked: its start failed; old-1 runs 2 commands; old-2 runs 1 commands?",
	} {
		forks := oldsForks()
		for name, n := range map[string]int{"old-1": 2, "old-2": 1} {
			check := forks.checks[name]
			check.Commands = map[string]int{name: n}
			if !work {
				check.Guarded = nil
			}
			forks.checks[name] = check
		}
		_, errs, err := removeOldForks(removeMachine(), &effecttest.Units{}, forks, "yes\n")
		if err != nil || strings.Count(errs, "? (yes/no)") != 1 || !strings.Contains(errs, want) {
			t.Errorf("with work %v: errs %q, err %v, want one question with %q", work, errs, err, want)
		}
	}
}

// A fork that the guest makes during the question, or as its forks go, goes too, so that none
// outlives the guest.
func TestGuestsRemoveTakesTheForksMadeMeanwhile(t *testing.T) {
	t.Parallel()
	m, forks := removeMachine(), oldsForks()
	forks.made = map[int][]wire.Entry{2: {{Name: "old-3", Parent: "old"}}, 3: {{Name: "old-4", Parent: "old"}}}
	out, _, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || strings.Join(forks.removed, " ") != "old-1 old-1-1 old-2 old-3 old-4" {
		t.Fatalf("err %v, removed %q, want old-3 and old-4 too", err, forks.removed)
	}
	if i := strings.Index(out, "removed the fork old-4"); i < strings.Index(out, "deleted the guest old") {
		t.Errorf("out %q, want old-4 swept once the guest is gone", out)
	}
}

// A fork that the sweep after the guest fails to remove stops no other, and a rerun, which finds no
// guest, asks for the forks it left and removes them. A name that Incus holds is no removed guest.
func TestGuestsRemoveRerunTakesTheForksLeft(t *testing.T) {
	t.Parallel()
	m, forks := removeMachine(), oldsForks()
	forks.made = map[int][]wire.Entry{3: {{Name: "old-3", Parent: "old"}, {Name: "old-4", Parent: "old"}}}
	forks.fails = map[string]error{"old-3": errors.New("busy")}
	if _, _, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n"); err == nil || !strings.Contains(err.Error(), "old-3") || !slices.Contains(forks.removed, "old-4") {
		t.Fatalf("err %v, removed %q, want old-3's fault and old-4 removed", err, forks.removed)
	}
	m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[]`)}
	forks.fails = nil
	out, errs, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || !strings.Contains(errs, "old-3") || !strings.Contains(out, "removed the fork old-3\n") {
		t.Errorf("rerun: out %q, errs %q, err %v, want old-3 asked for and removed", out, errs, err)
	}
	if n := slices.Index(m.Calls, "run incus delete --force old"); n < 0 || slices.Contains(m.Calls[n+1:], "run incus delete --force old") {
		t.Errorf("calls %q, want the guest deleted once", m.Calls)
	}
	m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"old","profiles":["default"]}]`)}
	forks.entries = []wire.Entry{{Name: "old-5", Parent: "old"}}
	if _, _, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n"); err == nil || !strings.Contains(err.Error(), "no guest of ws's") || slices.Contains(forks.removed, "old-5") {
		t.Errorf("another profile's old: err %v, removed %q, want a refusal", err, forks.removed)
	}
}

// A fork that goes between the list and its check is no fault: the question leaves it out.
func TestGuestsRemoveSkipsAForkGoneBeforeItsCheck(t *testing.T) {
	t.Parallel()
	m, forks := removeMachine(), oldsForks()
	forks.fails = map[string]error{"old-2": &client.Error{Fail: wire.Fail{Code: "not-found", Message: "no such fork"}}}
	_, errs, err := removeOldForks(m, &effecttest.Units{}, forks, "yes\n")
	if err != nil || !strings.Contains(errs, "and its forks old-1, old-1-1, whose") {
		t.Errorf("errs %q, err %v, want a question without old-2", errs, err)
	}
}

// A no keeps the guest and its forks.
func TestGuestsRemoveNoKeepsTheForks(t *testing.T) {
	t.Parallel()
	m, forks := removeMachine(), oldsForks()
	if _, _, err := removeOldForks(m, &effecttest.Units{}, forks, "no\n"); err == nil || len(forks.removed) > 0 {
		t.Errorf("err %v, removed %q, want a refusal and none removed", err, forks.removed)
	}
}

// Where the service does not answer and Incus holds a fork of the guest, the guest stays, so that
// no fork outlives it.
func TestGuestsRemoveRefusesWhereTheServiceIsDown(t *testing.T) {
	t.Parallel()
	m := removeMachine()
	m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"old","status":"Stopped","profiles":["ws"]},` +
		`{"name":"old-1","status":"Stopped","profiles":["ws-fork"],"config":{"user.ws.parent":"old"}}]`)}
	_, _, err := removeOldForks(m, &effecttest.Units{}, &fakeForks{listErr: errors.New("down")}, "yes\n")
	if err == nil || !strings.Contains(err.Error(), "forks of old stay in Incus, and the fork service that removes them does not answer") || slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run incus delete") }) {
		t.Errorf("err %v, calls %q, want a refusal and no delete", err, m.Calls)
	}
}

// A fork names its parent, so the list shows it neither as a guest nor as a stray.
func TestGuestsListShowsNoFork(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	m.Files[hostVars] = []byte(guestsFile)
	m.Results["incus list --columns ns --format json"] = effecttest.Result{Out: []byte(`[{"name":"lab","status":"Running","profiles":["ws"]},` +
		`{"name":"lab-1","status":"Running","profiles":["ws"],"config":{"user.ws.parent":"lab"}},` +
		`{"name":"lab-2","status":"Stopped","profiles":["ws-fork"],"config":{"user.ws.parent":"lab"}}]`)}
	out, err := runGuests(m, "", "list")
	if want := "lab\t10.99.72.10\tRunning\n"; err != nil || out != want {
		t.Errorf("list = %q, %v, want %q", out, err, want)
	}
}
