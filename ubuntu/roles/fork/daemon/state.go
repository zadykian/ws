package daemon

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/zadykian/ws/ubuntu/handles"
)

// The keys of an instance's config where the service keeps its state. A fork's truth is on its
// instance, so a restart or a reboot of the host loses none. A key has one writer. KeyID and
// KeyParent stand for keys of handles, which the incus role reads too, so the block names them all.
const (
	// KeyID is the id on the host, as a guest's (handles.IDKey).
	KeyID = handles.IDKey
	// KeyParent is the name of the instance that a fork was made from. A listed guest has none.
	KeyParent = handles.ParentKey
	// KeyLabel is the --label of a fork, unique among its parent's forks.
	KeyLabel = "user.ws.label"
	// KeySeq is the last number given to a child, which never goes back.
	KeySeq = "user.ws.seq"
	// KeyBorn is the time of the create, as RFC 3339.
	KeyBorn = "user.ws.born"
	// KeyDirs is a JSON list of the directories that a command started in, 64 at most.
	KeyDirs = "user.ws.dirs"
	// KeyInRepo is a JSON object of the recorded directories that the record found standing: true
	// where one sat in a repository. The guard reads a gone directory by it.
	KeyInRepo = "user.ws.inrepo"
	// KeyStarted and KeyStopped are the times of the last start and stop.
	KeyStarted = "user.ws.started"
	KeyStopped = "user.ws.stopped"
	// KeyGuard is a JSON object of the guard of a fork's removal.
	KeyGuard = "user.ws.guard"
)

// State is what the service reads of an instance's keys. A key that does not read leaves its field
// zero: only the service writes them.
type State struct {
	ID     int
	Parent string
	Label  string
	Dirs   []string
	InRepo map[string]bool
	Seq    int
	Born   time.Time
	// Started and Stopped are the last start and the last stop that the service made, and Guard
	// the answer that the stop kept, nil for none.
	Started, Stopped time.Time
	Guard            *Guard
}

// ParseState reads the keys of an instance's config.
func ParseState(config map[string]string) State {
	s := State{Parent: config[KeyParent], Label: config[KeyLabel]}
	if id, err := strconv.Atoi(config[KeyID]); err == nil && id > 0 {
		s.ID = id
	}
	if seq, err := strconv.Atoi(config[KeySeq]); err == nil && seq > 0 {
		s.Seq = seq
	}
	if born, err := time.Parse(time.RFC3339, config[KeyBorn]); err == nil {
		s.Born = born
	}
	s.Started, _ = time.Parse(time.RFC3339Nano, config[KeyStarted])
	s.Stopped, _ = time.Parse(time.RFC3339Nano, config[KeyStopped])
	if text := config[KeyGuard]; text != "" {
		var g Guard
		if json.Unmarshal([]byte(text), &g) == nil {
			s.Guard = &g
		}
	}
	if text := config[KeyDirs]; text != "" {
		if err := json.Unmarshal([]byte(text), &s.Dirs); err != nil {
			s.Dirs = nil
		}
	}
	if text := config[KeyInRepo]; text != "" {
		if err := json.Unmarshal([]byte(text), &s.InRepo); err != nil {
			s.InRepo = nil
		}
	}
	return s
}

// IsFork reports whether the instance is a fork: it keeps its parent. A listed guest does not.
func (s State) IsFork() bool { return s.Parent != "" }
