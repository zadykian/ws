// Package review runs a round of the reviewer [R] in a fork of the reviewer guest: the fork
// command that the fork service's review operation starts there. README.md says what a round does.
package review

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/values"
)

// The exit codes of a round, which [A]'s command exits with too.
const (
	ExitPosted  = 0  // a round posted, or one at this head answered
	ExitFailed  = 1  // three tries failed, and [R] said so on the pull request
	ExitUsage   = 64 // a call that no fork of the reviewer guest takes
	ExitRefused = 65 // a pull request that GitHub does not show, is closed, or is by another author
	ExitLimit   = 75 // claude's usage limit, until its reset
)

// TokenVar is the host's secret input that holds the token of claude setup-token, which the
// rounds run by. The secrets role seals it, and the fork service passes it to each round.
const TokenVar = "WS_REVIEW_CLAUDE_TOKEN"

// The round's paths in the fork. The state dir holds the fork's one pull request and the round's
// input, the clones the pull request's code.
const (
	valuesFile = "/etc/ws/values.yml"
	stateDir   = "/var/lib/ws/review"
	prFile     = stateDir + "/pr"
	roundFile  = stateDir + "/round.json"
	clonesDir  = "/root/review"
)

// PR is the pull request of a round, as the command parses it.
type PR struct {
	Owner, Repo string
	Number      int
}

// String is the pull request as OWNER/REPO#N.
func (p PR) String() string { return p.Owner + "/" + p.Repo + "#" + strconv.Itoa(p.Number) }

// Config holds a round's bounds. Defaults gives them, and a test its own.
type Config struct {
	// Pauses are the waits between the tries: their count is the tries' less one.
	Pauses []time.Duration
	// Try bounds one try: its reads of GitHub, its git and its run of claude.
	Try time.Duration
	// Unset names the variables of ws's env that claude goes without.
	Unset []string
	// Sleep waits d, or until ctx ends.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Defaults are a round's bounds: three tries, 30 s and 2 min apart, of an hour each at most.
func Defaults(env []string) Config {
	return Config{Pauses: []time.Duration{30 * time.Second, 2 * time.Minute}, Try: time.Hour, Unset: ClaudeVars(env),
		Sleep: sleep}
}

// ClaudeVars names the entries of env that would change claude's account or settings, so that the
// round's own token is all it takes.
func ClaudeVars(env []string) []string {
	var out []string
	for _, e := range env {
		name, _, _ := strings.Cut(e, "=")
		if strings.HasPrefix(name, "ANTHROPIC_") || strings.HasPrefix(name, "CLAUDE_") {
			out = append(out, name)
		}
	}
	return out
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Round runs a round of pr in this fork, with the token that in's first line holds, and returns its
// exit code. out takes the round for [A], errs each refusal and each try's failure.
func Round(ctx context.Context, m effect.Machine, in io.Reader, out, errs io.Writer, pr PR, cfg Config) int {
	r, code := start(m, in, errs, pr)
	if r == nil {
		return code
	}
	r.out, r.errs, r.cfg = out, errs, cfg
	return r.tries(ctx)
}

// start refuses a call that is not the fork service's, in a fork of the reviewer guest, and binds
// the fork to its one pull request. It returns the round, or nil and the exit code.
func start(m effect.Machine, in io.Reader, errs io.Writer, pr PR) (*round, int) {
	refuse := func(format string, a ...any) (*round, int) {
		_, _ = fmt.Fprintf(errs, "review: "+format+"\n", a...)
		return nil, ExitUsage
	}
	streams, ok := m.(effect.Streams)
	if !ok {
		return refuse("this machine streams no command")
	}
	if _, err := m.Stat(handles.ForkMark); err != nil {
		return refuse("this is no fork: the fork service runs a round in a fork of the reviewer guest")
	}
	v, err := values.Load(m, valuesFile)
	if err != nil {
		return refuse("%v", err)
	}
	if v.Review == nil {
		return refuse("%s holds no WS_REVIEW: this is no fork of the reviewer guest", valuesFile)
	}
	token, _ := bufio.NewReader(io.LimitReader(in, 64<<10)).ReadString('\n')
	if token = strings.TrimSpace(token); token == "" {
		return refuse("no claude token came on the standard input")
	}
	if err := bind(m, pr); err != nil {
		return refuse("%v", err)
	}
	return &round{m: m, streams: streams, pr: pr, token: token, rounds: v.Review.Rounds, exchanges: v.Review.Exchanges}, 0
}

// bind writes the fork's pull request where none is written, and refuses another: a fork's clone
// and session are its one pull request's.
func bind(m effect.Machine, pr PR) error {
	data, err := m.ReadFile(prFile)
	switch {
	case err == nil:
		if held := strings.TrimSpace(string(data)); !strings.EqualFold(held, pr.String()) {
			return fmt.Errorf("this fork reviews %s, not %s", held, pr)
		}
		return nil
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	for _, dir := range []struct {
		path string
		mode fs.FileMode
	}{{"/var/lib/ws", 0o755}, {stateDir, 0o700}} {
		if err := m.Mkdir(dir.path, dir.mode); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return m.WriteAtomic(prFile, []byte(pr.String()+"\n"), effect.Attrs{Mode: 0o600})
}
