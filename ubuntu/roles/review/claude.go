package review

import (
	"context"
	"crypto/sha1" //nolint:gosec // G505: a UUID of version 5 is SHA-1's by RFC 9562, and keeps no secret
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// The claude of root, which the claude role installs, and the shared volume's projects, which
// hold each session's transcript whatever fork ran it.
const (
	claudeBin   = "/root/.local/bin/claude"
	projectsDir = "/root/.claude/projects"
	// outputCap bounds what ws keeps of claude's output and of its standard error.
	outputCap = 4 << 20
)

// sessionSpace is the namespace of the sessions' ids, so that each pull request has one session
// for all its rounds, in whatever fork.
var sessionSpace = [16]byte{0x6b, 0x2e, 0x51, 0x0c, 0x93, 0x4d, 0x4f, 0x1a, 0x8e, 0x27, 0xc4, 0x5b, 0x10, 0xd9, 0x7a, 0x36}

// limitForm is claude's line of a usage limit, with the limit's name and when it resets.
var limitForm = regexp.MustCompile(`You(?:'|’)ve hit your (\w+) limit · resets ([^\n"]+)`)

// sessionID is the pull request's session: a UUID of version 5 of its key.
func sessionID(key string) string {
	h := sha1.New() //nolint:gosec // G401: as at the import, version 5 is SHA-1's
	h.Write(sessionSpace[:])
	h.Write([]byte(key))
	u := h.Sum(nil)[:16]
	u[6] = u[6]&0x0f | 0x50
	u[8] = u[8]&0x3f | 0x80
	s := hex.EncodeToString(u)
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

// session resumes the pull request's session where its transcript exists, and else starts it.
func (r *round) session() []string {
	id := sessionID(strings.ToLower(r.pr.String()))
	names, _ := r.m.ReadDir(projectsDir)
	for _, n := range names {
		if _, err := r.m.Stat(path.Join(projectsDir, n, id+".jsonl")); err == nil {
			return []string{"--resume", id}
		}
	}
	return []string{"--session-id", id}
}

// claudeEnv is what claude gets past ws's env: the token by the env alone, a scrub of it from the
// session's commands, and no update.
func (r *round) claudeEnv() []string {
	return []string{"CLAUDE_CODE_OAUTH_TOKEN=" + r.token, "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1", "DISABLE_AUTOUPDATER=1"}
}

// claudeArgv is env's argv: claude in the clone, without the names of Unset, headless with [R]'s
// skill. The user's settings alone load, so that a pull request's own hooks and servers never run.
func (r *round) claudeArgv() []string {
	argv := []string{"-C", r.clone()}
	set := r.claudeEnv()
	for _, name := range r.cfg.Unset {
		if !slices.ContainsFunc(set, func(e string) bool { return strings.HasPrefix(e, name+"=") }) {
			argv = append(argv, "-u", name)
		}
	}
	argv = append(append(argv, claudeBin, "-p"), r.session()...)
	return append(argv, "--effort", "high", "--permission-mode", "auto", "--permission-prompts", "none",
		"--setting-sources", "user", "--strict-mcp-config", "--output-format", "json", "/review-round "+roundFile)
}

// result is a run of claude: a usage limit's line, or the cause of a failure, or neither.
type result struct{ limit, cause string }

// claude runs the round's session, within the bound of its try.
func (r *round) claude(ctx context.Context) result {
	stdout, stderr := &capped{max: outputCap}, &capped{max: outputCap}
	spec := effect.StreamSpec{Stdout: stdout, Stderr: stderr, Env: r.claudeEnv()}
	exit, err := r.streams.Stream(ctx, spec, "env", r.claudeArgv()...)
	var reply struct {
		IsError bool   `json:"is_error"`
		Result  string `json:"result"`
	}
	_ = json.Unmarshal(stdout.buf, &reply)
	// A run that passed may quote the line, as a pull request's own text can hold it.
	failed := err != nil || exit != 0 || reply.IsError
	if m := limitForm.FindStringSubmatch(reply.Result + "\n" + string(stderr.buf)); failed && m != nil {
		return result{limit: fmt.Sprintf("claude's %s limit, resets %s", m[1], strings.TrimSpace(m[2]))}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return result{cause: fmt.Sprintf("claude ran past the try's bound of %s", r.cfg.Try)}
	case err != nil:
		return result{cause: fmt.Sprintf("claude did not run: %v", err)}
	case exit != 0:
		why := reply.Result
		if why == "" {
			why = lastLine(string(stderr.buf))
		}
		return result{cause: strings.TrimSuffix(fmt.Sprintf("claude exited %d: %s", exit, why), ": ")}
	case reply.IsError:
		return result{cause: reply.Result}
	}
	return result{}
}

// lastLine is the last line of s that holds text.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// capped keeps the first max bytes written to it, and takes the rest unkept.
type capped struct {
	buf []byte
	max int
}

func (c *capped) Write(b []byte) (int, error) {
	if room := c.max - len(c.buf); room > 0 {
		c.buf = append(c.buf, b[:min(room, len(b))]...)
	}
	return len(b), nil
}
