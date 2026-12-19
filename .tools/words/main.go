// Command words checks text for the words of the local list, which never enter ws, as ws is
// public. A word or phrase of the list matches case-insensitively where no letter or digit
// touches it, and _ separates words, as - does:
//
//	go run ./.tools/words [-list FILE] [-C DIR] staged         the staged changes, for pre-commit
//	go run ./.tools/words [-list FILE] [-C DIR] message FILE   a commit message, for commit-msg
//	go run ./.tools/words [-list FILE] [-C DIR] pr EVENT       a pull request, for words.yml
//	go run ./.tools/words [-list FILE] issue EVENT             an issue, for words.yml
//	go run ./.tools/words [-list FILE] files FILE...           any other text, as a release's files
//
// The list is ~/.config/ws/forbidden-words unless -list names one: a word or phrase a line, blank
// lines and lines starting with # skipped. The hooks' modes, staged and message, pass where the
// list is missing, on a machine that keeps none. The others fail where it holds no word. EVENT is a
// workflow's event file. git runs in DIR, and a relative FILE is read there.
//
// Its output says where a word is and never what: a file and a line, a commit, or a field of the
// event. A run's log is public. It exits with 1 on a hit and 2 on an error, though go run exits
// with 1 for both.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// checker holds what each mode reads: the words, folded, and the directory git runs in. env is
// git's environment, the process's where nil.
type checker struct {
	words [][]byte
	dir   string
	env   []string
	out   io.Writer
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("words", flag.ContinueOnError)
	flags.SetOutput(stderr)
	list := flags.String("list", defaultList(), "the list of words")
	dir := flags.String("C", ".", "the directory git runs in")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	args = flags.Args()
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "words: name a mode: staged, message, pr, issue or files")
		return 2
	}
	mode, rest := args[0], args[1:]
	hook := mode == "staged" || mode == "message"
	words, err := readList(*list)
	switch {
	case hook && errors.Is(err, fs.ErrNotExist):
		return 0
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "words: %v\n", err)
		return 2
	case !hook && len(words) == 0:
		_, _ = fmt.Fprintf(stderr, "words: %s holds no word\n", *list)
		return 2
	}
	c := checker{words: words, dir: *dir, out: stdout}
	hits, err := c.mode(mode, rest)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "words: %v\n", err)
		return 2
	}
	if !hook {
		_, _ = fmt.Fprintf(stdout, "words: %d hits\n", hits)
	}
	return min(hits, 1)
}

// mode runs one mode on its arguments and returns the number of hits it printed.
func (c checker) mode(mode string, args []string) (int, error) {
	one := len(args) == 1
	switch {
	case mode == "staged" && len(args) == 0:
		return c.staged()
	case mode == "message" && one:
		return c.message(c.path(args[0]), os.Getenv("GIT_EDITOR") == ":")
	case mode == "pr" && one:
		return c.pullRequest(args[0])
	case mode == "issue" && one:
		return c.issue(args[0])
	case mode == "files" && len(args) > 0:
		return c.files(args)
	}
	return 0, fmt.Errorf("no mode %q takes %d arguments", mode, len(args))
}

// defaultList is the local list's path, or none where there is no home.
func defaultList() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "ws", "forbidden-words")
}

// path is file read from the directory git runs in.
func (c checker) path(file string) string {
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(c.dir, file)
}

// files prints FILE line N for each line of the files that holds a word.
func (c checker) files(files []string) (int, error) {
	hits := 0
	for _, file := range files {
		text, err := os.ReadFile(c.path(file))
		if err != nil {
			return hits, err
		}
		for _, n := range lines(c.words, text) {
			_, _ = fmt.Fprintf(c.out, "%s line %d\n", file, n)
			hits++
		}
	}
	return hits, nil
}
