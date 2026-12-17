package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeRelease is a release that the fake GitHub serves: its tag, its files by name and content,
// and the files it gives no digest.
type fakeRelease struct {
	tag      string
	files    map[string]string
	noDigest map[string]bool
}

// fakeGitHub serves releases as GitHub's API does, and the files' downloads, and records the
// requests.
type fakeGitHub struct {
	srv      *httptest.Server
	mu       sync.Mutex
	releases map[string]fakeRelease
	// asked holds each path requested, and authed each that carried the token.
	asked, authed []string
}

func newFakeGitHub(t *testing.T, releases map[string]fakeRelease) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{releases: releases}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

// client returns a client of the fake with the token fake-token, a made-up one.
func (f *fakeGitHub) client() *github {
	return newGitHub(f.srv.URL+"/api", "fake-token")
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.asked = append(f.asked, r.URL.Path)
	if r.Header.Get("Authorization") == "Bearer fake-token" {
		f.authed = append(f.authed, r.URL.Path)
	}
	f.mu.Unlock()
	if repo, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/repos/"), "/releases/latest"); ok {
		rel, ok := f.releases[repo]
		if !ok {
			http.NotFound(w, r)
			return
		}
		out := release{Tag: rel.tag}
		for name, content := range rel.files {
			a := asset{Name: name, URL: f.srv.URL + "/dl/" + repo + "/" + name}
			if !rel.noDigest[name] {
				a.Digest = "sha256:" + sumOf(content)
			}
			out.Assets = append(out.Assets, a)
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/dl/"); ok {
		i := strings.LastIndex(rest, "/")
		if content, ok := f.releases[rest[:i]].files[rest[i+1:]]; ok {
			_, _ = w.Write([]byte(content))
			return
		}
	}
	http.NotFound(w, r)
}

func sumOf(content string) string {
	s := sha256.Sum256([]byte(content))
	return hex.EncodeToString(s[:])
}

func TestSumTakesTheDigestElseTheDownload(t *testing.T) {
	t.Parallel()
	f := newFakeGitHub(t, map[string]fakeRelease{"o/r": {
		tag:      "v1.0.0",
		files:    map[string]string{"a": "first", "b": "second"},
		noDigest: map[string]bool{"b": true},
	}})
	gh := f.client()
	rel, err := gh.latest(context.Background(), "o/r")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a": sumOf("first"), "b": sumOf("second")} {
		got, err := gh.sum(context.Background(), "o/r", rel, name)
		if err != nil || got != want {
			t.Errorf("sum(%s) = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := gh.sum(context.Background(), "o/r", rel, "c"); err == nil || !strings.Contains(err.Error(), "no file c") {
		t.Errorf("sum of a missing file: %v; want it named", err)
	}
	if strings.Join(f.asked, " ") != "/api/repos/o/r/releases/latest /dl/o/r/b" {
		t.Errorf("asked %v; want the release once and b's download alone", f.asked)
	}
	if strings.Join(f.authed, " ") != "/api/repos/o/r/releases/latest" {
		t.Errorf("the token went to %v; want the API alone", f.authed)
	}
}

func TestLatestFailsOnAMissingRelease(t *testing.T) {
	t.Parallel()
	f := newFakeGitHub(t, nil)
	if _, err := f.client().latest(context.Background(), "o/none"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("latest of a missing release: %v; want its status", err)
	}
}
