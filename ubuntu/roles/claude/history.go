package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
	"github.com/zadykian/ws/ubuntu/values"
)

// historyFile is claude's recall of the prompts typed, below the home. claude's own sweep trims it
// under its HIPAA configuration alone.
const historyFile = ".claude/history.jsonl"

// History drops the entries of claude's history older than Days, so that a token typed into a
// prompt goes with its transcript. It writes the file only where it drops a line.
type History struct {
	M       effect.Machine
	Account account.Account
	Days    int
	// Now returns the time. Nil means time.Now.
	Now func() time.Time
}

// HistoryParts drops root's history entries older than claudecfg.KeepDays, as claude its transcripts.
func HistoryParts(_ values.Values, a account.Account, m effect.Machine, _ effect.Units, _ effect.Out) []resource.Resource {
	return []resource.Resource{History{M: m, Account: a, Days: claudecfg.KeepDays}}
}

// Plan reads the file through the home's guard, and plans its write as a secret, by a rename, with
// the old lines gone. claude appends to it: a prompt typed between the read and the rename is lost
// from the recall alone, as its transcript keeps it.
func (h History) Plan(ctx context.Context) ([]resource.Change, error) {
	body, err := h.Account.ReadHome(h.M, historyFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	cutoff := now().Add(-time.Duration(h.Days) * 24 * time.Hour)
	var kept []byte
	dropped := false
	for _, line := range bytes.SplitAfter(body, []byte("\n")) {
		if at, ok := entryTime(line); ok && at.Before(cutoff) {
			dropped = true
			continue
		}
		kept = append(kept, line...)
	}
	if !dropped {
		return nil, nil
	}
	f := h.Account.File(h.M, historyFile, kept, 0o600)
	f.Secret = true
	return f.Plan(ctx)
}

// entryTime reads a whole line's timestamp: claude's milliseconds since the epoch, or an RFC 3339
// string. A line that it cannot read, or one that claude is still writing, has none.
func entryTime(line []byte) (time.Time, bool) {
	var e struct {
		Timestamp json.RawMessage `json:"timestamp"`
	}
	if !bytes.HasSuffix(line, []byte("\n")) || json.Unmarshal(line, &e) != nil || e.Timestamp == nil {
		return time.Time{}, false
	}
	var ms int64
	if json.Unmarshal(e.Timestamp, &ms) == nil {
		return time.UnixMilli(ms), true
	}
	var s string
	if json.Unmarshal(e.Timestamp, &s) != nil {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339, s)
	return at, err == nil
}
