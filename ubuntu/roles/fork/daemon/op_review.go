package daemon

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// reviewToken is the sealed claude token of the rounds, which the secrets role writes.
var reviewToken = filepath.Join(kind.SealedDir, handles.ReviewToken)

// reviewOp is review: a round of [R] on a pull request, in the pull request's fork of the reviewer
// guest. Any guest or fork may ask, but the reviewer's own, as a round there would review itself.
// The round runs past the client: one that leaves ends its call alone, and the next call joins or
// finds the round's review.
func reviewOp() Operation {
	op := Handle(wire.OpReview, OnSelf, nil, func(c *Call, args wire.ReviewRequest) (any, error) {
		pr, err := wire.ParsePR(args.PR)
		if err != nil {
			return nil, fail("bad-request", wire.ExitUsage, "%v", err)
		}
		guest := c.Svc.Limits().Review.Guest
		if guest == "" {
			return nil, fail("no-review", wire.ExitUnavailable, "no guest takes WS_REVIEW")
		}
		if top, _ := c.Tree.Root(c.Caller.Name); top == guest {
			return nil, fail("no-perm", wire.ExitNoPerm, "the reviewer's forks ask no review")
		}
		if _, err := c.Svc.M.Stat(reviewToken); errors.Is(err, fs.ErrNotExist) {
			return nil, fail("no-token", wire.ExitUnavailable, "the host holds no claude token for reviews")
		} else if err != nil {
			return nil, err
		}
		return c.Svc.review(c, pr, guest)
	})
	return op
}

// roundCounts is the line of the rounds: one name, with the reviewer's rounds at once. A host
// with no reviewer holds none, and a count of zero would hold every round, so it takes one.
func roundCounts(l Limits) map[string]int {
	if l.Review.Guest == "" {
		return map[string]int{}
	}
	return map[string]int{roundLine: max(l.Review.Parallel, 1)}
}

// slugRun is a run of what a name's form lacks.
var slugRun = regexp.MustCompile(`[^a-z0-9]+`)

// maxSlug bounds the repo's share of a label, so that the label stays within a name's 63.
const maxSlug = 32

// roundLabel is the label of the pull request's fork: r-SLUG-N-H. SLUG is the repo in a name's
// form. H is 8 letters of the key's hash, which keep two owners' repos apart, and its last letter
// keeps the label out of a fork's form, PARENT-N.
func roundLabel(pr wire.PR) string {
	slug := strings.Trim(slugRun.ReplaceAllString(strings.ToLower(pr.Repo), "-"), "-")
	slug = strings.Trim(slug[:min(len(slug), maxSlug)], "-")
	if slug == "" {
		slug = "repo"
	}
	sum := sha256.Sum256([]byte(pr.Key()))
	h := make([]byte, 0, 8)
	for _, b := range sum[:4] {
		h = append(h, 'a'+b>>4, 'a'+b&0xf)
	}
	return wire.RoundPrefix + slug + "-" + strconv.Itoa(pr.Number) + "-" + string(h)
}
