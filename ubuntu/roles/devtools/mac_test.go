package devtools_test

import (
	"os"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// macConfig is the Mac's devtools file, which installs the guest's language servers for Fresh.
const macConfig = "../../../macos/roles/devtools/mise.macos.toml"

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
