package secrets_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/roles/secrets"
)

// The lines that land a change of fnox.toml in the clone of o/n, at 18:00:00 UTC.
const (
	branch     = "ws/init-20261119-180000"
	statusLine = "git -C " + cloneDir + " status --porcelain=v1 -- fnox.toml"
	switchLine = "git -C " + cloneDir + " switch -q -c " + branch
	addLine    = "git -C " + cloneDir + " add -- fnox.toml"
	commitLine = "git -C " + cloneDir + " commit -q -S -m chore: set up -m The recipients."
	headLine   = "git -C " + cloneDir + " rev-parse HEAD"
	pushLine   = "env GIT_TERMINAL_PROMPT=0 git -C " + cloneDir + " push -q -u origin " + branch
	createLine = secrets.GH + " pr create --repo o/n --base main --head " + branch +
		" --title chore: set up --body The recipients."
	pullURL    = "https://github.com/o/n/pull/7"
	checksLine = secrets.GH + " pr checks " + pullURL + " --json name,bucket"
	mergeLine  = secrets.GH + " pr merge " + pullURL + " --merge --delete-branch --match-head-commit abc123"
	bothGreen  = `[{"name":"values","bucket":"pass"},{"name":"lint","bucket":"fail"},{"name":"gitleaks","bucket":"pass"}]`
	signsLine  = "a card signs the commit on " + branch + ": type its OpenPGP PIN where asked, and touch it where its light blinks\n"
	oneRunning = `[{"name":"values","bucket":"pass"},{"name":"gitleaks","bucket":"pending"}]`
)

var landing = secrets.Landing{Topic: "init", Title: "chore: set up", Body: "The recipients."}

// clock is Land's clock: each sleep moves it on, and runs the test's turn where it has one.
type clock struct {
	now   time.Time
	slept int
	turn  func(slept int)
}

func (k *clock) Now() time.Time { return k.now }

func (k *clock) Sleep(_ context.Context, d time.Duration) error {
	k.now = k.now.Add(d)
	k.slept++
	if k.turn != nil {
		k.turn(k.slept)
	}
	return nil
}

