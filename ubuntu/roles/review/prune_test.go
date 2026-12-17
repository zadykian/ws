package review

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// forkService is the fork service as the reviewer guest sees it: its rounds' forks, and the
// removals asked, each failing by fails.
type forkService struct {
	rounds  []string
	listErr error
	fails   map[string]error
	removed []string
}

func (f *forkService) Rounds(context.Context) ([]string, error) { return f.rounds, f.listErr }

func (f *forkService) Remove(_ context.Context, name string) error {
	if err := f.fails[name]; err != nil {
		return err
	}
	f.removed = append(f.removed, name)
	return nil
}

// parseTestPR reads OWNER/REPO#N, as the command's parse does.
func parseTestPR(s string) (PR, error) {
	repo, n, ok := strings.Cut(s, "#")
	owner, name, ok2 := strings.Cut(repo, "/")
	num, err := strconv.Atoi(n)
	if !ok || !ok2 || err != nil {
		return PR{}, fmt.Errorf("%q is not a pull request as OWNER/REPO#N", s)
	}
	return PR{Owner: owner, Repo: name, Number: num}, nil
}

// took makes each fork's root hold its pull request, by its name.
func took(m *effecttest.Machine, prs map[string]string) {
	for name, pr := range prs {
		m.Files["/forks/"+name+prFile] = []byte(pr + "\n")
	}
}

// states makes gh's query answer each alias's state in order, and null for an empty one.
func states(m *effecttest.Machine, err error, s ...string) {
	var fields []string
	for i, state := range s {
		v := "null"
		if state != "" {
			v = `{"pullRequest":{"state":"` + state + `"}}`
		}
		fields = append(fields, `"p`+strconv.Itoa(i)+`":`+v)
	}
	m.Starts["gh api graphql"] = effecttest.Result{Out: []byte(`{"data":{` + strings.Join(fields, ",") + `}}`), Err: err}
}

func prune(m *effecttest.Machine, svc *forkService) (out, errs string, err error) {
	var o, e bytes.Buffer
	err = Prune(context.Background(), m, svc, parseTestPR, &o, &e)
	return o.String(), e.String(), err
}

// A merged and a closed pull request's forks go, an open one's stays, and a fork that took no
// round yet stays for the idle removal.
func TestPruneRemovesTheForksOfMergedAndClosedPullRequests(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	svc := &forkService{rounds: []string{"review-1", "review-2", "review-3", "review-4"}}
	took(m, map[string]string{"review-1": "acme/ws#7", "review-2": "acme/ws#8", "review-3": "acme/tools#9"})
	states(m, nil, "MERGED", "OPEN", "CLOSED")
	out, errs, err := prune(m, svc)
	if err != nil || errs != "" {
		t.Fatalf("Prune = %v, errs %q", err, errs)
	}
	if want := []string{"review-1", "review-3"}; !slices.Equal(svc.removed, want) {
		t.Errorf("removed %q, want %q", svc.removed, want)
	}
	if want := "removed review-1 (acme/ws#7)\nremoved review-3 (acme/tools#9)\n"; out != want {
		t.Errorf("out = %q, want %q", out, want)
	}
}

// The query names no pull request in its text: each comes by its variables, and one that two
// forks took is asked once.
func TestPruneAsksGitHubOnceByVariables(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	svc := &forkService{rounds: []string{"review-1", "review-2", "review-3"}}
	took(m, map[string]string{"review-1": "acme/ws#7", "review-2": "Acme/WS#7", "review-3": "acme/x1#12"})
	states(m, nil, "OPEN", "OPEN")
	if _, _, err := prune(m, svc); err != nil {
		t.Fatal(err)
	}
	var queries []string
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "run gh api graphql") {
			queries = append(queries, c)
		}
	}
	if len(queries) != 1 {
		t.Fatalf("gh's queries %q, want one", queries)
	}
	want := "run gh api graphql -f o0=acme -f r0=ws -F n0=7 -f o1=acme -f r1=x1 -F n1=12 -f query=query(" +
		"$o0: String!, $r0: String!, $n0: Int!, $o1: String!, $r1: String!, $n1: Int!) {\n" +
		"  p0: repository(owner: $o0, name: $r0) { pullRequest(number: $n0) { state } }\n" +
		"  p1: repository(owner: $o1, name: $r1) { pullRequest(number: $n1) { state } }\n}"
	if queries[0] != want {
		t.Errorf("query\n%s\nwant\n%s", queries[0], want)
	}
}

