package review

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/internal/gitcfg"
)

// causeCap bounds the cause that a failed round's comment quotes.
const causeCap = 500

// round is one call's round: the fork's pull request, its token and the guest's caps.
type round struct {
	m         effect.Machine
	streams   effect.Streams
	pr        PR
	token     string
	rounds    int
	exchanges int
	out, errs io.Writer
	cfg       Config
}

// tries runs the round's tries. Each reads the pull request first, so that a try after one that
// posted answers with that round. After the last, [R] tags the maintainer with the cause.
func (r *round) tries(ctx context.Context) int {
	tries := len(r.cfg.Pauses) + 1
	var cause string
	k := 0
	for try := 1; ; try++ {
		if ctx.Err() != nil {
			_, _ = fmt.Fprintf(r.errs, "review: the round of %s was stopped: %v\n", r.pr, ctx.Err())
			return ExitFailed
		}
		tctx, cancel := context.WithTimeout(ctx, r.cfg.Try)
		code, done, why, at := r.try(tctx)
		cancel()
		if done {
			return code
		}
		cause = why
		if at > 0 {
			k = at
		}
		if try == tries {
			break
		}
		pause := r.cfg.Pauses[try-1]
		_, _ = fmt.Fprintf(r.errs, "review: try %d of %d failed: %s; the next in %s\n", try, tries, cause, pause)
		if err := r.cfg.Sleep(ctx, pause); err != nil {
			_, _ = fmt.Fprintf(r.errs, "review: the round of %s was stopped: %v\n", r.pr, err)
			return ExitFailed
		}
	}
	_, _ = fmt.Fprintf(r.errs, "review: try %d of %d failed: %s\n", tries, tries, cause)
	// A round that never read the pull request has no round to name, and GitHub is likely to take
	// no comment either.
	if k == 0 {
		return ExitFailed
	}
	body := fmt.Sprintf("@%s [R]'s round %d failed %d times: %s", gitcfg.Maintainer().Name, k, tries, cut(cause, causeCap))
	if err := r.comment(ctx, body); err != nil {
		_, _ = fmt.Fprintf(r.errs, "review: the comment on %s failed: %v\n", r.pr, err)
	}
	return ExitFailed
}

// try is one try: it returns done with the round's exit code, or the cause of its failure and the
// round it ran, 0 where it ran none.
func (r *round) try(ctx context.Context) (code int, done bool, cause string, k int) {
	p, err := r.fetch(ctx)
	if errors.As(err, new(missingError)) {
		_, _ = fmt.Fprintf(r.errs, "review: %v\n", err)
		return ExitRefused, true, "", 0
	}
	if err != nil {
		return 0, false, err.Error(), 0
	}
	if errors.Is(r.judge(p), errRefused) {
		return ExitRefused, true, "", 0
	}
	last := lastMark(p)
	if last != nil && last.head == p.HeadRefOid {
		r.print(p, last)
		return ExitPosted, true, "", 0
	}
	if k = 1; last != nil {
		k = last.round + 1
	}
	if k > r.rounds {
		_, _ = fmt.Fprintf(r.out, "[R] stopped after %d rounds\n", r.rounds)
		r.print(p, last)
		return ExitPosted, true, "", 0
	}
	if err := r.checkout(ctx, p); err != nil {
		return 0, false, err.Error(), k
	}
	if err := r.write(p, k, last); err != nil {
		return 0, false, err.Error(), k
	}
	res := r.claude(ctx)
	// The mark is the review's last word, so a review that holds the mark is the round's, whole.
	if after, err := r.fetch(ctx); err == nil {
		if m := lastMark(after); m != nil && m.round == k && m.head == p.HeadRefOid {
			r.print(after, m)
			return ExitPosted, true, "", k
		}
	}
	if res.limit != "" {
		_, _ = fmt.Fprintf(r.errs, "review: %s\n", res.limit)
		return ExitLimit, true, "", k
	}
	if res.cause == "" {
		res.cause = fmt.Sprintf("claude ended, and [R] posted no review of round %d at %s", k, short(p.HeadRefOid))
	}
	return 0, false, res.cause, k
}

// cut is s at n bytes at most, ended at a whole character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

// short is a commit's first 12 digits.
func short(sha string) string { return cut(sha, 12) }
