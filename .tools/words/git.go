package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// addedLine is a line that a diff adds: its file, the new file's blob where the diff names it,
// its number in the new file, and its text.
type addedLine struct {
	file, blob string
	n          int
	text       []byte
}

// diffOptions pin the diff's shape against the user's config and .gitattributes. They take the
// bytes as text, binary files and those marked -diff included, and never a textconv's rewrite.
var diffOptions = []string{
	"-c", "core.quotePath=false", "diff", "--text", "--no-textconv", "--no-color", "--no-ext-diff",
	"--no-prefix", "-U0", "--inter-hunk-context=0", "--diff-filter=d",
}

// scissors is the line below which git cuts a message written in the editor.
var scissors = regexp.MustCompile(`^# -* >8 -*$`)

// git runs git in the checker's directory and returns its output. The error names the command
// alone, as git's own errors could name a path or a ref in a public log.
func (c checker) git(args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // the arguments are the modes' own
	cmd.Dir = c.dir
	cmd.Env = c.env
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s failed: %w", gitCommand(args), err)
	}
	return out, nil
}

// gitCommand is the first argument of args that names a git command.
func gitCommand(args []string) string {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-c":
			i++
		case !strings.HasPrefix(args[i], "-"):
			return args[i]
		}
	}
	return ""
}

// added returns the lines that a diff adds. A line starting with +++ names the file only in the
// header, before the first @@, and an index line there names the blob.
func added(diff []byte) []addedLine {
	var out []addedLine
	var file, blob string
	header, n := false, 0
	for line := range bytes.Lines(diff) {
		line = bytes.TrimSuffix(line, []byte("\n"))
		s := string(line)
		switch {
		case strings.HasPrefix(s, "diff --git "):
			header = true
		case header && strings.HasPrefix(s, "index "):
			_, blob, _ = strings.Cut(strings.Fields(s)[1], "..")
		case header && strings.HasPrefix(s, "+++ "):
			file = strings.TrimSuffix(s[4:], "\t")
		case strings.HasPrefix(s, "@@ "):
			header = false
			if fields := strings.Fields(s); len(fields) > 2 {
				start, _, _ := strings.Cut(strings.TrimPrefix(fields[2], "+"), ",")
				n, _ = strconv.Atoi(start)
			}
		case header:
		case strings.HasPrefix(s, "+"):
			out = append(out, addedLine{file: file, blob: blob, n: n, text: line[1:]})
			n++
		case strings.HasPrefix(s, " "):
			n++
		}
	}
	return out
}

// hitLines returns the added lines that hold a word.
func (c checker) hitLines(lines []addedLine) []addedLine {
	var hits []addedLine
	for _, l := range lines {
		if holds(c.words, fold(l.text)) {
			hits = append(hits, l)
		}
	}
	return hits
}

// names returns the NUL-separated names of out a line each. git quotes a name holding a tab, a
// newline, a quote or a backslash, even with core.quotePath=false, but not under -z.
func names(out []byte) []byte {
	return bytes.TrimSuffix(bytes.ReplaceAll(out, []byte{0}, []byte("\n")), []byte("\n"))
}

// staged prints the staged lines and the names of staged files that hold a word. The file names
// print whole, as the committer renames a file by its name, and git status prints it too.
func (c checker) staged() (int, error) {
	diff, err := c.git(append(diffOptions, "--cached")...)
	if err != nil {
		return 0, err
	}
	nameList, err := c.git("diff", "--cached", "--name-only", "--diff-filter=d", "-z")
	if err != nil {
		return 0, err
	}
	hits := c.hitLines(added(diff))
	if len(hits) > 0 {
		_, _ = fmt.Fprintln(c.out, "words: a word of the local list is in these added lines:")
		for _, l := range hits {
			_, _ = fmt.Fprintf(c.out, "    %s:%d\n", l.file, l.n)
		}
	}
	all := strings.Split(string(names(nameList)), "\n")
	nums := lines(c.words, names(nameList))
	if len(nums) > 0 {
		_, _ = fmt.Fprintln(c.out, "words: a word of the local list is in these file names:")
		for _, n := range nums {
			_, _ = fmt.Fprintf(c.out, "    %s\n", all[n-1])
		}
	}
	return len(hits) + len(nums), nil
}

// message prints the lines of a commit message that hold a word. From a message written in the
// editor, git strips its comments, the lines starting with #, and the diff below the scissors
// line. Those become blank lines here, so that the numbers stay the message's. A message given
// with -m or -F keeps every line: git runs the hooks with GIT_EDITOR=: then (githooks(5)).
func (c checker) message(file string, given bool) (int, error) {
	text, err := os.ReadFile(file) //nolint:gosec // git names the message's file
	if err != nil {
		return 0, err
	}
	if !given {
		kept := bytes.Split(text, []byte("\n"))
		for i, line := range kept {
			if scissors.Match(line) {
				kept = kept[:i]
				break
			}
			if bytes.HasPrefix(line, []byte("#")) {
				kept[i] = nil
			}
		}
		text = bytes.Join(kept, []byte("\n"))
	}
	nums := lines(c.words, text)
	if len(nums) > 0 {
		_, _ = fmt.Fprintln(c.out, "words: a word of the local list is in these lines of the message:")
		for _, n := range nums {
			_, _ = fmt.Fprintf(c.out, "    line %d\n", n)
		}
	}
	return len(nums), nil
}
