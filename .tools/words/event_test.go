package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// writeEvent writes an event file of key, as the job reads it, and returns its path.
func writeEvent(t *testing.T, key, base, head, ref, title, body string) string {
	t.Helper()
	e := map[string]any{key: map[string]any{
		"base": map[string]string{"sha": base}, "head": map[string]string{"sha": head, "ref": ref},
		"title": title, "body": body,
	}}
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The cases of the job's shell test, which this program takes from it, each on base..HEAD.
func TestPullRequest(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                string
		commits             func(r *repo)
		branch, title, body string
		want                string
		hits                int
	}{
		{"an added line", func(r *repo) { r.commit("f.txt", "one\nAcmeWord here\n", "add") },
			"", "", "", `^[0-9a-f]{40}: blob [0-9a-f]{40} line 2\n$`, 1},
		{"an added line, a _ for a space", func(r *repo) { r.commit("f.txt", "Foo_Bar\n", "add") },
			"", "", "", `blob [0-9a-f]{40} line 1\n$`, 1},
		{"an added line, a - beside a word", func(r *repo) { r.commit("f.txt", "x-acmeword-y\n", "add") },
			"", "", "", `blob [0-9a-f]{40} line 1\n$`, 1},
		{"a file name", func(r *repo) { r.commit("acmeword.txt", "clean\n", "add") },
			"", "", "", `^[0-9a-f]{40}: a file name\n$`, 1},
		{"a renamed file", func(r *repo) {
			r.commit("ok.txt", "clean\n", "add")
			r.git("mv", "ok.txt", "foo_bar.txt")
			r.git("commit", "-q", "-m", "rename")
		}, "", "", "", `^[0-9a-f]{40}: a file name\n$`, 1},
		{"a message", func(r *repo) { r.commit("f.txt", "clean\n", "a subject\nbaz_qux in the body") },
			"", "", "", `^[0-9a-f]{40}: message line 2\n$`, 1},
		{"a word inside a longer word", func(r *repo) {
			r.commit("f.txt", "acmewords and xacmeword and acmeword2\n", "a clean message")
		}, "", "", "", `^$`, 0},
		{"a clean commit", func(r *repo) { r.commit("f.txt", "clean\n", "add") }, "", "", "", `^$`, 0},
		{"a word in an earlier commit", func(r *repo) {
			r.commit("f.txt", "acmeword\n", "add")
			r.commit("f.txt", "clean\n", "remove")
		}, "", "", "", `^[0-9a-f]{40}: blob [0-9a-f]{40} line 1\n$`, 1},
		{"a branch name", func(r *repo) { r.commit("f.txt", "clean\n", "add") },
			"foo_bar", "", "", `^branch name\n$`, 1},
		{"a title", func(*repo) {}, "", "The ACMEWORD", "", `^title\n$`, 1},
		{"a body", func(*repo) {}, "", "", "fine\nsay foo bar", `^body line 2\n$`, 1},
	} {
		r := newRepo(t)
		r.commit("base.txt", "clean\n", "the base")
		base := r.git("rev-parse", "HEAD")
		c.commits(r)
		branch, title, body := or(c.branch, "feature"), or(c.title, "a title"), or(c.body, "a body")
		k, out := r.checker()
		n, err := k.pullRequest(writeEvent(t, "pull_request", base, r.git("rev-parse", "HEAD"), branch, title, body))
		if err != nil || n != c.hits || !regexp.MustCompile(c.want).MatchString(out.String()) {
			t.Errorf("%s: got %d hits, %v and %q; want %d hits and %s", c.name, n, err, out, c.hits, c.want)
		}
		noStandIn(t, c.name, out.String())
	}
}

func or(s, otherwise string) string {
	if s == "" {
		return otherwise
	}
	return s
}

// A root commit is checked against the empty tree.
func TestPullRequestChecksARootCommit(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.commit("f.txt", "acmeword\n", "the root")
	k, out := r.checker()
	if n, err := k.commit(r.git("rev-parse", "HEAD")); err != nil || n != 1 {
		t.Errorf("got %d hits, %v and %q; want 1", n, err, out)
	}
}

// A bad range is an error, which names no ref.
func TestPullRequestFailsOnABadRange(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.commit("base.txt", "clean\n", "the base")
	k, _ := r.checker()
	_, err := k.pullRequest(writeEvent(t, "pull_request", r.git("rev-parse", "HEAD"), "nothere", "b", "t", "b"))
	if err == nil || err.Error() != "git rev-list failed: exit status 128" {
		t.Errorf("got %v, want git rev-list's failure alone", err)
	}
}

// An issue has a title and a body alone, and needs no repository.
func TestIssue(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, title, want string
		hits              int
	}{
		{"an issue title", "baz qux", "title\n", 1},
		{"a clean issue", "fine", "", 0},
	} {
		var out bytes.Buffer
		k := checker{words: standInWords(t), dir: t.TempDir(), out: &out}
		n, err := k.issue(writeEvent(t, "issue", "", "", "", c.title, "fine"))
		if err != nil || n != c.hits || out.String() != c.want {
			t.Errorf("%s: got %d hits, %v and %q; want %d hits and %q", c.name, n, err, out.String(), c.hits, c.want)
		}
	}
}
