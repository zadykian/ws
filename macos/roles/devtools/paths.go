// Package devtools names the Mac's language servers' paths, which Fresh's config holds. The role
// itself is mise config and units, which set the servers up at these paths.
package devtools

import "github.com/zadykian/ws/internal/fresh"

// Servers returns, for the home, the command of each language server that Fresh's config starts.
// which gives mise's path of a tool's program for the tree: gopls and the github servers are
// mise's tools alone. The npm servers sit below the home, and dotnet puts roslyn there.
func Servers(home string, which func(name string) string) fresh.Servers {
	npm := home + "/.local/lib/language-servers/node_modules/.bin/"
	return fresh.Servers{
		Roslyn:     home + "/.dotnet/tools/roslyn-language-server",
		Docker:     which("docker-language-server"),
		Dockerfile: npm + "docker-langserver",
		Gopls:      which("gopls"),
		HTML:       npm + "vscode-html-language-server",
		Postgres:   which("postgres-language-server"),
	}
}
