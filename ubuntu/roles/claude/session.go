package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
)

// StartInput is where and how a person starts claude: the directory, the PATH and the user's home,
// and the arguments they give claude.
type StartInput struct {
	Dir, Path, Home string
	Args            []string
}

// Launch is the claude to run: its file, its arguments, the variables set beside ws's env, and a
// line for the person that the start earned.
type Launch struct {
	Bin       string
	Args, Env []string
	Note      string
}

// resumeFlags are the arguments that choose a conversation, so that the person's choice stands.
var resumeFlags = []string{"--resume", "-r", "--continue", "-c", "--session-id"}

// Start decides how claude starts in a directory. In a fork whose own record holds the directory's
// conversation, with its transcript there, claude resumes that one: `--continue` would take the
// newest of the whole tree. A fork's claude starts no Rex server. A listed guest runs claude plain.
func Start(m effect.Machine, in StartInput) (Launch, error) {
	l := Launch{Bin: findClaude(m, in.Path, in.Home), Args: in.Args}
	fork, err := forkName(m)
	if err != nil || fork == "" {
		return l, err
	}
	l.Env = []string{"REX_AUTOSTART=0"}
	dir := filepath.Clean(in.Dir)
	id := recorded(m, fork, dir)
	if id == "" || chooses(in.Args) {
		return l, nil
	}
	found, err := hasTranscript(m, in.Home, id)
	if err != nil {
		return l, err
	}
	if !found {
		l.Note = fmt.Sprintf("claude session: the transcript of %s in %s is gone: starting a new conversation", id, dir)
		return l, nil
	}
	l.Args = append([]string{"--resume", id}, in.Args...)
	return l, nil
}

// findClaude returns the first claude that PATH holds, else the one that claude's installer makes.
func findClaude(m effect.Machine, path, home string) string {
	for _, d := range filepath.SplitList(path) {
		if d == "" {
			continue
		}
		bin := filepath.Join(d, "claude")
		if info, err := m.Stat(bin); err == nil && info.Mode.IsRegular() && info.Mode&0o111 != 0 {
			return bin
		}
	}
	return home + "/.local/bin/claude"
}

// recorded returns the id that this fork's record holds for dir. It returns empty where there is no
// record or the record names another fork, as a fork of a fork starts with its parent's.
func recorded(m effect.Machine, fork, dir string) string {
	data, err := m.ReadFile(recordPath(dir))
	if err != nil {
		return ""
	}
	var e Entry
	if json.Unmarshal(data, &e) != nil || e.Fork != fork || e.Dir != dir || !sessionID.MatchString(e.ID) {
		return ""
	}
	return e.ID
}

// chooses tells whether the person's arguments pick a conversation, in the form of a flag or its =.
func chooses(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		name, _, _ := strings.Cut(a, "=")
		return slices.Contains(resumeFlags, name)
	})
}

// hasTranscript tells whether any project of claude holds the conversation's file. A project's
// name is its directory's path cut and hashed past 200 characters, so each one is looked in.
func hasTranscript(m effect.Machine, home, id string) (bool, error) {
	root := home + "/.claude/projects"
	projects, err := m.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, p := range projects {
		if info, err := m.Stat(root + "/" + p + "/" + id + ".jsonl"); err == nil && info.Mode.IsRegular() {
			return true, nil
		}
	}
	return false, nil
}
