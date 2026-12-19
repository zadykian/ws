package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// event holds the fields of a workflow's event file that the job checks. They are read from the
// file and never pass through the environment, as a step's env is printed in the log.
type event struct {
	PullRequest *struct {
		Base struct {
			SHA string `json:"sha"`
		} `json:"base"`
		Head struct {
			SHA string `json:"sha"`
			Ref string `json:"ref"`
		} `json:"head"`
		Title string `json:"title"`
		Body  string `json:"body"`
	} `json:"pull_request"`
	Issue *struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	} `json:"issue"`
}

func readEvent(path string) (event, error) {
	var e event
	data, err := os.ReadFile(path) //nolint:gosec // the workflow names its event file
	if err == nil {
		err = json.Unmarshal(data, &e)
	}
	return e, err
}

// pullRequest checks a pull request: each commit from its base to its head, as the hooks check
// it, then its branch's name, its title and its body.
func (c checker) pullRequest(path string) (int, error) {
	e, err := readEvent(path)
	if err != nil {
		return 0, err
	}
	pr := e.PullRequest
	if pr == nil || pr.Base.SHA == "" || pr.Head.SHA == "" {
		return 0, errors.New("the event names no pull request's base and head")
	}
	list, err := c.git("rev-list", pr.Base.SHA+".."+pr.Head.SHA)
	if err != nil {
		return 0, err
	}
	hits := 0
	for _, sha := range strings.Fields(string(list)) {
		n, err := c.commit(sha)
		hits += n
		if err != nil {
			return hits, err
		}
	}
	hits += c.single("", "branch name", pr.Head.Ref)
	return hits + c.text(pr.Title, pr.Body), nil
}

// issue checks an issue's title and body, which need no repository.
func (c checker) issue(path string) (int, error) {
	e, err := readEvent(path)
	if err != nil {
		return 0, err
	}
	if e.Issue == nil {
		return 0, errors.New("the event names no issue")
	}
	return c.text(e.Issue.Title, e.Issue.Body), nil
}

// text prints a hit of the title, and each line of the body that holds a word.
func (c checker) text(title, body string) int {
	hits := c.single("", "title", title)
	for _, n := range lines(c.words, []byte(body)) {
		_, _ = fmt.Fprintf(c.out, "body line %d\n", n)
		hits++
	}
	return hits
}

// single prints prefix and what, once, where text holds a word.
func (c checker) single(prefix, what, text string) int {
	if len(lines(c.words, []byte(text))) == 0 {
		return 0
	}
	_, _ = fmt.Fprintf(c.out, "%s%s\n", prefix, what)
	return 1
}

// commit checks a commit as the hooks do: the lines it adds against its first parent, each named
// by the new file's blob. Then the names of the files it adds or renames to, and its message. A
// root commit has the empty tree for its parent.
func (c checker) commit(sha string) (int, error) {
	parent := sha + "^"
	if _, err := c.git("rev-parse", "--verify", "-q", parent+"^{commit}"); err != nil {
		tree, err := c.git("hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return 0, err
		}
		parent = string(bytes.TrimSpace(tree))
	}
	diff, err := c.git(append(diffOptions, "--full-index", parent, sha)...)
	if err != nil {
		return 0, err
	}
	hits := 0
	for _, l := range c.hitLines(added(diff)) {
		_, _ = fmt.Fprintf(c.out, "%s: blob %s line %d\n", sha, l.blob, l.n)
		hits++
	}
	nameList, err := c.git("diff", "--name-only", "--diff-filter=ARC", "-z", parent, sha)
	if err != nil {
		return hits, err
	}
	hits += c.single(sha+": ", "a file name", string(names(nameList)))
	object, err := c.git("cat-file", "commit", sha)
	if err != nil {
		return hits, err
	}
	_, message, _ := bytes.Cut(object, []byte("\n\n"))
	for _, n := range lines(c.words, message) {
		_, _ = fmt.Fprintf(c.out, "%s: message line %d\n", sha, n)
		hits++
	}
	return hits, nil
}
