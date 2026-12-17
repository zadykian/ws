package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// ending is a run of e2e.yml on main that ended, as e2e-issue.yml names it.
type ending struct {
	ID, Number, Attempt int64
	URL, Conclusion     string
}

// The issue's label, title and the line under its first text.
const (
	label            = "e2e"
	labelColor       = "b60205"
	labelDescription = "main's e2e.yml is red: e2e-issue.yml opens and closes the issue"
	title            = "ci: main's e2e run is red"
	footer           = "Each later red run adds a comment, and the next green one closes this issue."
)

// keep opens, comments on or closes the one issue labelled e2e, as the run e ended. The issue is
// public, so it never holds a commit's, a branch's or a person's text.
func keep(ctx context.Context, gh *github, e ending, out io.Writer) error {
	issue, err := openIssue(ctx, gh)
	if err != nil {
		return err
	}
	run := fmt.Sprintf("Run [%d](%s) of `e2e.yml` on `main`, attempt %d,", e.Number, e.URL, e.Attempt)
	if e.Conclusion == "success" {
		if issue == 0 {
			return nil
		}
		newer, err := newerNotGreen(ctx, gh, e.Number)
		if err != nil {
			return err
		}
		if newer != 0 {
			_, err := fmt.Fprintf(out, "issue %d stays open, as run %d is newer and not green\n", issue, newer)
			return err
		}
		return closeIssue(ctx, gh, issue, run+" passed.", out)
	}
	jobs, err := failedJobs(ctx, gh, e)
	if err != nil {
		return err
	}
	text := run + " ended in `" + e.Conclusion + "`."
	if jobs != "" {
		text += "\n\n" + jobs
	}
	if issue != 0 {
		return comment(ctx, gh, issue, text, out)
	}
	return openNew(ctx, gh, text+"\n\n"+footer, out)
}

// openIssue returns the number of the open issue labelled e2e that the workflow opened, or 0. The
// REST list shows an issue once opened, where GitHub's search index lags. An issue that a person
// labelled e2e is not the workflow's to close.
func openIssue(ctx context.Context, gh *github) (int64, error) {
	var issues []struct {
		Number int64 `json:"number"`
		User   struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := gh.get(ctx, "issues?labels="+label+"&state=open&per_page=100", &issues); err != nil {
		return 0, err
	}
	for _, i := range issues {
		if i.User.Login == "github-actions[bot]" {
			return i.Number, nil
		}
	}
	return 0, nil
}

// newerNotGreen returns the number of a run of main newer than number that is not green, or 0.
// Runs overlap, so a newer one may have ended red before this one. A newer run that is tried again
// counts as red until it ends, as its end comes here too.
func newerNotGreen(ctx context.Context, gh *github, number int64) (int64, error) {
	var runs struct {
		Runs []struct {
			Number     int64  `json:"run_number"`
			Event      string `json:"event"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			Attempt    int64  `json:"run_attempt"`
		} `json:"workflow_runs"`
	}
	if err := gh.get(ctx, "actions/workflows/e2e.yml/runs?branch=main&per_page=100", &runs); err != nil {
		return 0, err
	}
	for _, r := range runs.Runs {
		if r.Number > number && (r.Event == "push" || r.Event == "schedule") && r.Conclusion != "success" &&
			(r.Status == "completed" || r.Attempt > 1) {
			return r.Number, nil
		}
	}
	return 0, nil
}

// failedJobs returns a line for each job of e's attempt that is neither green nor skipped, with
// its steps that failed. A job that was cancelled before it started has no step.
func failedJobs(ctx context.Context, gh *github, e ending) (string, error) {
	var jobs struct {
		Jobs []struct {
			Name       string `json:"name"`
			Conclusion string `json:"conclusion"`
			Steps      []struct {
				Name       string `json:"name"`
				Conclusion string `json:"conclusion"`
			} `json:"steps"`
		} `json:"jobs"`
	}
	path := fmt.Sprintf("actions/runs/%d/attempts/%d/jobs?per_page=100", e.ID, e.Attempt)
	if err := gh.get(ctx, path, &jobs); err != nil {
		return "", err
	}
	var lines []string
	for _, j := range jobs.Jobs {
		if j.Conclusion == "success" || j.Conclusion == "skipped" {
			continue
		}
		var steps []string
		for _, s := range j.Steps {
			if s.Conclusion == "failure" || s.Conclusion == "cancelled" || s.Conclusion == "timed_out" {
				steps = append(steps, "`"+s.Name+"`")
			}
		}
		line := "- `" + j.Name + "`, " + j.Conclusion
		if len(steps) > 0 {
			line += ": " + strings.Join(steps, ", ")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

func comment(ctx context.Context, gh *github, issue int64, text string, out io.Writer) error {
	if err := gh.send(ctx, http.MethodPost, "issues/"+strconv.FormatInt(issue, 10)+"/comments", map[string]string{"body": text}); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "commented on issue %d\n", issue)
	return err
}

// closeIssue comments, then closes, as gh's close with a comment does.
func closeIssue(ctx context.Context, gh *github, issue int64, text string, out io.Writer) error {
	if err := comment(ctx, gh, issue, text, out); err != nil {
		return err
	}
	if err := gh.send(ctx, http.MethodPatch, "issues/"+strconv.FormatInt(issue, 10), map[string]string{"state": "closed"}); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "closed issue %d\n", issue)
	return err
}

// openNew creates the label, or sets its color and description where it exists, and opens the
// issue with body.
func openNew(ctx context.Context, gh *github, body string, out io.Writer) error {
	l := map[string]string{"name": label, "color": labelColor, "description": labelDescription}
	err := gh.send(ctx, http.MethodPost, "labels", l)
	if se := (*statusError)(nil); errors.As(err, &se) && se.status == http.StatusUnprocessableEntity {
		// The label is there from an earlier issue.
		err = gh.send(ctx, http.MethodPatch, "labels/"+label, map[string]string{"color": labelColor, "description": labelDescription})
	}
	if err != nil {
		return err
	}
	var issue struct {
		Number int64 `json:"number"`
	}
	in := map[string]any{"title": title, "body": body, "labels": []string{label}}
	if err := gh.call(ctx, http.MethodPost, "issues", in, &issue); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "opened issue %d\n", issue.Number)
	return err
}
