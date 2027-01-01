package cli

import (
	"io/fs"
	"path"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/macos/values"
)

func TestServersAddReplacesTheUsersFileWhole(t *testing.T) {
	t.Parallel()
	p, m := serverAddFixture(t)
	p = withEnv(p, map[string]string{"HOME": "/h", "WS_SERVERS": "/h/servers"})
	const file = "/h/servers/lab/values.yml"
	m.Files[file] = []byte(slotted("5"))
	m.Dirs["/h/servers"], m.Dirs["/h/servers/lab"] = 0o755, 0o755
	m.Results["mkdir -p /h/servers/lab"] = effecttest.Result{}
	status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--rewrite", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	if status != 0 {
		t.Fatalf("status %d, stderr %q", status, stderr)
	}
	want := values.Text("WS_SLOT", "5", "WS_PUBLIC_ADDRESS", "203.0.113.7", "WS_PUBLIC_SSH_PORT", "22022")
	if got := string(m.Files[file]); got != want {
		t.Errorf("the Mac's file = %q, want %q", got, want)
	}
	// Through a pending file, as ws's own user's: a failed write keeps the server's slot.
	if !slices.Contains(m.Calls, "atomic "+file+" 644") || m.Owners[file] != [2]int{-1, -1} {
		t.Errorf("the Mac's file was written in place, or as another's: %q, owner %v", m.Calls, m.Owners[file])
	}
}

// fullDisk fails each atomic write as a real one does, by the name of its pending file.
type fullDisk struct{ *effecttest.Machine }

func (fullDisk) WriteAtomic(file string, _ []byte, _ effect.Attrs) error {
	return &fs.PathError{Op: "write", Path: path.Join(path.Dir(file), ".values.yml1"), Err: syscall.ENOSPC}
}

func TestServersAddNamesTheFileThatItCannotWrite(t *testing.T) {
	t.Parallel()
	p, m := serverAddFixture(t)
	p = withEnv(p, map[string]string{"HOME": "/h", "WS_SERVERS": "/h/servers"})
	p.Machine = fullDisk{m}
	m.Dirs["/h/servers"] = 0o755
	m.Results["mkdir -p /h/servers/lab"] = effecttest.Result{}
	status, _, stderr := runWs(p, "macos", "servers", "add", "lab", "--target", "metal", "--volume", "/Volumes/CIDATA", "--address", "203.0.113.7", "--port", "22022")
	if want := "cannot write /h/servers/lab/values.yml: "; status != 1 || !strings.Contains(stderr, want) {
		t.Errorf("status %d, stderr %q, want 1 and %q", status, stderr, want)
	}
}
