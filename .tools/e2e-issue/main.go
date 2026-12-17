// Command e2e-issue opens, comments on or closes the one issue labelled e2e, as a run of e2e.yml on
// main ends. .github/workflows/e2e-issue.yml runs it with the run's token in GITHUB_TOKEN, and names
// the run by RUN_ID, RUN_NUMBER, RUN_ATTEMPT, RUN_URL and CONCLUSION. GITHUB_API_URL and
// GITHUB_REPOSITORY are Actions' own.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
)

func main() {
	if err := run(context.Background(), os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "e2e-issue:", err)
		os.Exit(1)
	}
}

// run reads its inputs by getenv and keeps the issue, writing what it did to out.
func run(ctx context.Context, getenv func(string) string, out io.Writer) error {
	vars := map[string]string{}
	for _, name := range []string{"GITHUB_API_URL", "GITHUB_REPOSITORY", "GITHUB_TOKEN", "RUN_ID", "RUN_NUMBER",
		"RUN_ATTEMPT", "RUN_URL", "CONCLUSION"} {
		if vars[name] = getenv(name); vars[name] == "" {
			return fmt.Errorf("%s is empty", name)
		}
	}
	e := ending{URL: vars["RUN_URL"], Conclusion: vars["CONCLUSION"]}
	for name, n := range map[string]*int64{"RUN_ID": &e.ID, "RUN_NUMBER": &e.Number, "RUN_ATTEMPT": &e.Attempt} {
		v, err := strconv.ParseInt(vars[name], 10, 64)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		*n = v
	}
	gh := newGitHub(vars["GITHUB_API_URL"], vars["GITHUB_REPOSITORY"], vars["GITHUB_TOKEN"])
	return keep(ctx, gh, e, out)
}
