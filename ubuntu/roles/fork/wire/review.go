package wire

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// OpReview is the operation that runs a round of the reviewer [R] on a pull request, in the pull
// request's fork of the reviewer guest. A guest or a fork calls it, but the reviewer's own.
const OpReview = "review"

// RoundPrefix starts the label of each fork that review makes, so that the reviewer guest's
// cleanup tells a round's fork from another.
const RoundPrefix = "r-"

// ReviewRequest is review's argument: the pull request as OWNER/REPO#N.
type ReviewRequest struct {
	PR string `json:"pr"`
}

// ReviewReply is review's reply: the round's exit code and its output, which the fork command
// printed for [A].
type ReviewReply struct {
	Exit int    `json:"exit"`
	Out  string `json:"out"`
}

// prForm is a pull request as OWNER/REPO#N, in the forms that GitHub gives an owner and a repo.
var prForm = regexp.MustCompile(`^([A-Za-z0-9-]{1,39})/([A-Za-z0-9._-]{1,100})#([1-9][0-9]{0,9})$`)

// PR is a pull request on GitHub.
type PR struct {
	Owner, Repo string
	Number      int
}

// ParsePR reads OWNER/REPO#N. The repo is a path's word in a fork, so . and .. are refused.
func ParsePR(s string) (PR, error) {
	m := prForm.FindStringSubmatch(s)
	if m == nil || m[2] == "." || m[2] == ".." {
		return PR{}, fmt.Errorf("%q is not a pull request as OWNER/REPO#N", Printable(s))
	}
	n, err := strconv.Atoi(m[3])
	if err != nil {
		return PR{}, fmt.Errorf("%q is not a pull request as OWNER/REPO#N: %w", Printable(s), err)
	}
	return PR{Owner: m[1], Repo: m[2], Number: n}, nil
}

// String is the pull request as OWNER/REPO#N.
func (p PR) String() string { return p.Owner + "/" + p.Repo + "#" + strconv.Itoa(p.Number) }

// Key is the pull request in lower case, as GitHub's names take no case: a flight's and a label's.
func (p PR) Key() string { return strings.ToLower(p.String()) }
