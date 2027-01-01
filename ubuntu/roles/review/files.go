package review

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// shaForm is a commit's id, SHA-1's or SHA-256's.
var shaForm = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// clone is the pull request's clone in the fork.
func (r *round) clone() string {
	return path.Join(clonesDir, r.pr.Owner, r.pr.Repo, strconv.Itoa(r.pr.Number))
}

// checkout fetches the pull request's head and base into its clone, and checks the head out. The
// base and the head come from GitHub, so each is checked, and each is one word of git's argv.
func (r *round) checkout(ctx context.Context, p pull) error {
	if !shaForm.MatchString(p.HeadRefOid) || !shaForm.MatchString(p.BaseRefOid) {
		return fmt.Errorf("GitHub gave %s a head or a base that is no commit's id", r.pr)
	}
	if strings.HasPrefix(p.BaseRefName, "-") {
		return fmt.Errorf("the base of %s is no branch's name", r.pr)
	}
	if _, err := r.m.Run(ctx, "git", "check-ref-format", "--branch", p.BaseRefName); err != nil {
		return fmt.Errorf("the base of %s is no branch's name: %w", r.pr, err)
	}
	// Each try sets the clone up again, as both steps are idempotent: a try that ended half way
	// leaves nothing to repair. The skill fetches from origin too.
	dir := r.clone()
	url := fmt.Sprintf("https://github.com/%s/%s.git", r.pr.Owner, r.pr.Repo)
	if _, err := r.m.Run(ctx, "git", "init", "-q", dir); err != nil {
		return err
	}
	if _, err := r.m.Run(ctx, "git", "-C", dir, "config", "remote.origin.url", url); err != nil {
		return err
	}
	// The fork's guard leaves out the commits below refs/remotes alone, so a clean fork goes at idle.
	// Two fixed names, as a base "feat" cannot stand beside the "feat/x" of an older round.
	refs := []string{fmt.Sprintf("+refs/pull/%d/head:refs/remotes/ws/head", r.pr.Number), "+refs/heads/" + p.BaseRefName + ":refs/remotes/ws/base"}
	if _, err := r.m.Run(ctx, "git", append([]string{"-C", dir, "fetch", "-q", "origin"}, refs...)...); err != nil {
		return fmt.Errorf("fetch %s: %w", r.pr, err)
	}
	if _, err := r.m.Run(ctx, "git", "-C", dir, "checkout", "-q", "--force", "--detach", p.HeadRefOid); err != nil {
		return fmt.Errorf("check out %s at %s: %w", r.pr, short(p.HeadRefOid), err)
	}
	return nil
}

// The round's input as the skill reads it. Authors are as GitHub shows them.
type (
	inComment struct {
		Author    string `json:"author"`
		Body      string `json:"body"`
		CreatedAt string `json:"createdAt"`
	}
	inReview struct {
		Author      string `json:"author"`
		Body        string `json:"body"`
		State       string `json:"state"`
		SubmittedAt string `json:"submittedAt"`
	}
	inThread struct {
		ID         string      `json:"id"`
		Resolved   bool        `json:"isResolved"`
		Outdated   bool        `json:"isOutdated"`
		CanResolve bool        `json:"viewerCanResolve"`
		Path       string      `json:"path"`
		Line       *int        `json:"line"`
		Comments   []inComment `json:"comments"`
	}
	input struct {
		PR        string      `json:"pr"`
		Round     int         `json:"round"`
		Rounds    int         `json:"rounds"`
		Exchanges int         `json:"exchanges"`
		Head      string      `json:"head"`
		Base      string      `json:"base"`
		BaseSha   string      `json:"baseSha"`
		Last      string      `json:"last"`
		Mark      string      `json:"mark"`
		Title     string      `json:"title"`
		Body      string      `json:"body"`
		Reviews   []inReview  `json:"reviews"`
		Threads   []inThread  `json:"threads"`
		Comments  []inComment `json:"comments"`
	}
)

// write writes round k's input. Only the authors' text passes: another's comment is dropped
// whole, and a thread keeps their comments alone, or goes where none is left.
func (r *round) write(p pull, k int, last *mark) error {
	in := input{PR: r.pr.String(), Round: k, Rounds: r.rounds, Exchanges: r.exchanges, Head: p.HeadRefOid,
		Base: p.BaseRefName, BaseSha: p.BaseRefOid, Mark: markLine(k, p.HeadRefOid), Title: p.Title, Body: p.Body,
		Reviews: []inReview{}, Threads: []inThread{}, Comments: kept(p.Comments.Nodes)}
	if last != nil {
		in.Last = last.head
	}
	for _, rv := range p.Reviews.Nodes {
		if name := rv.Author.name(); slices.Contains(authors, name) {
			in.Reviews = append(in.Reviews, inReview{Author: name, Body: rv.Body, State: rv.State, SubmittedAt: rv.SubmittedAt})
		}
	}
	for _, t := range p.ReviewThreads.Nodes {
		if cs := kept(t.Comments.Nodes); len(cs) > 0 {
			in.Threads = append(in.Threads, inThread{ID: t.ID, Resolved: t.IsResolved, Outdated: t.IsOutdated,
				CanResolve: t.ViewerCanResolve, Path: t.Path, Line: t.Line, Comments: cs})
		}
	}
	data, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	return r.m.WriteAtomic(roundFile, append(data, '\n'), effect.Attrs{Mode: 0o600})
}

// kept is the comments of the authors alone.
func kept(cs []comment) []inComment {
	out := []inComment{}
	for _, c := range cs {
		if name := c.Author.name(); slices.Contains(authors, name) {
			out = append(out, inComment{Author: name, Body: c.Body, CreatedAt: c.CreatedAt})
		}
	}
	return out
}
