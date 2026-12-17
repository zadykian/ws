package devtools_test

import (
	"testing"

	"github.com/zadykian/ws/internal/fresh"
	"github.com/zadykian/ws/macos/roles/devtools"
)

// mise's tools come from which, and the rest sit below the home.
func TestServersNameMisesToolsAndTheHomes(t *testing.T) {
	t.Parallel()
	got := devtools.Servers("/Users/v", func(name string) string { return "/m/" + name })
	want := fresh.Servers{
		Roslyn:     "/Users/v/.dotnet/tools/roslyn-language-server",
		Docker:     "/m/docker-language-server",
		Dockerfile: "/Users/v/.local/lib/language-servers/node_modules/.bin/docker-langserver",
		Gopls:      "/m/gopls",
		HTML:       "/Users/v/.local/lib/language-servers/node_modules/.bin/vscode-html-language-server",
		Postgres:   "/m/postgres-language-server",
	}
	if got != want {
		t.Errorf("servers %+v, want %+v", got, want)
	}
}
