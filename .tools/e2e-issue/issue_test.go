package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// token is the stand-in's token, which every call must carry.
const token = "made-up-token"

// write is a call that changes the repository, with its JSON body decoded.
type write struct {
	call string
	body map[string]any
}

func (w write) String() string {
	b, _ := json.Marshal(w.body)
	return w.call + " " + string(b)
}

// standIn answers the API's calls for the repository o/ws: each read from a file of testdata, and
// each write with its recorded value. A read whose file is empty answers 404, and so does any other
// call. broken, METHOD and request URI, answers 502.
type standIn struct {
	issues, runs, jobs string
	// labelThere has the label's creation refused, as GitHub refuses a name that exists.
	labelThere bool
	broken     string

	mu     sync.Mutex
	writes []write
	calls  []string
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	call := r.Method + " " + r.URL.RequestURI()
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+token {
		http.Error(w, "no token", http.StatusUnauthorized)
		return
	}
	if call == s.broken {
		http.Error(w, "broken", http.StatusBadGateway)
		return
	}
	reads := map[string]string{
		"GET /repos/o/ws/issues?labels=e2e&state=open&per_page=100":               s.issues,
		"GET /repos/o/ws/actions/workflows/e2e.yml/runs?branch=main&per_page=100": s.runs,
		"GET /repos/o/ws/actions/runs/900/attempts/2/jobs?per_page=100":           s.jobs,
	}
	if file := reads[call]; file != "" {
		data, err := os.ReadFile(filepath.Join("testdata", file)) //nolint:gosec // file is a fixture name of the test's own
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(data)
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPatch {
		http.Error(w, "no such call", http.StatusNotFound)
		return
	}
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.writes = append(s.writes, write{call, body})
	s.mu.Unlock()
	switch {
	case call == "POST /repos/o/ws/labels" && s.labelThere:
		http.Error(w, `{"message": "Validation Failed"}`, http.StatusUnprocessableEntity)
	case call == "POST /repos/o/ws/issues":
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"number": 9}`)
	default:
		_, _ = io.WriteString(w, `{}`)
	}
}

// got returns the writes and the calls so far.
func (s *standIn) got() ([]write, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes, s.calls
}

// keepWith runs the program against s, its environment as e2e-issue.yml sets it, for a run that
// ended in conclusion.
func keepWith(t *testing.T, s *standIn, conclusion string) error {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	vars := map[string]string{"GITHUB_API_URL": srv.URL, "GITHUB_REPOSITORY": "o/ws", "GITHUB_TOKEN": token,
		"RUN_ID": "900", "RUN_NUMBER": "50", "RUN_ATTEMPT": "2", "RUN_URL": "https://example.com/runs/900",
		"CONCLUSION": conclusion}
	return run(t.Context(), func(name string) string { return vars[name] }, io.Discard)
}

const runText = "Run [50](https://example.com/runs/900) of `e2e.yml` on `main`, attempt 2,"

// opened returns the writes that open an issue of text.
func opened(text string) []write {
	return []write{
		{"POST /repos/o/ws/labels", map[string]any{"name": "e2e", "color": "b60205",
			"description": "main's e2e.yml is red: e2e-issue.yml opens and closes the issue"}},
		{"POST /repos/o/ws/issues", map[string]any{"title": "ci: main's e2e run is red", "labels": []any{"e2e"},
			"body": text + "\n\nEach later red run adds a comment, and the next green one closes this issue."}},
	}
}

// commented returns the write that comments text on issue 7.
func commented(text string) []write {
	return []write{{"POST /repos/o/ws/issues/7/comments", map[string]any{"body": text}}}
}

func TestKeep(t *testing.T) {
	t.Parallel()
	red := runText + " ended in `failure`.\n\n- `host`, failure: `The cases`\n- `client`, cancelled: `Set up`, `Doctor`"
	stopped := runText + " ended in `cancelled`.\n\n- `host`, cancelled"
	unstarted := runText + " ended in `startup_failure`."
	closed := append(commented(runText+" passed."), write{"PATCH /repos/o/ws/issues/7", map[string]any{"state": "closed"}})
	// A green run reads no jobs, and a red one no runs.
	for _, c := range []struct {
		name, conclusion string
		in               *standIn
		want             []write
	}{
		{"a first red run", "failure", &standIn{issues: "issues-none.json", jobs: "jobs-failure.json"}, opened(red)},
		{"a second red run", "failure", &standIn{issues: "issues-open.json", jobs: "jobs-failure.json"}, commented(red)},
		{"a cancelled run", "cancelled", &standIn{issues: "issues-none.json", jobs: "jobs-cancelled.json"}, opened(stopped)},
		{"a run with no job", "startup_failure", &standIn{issues: "issues-none.json", jobs: "jobs-none.json"}, opened(unstarted)},
		{"a red run beside an issue by hand", "failure", &standIn{issues: "issues-by-hand.json", jobs: "jobs-failure.json"},
			opened(red)},
		// gh's label create --force did this inside gh, which the shell's stand-in never reached.
		{"a red run, the label there", "failure",
			&standIn{issues: "issues-none.json", jobs: "jobs-failure.json", labelThere: true},
			[]write{opened(red)[0], {"PATCH /repos/o/ws/labels/e2e", map[string]any{"color": "b60205",
				"description": "main's e2e.yml is red: e2e-issue.yml opens and closes the issue"}}, opened(red)[1]}},

		{"a green run, the issue open", "success", &standIn{issues: "issues-open.json", runs: "runs-alone.json"}, closed},
		{"a green run, no issue", "success", &standIn{issues: "issues-none.json", runs: "runs-alone.json"}, nil},
		{"a green run beside an issue by hand", "success", &standIn{issues: "issues-by-hand.json", runs: "runs-alone.json"},
			nil},
		{"a green run, a newer red one", "success", &standIn{issues: "issues-open.json", runs: "runs-newer-red.json"}, nil},
		{"a green run, a newer cancelled night", "success",
			&standIn{issues: "issues-open.json", runs: "runs-newer-cancelled-night.json"}, nil},
		{"a green run, a newer one tried again", "success",
			&standIn{issues: "issues-open.json", runs: "runs-newer-tried-again.json"}, nil},
		{"a green run, a newer one not ended", "success",
			&standIn{issues: "issues-open.json", runs: "runs-newer-not-ended.json"}, closed},
		{"a green run, a newer green one", "success", &standIn{issues: "issues-open.json", runs: "runs-newer-green.json"},
			closed},
		{"a green run, a newer red one by hand", "success",
			&standIn{issues: "issues-open.json", runs: "runs-newer-red-by-hand.json"}, closed},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := c.in
			if err := keepWith(t, s, c.conclusion); err != nil {
				t.Fatalf("keep: %v", err)
			}
			if writes, _ := s.got(); !reflect.DeepEqual(writes, c.want) {
				t.Errorf("writes:\ngot  %v\nwant %v", writes, c.want)
			}
		})
	}
}

// TestFailedCall fails each call in turn: keep must make it, and fail.
func TestFailedCall(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, call, conclusion, issues string
	}{
		{"api repos/o/ws/issues", "GET /repos/o/ws/issues?labels=e2e&state=open&per_page=100", "success",
			"issues-open.json"},
		{"api repos/o/ws/actions/workflows", "GET /repos/o/ws/actions/workflows/e2e.yml/runs?branch=main&per_page=100",
			"success", "issues-open.json"},
		{"issue close", "PATCH /repos/o/ws/issues/7", "success", "issues-open.json"},
		{"api repos/o/ws/actions/runs", "GET /repos/o/ws/actions/runs/900/attempts/2/jobs?per_page=100", "failure",
			"issues-none.json"},
		{"issue comment", "POST /repos/o/ws/issues/7/comments", "failure", "issues-open.json"},
		{"label create", "POST /repos/o/ws/labels", "failure", "issues-none.json"},
		{"issue create", "POST /repos/o/ws/issues", "failure", "issues-none.json"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := &standIn{issues: c.issues, runs: "runs-alone.json", jobs: "jobs-failure.json", broken: c.call}
			err := keepWith(t, s, c.conclusion)
			last := ""
			if _, calls := s.got(); len(calls) > 0 {
				last = calls[len(calls)-1]
			}
			if last != c.call {
				t.Errorf("the last call: got %q, want %q", last, c.call)
			}
			if want := fmt.Sprint("HTTP ", http.StatusBadGateway); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err: got %v, want one of %s", err, want)
			}
		})
	}
}
