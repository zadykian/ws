package daemon

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// roundToken is a made-up claude token, which the fake decrypt gives.
const roundToken = "made-up-claude-token"

var (
	pr7 = wire.PR{Owner: "acme", Repo: "ws", Number: 7}
	pr8 = wire.PR{Owner: "acme", Repo: "ws", Number: 8}
)

// roundExec is one exec of the fork command: its argv and what its standard input held.
type roundExec struct {
	argv  []string
	stdin string
}

// rounding is the fake machine whose decrypt gives the token anew each time, as the service clears
// what it read, and whose fork commands play.
type rounding struct {
	*effecttest.Machine
	play  func(ctx context.Context, spec effect.StreamSpec) (int, error)
	execs chan roundExec
}

func (r *rounding) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := r.Machine.Run(ctx, name, args...)
	if name == "systemd-creds" && err == nil {
		return []byte(roundToken), nil
	}
	return out, err
}

func (r *rounding) Stream(ctx context.Context, spec effect.StreamSpec, name string, args ...string) (int, error) {
	if name == "incus" && slices.Contains(args, "systemd-run") {
		in, _ := io.ReadAll(spec.Stdin)
		r.execs <- roundExec{argv: args, stdin: string(in)}
		return r.play(ctx, spec)
	}
	return r.Machine.Stream(ctx, spec, name, args...)
}

// reviewHost is a service whose guest b reviews. Its fork b-1 is acme/ws#7's, and b-2 acme/ws#8's,
// each running and with /root in its record.
func reviewHost(t *testing.T, review Review, play func(context.Context, effect.StreamSpec) (int, error)) (*host, *rounding) {
	t.Helper()
	root := map[string]bool{"/root": false}
	list := incusList(t, held{name: "a", id: 900001}, held{name: "b", id: 900002},
		held{name: "b-1", id: 900003, parent: "b", label: roundLabel(pr7), dirs: []string{"/root"}, inRepo: root},
		held{name: "b-2", id: 900004, parent: "b", label: roundLabel(pr8), dirs: []string{"/root"}, inRepo: root})
	h := newHost(t, list, "a", "b", "b-1")
	r := &rounding{Machine: h.m, play: play, execs: make(chan roundExec, 8)}
	h.svc.M = r
	h.svc.Load = limitsOf(Limits{Running: 8, Total: 16, Depth: 3, Idle: time.Minute, Keep: time.Hour, Review: review})
	h.m.Files[reviewToken] = []byte("sealed")
	h.m.Results["systemd-creds decrypt --name="+handles.ReviewToken+" --newline=no "+reviewToken+" -"] = effecttest.Result{}
	h.run(t)
	return h, r
}

func reviewCall(t *testing.T, sock string, pr string) []wire.Frame {
	t.Helper()
	payload, err := wire.Call(wire.OpReview, wire.ReviewRequest{PR: pr})
	if err != nil {
		t.Fatal(err)
	}
	return call(t, sock, payload)
}

func reviewReply(t *testing.T, frames []wire.Frame) wire.ReviewReply {
	t.Helper()
	last := frames[len(frames)-1]
	var reply wire.Reply
	var out wire.ReviewReply
	if last.Type != wire.TypeReply || wire.Decode(last.Payload, &reply) != nil || json.Unmarshal(reply.Data, &out) != nil {
		t.Fatalf("frames %q end in no review's reply", frames)
	}
	return out
}

// played returns a fork command that writes out and a line of err, then exits with exit.
func played(out, err string, exit int) func(context.Context, effect.StreamSpec) (int, error) {
	return func(_ context.Context, spec effect.StreamSpec) (int, error) {
		_, _ = io.WriteString(spec.Stdout, out)
		_, _ = io.WriteString(spec.Stderr, err)
		return exit, nil
	}
}

// waiting returns a fork command that waits for a word on release, and tells ended as it ends
// whether its context ended first.
func waiting(release <-chan struct{}, ended chan<- bool) func(context.Context, effect.StreamSpec) (int, error) {
	return func(ctx context.Context, spec effect.StreamSpec) (int, error) {
		select {
		case <-release:
		case <-ctx.Done():
		}
		ended <- ctx.Err() != nil
		_, _ = io.WriteString(spec.Stdout, "posted\n")
		return 0, nil
	}
}

