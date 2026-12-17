package claude

import (
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/handles"
)

const transcript = "/root/.claude/projects/-root-p/" + idOne + ".jsonl"

// inFork is a fork ci-3 whose record holds idOne for /root/p and whose transcript is there.
func inFork() *effecttest.Machine {
	m := forkMachine()
	m.Dirs["/root/.claude/projects"] = 0o700
	m.Dirs["/root/.claude/projects/-root-p"] = 0o700
	m.Files[transcript] = []byte("{}\n")
	m.Files[SessionsDir+"/"+pHash+".json"] = []byte(`{"fork":"ci-3","dir":"/root/p","id":"` + idOne + `"}` + "\n")
	return m
}

func start(t *testing.T, m *effecttest.Machine, args ...string) Launch {
	l, err := Start(m, StartInput{Dir: "/root/p", Path: "/usr/bin", Home: "/root", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// The fork's own conversation resumes before the person's arguments, with Rex's server off.
func TestSessionResumesTheForksRecord(t *testing.T) {
	t.Parallel()
	l := start(t, inFork(), "-x")
	if want := []string{"--resume", idOne, "-x"}; !slices.Equal(l.Args, want) {
		t.Errorf("args %q, want %q", l.Args, want)
	}
	if !slices.Equal(l.Env, []string{"REX_AUTOSTART=0"}) || l.Note != "" || l.Bin != "/root/.local/bin/claude" {
		t.Errorf("env %q, note %q, bin %q", l.Env, l.Note, l.Bin)
	}
}

func TestSessionStartsAnewWithoutARecord(t *testing.T) {
	t.Parallel()
	m := inFork()
	delete(m.Files, SessionsDir+"/"+pHash+".json")
	if l := start(t, m, "-x"); !slices.Equal(l.Args, []string{"-x"}) || l.Note != "" || len(l.Env) != 1 {
		t.Errorf("launch %+v", l)
	}
}

// A fork of a fork starts with its parent's record, which names the parent: that is none.
func TestSessionIgnoresAnotherForksRecord(t *testing.T) {
	t.Parallel()
	m := inFork()
	m.Files[handles.ForkMark] = []byte("ci-3-1\n")
	if l := start(t, m); len(l.Args) != 0 || l.Note != "" {
		t.Errorf("launch %+v", l)
	}
	m = inFork()
	m.Files[SessionsDir+"/"+pHash+".json"] = []byte(`{"fork":"ci-3","dir":"/root/q","id":"` + idOne + `"}`)
	if l := start(t, m); len(l.Args) != 0 {
		t.Errorf("another directory's record resumed: %+v", l)
	}
}

// claude's resume of an id that no project holds reports an error, so ws checks the transcript first.
func TestSessionStartsAnewWhereTheTranscriptIsGone(t *testing.T) {
	t.Parallel()
	m := inFork()
	delete(m.Files, transcript)
	l := start(t, m, "-x")
	if !slices.Equal(l.Args, []string{"-x"}) || !strings.Contains(l.Note, idOne) || !strings.Contains(l.Note, "gone") {
		t.Errorf("launch %+v", l)
	}
}

// Another project of claude may hold the transcript, as a directory's name is cut past 200 characters.
func TestSessionFindsTheTranscriptInAnyProject(t *testing.T) {
	t.Parallel()
	m := inFork()
	delete(m.Files, transcript)
	m.Dirs["/root/.claude/projects/-root-other"] = 0o700
	m.Files["/root/.claude/projects/-root-other/"+idOne+".jsonl"] = []byte("{}\n")
	if l := start(t, m); len(l.Args) != 2 {
		t.Errorf("launch %+v", l)
	}
}

// The person's own choice of a conversation stands, in each form of its flag.
func TestSessionLeavesTheResumeToTheCaller(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--resume", "x"}, {"-r", "x"}, {"--continue"}, {"-c"}, {"--session-id", idTwo}, {"--resume=x"}, {"--session-id=" + idTwo}} {
		if l := start(t, inFork(), args...); !slices.Equal(l.Args, args) || len(l.Env) != 1 {
			t.Errorf("%q: launch %+v", args, l)
		}
	}
	// -p is no choice of a conversation: it resumes the record, as the maintainer decided.
	if l := start(t, inFork(), "-p", "hi"); !slices.Equal(l.Args, []string{"--resume", idOne, "-p", "hi"}) {
		t.Errorf("-p: launch %+v", l)
	}
}

// A listed guest has no mark: claude runs plain, its env untouched, and nothing is read of a record.
func TestSessionOnAListedGuestRunsPlainClaude(t *testing.T) {
	t.Parallel()
	m := inFork()
	delete(m.Files, handles.ForkMark)
	l := start(t, m, "-x")
	if !slices.Equal(l.Args, []string{"-x"}) || l.Env != nil || l.Note != "" {
		t.Errorf("launch %+v", l)
	}
	for _, c := range m.Calls {
		if strings.Contains(c, SessionsDir) {
			t.Errorf("read %q", c)
		}
	}
}

// PATH's first claude runs, a regular file that can run, else the installer's.
func TestSessionFindsClaude(t *testing.T) {
	t.Parallel()
	m := inFork()
	m.Files["/opt/a/claude"] = nil
	m.Files["/opt/b/claude"] = nil
	m.Modes["/opt/b/claude"] = 0o755
	l, err := Start(m, StartInput{Dir: "/root/p", Path: "/opt/a::/opt/b:/usr/bin", Home: "/root"})
	if err != nil || l.Bin != "/opt/b/claude" {
		t.Errorf("bin %q: %v", l.Bin, err)
	}
	if l, _ = Start(m, StartInput{Dir: "/root/p", Path: "/opt/a", Home: "/home/u"}); l.Bin != "/home/u/.local/bin/claude" {
		t.Errorf("bin %q", l.Bin)
	}
}
