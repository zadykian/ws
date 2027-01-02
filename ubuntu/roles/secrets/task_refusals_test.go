package secrets_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// fetched runs the task once, so that the clone exists, and clears mise's log of that run.
func (f *fixture) fetched() {
	if code, out := f.run(); code != 0 {
		f.t.Fatalf("the first run exits %d:\n%s", code, out)
	}
	if err := os.Remove(filepath.Join(f.logs, "mise")); err != nil {
		f.t.Fatal(err)
	}
}

// fnox loads every fnox file of the clone, an ignored one too, so the task runs on origin's main
// alone. Each refusal names the clone, and a run after its removal clones it again.
func TestTaskRefusesAChangeOfTheClones(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		want   string
		change func(f *fixture)
	}{
		{"a tracked change", "holds changes of its own", func(f *fixture) { f.write("fnox.toml", "root = false\n") }},
		{"an untracked file", "holds changes of its own", func(f *fixture) { f.write("fnox.other.toml", "") }},
		{"an ignored fnox.local.toml", "holds changes of its own", func(f *fixture) {
			f.write(".git/info/exclude", "fnox.local.toml\n")
			f.write("fnox.local.toml", "[secrets]\n")
		}},
		{"a commit of its own", "holds a commit of its own", func(f *fixture) {
			f.git(f.clone(), "commit", "-q", "--allow-empty", "-m", "local")
		}},
		{"a detached HEAD", "is not on main", func(f *fixture) { f.git(f.clone(), "checkout", "-q", "--detach") }},
		{"another branch", "is not on main", func(f *fixture) { f.git(f.clone(), "checkout", "-q", "-b", "other") }},
		{"no clone", "is not a clone", func(f *fixture) {
			if err := os.RemoveAll(filepath.Join(f.clone(), ".git")); err != nil {
				f.t.Fatal(err)
			}
		}},
		{"a link", "is not a clone", func(f *fixture) {
			other := filepath.Join(f.root, "other")
			if err := os.Rename(f.clone(), other); err != nil {
				f.t.Fatal(err)
			}
			if err := os.Symlink(other, f.clone()); err != nil {
				f.t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.fetched()
			c.change(f)
			code, out := f.run()
			f.refused(code, out, f.clone()+" "+c.want+": remove it")
			if err := os.RemoveAll(f.clone()); err != nil {
				t.Fatal(err)
			}
			if code, out := f.run(); code != 0 {
				t.Fatalf("a run after the clone's removal exits %d:\n%s", code, out)
			}
			f.cloned()
		})
	}
}

// A fetch without + refuses a main that origin rewrote, so a forced push reaches no server. The
// task tells it by git's words, which git translates under a host's locale.
func TestTaskRefusesARewrittenOrigin(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		change func(f *fixture)
	}{
		{"under no locale", func(*fixture) {}},
		{"under a locale that git translates", (*fixture).german},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.fetched()
			f.git(f.seed, "checkout", "-q", "--orphan", "other")
			f.git(f.seed, "commit", "-q", "-m", "other")
			f.git(f.seed, "push", "-q", "-f", "origin", "other:main")
			c.change(f)
			code, out := f.run()
			f.refused(code, out, "has a main that origin")
		})
	}
}

// german gives the task a German locale and git's one message in it, both of the test's own, so that
// the machine needs no language pack. The locale is libc's C.utf8 under another name.
func (f *fixture) german() {
	const text, translated = "non-fast-forward", "kein Vorspulen"
	dir := filepath.Join(f.root, "locale")
	messages := filepath.Join(dir, "de/LC_MESSAGES")
	if err := os.MkdirAll(messages, 0o700); err != nil {
		f.t.Fatal(err)
	}
	locale := filepath.Join(dir, "de_DE.utf8")
	if err := os.Symlink("/usr/lib/locale/C.utf8", locale); err != nil {
		f.t.Fatal(err)
	}
	if _, err := os.Stat(locale); err != nil {
		f.t.Fatal(err)
	}
	// gettext's binary catalogue: its magic number, its version, the count of messages, the offsets
	// of both tables, no hash table, then the length and the offset of each text.
	var b []byte
	for _, n := range []uint32{0x950412de, 0, 1, 28, 36, 0, 44, uint32(len(text)), 44,
		uint32(len(translated)), 44 + uint32(len(text)) + 1} {
		b = binary.LittleEndian.AppendUint32(b, n)
	}
	b = append(b, text+"\x00"+translated+"\x00"...)
	if err := os.WriteFile(filepath.Join(messages, "git.mo"), b, 0o600); err != nil {
		f.t.Fatal(err)
	}
	f.env["LC_ALL"], f.env["LOCPATH"], f.env["GIT_TEXTDOMAINDIR"] = "de_DE.UTF-8", dir, dir
}

func TestTaskRefusesAnotherOrigin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.fetched()
	f.git(f.clone(), "remote", "set-url", "origin", filepath.Join(f.root, "elsewhere.git"))
	code, out := f.run()
	f.refused(code, out, "another repository")
}

// A file that ws refuses reaches no fnox, and neither does an empty list.
func TestTaskRefusesTheFileThatWsRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, env, value, want string }{
		{"a refusal", "FAKE_CHECK", "1", "are refused, as ws says above"},
		{"no line", "FAKE_NAMES", "", "ws names no input"},
		{"no name", "FAKE_NAMES", "\\n", "ws names no input"},
		{"missing names alone", "FAKE_NAMES", "\\nWS_C\\n", "ws names no input"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.env[c.env] = c.value
			code, out := f.run()
			f.refused(code, out, c.want)
			if fnox, creds := f.log("fnox"), f.log("systemd-creds"); fnox != "" || creds != "" {
				t.Errorf("fnox ran %q and systemd-creds %q after the refusal, want neither", fnox, creds)
			}
		})
	}
}

func (f *fixture) write(name, text string) {
	if err := os.WriteFile(filepath.Join(f.clone(), name), []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
}
