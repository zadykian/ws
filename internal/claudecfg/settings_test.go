package claudecfg

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const settingsPath = "/home/u/.claude/settings.json"

var setFiles = fstest.MapFS{
	"files/settings/permissions/readonly.json": {Data: []byte(`{"permissions":{"allow":["Read"],"deny":["Edit"]}}`)},
}

func newSettings(set string) (*effecttest.Machine, UserSettings) {
	m := effecttest.NewMachine()
	cmd := WriteCommand(settingsPath, 0)
	m.Starts[strings.Join(cmd[:len(cmd)-1], " ")+" "] = effecttest.Result{}
	return m, UserSettings{File: File{M: m, Home: "/home/u", Pass: m.PassInput}, Files: setFiles, Permissions: set}
}

// The plan writes nothing, the run writes the file as its owner, and a second plan finds nothing due.
func TestUserSettingsCreatesTheFile(t *testing.T) {
	t.Parallel()
	m, s := newSettings("readonly")
	got, err := s.Plan(context.Background())
	if err != nil || len(got) != 1 || got[0].String() != "create "+settingsPath+" with: permissions.allow, permissions.deny" {
		t.Fatalf("plan: %v %v", got, err)
	}
	if len(m.Inputs) != 0 || strings.Contains(strings.Join(m.Calls, "\n"), "run ") {
		t.Fatalf("the plan ran %q", m.Calls)
	}
	if err := got[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(m.Inputs) != 1 {
		t.Fatalf("written %d times", len(m.Inputs))
	}
	m.Files[settingsPath] = []byte(m.Inputs[0])
	if got, err := s.Plan(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("second plan: %v %v", got, err)
	}
}

// A rule of the user's stays, and so do the keys of others, such as a hook. The report names keys
// alone.
func TestUserSettingsKeepsWhatIsThere(t *testing.T) {
	t.Parallel()
	m, s := newSettings("readonly")
	m.Files[settingsPath] = []byte(`{"theme":"light","hooks":{"SessionStart":[{"hooks":[]}]},"permissions":{"allow":["Bash(ls:*)"]}}`)
	got, err := s.Plan(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("plan: %v %v", got, err)
	}
	if text := got[0].String(); text != "add to "+settingsPath+" what it lacks: permissions.allow, permissions.deny" {
		t.Errorf("report %q", text)
	}
	if err := got[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	written := m.Inputs[0]
	for _, kept := range []string{`"theme": "light"`, `"SessionStart"`, `"Bash(ls:*)"`, `"Read"`, `"Edit"`} {
		if !strings.Contains(written, kept) {
			t.Errorf("%s left out of\n%s", kept, written)
		}
	}
}

func TestUserSettingsRefusesASetItLacks(t *testing.T) {
	t.Parallel()
	for _, set := range []string{"wide", "../choices", ""} {
		_, s := newSettings(set)
		if _, err := s.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "no permission set") {
			t.Errorf("%q: %v", set, err)
		}
	}
}

// A write through a link to no file would make the file it names, so the plan refuses it.
func TestUserSettingsRefusesADanglingLink(t *testing.T) {
	t.Parallel()
	m, s := newSettings("readonly")
	m.Links[settingsPath] = "/nowhere"
	if _, err := s.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "a file that does not exist") {
		t.Errorf("a link to no file: %v", err)
	}
}

func TestUserSettingsRefusesAFileOfAnotherShape(t *testing.T) {
	t.Parallel()
	m, s := newSettings("readonly")
	m.Files[settingsPath] = []byte(`{"permissions":{"allow":"Read"}}`)
	if _, err := s.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), settingsPath+" permissions.allow") {
		t.Fatalf("%v", err)
	}
}

// A side's keys go in after the set, an entry beside the file's own, and a second plan finds none due.
func TestUserSettingsAddsItsKeys(t *testing.T) {
	t.Parallel()
	m, s := newSettings("readonly")
	s.Keys = []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"ours"}]}]}}`)
	m.Files[settingsPath] = []byte(`{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"theirs"}]}]}}`)
	got, err := s.Plan(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("plan: %v %v", got, err)
	}
	if text := got[0].String(); !strings.Contains(text, "hooks.SessionStart") {
		t.Errorf("report %q", text)
	}
	if err := got[0].Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	written := m.Inputs[0]
	if !strings.Contains(written, `"theirs"`) || strings.Index(written, `"ours"`) < strings.Index(written, `"theirs"`) {
		t.Errorf("their group first, ours after:\n%s", written)
	}
	m.Files[settingsPath] = []byte(written)
	if got, err := s.Plan(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("second plan: %v %v", got, err)
	}
}

// The plan names a marketplace that the file lacks, and adds it in claude's form. One whose name the
// file holds keeps its source, unmixed, and a second plan finds none due.
func TestUserSettingsAddsTheMarketplacesItLacks(t *testing.T) {
	t.Parallel()
	m, s := newSettings("readonly")
	s.Marketplaces = map[string]Source{
		"held": {Source: "git", URL: "https://git.example.test/new.git", Ref: "v2"},
		"new":  {Source: "git", URL: "https://git.example.test/p.git"},
	}
	m.Files[settingsPath] = []byte(`{"permissions":{"allow":["Read"],"deny":["Edit"]},
		"extraKnownMarketplaces":{"held":{"source":{"source":"github","repo":"o/old"}}}}`)
	got, err := s.Plan(t.Context())
	if err != nil || len(got) != 1 || got[0].String() != "add to "+settingsPath+
		" what it lacks: extraKnownMarketplaces.new.source.source, extraKnownMarketplaces.new.source.url" {
		t.Fatalf("plan: %v %v; want the new marketplace alone", got, err)
	}
	if err := got[0].Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	var written struct {
		Marketplaces map[string]map[string]map[string]string `json:"extraKnownMarketplaces"`
	}
	if err := json.Unmarshal([]byte(m.Inputs[0]), &written); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]map[string]string{
		"held": {"source": {"source": "github", "repo": "o/old"}},
		"new":  {"source": {"source": "git", "url": "https://git.example.test/p.git"}},
	}
	if !reflect.DeepEqual(written.Marketplaces, want) {
		t.Errorf("marketplaces = %v, want %v", written.Marketplaces, want)
	}
	m.Files[settingsPath] = []byte(m.Inputs[0])
	if got, err := s.Plan(t.Context()); err != nil || len(got) != 0 {
		t.Fatalf("second plan: %v %v", got, err)
	}
}

func TestUserSettingsRefusesMarketplacesOfAnotherShape(t *testing.T) {
	t.Parallel()
	m, s := newSettings("readonly")
	s.Marketplaces = map[string]Source{"new": {Source: "github", Repo: "o/r"}}
	m.Files[settingsPath] = []byte(`{"extraKnownMarketplaces":["new"]}`)
	if _, err := s.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), settingsPath+" extraKnownMarketplaces is not") {
		t.Errorf("plan: %v; want the file and the key named", err)
	}
}

// Keys that are no JSON object fail the plan.
func TestUserSettingsRefusesBadKeys(t *testing.T) {
	t.Parallel()
	_, s := newSettings("readonly")
	s.Keys = []byte(`[1]`)
	if _, err := s.Plan(context.Background()); err == nil {
		t.Error("an array of keys was taken")
	}
}
