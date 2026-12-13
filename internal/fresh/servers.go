// Package fresh is what both sides know of the Fresh editor's config: the language servers that
// its template names, which each side fills with its own paths.
package fresh

// Servers holds the command of each language server that config.json.tmpl starts, by the side's
// paths.
type Servers struct {
	// Roslyn serves C#.
	Roslyn string
	// Docker is docker-language-server, which serves compose files and Dockerfiles.
	Docker string
	// Dockerfile is docker-langserver, npm's, which serves Dockerfiles beside Docker.
	Dockerfile string
	// Gopls serves Go.
	Gopls string
	// HTML is vscode-html-language-server.
	HTML string
	// Postgres is postgres-language-server, which serves SQL.
	Postgres string
}
