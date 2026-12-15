package values

import (
	"github.com/zadykian/ws/internal/fresh"
	"github.com/zadykian/ws/ubuntu/roles/devtools"
)

// LSP is the language servers that Fresh's config starts, at the paths where devtools installs
// them for root, who runs Fresh on Ubuntu's side.
func (Values) LSP() fresh.Servers {
	p := devtools.ServerPaths("/root")
	return fresh.Servers{
		Roslyn:     p["roslyn-language-server"],
		Docker:     p["docker-language-server"],
		Dockerfile: p["dockerfile-language-server"],
		Gopls:      p["gopls"],
		HTML:       p["vscode-html-language-server"],
		Postgres:   p["postgres-language-server"],
	}
}

// LSP is a guest's servers on the host too, as one config serves both. The host installs none of
// them, so Fresh there starts no server.
func (Host) LSP() fresh.Servers { return Values{}.LSP() }
