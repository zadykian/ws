package claude

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
)

// SessionsDir holds a fork's record of each directory's conversation. It stays outside the volume
// that the guest and its forks share, so each fork has its own.
const SessionsDir = "/var/lib/ws/claude-sessions"

// hookInputMax caps what the hook reads: claude's input is a few hundred bytes.
const hookInputMax = 64 << 10

// sessionID is the form of a conversation's id, a UUID, which becomes a file name below claude's
// projects.
var sessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Entry is the record of one directory in one fork: the conversation that its claude holds.
type Entry struct {
	Fork string `json:"fork"`
	Dir  string `json:"dir"`
	ID   string `json:"id"`
}

// recordPath is the file of dir's record: a hash of the directory names it, so that two sessions
// that start together write two files.
func recordPath(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return SessionsDir + "/" + hex.EncodeToString(sum[:8]) + ".json"
}

// Record reads a SessionStart hook's input and, in a fork, records the conversation's id for the
// directory claude started in, project, else the input's cwd. A source that starts a new
// conversation, as a clear, moves the record. It writes nothing where the fork's mark is missing,
// and refuses an input of another form.
func Record(m effect.Machine, in io.Reader, project string) error {
	raw, err := io.ReadAll(io.LimitReader(in, hookInputMax+1))
	if err != nil {
		return err
	}
	if len(raw) > hookInputMax {
		return fmt.Errorf("the hook's input is over %d bytes", hookInputMax)
	}
	var input struct {
		ID  string `json:"session_id"`
		Dir string `json:"cwd"`
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return fmt.Errorf("the hook's input is no JSON object: %w", err)
	}
	if !sessionID.MatchString(input.ID) {
		return errors.New("the hook's session_id is no UUID")
	}
	// The cwd follows a cd, while `claude session` looks up the folder that claude started in.
	if project != "" {
		input.Dir = project
	}
	if !filepath.IsAbs(input.Dir) {
		return errors.New("the hook's directory is no absolute path")
	}
	fork, err := forkName(m)
	if err != nil || fork == "" {
		return err
	}
	dir := filepath.Clean(input.Dir)
	data, err := json.Marshal(Entry{Fork: fork, Dir: dir, ID: input.ID})
	if err != nil {
		return err
	}
	// A session that starts with this one may make the directory first.
	if err := m.Mkdir(SessionsDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return m.WriteAtomic(recordPath(dir), append(data, '\n'), effect.Attrs{UID: 0, GID: 0, Mode: 0o600})
}

// forkName returns the name in the fork's mark, and empty where the machine is no fork.
func forkName(m effect.Machine) (string, error) {
	mark, err := m.ReadFile(handles.ForkMark)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(mark)), err
}
