package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/zadykian/ws/internal/gitcfg"
)

// reviewer is [R]'s bot, as GitHub names the App ws-review's comments.
var reviewer = gitcfg.ReviewBot().Name

// authors are those whose text reaches [R]'s session: the author's bot, the maintainer and [R].
// Text of anyone else is data that could steer the session, so it never passes.
var authors = []string{gitcfg.Bot().Name, gitcfg.Maintainer().Name, reviewer}

// query reads the pull request whole, in one call: what the round refuses by, its marks, and its
// threads and comments. The pull request comes by variables, never in the query's text.
const query = `query($owner: String!, $repo: String!, $n: Int!) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $n) {
      state isDraft title body headRefOid baseRefName baseRefOid
      author { __typename login }
      reviews(last: 100) { nodes { author { __typename login } body state submittedAt } }
      reviewThreads(first: 100) { nodes { id isResolved isOutdated viewerCanResolve path line
        comments(first: 50) { nodes { author { __typename login } body createdAt } } } }
      comments(last: 100) { nodes { author { __typename login } body createdAt } }
    }
  }
}`

// author is a comment's author as GraphQL gives it. A bot's login lacks the [bot] that its
// comments show.
type author struct {
	Typename string `json:"__typename"`
	Login    string `json:"login"`
}

// name is the author as GitHub shows it, and empty for a deleted account.
func (a *author) name() string {
	switch {
	case a == nil:
		return ""
	case a.Typename == "Bot":
		return a.Login + "[bot]"
	}
	return a.Login
}

type comment struct {
	Author    *author `json:"author"`
	Body      string  `json:"body"`
	CreatedAt string  `json:"createdAt"`
}

type review struct {
	Author      *author `json:"author"`
	Body        string  `json:"body"`
	State       string  `json:"state"`
	SubmittedAt string  `json:"submittedAt"`
}

type thread struct {
	ID               string `json:"id"`
	IsResolved       bool   `json:"isResolved"`
	IsOutdated       bool   `json:"isOutdated"`
	ViewerCanResolve bool   `json:"viewerCanResolve"`
	Path             string `json:"path"`
	Line             *int   `json:"line"`
	Comments         struct {
		Nodes []comment `json:"nodes"`
	} `json:"comments"`
}

// pull is the pull request as the query reads it.
type pull struct {
	State       string  `json:"state"`
	IsDraft     bool    `json:"isDraft"`
	Title       string  `json:"title"`
	Body        string  `json:"body"`
	Author      *author `json:"author"`
	HeadRefOid  string  `json:"headRefOid"`
	BaseRefName string  `json:"baseRefName"`
	BaseRefOid  string  `json:"baseRefOid"`
	Reviews     struct {
		Nodes []review `json:"nodes"`
	} `json:"reviews"`
	ReviewThreads struct {
		Nodes []thread `json:"nodes"`
	} `json:"reviewThreads"`
	Comments struct {
		Nodes []comment `json:"nodes"`
	} `json:"comments"`
}

// queryArgs is gh's call of the query. -f passes the owner and the repo as strings, as -F would
// read one of digits as a number.
func queryArgs(pr PR) []string {
	return []string{"api", "graphql", "-f", "query=" + query, "-f", "owner=" + pr.Owner, "-f", "repo=" + pr.Repo,
		"-F", "n=" + strconv.Itoa(pr.Number)}
}

// fetch reads the pull request through gh, which the guest's git proxy answers as [R].
func (r *round) fetch(ctx context.Context) (pull, error) {
	data, err := r.m.Run(ctx, "gh", queryArgs(r.pr)...)
	var reply struct {
		Data struct {
			Repository *struct {
				PullRequest *pull `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
		Errors []gqlError `json:"errors"`
	}
	jerr := json.Unmarshal(data, &reply)
	// gh exits 1 on GraphQL's NOT_FOUND, and prints the reply all the same.
	notFound := slices.ContainsFunc(reply.Errors, func(e gqlError) bool { return e.Type == "NOT_FOUND" })
	missing := reply.Data.Repository == nil || reply.Data.Repository.PullRequest == nil
	switch {
	case jerr == nil && missing && (err == nil || notFound):
		return pull{}, missingError{r.pr}
	case err != nil:
		return pull{}, fmt.Errorf("gh's query of %s: %w", r.pr, err)
	case jerr != nil:
		return pull{}, fmt.Errorf("gh's reply on %s does not read: %w", r.pr, jerr)
	}
	return *reply.Data.Repository.PullRequest, nil
}

// gqlError is an error of GraphQL's reply, by its type alone.
type gqlError struct {
	Type string `json:"type"`
}

// missingError is a pull request that GitHub does not show [R]: no number of it, or a repository
// where the App is not installed.
type missingError struct{ pr PR }

func (e missingError) Error() string { return "GitHub shows [R] no pull request " + e.pr.String() }

// errRefused is a pull request that [R] takes no round of.
var errRefused = errors.New("refused")

// judge refuses a pull request that is not open, or that is by another author than the author's
// bot and the maintainer, whose text would steer the session.
func (r *round) judge(p pull) error {
	if p.State != "OPEN" {
		_, _ = fmt.Fprintf(r.errs, "review: %s is %s, not open\n", r.pr, strings.ToLower(p.State))
		return errRefused
	}
	if name := p.Author.name(); name != authors[0] && name != authors[1] {
		if name == "" {
			name = "a deleted account"
		}
		_, _ = fmt.Fprintf(r.errs, "review: %s is by %s, not %s or %s\n", r.pr, name, authors[0], authors[1])
		return errRefused
	}
	return nil
}

// markForm is the line that ends each review of [R], its round and the head it reviewed.
var markForm = regexp.MustCompile(`<!-- ws-review round=([0-9]{1,4}) head=([0-9a-f]{40,64}) -->`)

// markLine is round k's mark at head.
func markLine(k int, head string) string {
	return fmt.Sprintf("<!-- ws-review round=%d head=%s -->", k, head)
}

// mark is a review of [R] with its round and head.
type mark struct {
	round  int
	head   string
	review review
}

// lastMark is [R]'s last review that holds a mark, or nil before its first round.
func lastMark(p pull) *mark {
	var last *mark
	for _, rv := range p.Reviews.Nodes {
		if rv.Author.name() != reviewer {
			continue
		}
		if m := markForm.FindStringSubmatch(rv.Body); m != nil {
			k, _ := strconv.Atoi(m[1])
			last = &mark{round: k, head: m[2], review: rv}
		}
	}
	return last
}

// comment posts body on the pull request as [R]: the body goes on gh's standard input.
func (r *round) comment(ctx context.Context, body string) error {
	path := fmt.Sprintf("repos/%s/%s/issues/%d/comments", r.pr.Owner, r.pr.Repo, r.pr.Number)
	_, err := r.m.RunInput(ctx, []byte(body), "gh", "api", path, "-F", "body=@-")
	return err
}
