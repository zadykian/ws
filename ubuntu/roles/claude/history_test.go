package claude

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/account"
	"github.com/zadykian/ws/internal/claudecfg"
)

const historyPath = "/root/.claude/history.jsonl"

var (
	rootAccount = account.Account{User: account.User{Name: "root", Home: "/root"}}
	historyNow  = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
)

// entry is a line of claude's history, typed at the time given.
func entry(prompt string, at time.Time) string {
	return fmt.Sprintf(`{"display":%q,"pastedContents":{},"timestamp":%d,"project":"/root"}`+"\n", prompt, at.UnixMilli())
}

func historyMachine(body string) (*effecttest.Machine, History) {
	m := effecttest.NewMachine()
	m.Dirs["/root"], m.Dirs["/root/.claude"] = 0o700, 0o700
	if body != "" {
		m.Files[historyPath] = []byte(body)
	}
	return m, History{M: m, Account: rootAccount, Days: claudecfg.KeepDays, Now: func() time.Time { return historyNow }}
}

func applyAll(t *testing.T, r resource.Resource) []resource.Change {
	changes, err := r.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if err := c.Apply(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	return changes
}

// A line older than claudecfg.KeepDays goes, a newer one stays, and the next run has nothing to drop. The
// plan shows no prompt, as one may hold a token.
func TestHistoryDropsTheEntriesOlderThanItsDays(t *testing.T) {
	t.Parallel()
	day := 24 * time.Hour
	old := entry("old", historyNow.Add(-(claudecfg.KeepDays+1)*day))
	edge := entry("edge", historyNow.Add(-claudecfg.KeepDays*day+time.Minute))
	recent := entry("recent", historyNow.Add(-time.Hour))
	m, h := historyMachine(old + edge + recent)
	changes := applyAll(t, h)
	if len(changes) != 1 || strings.Contains(changes[0].String(), "old") || strings.Contains(changes[0].String(), "recent") {
		t.Fatalf("changes = %v, want one write that shows no prompt", changes)
	}
	if got := string(m.Files[historyPath]); got != edge+recent {
		t.Errorf("history = %q, want the two newer lines", got)
	}
	if m.Modes[historyPath] != 0o600 {
		t.Errorf("mode = %o, want 600", m.Modes[historyPath])
	}
	if changes := applyAll(t, h); len(changes) != 0 {
		t.Errorf("second run: %v", changes)
	}
}

// A file with nothing old is not written, and a missing one is not made. A line whose time the
// command cannot read stays, as does a last line that claude is still writing.
func TestHistoryWritesOnlyWhereItDropsALine(t *testing.T) {
	t.Parallel()
	recent := entry("recent", historyNow.Add(-time.Hour))
	for name, body := range map[string]string{
		"recent":     recent,
		"unreadable": "not json\n" + `{"timestamp":"soon"}` + "\n" + `{"display":"no time"}` + "\n",
		"missing":    "",
	} {
		m, h := historyMachine(body)
		if changes := applyAll(t, h); len(changes) != 0 {
			t.Errorf("%s: changes = %v", name, changes)
		}
		if got := string(m.Files[historyPath]); got != body {
			t.Errorf("%s: history = %q", name, got)
		}
	}
	partial := `{"display":"half`
	m, h := historyMachine(entry("old", historyNow.Add(-(claudecfg.KeepDays+1)*24*time.Hour)) + partial)
	applyAll(t, h)
	if got := string(m.Files[historyPath]); got != partial {
		t.Errorf("history = %q, want the line being written", got)
	}
}

// claude's timestamp is milliseconds since the epoch; an RFC 3339 string counts too.
func TestHistoryReadsATimestampStringToo(t *testing.T) {
	t.Parallel()
	old := fmt.Sprintf(`{"timestamp":%q}`+"\n", historyNow.Add(-(claudecfg.KeepDays+1)*24*time.Hour).Format(time.RFC3339))
	m, h := historyMachine(old)
	applyAll(t, h)
	if got := string(m.Files[historyPath]); got != "" {
		t.Errorf("history = %q, want it empty", got)
	}
}

// The file is root's home's: a link on the way fails the plan.
func TestHistoryRefusesALink(t *testing.T) {
	t.Parallel()
	m, h := historyMachine("")
	delete(m.Dirs, "/root/.claude")
	m.Links["/root/.claude"] = "/etc"
	if _, err := h.Plan(context.Background()); err == nil {
		t.Error("the plan read through a link")
	}
}
