package review

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

// A made-up token, and the heads of the tests' pull request.
const (
	token   = "made-up-claude-token"
	head    = "1111111111111111111111111111111111111111"
	oldHead = "2222222222222222222222222222222222222222"
	base    = "3333333333333333333333333333333333333333"
)

var testPR = PR{Owner: "acme", Repo: "ws", Number: 7}

// fork is a fork of the reviewer guest, whose WS_REVIEW takes 2 rounds, where git and gh's
// comments go well.
func fork(t *testing.T) *effecttest.Machine {
	t.Helper()
	m := effecttest.NewMachine()
	m.Files[handles.ForkMark] = []byte("review-1\n")
	m.Files[valuesFile] = []byte("WS_REVIEW: {rounds: 2}\n")
	m.Dirs["/var/lib/ws"] = 0o755
	m.Starts["git "] = effecttest.Result{}
	m.Starts["gh api repos/"] = effecttest.Result{}
	return m
}

func bot(login string) *author  { return &author{Typename: "Bot", Login: login} }
func user(login string) *author { return &author{Typename: "User", Login: login} }

// openPR is an open pull request of the author's bot at head, with no review yet.
func openPR() pull {
	return pull{State: "OPEN", Title: "feat: a change", Body: "the body", Author: bot("ws-author"),
		HeadRefOid: head, BaseRefName: "main", BaseRefOid: base}
}

// marked is p with a review of [R] that holds round k's mark at h.
func marked(p pull, k int, h, state string) pull {
	p.Reviews.Nodes = append(p.Reviews.Nodes, review{Author: bot("ws-review"), State: state,
		Body: "Looks right.\n\n" + markLine(k, h)})
	return p
}

// serve makes gh's query answer p.
func serve(t *testing.T, m *effecttest.Machine, p pull) {
	t.Helper()
	var reply struct {
		Data struct {
			Repository struct {
				PullRequest pull `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	reply.Data.Repository.PullRequest = p
	data, err := json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	m.Starts["gh api graphql"] = effecttest.Result{Out: data}
}

// config is a round's bounds with no wait, whose sleeps go to slept.
func config(slept *[]time.Duration) Config {
	return Config{Pauses: []time.Duration{30 * time.Second, 2 * time.Minute}, Try: time.Minute,
		Unset: []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"},
		Sleep: func(_ context.Context, d time.Duration) error { *slept = append(*slept, d); return nil }}
}

// claudeLine is the stream's line of claude's run in the fork m, as it stands now.
func claudeLine(m *effecttest.Machine, cfg Config) string {
	r := &round{m: m, pr: testPR, token: token, cfg: cfg}
	return "env " + strings.Join(r.claudeArgv(), " ")
}

// play makes claude's run call fn, which writes its streams and returns its exit code.
func play(m *effecttest.Machine, cfg Config, fn func(spec effect.StreamSpec) int) {
	m.Streamers = map[string]effecttest.Streamer{claudeLine(m, cfg): func(_ context.Context, spec effect.StreamSpec) (int, error) {
		return fn(spec), nil
	}}
}

// run runs a round of testPR in m, and returns its exit code, its output and its errors.
func run(t *testing.T, m *effecttest.Machine, cfg Config) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := Round(t.Context(), m, strings.NewReader(token+"\n"), &out, &errs, testPR, cfg)
	return code, out.String(), errs.String()
}

// streams counts claude's runs.
func streams(m *effecttest.Machine) int {
	n := 0
	for _, c := range m.Calls {
		if strings.HasPrefix(c, "stream ") {
			n++
		}
	}
	return n
}
