package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// github calls the REST API of GitHub for one repository, with the run's token.
type github struct {
	// api is the API's base URL, https://api.github.com but in tests.
	api    string
	repo   string
	token  string
	client *http.Client
}

func newGitHub(api, repo, token string) *github {
	return &github{api: strings.TrimSuffix(api, "/"), repo: repo, token: token, client: &http.Client{Timeout: time.Minute}}
}

// statusError is an answer of the API outside 2xx.
type statusError struct {
	call   string
	status int
	text   string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%s: HTTP %d: %s", e.call, e.status, e.text)
}

// get decodes into out the answer to a GET of path, which is relative to the repository and may
// hold a query.
func (g *github) get(ctx context.Context, path string, out any) error {
	return g.call(ctx, http.MethodGet, path, nil, out)
}

// send sends in as JSON to path by method, and drops the answer's body.
func (g *github) send(ctx context.Context, method, path string, in any) error {
	return g.call(ctx, method, path, in, nil)
}

func (g *github) call(ctx context.Context, method, path string, in, out any) error {
	name := method + " repos/" + g.repo + "/" + path
	var body io.Reader = http.NoBody
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.api+"/repos/"+g.repo+"/"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &statusError{call: name, status: resp.StatusCode, text: strings.TrimSpace(string(data))}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
