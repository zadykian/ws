package review

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// A call that is not the fork service's, in a fork of the reviewer guest, exits 64 and runs no
// query.
func TestRoundRefusesABadCall(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	for name, c := range map[string]struct {
		edit  func(*effecttest.Machine)
		input string
		want  string
	}{
		"no fork":         {func(m *effecttest.Machine) { delete(m.Files, handles.ForkMark) }, token + "\n", "this is no fork"},
		"no WS_REVIEW":    {func(m *effecttest.Machine) { m.Files[valuesFile] = []byte("---\n") }, token + "\n", "holds no WS_REVIEW"},
		"no token":        {func(*effecttest.Machine) {}, "\n", "no claude token"},
		"another PR":      {func(m *effecttest.Machine) { m.Files[prFile] = []byte("acme/other#7\n") }, token + "\n", "reviews acme/other#7"},
		"a bad WS_REVIEW": {func(m *effecttest.Machine) { m.Files[valuesFile] = []byte("WS_REVIEW: {rounds: 0}\n") }, token + "\n", "WS_REVIEW.rounds"},
	} {
		t.Run(name, func(t *testing.T) {
			m := fork(t)
			c.edit(m)
			var out, errs bytes.Buffer
			code := Round(t.Context(), m, strings.NewReader(c.input), &out, &errs, testPR, config(&slept))
			if code != ExitUsage || !strings.Contains(errs.String(), c.want) {
				t.Errorf("exit %d, errors %q, want 64 and %q", code, errs.String(), c.want)
			}
			if strings.Contains(strings.Join(m.Calls, "\n"), "gh api") {
				t.Errorf("a refused call ran gh: %v", m.Calls)
			}
		})
	}
}

// The fork writes its pull request at its first call, and takes the same one in any case later.
func TestRoundBindsTheForkToItsPullRequest(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	m := fork(t)
	serve(t, m, marked(openPR(), 1, head, "APPROVED"))
	if code, _, errs := run(t, m, config(&slept)); code != ExitPosted {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if got := string(m.Files[prFile]); got != "acme/ws#7\n" || m.Modes[prFile] != 0o600 || m.Dirs[stateDir] != 0o700 {
		t.Errorf("the pull request's file holds %q at %o, its dir %o", got, m.Modes[prFile], m.Dirs[stateDir])
	}
	m.Files[prFile] = []byte("ACME/WS#7\n")
	if code, _, errs := run(t, m, config(&slept)); code != ExitPosted {
		t.Errorf("the same pull request in another case gave exit %d: %s", code, errs)
	}
}

// [R] takes no round of a pull request that is not open, or by another author than the author's
// bot and the maintainer.
func TestRoundRefusesAClosedOrForeignPullRequest(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	closed := openPR()
	closed.State = "MERGED"
	foreign := openPR()
	foreign.Author = user("stranger")
	impostor := openPR()
	impostor.Author = user("ws-author")
	for name, c := range map[string]struct {
		p    pull
		want string
	}{
		"merged":                  {closed, "acme/ws#7 is merged, not open"},
		"another user":            {foreign, "is by stranger, not ws-author[bot] or zadykian"},
		"a user named as the bot": {impostor, "is by ws-author, not"},
	} {
		t.Run(name, func(t *testing.T) {
			m := fork(t)
			serve(t, m, c.p)
			code, _, errs := run(t, m, config(&slept))
			if code != ExitRefused || !strings.Contains(errs, c.want) || streams(m) != 0 {
				t.Errorf("exit %d, %d runs of claude, errors %q, want 65 and %q", code, streams(m), errs, c.want)
			}
		})
	}
	m := fork(t)
	p := openPR()
	p.Author = user("zadykian")
	serve(t, m, marked(p, 1, head, "COMMENTED"))
	if code, _, errs := run(t, m, config(&slept)); code != ExitPosted {
		t.Errorf("the maintainer's pull request gave exit %d: %s", code, errs)
	}
}

// A call at a head that [R] reviewed prints that round, and runs no claude.
func TestRoundAnswersAReviewedHead(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	m := fork(t)
	p := marked(openPR(), 1, head, "COMMENTED")
	line := 12
	p.ReviewThreads.Nodes = []thread{
		{ID: "T1", Path: "a.go", Line: &line, Comments: struct {
			Nodes []comment `json:"nodes"`
		}{[]comment{{Author: bot("ws-review"), Body: "M1, medium: a fault.\nmore"}}}},
		{ID: "T2", Path: "b.go", IsResolved: true, Comments: struct {
			Nodes []comment `json:"nodes"`
		}{[]comment{{Author: bot("ws-review"), Body: "L1"}}}},
	}
	serve(t, m, p)
	code, out, errs := run(t, m, config(&slept))
	want := "round 1 of 2 at 111111111111: COMMENTED\nLooks right.\na.go:12  T1  M1, medium: a fault.\nopen threads: 1\n"
	if code != ExitPosted || out != want || streams(m) != 0 {
		t.Errorf("exit %d, %d runs, output %q, errors %q; want\n%s", code, streams(m), out, errs, want)
	}
}

// Past WS_REVIEW rounds, a call prints that [R] stopped, and its last round.
func TestRoundStopsPastTheRounds(t *testing.T) {
	t.Parallel()
	var slept []time.Duration
	m := fork(t)
	serve(t, m, marked(marked(openPR(), 1, base, "COMMENTED"), 2, oldHead, "COMMENTED"))
	code, out, _ := run(t, m, config(&slept))
	if code != ExitPosted || !strings.HasPrefix(out, "[R] stopped after 2 rounds\nround 2 of 2 at 222222222222") || streams(m) != 0 {
		t.Errorf("exit %d, %d runs, output %q", code, streams(m), out)
	}
}