// Each refusal comes before any round, with its code. The refused are a request that does not
// read, the host's root, the reviewer and its forks, and a host with no claude token or reviewer.
func TestReviewRefusals(t *testing.T) {
	t.Parallel()
	h, _ := reviewHost(t, Review{Guest: "b", Parallel: 1}, nil)
	for _, c := range []struct {
		sock, pr, code string
		exit           int
	}{
		{h.sock("a"), "acme/ws", "bad-request", wire.ExitUsage},
		{h.svc.RootSocket, "acme/ws#7", "no-caller", wire.ExitNoPerm},
		{h.sock("b"), "acme/ws#7", "no-perm", wire.ExitNoPerm},
		{h.sock("b-1"), "acme/ws#7", "no-perm", wire.ExitNoPerm},
	} {
		if f := failOf(t, reviewCall(t, c.sock, c.pr)); f.Code != c.code || f.Exit != c.exit {
			t.Errorf("%s from %s: fail %+v, want %s %d", c.pr, c.sock, f, c.code, c.exit)
		}
	}
	delete(h.m.Files, reviewToken)
	if f := failOf(t, reviewCall(t, h.sock("a"), "acme/ws#7")); f.Code != "no-token" || f.Exit != wire.ExitUnavailable {
		t.Errorf("no token: fail %+v", f)
	}
	if called(h.m.Calls, "run systemd-creds") >= 0 {
		t.Errorf("a refusal decrypted the token: %q", h.m.Calls)
	}
	none, _ := reviewHost(t, Review{}, nil)
	if f := failOf(t, reviewCall(t, none.sock("a"), "acme/ws#7")); f.Code != "no-review" || f.Exit != wire.ExitUnavailable || f.Message != "no guest takes WS_REVIEW" {
		t.Errorf("no reviewer: fail %+v", f)
	}
}

// The round runs the fork command in the pull request's fork, the pull request one word of its
// argv and the token on its standard input alone. Its output is the reply's, and its standard
// error comes as notes.
func TestReviewRunsTheForkCommand(t *testing.T) {
	t.Parallel()
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 2}, played("round 1 of 5 at abc: COMMENTED\n", "review: a try failed\n", 0))
	frames := reviewCall(t, h.sock("a"), "ACME/ws#7")
	got := reviewReply(t, frames)
	if got.Exit != 0 || got.Out != "round 1 of 5 at abc: COMMENTED\n" || !strings.Contains(streamed(frames, wire.TypeNote), "review: a try failed") {
		t.Errorf("reply %+v, frames %q", got, frames)
	}
	e := <-r.execs
	want := append(append([]string{}, reviewArgv...), "ACME/ws#7")
	if e.argv[1] != "b-1" || !slices.Equal(e.argv[len(e.argv)-len(want):], want) || e.stdin != roundToken+"\n" {
		t.Errorf("exec %q, stdin %q", e.argv, e.stdin)
	}
	if slices.ContainsFunc(append(e.argv, h.m.Calls...), func(s string) bool { return strings.Contains(s, roundToken) }) {
		t.Errorf("the token is in an argument: %q %q", e.argv, h.m.Calls)
	}
}

// A round's text reaches the caller's terminal with its lines and tabs, whatever its exit. It keeps
// no other control character, as an escape in a comment would write the clipboard or hide a line.
func TestReviewReplyIsPrintable(t *testing.T) {
	t.Parallel()
	h, _ := reviewHost(t, Review{Guest: "b", Parallel: 1}, played("a\x1b]52;c;QUJD\a\n\tb\x1b[2J\rc\n", "", 1))
	want := wire.ReviewReply{Exit: 1, Out: "a?]52;c;QUJD?\n\tb?[2J?c\n"}
	if got := reviewReply(t, reviewCall(t, h.sock("a"), "acme/ws#7")); got != want {
		t.Errorf("reply %+v, want %+v", got, want)
	}
}