// A removal that fails goes on to the next fork and fails the run. One that the service holds busy
// is left to the next run, and fails nothing.
func TestPruneGoesOnPastAFailedRemoval(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	svc := &forkService{rounds: []string{"review-1", "review-2", "review-3"}, fails: map[string]error{
		"review-1": errors.New("incus failed"), "review-2": fmt.Errorf("%w: review-2 is being removed already", ErrBusy)}}
	took(m, map[string]string{"review-1": "acme/ws#1", "review-2": "acme/ws#2", "review-3": "acme/ws#3"})
	states(m, nil, "CLOSED", "MERGED", "MERGED")
	out, errs, err := prune(m, svc)
	if err == nil || !strings.Contains(err.Error(), "review-1") || strings.Contains(err.Error(), "review-2") {
		t.Errorf("Prune = %v, want review-1's failure alone", err)
	}
	if !slices.Equal(svc.removed, []string{"review-3"}) || out != "removed review-3 (acme/ws#3)\n" {
		t.Errorf("removed %q, out %q, want review-3", svc.removed, out)
	}
	for _, want := range []string{"the removal of review-1 (acme/ws#1): incus failed", "review-2 (acme/ws#2) stays for the next run"} {
		if !strings.Contains(errs, want) {
			t.Errorf("errs = %q, want %q", errs, want)
		}
	}
}

// A pull request that GitHub does not show keeps its fork, and gh's failure on it keeps the
// others' states. A reply with no data fails the run, and removes nothing.
func TestPruneKeepsAForkWhosePullRequestGitHubDoesNotShow(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	svc := &forkService{rounds: []string{"review-1", "review-2"}}
	took(m, map[string]string{"review-1": "acme/gone#1", "review-2": "acme/ws#2"})
	states(m, effecttest.ExitError(1), "", "MERGED")
	_, errs, err := prune(m, svc)
	if err != nil || !slices.Equal(svc.removed, []string{"review-2"}) || !strings.Contains(errs, "GitHub shows no acme/gone#1, so review-1 stays") {
		t.Errorf("Prune = %v, removed %q, errs %q", err, svc.removed, errs)
	}

	m.Starts["gh api graphql"] = effecttest.Result{Out: []byte(`{"errors":[{"type":"RATE_LIMITED"}]}`), Err: effecttest.ExitError(1)}
	svc.removed = nil
	if _, _, err := prune(m, svc); err == nil || svc.removed != nil {
		t.Errorf("Prune on a reply with no data = %v, removed %q", err, svc.removed)
	}
}

// A fork's file is its code's to write: a link or a file that does not read leaves the fork, and
// asks GitHub nothing for it.
func TestPruneLeavesAForkWhoseFileDoesNotRead(t *testing.T) {
	t.Parallel()
	m := effecttest.NewMachine()
	svc := &forkService{rounds: []string{"review-1", "review-2"}}
	took(m, map[string]string{"review-1": "not a pull request"})
	m.Links["/forks/review-2/var/lib/ws"] = "/etc"
	m.Files["/forks/review-2"+prFile] = []byte("acme/ws#1\n")
	out, errs, err := prune(m, svc)
	if err != nil || out != "" || svc.removed != nil {
		t.Errorf("Prune = %v, out %q, removed %q", err, out, svc.removed)
	}
	for _, want := range []string{"review-1 stays", "review-2 stays"} {
		if !strings.Contains(errs, want) {
			t.Errorf("errs = %q, want %q", errs, want)
		}
	}
	if slices.ContainsFunc(m.Calls, func(c string) bool { return strings.HasPrefix(c, "run gh") }) {
		t.Errorf("calls %q ask GitHub", m.Calls)
	}
}

// A list that fails fails the run.
func TestPruneFailsWhereTheListDoes(t *testing.T) {
	t.Parallel()
	svc := &forkService{listErr: errors.New("no fork handle")}
	if _, _, err := prune(effecttest.NewMachine(), svc); err == nil || !strings.Contains(err.Error(), "no fork handle") {
		t.Errorf("Prune = %v, want the list's failure", err)
	}
}
