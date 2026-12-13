package devtools_test

import (
	"os"
	"slices"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// macConfig is the Mac's devtools file, which installs the guest's language servers for Fresh, and
// macDotnet the units of its dotnet role, which install roslyn-language-server.
const (
	macConfig = "../../../macos/roles/devtools/mise.macos.toml"
	macDotnet = "../../../macos/roles/dotnet/units.toml.tmpl"
)

// The Mac runs each of a guest's language servers at the guest's version, so that one config of
// Fresh's meets one server on both sides. A bump of one side alone fails here.
func TestTheMacsServersAreTheGuestsVersions(t *testing.T) {
	text, err := os.ReadFile(macConfig)
	if err != nil {
		t.Fatal(err)
	}
	var mac miseConfig
	if err := toml.Unmarshal(text, &mac); err != nil {
		t.Fatalf("%s: %v", macConfig, err)
	}
	guest := readConfig(t)
	for _, tool := range []string{
		"go:golang.org/x/tools/gopls",
		"github:supabase-community/postgres-language-server",
		"github:docker/docker-language-server",
	} {
		if got, want := mac.version(t, tool), guest.version(t, tool); got != want {
			t.Errorf("the Mac pins %s at %s, a guest at %s", tool, got, want)
		}
	}
}

// roslyn-language-server is a .NET tool, which each side's run installs by its version, and its
// check reads that version's directory of the store.
func TestTheMacsRoslynIsTheGuestsVersion(t *testing.T) {
	text, err := os.ReadFile(macDotnet)
	if err != nil {
		t.Fatal(err)
	}
	var u struct {
		State map[string]struct {
			Run run `toml:"run"`
		} `toml:"state"`
	}
	if err := toml.Unmarshal(text, &u); err != nil {
		t.Fatalf("%s: %v", macDotnet, err)
	}
	mac, guest := u.State["dotnet-roslyn"].Run, readRuns(t)["devtools-roslyn"]
	version := func(r run) string {
		i := slices.Index(r.Command, "--version")
		if i < 0 || i+1 == len(r.Command) || len(r.Check) == 0 {
			t.Fatalf("command %q, check %q name no version", r.Command, r.Check)
		}
		if r.Check[len(r.Check)-1] != r.Command[i+1] {
			t.Errorf("command %q, check %q name two versions", r.Command, r.Check)
		}
		return r.Command[i+1]
	}
	if got, want := version(mac), version(guest); got != want {
		t.Errorf("the Mac installs roslyn-language-server %s, a guest %s", got, want)
	}
}
