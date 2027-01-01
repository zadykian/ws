package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// github reads releases through GitHub's API. Its token goes to the API alone, never to a
// download's host.
type github struct {
	// api is the API's base URL, https://api.github.com but in tests.
	api    string
	token  string
	client *http.Client
	// releases holds each repository's latest release, read once a run.
	releases map[string]release
}

func newGitHub(api, token string) *github {
	return &github{api: strings.TrimSuffix(api, "/"), token: token, client: &http.Client{Timeout: 15 * time.Minute}, releases: map[string]release{}}
}

// release is a GitHub release: its tag and its files.
type release struct {
	Tag    string  `json:"tag_name"`
	Assets []asset `json:"assets"`
}

// asset is a file of a release. Digest is "sha256:HEX", or empty where GitHub gives none, as for a
// file uploaded before it summed them.
type asset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	URL    string `json:"browser_download_url"`
}

// latest returns the latest release of owner/repo, which leaves out drafts and prereleases.
func (g *github) latest(ctx context.Context, repo string) (release, error) {
	if r, ok := g.releases[repo]; ok {
		return r, nil
	}
	body, err := g.get(ctx, g.api+"/repos/"+repo+"/releases/latest")
	if err != nil {
		return release{}, err
	}
	var r release
	if err := json.Unmarshal(body, &r); err != nil {
		return release{}, fmt.Errorf("the latest release of %s: %w", repo, err)
	}
	if r.Tag == "" {
		return release{}, fmt.Errorf("the latest release of %s has no tag", repo)
	}
	g.releases[repo] = r
	return r, nil
}

// unfitError says why a release does not fit a pin: it lacks a file that the pin names, or its tag
// has another form.
type unfitError struct{ why string }

func (e *unfitError) Error() string { return e.why }

// sum returns the SHA-256 of the file named name in the release of repo, in hex: GitHub's digest,
// else the sum of its download. A release without the file is an unfitError.
func (g *github) sum(ctx context.Context, repo string, r release, name string) (string, error) {
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		if hexSum, ok := strings.CutPrefix(a.Digest, "sha256:"); ok {
			return hexSum, nil
		}
		return g.download(ctx, a.URL)
	}
	return "", &unfitError{why: fmt.Sprintf("release %s of %s has no file %s", r.Tag, repo, name)}
}

// download returns the SHA-256 of the file at url, in hex.
func (g *github) download(ctx context.Context, url string) (string, error) {
	resp, err := g.open(ctx, url)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, resp.Body); err != nil {
		return "", fmt.Errorf("%s: %w", url, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// get returns the body of url.
func (g *github) get(ctx context.Context, url string) ([]byte, error) {
	resp, err := g.open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	return body, nil
}

// open starts a GET of url, which fails on any status but 200. The token goes along to the API
// alone.
func (g *github) open(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(url, g.api+"/") {
		req.Header.Set("Accept", "application/vnd.github+json")
		if g.token != "" {
			req.Header.Set("Authorization", "Bearer "+g.token)
		}
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp, nil
}
