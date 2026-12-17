package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The fake tree's modules: one with a release, one with commits alone, one whose name the proxy
// escapes, and one whose pin is ahead of the proxy.
const (
	oldCommit       = "v0.0.0-20260101000000-0a1b2c3d4e5f"
	newCommit       = "v0.0.0-20260201000000-00112233aabb"
	fakeModulesFile = "example.com/a@v1.0.0\nexample.com/b@" + oldCommit + "\nexample.com/C@v1.0.0\nexample.com/d@v2.0.0\n"
)

// moduleProxy serves the latest version of each module by its escaped path, as Go's proxy does. It
// fails the test on a request that carries GitHub's token.
func moduleProxy(t *testing.T, latest map[string]string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("%s carries a token", r.URL.Path)
		}
		name, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/@latest")
		version, known := latest[name]
		if !ok || !known {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"Version":"` + version + `","Time":"2026-02-01T00:00:00Z"}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestModulesBumpsEachToTheProxysLatest(t *testing.T) {
	t.Parallel()
	root := writeTree(t, map[string]string{modulesFile: fakeModulesFile})
	tr := &tree{root: root, gh: newFakeGitHub(t, nil).client(), proxy: moduleProxy(t, map[string]string{
		"example.com/a": "v1.10.0", "example.com/b": newCommit, "example.com/!c": "v1.0.0", "example.com/d": "v1.9.0"})}
	if err := tr.modules(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := "example.com/a@v1.10.0\nexample.com/b@" + newCommit + "\nexample.com/C@v1.0.0\nexample.com/d@v2.0.0\n"
	if got := readFile(t, filepath.Join(root, modulesFile)); got != want {
		t.Errorf("the file holds\n%s\nwant\n%s", got, want)
	}
	moves := []move{{"caddy/example.com/a", "v1.0.0", "v1.10.0"}, {"caddy/example.com/b", oldCommit, newCommit}}
	if !slices.Equal(tr.r.moves, moves) {
		t.Errorf("moves %v; want %v", tr.r.moves, moves)
	}
	if len(tr.r.notes) != 1 || !strings.Contains(tr.r.notes[0], "caddy/example.com/d") {
		t.Errorf("notes %q; want the pin that is ahead named", tr.r.notes)
	}
}

func TestModulesFailsOnALineThatPinsNothingAndOnNoLatest(t *testing.T) {
	t.Parallel()
	for want, c := range map[string]struct{ file, latest string }{
		modulesFile + ":2": {"example.com/a@v1.0.0\nexample.com/b\n", "v1.0.0"},
		"names no version": {"example.com/a@v1.0.0\n", ""},
		"404":              {"example.com/gone@v1.0.0\n", "v1.0.0"},
	} {
		root := writeTree(t, map[string]string{modulesFile: c.file})
		tr := &tree{root: root, gh: newFakeGitHub(t, nil).client(), proxy: moduleProxy(t, map[string]string{"example.com/a": c.latest})}
		if err := tr.modules(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v; want %q", c.file, err, want)
		}
		if got := readFile(t, filepath.Join(root, modulesFile)); got != c.file {
			t.Errorf("a failed run wrote %q", got)
		}
	}
}