// Calls of one pull request at once make one round that runs and one that waits, which each later
// call joins. The waiting round runs once the first ends.
func TestReviewJoinsTheRounds(t *testing.T) {
	t.Parallel()
	release, ended := make(chan struct{}), make(chan bool, 4)
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 2}, waiting(release, ended))
	replies := make(chan wire.ReviewReply, 3)
	ask := func() { replies <- reviewReply(t, reviewCall(t, h.sock("a"), "acme/ws#7")) }
	go ask()
	<-r.execs
	go ask()
	go ask()
	waitUntil(t, func() bool {
		h.svc.flights.mu.Lock()
		defer h.svc.flights.mu.Unlock()
		p := h.svc.flights.byKey[pr7.Key()]
		if p == nil || p.waiting == nil {
			return false
		}
		p.waiting.mu.Lock()
		defer p.waiting.mu.Unlock()
		return len(p.waiting.calls) == 2
	})
	release <- struct{}{}
	<-r.execs
	release <- struct{}{}
	for range 3 {
		if got := <-replies; got.Exit != 0 || got.Out != "posted\n" {
			t.Errorf("reply %+v", got)
		}
	}
	if len(r.execs) != 0 {
		t.Errorf("%d rounds past two", len(r.execs))
	}
}

// With parallel 1, a second pull request's round waits in line for the first's, and says so.
func TestReviewQueuesPastParallel(t *testing.T) {
	t.Parallel()
	release, ended := make(chan struct{}), make(chan bool, 4)
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 1}, waiting(release, ended))
	first := make(chan wire.ReviewReply, 1)
	go func() { first <- reviewReply(t, reviewCall(t, h.sock("a"), "acme/ws#7")) }()
	<-r.execs
	second := make(chan []wire.Frame, 1)
	go func() { second <- reviewCall(t, h.sock("a"), "acme/ws#8") }()
	waitUntil(t, func() bool { return len(h.svc.rounds.List()[0].Waiters) == 1 })
	if len(r.execs) != 0 {
		t.Fatal("the second round ran past parallel 1")
	}
	release <- struct{}{}
	<-first
	if e := <-r.execs; e.argv[1] != "b-2" {
		t.Errorf("second exec in %s", e.argv[1])
	}
	release <- struct{}{}
	frames := <-second
	if note := streamed(frames, wire.TypeNote); !strings.Contains(note, "round of acme/ws#8: waiting for review: held by acme/ws#7") {
		t.Errorf("notes %q", note)
	}
}

// A client that leaves ends its call alone: the round runs to its end.
func TestReviewGoesOnPastItsClient(t *testing.T) {
	t.Parallel()
	release, ended := make(chan struct{}), make(chan bool, 1)
	h, r := reviewHost(t, Review{Guest: "b", Parallel: 1}, waiting(release, ended))
	conn := openCall(t, h.sock("a"), wire.OpReview, wire.ReviewRequest{PR: "acme/ws#7"})
	<-r.execs
	_ = conn.Close()
	waitUntil(t, func() bool {
		h.svc.flights.mu.Lock()
		defer h.svc.flights.mu.Unlock()
		f := h.svc.flights.byKey[pr7.Key()].running
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.calls) == 0
	})
	release <- struct{}{}
	if cancelled := <-ended; cancelled {
		t.Error("the round ended with its client")
	}
	waitUntil(t, func() bool {
		h.svc.flights.mu.Lock()
		defer h.svc.flights.mu.Unlock()
		return len(h.svc.flights.byKey) == 0
	})
}

// A label takes a name's form but not a fork's, within a name's 63, and two owners' repos of one
// name take two.
func TestRoundLabel(t *testing.T) {
	t.Parallel()
	long := wire.PR{Owner: "acme", Repo: strings.Repeat("Ab_", 40), Number: 1234567890}
	for _, pr := range []wire.PR{pr7, long, {Owner: "a", Repo: "...x", Number: 1}, {Owner: "a", Repo: "_", Number: 1}} {
		if l := roundLabel(pr); !ValidName(l) || handles.IsForkName(l) {
			t.Errorf("%s: label %q", pr, l)
		}
	}
	if got := roundLabel(pr7); !strings.HasPrefix(got, "r-ws-7-") || len(got) != len("r-ws-7-")+8 {
		t.Errorf("label %q", got)
	}
	if roundLabel(pr7) == roundLabel(wire.PR{Owner: "other", Repo: "ws", Number: 7}) || roundLabel(pr7) != roundLabel(wire.PR{Owner: "ACME", Repo: "WS", Number: 7}) {
		t.Error("the hash does not follow the key")
	}
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("the state did not come in 5 s")
}
