package secrets

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Landing is what a change lands under.
type Landing struct {
	// Topic names the branch, ws/TOPIC-YYYYMMDD-HHMMSS, as init or add-HOSTNAME.
	Topic string
	// Title and Body are the commit's and the pull request's. They hold no value.
	Title, Body string
}

const (
	// ChecksWait bounds Land's wait for the checks, which take a minute or two on GitHub.
	ChecksWait = 15 * time.Minute
	// checksEvery is how often Land reads the checks, as gh's --watch does.
	checksEvery = 10 * time.Second
)

// checks are the secrets repository's jobs that its ruleset requires before a merge.
var checks = []string{"values", "gitleaks"}

// Land encrypts the values whose recipients changed, and commits the edited files on a branch of
// their own. It merges the branch's pull request by a merge commit once its checks pass, as the
// ruleset on main refuses a push. It returns the pull request's URL, or "" where no file changed. A
// failed check stops it with the URL, and leaves the pull request open.
func (c *Change) Land(ctx context.Context, out io.Writer, l Landing) (string, error) {
	if len(c.edited) == 0 {
		return "", nil
	}
	if err := c.encrypt(ctx); err != nil {
		return "", err
	}
	git := func(args ...string) ([]byte, error) {
		return c.clone.M.Run(ctx, "git", append([]string{"-C", c.clone.Dir}, args...)...)
	}
	status, err := git(append([]string{"status", "--porcelain=v1", "--"}, c.edited...)...)
	if err != nil {
		return "", fmt.Errorf("cannot read the clone's status: %w", err)
	}
	if strings.TrimSpace(string(status)) == "" {
		return "", nil
	}
	branch := branches + l.Topic + "-" + c.now().UTC().Format("20060102-150405")
	commit := []string{"commit", "-q", "-S", "-m", l.Title}
	if l.Body != "" {
		commit = append(commit, "-m", l.Body)
	}
	_, _ = fmt.Fprintf(out, "a card signs the commit on %s: type its OpenPGP PIN where asked, and touch it where its light "+
		"blinks\n", branch)
	for _, args := range [][]string{{"switch", "-q", "-c", branch}, append([]string{"add", "--"}, c.edited...), commit} {
		if _, err := git(args...); err != nil {
			return "", fmt.Errorf("cannot commit the change on %s: %w: run the command again, as nothing is pushed", branch, err)
		}
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("cannot read the commit of %s: %w", branch, err)
	}
	if _, err := c.clone.M.Run(ctx, "env", "GIT_TERMINAL_PROMPT=0", "git", "-C", c.clone.Dir, "push", "-q", "-u", "origin",
		branch); err != nil {
		return "", fmt.Errorf("cannot push %s to %s: %w", branch, c.clone.Repo.Slug(), err)
	}
	url, err := c.openPull(ctx, l, branch)
	if err != nil {
		return "", err
	}
	_, _ = fmt.Fprintf(out, "opened %s\n", url)
	if err := c.waitChecks(ctx, out, url); err != nil {
		return url, err
	}
	// The head's SHA keeps a merge from taking a commit pushed to the branch after the checks.
	if _, err := c.clone.M.Run(ctx, GH, "pr", "merge", url, "--merge", "--delete-branch", "--match-head-commit",
		strings.TrimSpace(string(head))); err != nil {
		return url, fmt.Errorf("cannot merge %s: %w", url, err)
	}
	_, _ = fmt.Fprintf(out, "merged %s\n", url)
	return url, nil
}

// branches start the name of each branch that ws lands a change on.
const branches = "ws/"

// waiting are the URLs of the open pull requests of ws's branches. A run whose checks failed, or
// whose wait ran out, leaves its own open.
func (c *Change) waiting(ctx context.Context) ([]string, error) {
	out, err := c.clone.M.Run(ctx, GH, "pr", "list", "--repo", c.clone.Repo.Slug(), "--state", "open", "--limit", "100",
		"--json", "headRefName,url", "--jq", ".[] | [.headRefName, .url] | @tsv")
	if err != nil {
		return nil, fmt.Errorf("cannot list the open pull requests of %s: %w", c.clone.Repo.Slug(), err)
	}
	var urls []string
	for line := range strings.Lines(string(out)) {
		head, url, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if strings.HasPrefix(head, branches) {
			urls = append(urls, url)
		}
	}
	return urls, nil
}

// openPull opens the pull request of the pushed branch, and returns its URL, the last line of
// gh's output that is one.
func (c *Change) openPull(ctx context.Context, l Landing, branch string) (string, error) {
	out, err := c.clone.M.Run(ctx, GH, "pr", "create", "--repo", c.clone.Repo.Slug(), "--base", "main", "--head", branch,
		"--title", l.Title, "--body", l.Body)
	if err != nil {
		return "", fmt.Errorf("cannot open a pull request of %s: %w", branch, err)
	}
	url := ""
	for line := range strings.Lines(string(out)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "https://") {
			url = line
		}
	}
	if url == "" {
		return "", fmt.Errorf("gh named no pull request of %s", branch)
	}
	return url, nil
}

// waitChecks reads the pull request's checks every checksEvery until each one passes, one fails or
// ChecksWait ends.
func (c *Change) waitChecks(ctx context.Context, out io.Writer, url string) error {
	_, _ = fmt.Fprintf(out, "waiting for the checks %s of %s\n", strings.Join(checks, " and "), url)
	start := c.now()
	for {
		passed, err := c.checksPassed(ctx, url)
		if err != nil || passed {
			return err
		}
		if c.now().Sub(start) >= ChecksWait {
			return fmt.Errorf("the checks of %s have not ended in %v: merge it once they pass", url, ChecksWait)
		}
		if err := c.sleep(ctx, checksEvery); err != nil {
			return fmt.Errorf("stopped waiting for the checks of %s: %w", url, err)
		}
	}
}

// checksPassed reads the checks once. Right after the pull request opens, gh reports none, and
// fails so: that is a check still to come. Each check's every run must pass, and a re-run's failure
// stops it as the first run's does.
func (c *Change) checksPassed(ctx context.Context, url string) (bool, error) {
	out, err := c.clone.M.Run(ctx, GH, "pr", "checks", url, "--json", "name,bucket")
	if err != nil {
		if strings.Contains(err.Error(), "no checks reported") {
			return false, nil
		}
		return false, fmt.Errorf("cannot read the checks of %s: %w", url, err)
	}
	var runs []struct {
		Name   string `json:"name"`
		Bucket string `json:"bucket"`
	}
	if err := json.Unmarshal(out, &runs); err != nil {
		return false, fmt.Errorf("cannot read the checks of %s: %w", url, err)
	}
	passed := map[string]bool{}
	for _, r := range runs {
		if !slices.Contains(checks, r.Name) {
			continue
		}
		switch r.Bucket {
		case "fail", "cancel":
			return false, fmt.Errorf("the check %s failed: %s", r.Name, url)
		case "pass":
			if _, seen := passed[r.Name]; !seen {
				passed[r.Name] = true
			}
		default:
			passed[r.Name] = false
		}
	}
	for _, name := range checks {
		if !passed[name] {
			return false, nil
		}
	}
	return true, nil
}

func (c *Change) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Change) sleep(ctx context.Context, d time.Duration) error {
	if c.Sleep != nil {
		return c.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
