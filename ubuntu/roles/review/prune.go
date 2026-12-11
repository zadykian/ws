package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// forksView is where the reviewer guest reads each of its forks' roots, read-only, as the fork
// service shows a fork to its ancestors.
const forksView = "/forks"

// ErrBusy is what a removal wraps where the fork service holds the fork for now: the next run takes
// it.
var ErrBusy = errors.New("the fork is busy")

// Forks is the reviewer guest's end of the fork service, as the cleanup takes it.
type Forks interface {
	// Rounds names the guest's own forks that the service's review operation made.
	Rounds(ctx context.Context) ([]string, error)
	// Remove removes the fork and its own forks, whatever work they hold.
	Remove(ctx context.Context, name string) error
}

// held is a fork of a round and the pull request that it took.
type held struct {
	name string
	pr   PR
}

// Prune removes the guest's forks of rounds whose pull request is merged or closed. parse reads a
// fork's pull request as OWNER/REPO#N. out takes each removal, and errs each fork it leaves.
func Prune(ctx context.Context, m effect.Machine, forks Forks, parse func(string) (PR, error), out, errs io.Writer) error {
	names, err := forks.Rounds(ctx)
	if err != nil {
		return fmt.Errorf("the fork service's list: %w", err)
	}
	took := heldPRs(m, names, parse, errs)
	if len(took) == 0 {
		return nil
	}
	states, err := prStates(ctx, m, took)
	if err != nil {
		return err
	}
	var failed []string
	for _, f := range took {
		state, ok := states[prKey(f.pr)]
		switch {
		case !ok:
			_, _ = fmt.Fprintf(errs, "review: GitHub shows no %s, so %s stays\n", f.pr, f.name)
			continue
		case state != "MERGED" && state != "CLOSED":
			continue
		}
		switch err := forks.Remove(ctx, f.name); {
		case err == nil:
			_, _ = fmt.Fprintf(out, "removed %s (%s)\n", f.name, f.pr)
		case errors.Is(err, ErrBusy):
			_, _ = fmt.Fprintf(errs, "review: %s (%s) stays for the next run: %v\n", f.name, f.pr, err)
		default:
			_, _ = fmt.Fprintf(errs, "review: the removal of %s (%s): %v\n", f.name, f.pr, err)
			failed = append(failed, f.name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("the removal of %s failed", strings.Join(failed, ", "))
	}
	return nil
}

// heldPRs reads the pull request of each fork from its root. A fork that holds none took no round
// yet, and the fork role's idle removal takes it. The fork's code wrote the file, so a link or a
// file that does not read is left too.
func heldPRs(m effect.Machine, names []string, parse func(string) (PR, error), errs io.Writer) []held {
	var took []held
	for _, name := range names {
		root := filepath.Join(forksView, name)
		data, _, err := m.ReadHomeFile(root, filepath.Join(root, prFile))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			_, _ = fmt.Fprintf(errs, "review: %s stays: %v\n", name, err)
			continue
		}
		pr, err := parse(strings.TrimSpace(string(data)))
		if err != nil {
			_, _ = fmt.Fprintf(errs, "review: %s stays: %v\n", name, err)
			continue
		}
		took = append(took, held{name: name, pr: pr})
	}
	return took
}

// prKey is the pull request in lower case, as GitHub's names take no case.
func prKey(pr PR) string { return strings.ToLower(pr.String()) }

// stateArgs is gh's one query of the pull requests' states, an alias each. pI reads the I-th by the
// variables oI, rI and nI, so that no name from a fork enters the query's text.
func stateArgs(prs []PR) []string {
	var vars, fields []string
	args := []string{"api", "graphql"}
	for i, pr := range prs {
		n := strconv.Itoa(i)
		vars = append(vars, "$o"+n+": String!", "$r"+n+": String!", "$n"+n+": Int!")
		fields = append(fields, "  p"+n+": repository(owner: $o"+n+", name: $r"+n+") { pullRequest(number: $n"+n+") { state } }")
		args = append(args, "-f", "o"+n+"="+pr.Owner, "-f", "r"+n+"="+pr.Repo, "-F", "n"+n+"="+strconv.Itoa(pr.Number))
	}
	query := "query(" + strings.Join(vars, ", ") + ") {\n" + strings.Join(fields, "\n") + "\n}"
	return append(args, "-f", "query="+query)
}

// prStates asks GitHub for the state of each fork's pull request, by its key. A pull request that
// GitHub does not show has no entry, and gh's failure on it keeps the others' states.
func prStates(ctx context.Context, m effect.Machine, took []held) (map[string]string, error) {
	var prs []PR
	seen := map[string]bool{}
	for _, f := range took {
		if !seen[prKey(f.pr)] {
			seen[prKey(f.pr)] = true
			prs = append(prs, f.pr)
		}
	}
	data, err := m.Run(ctx, "gh", stateArgs(prs)...)
	var reply struct {
		Data map[string]*struct {
			PullRequest *struct {
				State string `json:"state"`
			} `json:"pullRequest"`
		} `json:"data"`
	}
	if jerr := json.Unmarshal(data, &reply); jerr != nil || len(reply.Data) == 0 {
		if err == nil {
			err = fmt.Errorf("its reply does not read: %w", jerr)
		}
		return nil, fmt.Errorf("gh's query of the forks' pull requests: %w", err)
	}
	states := map[string]string{}
	for i, pr := range prs {
		if got := reply.Data["p"+strconv.Itoa(i)]; got != nil && got.PullRequest != nil {
			states[prKey(pr)] = got.PullRequest.State
		}
	}
	return states, nil
}
