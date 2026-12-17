package review

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// A round that posted is the round, though [R]'s summary quotes claude's line of a usage limit, as
// a pull request's own text may hold it.
func TestRoundTakesAPostThatQuotesTheLimitLine(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	cfg := config(&slept)
	m := fork(t)
	serve(t, m, openPR())
	play(m, cfg, func(spec effect.StreamSpec) int {
		serve(t, m, marked(openPR(), 1, head, "COMMENTED"))
		_, _ = spec.Stdout.Write([]byte(`{"is_error":false,"result":"M1: it reads You've hit your session limit · resets 5pm (UTC) as a limit"}`))
		return 0
	})
	code, out, errs := run(t, m, cfg)
	if code != ExitPosted || !strings.HasPrefix(out, "round 1 of 2") {
		t.Errorf("exit %d, output %q, errors %q", code, out, errs)
	}
}

// A pull request that GitHub does not show [R] is refused at once, and draws no comment.
func TestRoundRefusesAPullRequestThatGitHubDoesNotShow(t *testing.T) {
	t.Parallel()
	for name, reply := range map[string]effecttest.Result{
		"null": {Out: []byte(`{"data":{"repository":{"pullRequest":null}}}`)},
		"not found": {Out: []byte(`{"data":{"repository":null},"errors":[{"type":"NOT_FOUND","message":"Could not resolve to a Repository"}]}`),
			Err: errors.New("exit status 1")},
	} {
		t.Run(name, func(t *testing.T) {
			var slept []time.Duration
			m := fork(t)
			m.Starts["gh api graphql"] = reply
			code, _, errs := run(t, m, config(&slept))
			if code != ExitRefused || len(slept) != 0 || len(m.Inputs) != 0 || !strings.Contains(errs, "GitHub shows [R] no pull request acme/ws#7") {
				t.Errorf("exit %d, slept %v, inputs %q, errors %q", code, slept, m.Inputs, errs)
			}
		})
	}
}

// Three tries that never read the pull request post no comment: no round was reached to name.
func TestRoundThatNeverReadThePullRequestPostsNoComment(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	m := fork(t)
	m.Starts["gh api graphql"] = effecttest.Result{Err: errors.New("exit status 1: connection refused")}
	code, _, errs := run(t, m, config(&slept))
	if code != ExitFailed || len(m.Inputs) != 0 || !strings.Contains(errs, "try 3 of 3 failed: gh's query of acme/ws#7") {
		t.Errorf("exit %d, inputs %q, errors %q", code, m.Inputs, errs)
	}
}

// A clone that an earlier try left, with or without its remote, gets its init and origin again.
func TestRoundSetsUpALeftCloneAgain(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	cfg := config(&slept)
	m := fork(t)
	m.Dirs["/root/review/acme/ws/7/.git"] = 0o755
	serve(t, m, openPR())
	play(m, cfg, func(effect.StreamSpec) int { serve(t, m, marked(openPR(), 1, head, "COMMENTED")); return 0 })
	code, _, errs := run(t, m, cfg)
	for _, want := range []string{"run git init -q /root/review/acme/ws/7",
		"run git -C /root/review/acme/ws/7 config remote.origin.url https://github.com/acme/ws.git"} {
		if !slices.Contains(m.Calls, want) {
			t.Errorf("exit %d, errors %q, no call %q in %v", code, errs, want, m.Calls)
		}
	}
}

// unbounded records each command that runs with no deadline.
type unbounded struct {
	*effecttest.Machine
	calls []string
}

func (u *unbounded) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if _, ok := ctx.Deadline(); !ok {
		u.calls = append(u.calls, name+" "+args[0])
	}
	return u.Machine.Run(ctx, name, args...)
}

// The bound of a try holds each of its commands, git's and gh's as well as claude's.
func TestEachCommandOfATryIsBounded(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	cfg := config(&slept)
	m := fork(t)
	serve(t, m, openPR())
	play(m, cfg, func(effect.StreamSpec) int { serve(t, m, marked(openPR(), 1, head, "COMMENTED")); return 0 })
	u := &unbounded{Machine: m}
	var out, errs strings.Builder
	code := Round(t.Context(), u, strings.NewReader(token+"\n"), &out, &errs, testPR, cfg)
	if code != ExitPosted || len(u.calls) != 0 {
		t.Errorf("exit %d, errors %q, unbounded %q", code, errs.String(), u.calls)
	}
}