// opened is a change of o/n on m, whose fnox runs with keyFile.
func opened(t *testing.T, m *effecttest.Machine) *secrets.Change {
	t.Helper()
	path := func(name string) string { return map[string]string{"PATH": "/usr/bin"}[name] }
	c, err := secrets.OpenChange(t.Context(), m, path, keyFile, "")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// landable is a change of o/n that declared an input in fnox.toml, on a Mac where each line of its
// landing passes and both checks pass. It returns the calls made so far, which Land's come after.
func landable(t *testing.T) (*effecttest.Machine, *secrets.Change, *clock, int) {
	t.Helper()
	m := cloneable()
	m.Files[sharedFile] = []byte(fnoxWrote)
	for line, out := range map[string]string{
		statusLine: " M fnox.toml\n", switchLine: "", addLine: "", commitLine: "", headLine: "abc123\n",
		pushLine: "", createLine: "Creating pull request\n" + pullURL + "\n", checksLine: bothGreen, mergeLine: "",
		fnoxSet + "WS_GIT_TOKENS --provider age": "",
	} {
		m.Results[line] = effecttest.Result{Out: []byte(out)}
	}
	c := opened(t, m)
	if err := c.Declare(t.Context(), "WS_GIT_TOKENS"); err != nil {
		t.Fatal(err)
	}
	k := &clock{now: time.Date(2026, 11, 19, 18, 0, 0, 0, time.UTC)}
	c.Now, c.Sleep = k.Now, k.Sleep
	return m, c, k, len(m.Calls)
}

func TestLandOpensNothingWithoutAChange(t *testing.T) {
	t.Parallel()
	m, c, _, _ := landable(t)
	m.Results[statusLine] = effecttest.Result{}
	url, err := c.Land(context.Background(), &strings.Builder{}, landing)
	if url != "" || err != nil {
		t.Fatalf("Land of no change gives %q, %v, want nothing", url, err)
	}
	for _, line := range []string{switchLine, pushLine, createLine} {
		if slices.Contains(m.Calls, "run "+line) {
			t.Errorf("Land of no change ran %s", line)
		}
	}
}

func TestLandMergesOnceBothChecksPass(t *testing.T) {
	t.Parallel()
	m, c, k, before := landable(t)
	m.Results[checksLine] = effecttest.Result{Err: errors.New("[gh pr checks]: exit status 1: " +
		"no checks reported on the '" + branch + "' branch")}
	k.turn = func(slept int) {
		m.Results[checksLine] = effecttest.Result{Out: []byte(map[int]string{1: oneRunning, 2: bothGreen}[slept])}
	}
	var out strings.Builder
	url, err := c.Land(context.Background(), &out, landing)
	if url != pullURL || err != nil {
		t.Fatalf("Land gives %q, %v, want %s", url, err, pullURL)
	}
	var want []string
	for _, line := range []string{statusLine, switchLine, addLine, commitLine, headLine, pushLine, createLine,
		checksLine, checksLine, checksLine, mergeLine} {
		want = append(want, "run "+line)
	}
	if got := m.Calls[before:]; !slices.Equal(got, want) {
		t.Errorf("Land ran\n%q\nwant\n%q", got, want)
	}
	if k.slept != 2 {
		t.Errorf("Land slept %d times, want 2", k.slept)
	}
	if want := signsLine + "opened " + pullURL + "\nwaiting for the checks values and gitleaks of " + pullURL +
		"\nmerged " + pullURL + "\n"; out.String() != want {
		t.Errorf("Land printed %q, want %q", out.String(), want)
	}
}

func TestLandStopsOnAFailedCheck(t *testing.T) {
	t.Parallel()
	for _, bucket := range []string{"fail", "cancel"} {
		m, c, _, _ := landable(t)
		m.Results[checksLine] = effecttest.Result{Out: []byte(`[{"name":"values","bucket":"pass"},` +
			`{"name":"gitleaks","bucket":"` + bucket + `"}]`)}
		url, err := c.Land(context.Background(), &strings.Builder{}, landing)
		if url != pullURL || err == nil || !strings.Contains(err.Error(), "gitleaks") ||
			!strings.Contains(err.Error(), pullURL) {
			t.Errorf("a check of %s gives %q, %v, want an error naming gitleaks and the URL", bucket, url, err)
		}
		if slices.Contains(m.Calls, "run "+mergeLine) {
			t.Errorf("a check of %s merged", bucket)
		}
	}
}

// The card asks for its touch by a light alone, so Land says that a signature is due before git waits
// for one. A commit that no card signs pushes nothing.
func TestLandSaysThatACardSignsBeforeItsCommit(t *testing.T) {
	t.Parallel()
	m, c, _, _ := landable(t)
	m.Results[commitLine] = effecttest.Result{Err: errors.New("[git commit]: exit status 128: agent refused operation")}
	var out strings.Builder
	url, err := c.Land(context.Background(), &out, landing)
	if want := "agent refused operation: run the command again, as nothing is pushed"; url != "" || err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Errorf("a commit that no card signs gives %q, %v, want an error with %q", url, err, want)
	}
	if out.String() != signsLine {
		t.Errorf("Land printed %q before its commit, want %q", out.String(), signsLine)
	}
	if slices.Contains(m.Calls, "run "+pushLine) {
		t.Errorf("Land pushed a commit that no card signed: %q", m.Calls)
	}
}

func TestLandStopsWhereTheChecksOutlastTheWait(t *testing.T) {
	t.Parallel()
	m, c, k, _ := landable(t)
	m.Results[checksLine] = effecttest.Result{Out: []byte(oneRunning)}
	_, err := c.Land(context.Background(), &strings.Builder{}, landing)
	if err == nil || !strings.Contains(err.Error(), pullURL) || !strings.Contains(err.Error(), "15m0s") {
		t.Errorf("checks past the wait give %v, want an error naming the URL and 15m0s", err)
	}
	if k.slept != 90 || slices.Contains(m.Calls, "run "+mergeLine) {
		t.Errorf("Land slept %d times and ran %q, want 90 sleeps and no merge", k.slept, m.Calls)
	}
}

func TestLandNamesThePullRequestWhereTheMergeFails(t *testing.T) {
	t.Parallel()
	m, c, _, _ := landable(t)
	m.Results[mergeLine] = effecttest.Result{Err: errors.New("[gh pr merge]: exit status 1: not mergeable")}
	url, err := c.Land(context.Background(), &strings.Builder{}, landing)
	if url != pullURL || err == nil || !strings.Contains(err.Error(), pullURL) {
		t.Errorf("a failed merge gives %q, %v, want an error naming %s", url, err, pullURL)
	}
}

func TestLandStagesTheNamedFilesAlone(t *testing.T) {
	t.Parallel()
	m, c, k, _ := landable(t)
	k.now = time.Date(2026, 11, 19, 21, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	if _, err := c.Land(context.Background(), &strings.Builder{}, landing); err != nil {
		t.Fatal(err)
	}
	var adds []string
	for _, call := range m.Calls {
		if strings.Contains(call, " add ") {
			adds = append(adds, call)
		}
	}
	if !slices.Equal(adds, []string{"run " + addLine}) || !slices.Contains(m.Calls, "run "+switchLine) {
		t.Errorf("Land staged %q on %q, want fnox.toml alone on %s", adds, m.Calls, branch)
	}
}
